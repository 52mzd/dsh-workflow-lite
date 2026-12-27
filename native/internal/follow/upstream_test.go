//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// Set up a real Codex rollout and a DSH plugin projection in isolated homes.
// The caller can append to the rollout while the same Feed is polling.
func feedProject(t *testing.T) (root string, step func(string)) {
	t.Helper()
	root, write := fixture(t)
	base := time.Now().UTC().Add(-time.Minute)
	write("tasks/alpha/task.json", `{"title":"Alpha","status":"in_progress"}`)
	write("tasks/beta/task.json", `{"title":"Beta","status":"in_progress"}`)
	write("workflow.md", "#### 1.1 Notes\n#### 2.1 Work\n#### 2.2 Check\n#### 2.3 Fix\n")
	write(pointer+"codex_demo.json", fmt.Sprintf(`{"current_task":"tasks/alpha","last_seen_at":%q}`, base.Format(time.RFC3339Nano)))
	write(pointer+"dsh_example.json", fmt.Sprintf(`{"current_task":"beta","last_seen_at":%q}`, base.Add(-time.Second).Format(time.RFC3339Nano)))
	writeFile := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite", "projections", "beta.json"),
		fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":".specrune/tasks/beta"},"savedAt":%q,"session":"session-example","currentStep":"2.3","steps":[{"id":"1.1"},{"id":"2.3","at":1000}],"cursor":{"seq":2,"time":1000},"document":{"nodes":[],"edges":[]}}`,
			root, time.Now().UTC().Add(time.Second).Format(time.RFC3339Nano)))
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions", "2026", "12", "20", "rollout-2026-12-20T03-00-00-demo.jsonl")
	log := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"demo","cwd":%q}}`+"\n", root)
	log += `{"type":"response_item","payload":{"type":"message","text":"private specrune context --mode phase --step 1.1"}}` + "\n"
	step = func(id string) {
		t.Helper()
		base = base.Add(time.Second)
		args := fmt.Sprintf(`{"cmd":"specrune context --mode phase --step %s"}`, id)
		log += fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":%q}}`+"\n", base.Format(time.RFC3339Nano), args)
		writeFile(path, log)
	}
	step("2.1")
	return root, step
}

func TestFeedSwitchWithUnchangedHistoricalCalls(t *testing.T) {
	root, _ := feedProject(t)
	feed := NewFeed()
	read := func() observation {
		t.Helper()
		_, sessions, err := feed.Read(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, session := range sessions {
			if session.Host == "codex" {
				var result observation
				if err := json.Unmarshal(session.External, &result); err != nil {
					t.Fatal(err)
				}
				return result
			}
		}
		t.Fatal("missing Codex history")
		return observation{}
	}
	before := read()
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/rollout-2026-12-20T03-00-00-demo.jsonl")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fmt.Fprintf(file, `{"type":"event_msg","payload":{"type":"task_started"}}
{"timestamp":%q,"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","status":"completed","exit_code":0,"cwd":%q,"command":["sh","-c","cd .. && specrune task start alpha"]}}}
`, time.Now().UTC().Format(time.RFC3339Nano), root)
	if closeErr := file.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	after := read()
	if before.Detached || !after.Detached || len(before.Calls) != 1 || !slices.Equal(before.Calls, after.Calls) {
		t.Fatalf("switch should change only the session attachment: %+v -> %+v", before, after)
	}
}

func TestFeedReadsBindingsAndRevokesStaleHistory(t *testing.T) {
	root, step := feedProject(t)
	feed := NewFeed()
	entries, sessions, err := feed.Read(root)
	if err != nil || len(entries) != 2 || len(sessions) != 2 {
		t.Fatal(entries, sessions, err)
	}
	for _, entry := range entries {
		if entry.Ref != ".specrune/tasks/"+entry.ID || entry.Active != (entry.ID == "alpha") ||
			entry.Host != map[string]string{"alpha": "codex", "beta": "dsh"}[entry.ID] {
			t.Fatal(entry)
		}
	}
	for _, s := range sessions {
		var report observation
		if err := json.Unmarshal(s.External, &report); err != nil || report.Generation == "" ||
			report.Ref != ".specrune/tasks/"+s.Task || s.Cwd != root || s.Running || len(s.Steps) != 0 {
			t.Fatal(s, err)
		}
		switch s.Host {
		case "codex":
			if s.Task != "alpha" || len(report.Calls) != 1 || !strings.HasSuffix(report.Calls[0].Command, "--step 2.1") {
				t.Fatal(report)
			}
		case "dsh":
			if s.Task != "beta" || report.Cursor != "2.3" || len(report.Steps) != 1 || report.Steps[0].ID != "2.3" {
				t.Fatal(report)
			}
		default:
			t.Fatal(s.Host)
		}
	}
	step("2.2")
	_, latest, err := feed.Read(root)
	if err != nil || len(latest) != 2 || !strings.Contains(string(latest[0].External), "--step 2.2") || strings.Contains(string(sessions[0].External), "--step 2.2") {
		t.Fatal(latest, err)
	}
	// Moving a binding without a new call cannot seed Beta from Alpha's log.
	rebind := fmt.Sprintf(`{"current_task":"beta","last_seen_at":%q}`, time.Now().UTC().Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(root, ".specrune", pointer, "codex_demo.json"), []byte(rebind), 0600); err != nil {
		t.Fatal(err)
	}
	entries, latest, err = feed.Read(root)
	if err != nil || len(latest) != 1 || latest[0].Host != "dsh" {
		t.Fatal(latest, err)
	}
	for _, entry := range entries {
		if entry.Active != (entry.ID == "beta") {
			t.Fatal(entry)
		}
	}
	if err := os.RemoveAll(filepath.Join(root, ".specrune", pointer)); err != nil {
		t.Fatal(err)
	}
	entries, latest, err = feed.Read(root)
	if err != nil || len(latest) != 1 || latest[0].Host != "dsh" || entries[0].Active || entries[1].Active {
		t.Fatal("detached projection must remain history", entries, latest, err)
	}
}

func TestEntriesShareBindingsButDoNotReadOrDiscardEvidence(t *testing.T) {
	root, step := feedProject(t)
	feed := NewFeed()
	nav, err := feed.Entries(root)
	if err != nil || len(nav) != 2 || feed.history.reader != nil {
		t.Fatal("a navigation poll opened client history", nav, err)
	}
	rows, first, err := feed.Read(root)
	if err != nil || !slices.Equal(nav, rows) || len(first) != 2 {
		t.Fatal(rows, first, err)
	}
	history := feed.history
	step("2.2")
	if next, err := feed.Entries(root); err != nil || !slices.Equal(next, rows) ||
		feed.history != history || len(history.cache) != 2 {
		t.Fatal("metadata poll flushed the evidence cache", next, err)
	}
	rows, after, err := feed.Read(root)
	if err != nil || !slices.Equal(nav, rows) || len(after) != 2 ||
		!strings.Contains(string(after[0].External), "--step 2.2") ||
		strings.Contains(string(first[0].External), "--step 2.2") ||
		&first[1].External[0] != &after[1].External[0] {
		t.Fatal("incremental history did not survive navigation", after, err)
	}
	if err := os.Remove(filepath.Join(root, ".specrune", pointer, "codex_demo.json")); err != nil {
		t.Fatal(err)
	}
	nav, err = feed.Entries(root)
	if err != nil || len(nav) != 2 || len(history.cache) != 2 {
		t.Fatal(nav, err)
	}
	for _, row := range nav {
		if row.Active != (row.ID == "beta") || (row.ID == "alpha" && row.Host != "") {
			t.Fatal("stale pointer", row)
		}
	}
	rows, after, err = feed.Read(root)
	if err != nil || !slices.Equal(rows, nav) || len(after) != 1 || after[0].Host != "dsh" {
		t.Fatal(rows, after, err)
	}
}

func TestConcurrentFeedNavigationKeepsSameNamedTasksInTheirWorkspace(t *testing.T) {
	root, _ := feedProject(t)
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(other, ".specrune", "tasks", "alpha")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	feed := NewFeed()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			rows, sessions, err := feed.Read(root)
			if err != nil || len(rows) != 2 || len(sessions) != 2 || sessions[0].Cwd != root {
				t.Error(rows, sessions, err)
			}
		})
		wg.Go(func() {
			rows, err := feed.Entries(other)
			if err != nil || len(rows) != 1 || rows[0].Active || rows[0].Title != "alpha" {
				t.Error(rows, err)
			}
		})
	}
	wg.Wait()
}

// Exercise the unchanged-project poll with a populated archive and isolated
// client homes, without reading the developer's own tasks or conversations.
func BenchmarkArchivedFeed400(b *testing.B) {
	b.Setenv("DSH_HOME", b.TempDir())
	b.Setenv("CODEX_HOME", b.TempDir())
	root, err := filepath.EvalSymlinks(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	for i := range 400 {
		dir := filepath.Join(root, ".specrune", "tasks", "archive", "2026-12", fmt.Sprintf("task-%03d", i))
		if err := os.MkdirAll(dir, 0700); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "task.json"), []byte(`{"title":"已归档","status":"completed"}`), 0600); err != nil {
			b.Fatal(err)
		}
	}
	for _, mode := range []string{"Read", "Entries"} {
		b.Run(mode, func(b *testing.B) {
			feed := NewFeed()
			if rows, _, err := feed.Read(root); err != nil || len(rows) != 400 {
				b.Fatal(len(rows), err)
			}
			b.ReportAllocs()
			for b.Loop() {
				var rows []Entry
				var err error
				if mode == "Read" {
					rows, _, err = feed.Read(root)
				} else {
					rows, err = feed.Entries(root)
				}
				if err != nil || len(rows) != 400 {
					b.Fatal(len(rows), err)
				}
			}
		})
	}
}

func TestFeedArchivedTaskAndWorkspaceSwitch(t *testing.T) {
	root, write := fixture(t)
	feed := NewFeed()
	write("tasks/archive/2026-12/a/task.json", `{"title":"Old","status":"completed"}`)
	write(pointer+"codex_test.json", `{"current_task":".specrune/tasks/a"}`)
	entries, sessions, err := feed.Read(root)
	if err != nil || len(entries) != 1 || len(sessions) != 0 || entries[0].Ref != ".specrune/tasks/archive/2026-12/a" || !entries[0].Active {
		t.Fatal(entries, sessions, err)
	}
	entries, sessions, err = feed.Read(t.TempDir())
	if err != nil || len(entries)+len(sessions) != 0 {
		t.Fatal(entries, sessions, err)
	}
	if _, _, err := feed.Read(filepath.Join(root, "missing")); err == nil {
		t.Fatal("nonexistent workspace accepted")
	}
}

func TestFeedOnlyForwardsWorkflowInputs(t *testing.T) {
	command := "specrune context --mode phase --step 2.2"
	data, err := externalReport("gen", "ref", evidence.Evidence{
		Events: []evidence.Event{
			{Tool: "exec", Command: "git commit -m private"},
			{Tool: "exec", Command: "specrune task create private --slug x"},
			{Tool: "exec", Command: "echo \"" + command + "\""},
			{Tool: "exec", Command: "cat <<EOF\n" + command + "\nprivate\nEOF"},
			{Tool: "exec", Command: command + strings.Repeat("private", 1024)},
			{Tool: "write", Path: "private"},
			{Tool: "apply_patch", Path: ".specrune/tasks/x/prd.md", Command: "private"},
			{Tool: "specrune_check", Command: "private"},
			{Tool: "exec", Command: "cd 'private dir' && " + command + "; echo private"},
		},
		Steps: []evidence.Step{{ID: "1.1"}, {ID: "2.1", Inferred: true, At: 100}},
	})
	var report observation
	if err != nil || json.Unmarshal(data, &report) != nil || strings.Contains(string(data), "private") || len(report.Calls) != 5 || len(report.Steps) != 0 {
		t.Fatal(string(data), err)
	}
	if report.Calls[0].Command != "git commit" || report.Calls[1].Command != "specrune task create" || report.Calls[4].Command != command {
		t.Fatal(report.Calls)
	}
}
