//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func fixture(t *testing.T) (string, func(string, string)) {
	t.Helper()
	t.Setenv("DSH_HOME", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root, func(name, content string) {
		t.Helper()
		path := filepath.Join(root, ".specrune", name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

const pointer = ".runtime/sessions/"

func TestArchiveScanKeepsSameNamedTasksSeparate(t *testing.T) {
	root, write := fixture(t)
	write("tasks/same/task.json", `{"title":"Current"}`)
	write("tasks/archive/2026-10/same/task.json", `{"title":"October"}`)
	write("tasks/archive/2026-11/same/task.json", `{"title":"November"}`)
	write("tasks/archive/bad-month/same/task.json", `{"title":"Invalid"}`)
	spec, err := os.OpenRoot(filepath.Join(root, ".specrune"))
	if err != nil {
		t.Fatal(err)
	}
	defer spec.Close()
	var idx index
	check := func(active string, latest string) {
		t.Helper()
		c := idx.scan(spec, root)
		idx.prune()
		if len(c.Tasks) != 3 || len(idx.files) != 3 {
			t.Fatalf("tasks=%v cached=%d", c.Tasks, len(idx.files))
		}
		selected := c.Find(idx.taskFor(root, "same"))
		if selected == nil || selected.ID != active || selected.Title != latest {
			t.Fatalf("selected=%+v", selected)
		}
		older := c.Find(idx.taskFor(root, "tasks/archive/2026-10/same"))
		if older == nil || older.Title != "October" || !older.Archived {
			t.Fatalf("older=%+v", older)
		}
	}
	check("same", "Current")
	check("same", "Current")
	if err := spec.Mkdir("tasks/archive/2026-12", 0700); err != nil {
		t.Fatal(err)
	}
	if err := spec.Rename("tasks/same", "tasks/archive/2026-12/same"); err != nil {
		t.Fatal(err)
	}
	write("tasks/archive/2026-12/same/task.json", `{"title":"December"}`)
	check("archive/2026-12/same", "December")
}

func TestHostSelectionAndPointerFallback(t *testing.T) {
	root, write := fixture(t)
	write("tasks/a/task.json", `{"title":"Alpha","status":"planning"}`)
	write("tasks/b/task.json", `{"title":"Beta","status":"in_progress"}`)
	write(pointer+"dsh_session-id.json", `{"current_task":"a","last_seen_at":"2026-01-01T00:00:00Z"}`)
	write(pointer+"codex_id.json", `{"current_task":"tasks/b","last_seen_at":"2026-02-01T00:00:00Z"}`)
	m := New()
	first := m.Read(root, Selection{})
	if first.Current == nil || first.Current.Title != "Beta" || first.Cursor != "" || first.Status["2.1"] != "pending" {
		t.Fatal(first)
	}
	dsh := Selection{Session: "dsh_id"}
	if d := m.Read(root, dsh); d.Current == nil || d.Current.ID != "a" || d.Current.Phase != "plan" {
		t.Fatal(d)
	}
	for _, item := range []struct{ data, problem string }{
		{`{"current_task":""}`, "没有绑定"},
		{`{"current_task":"missing"}`, "已失效"},
		{`{"current_task":"tasks/../a"}`, "已失效"},
		{"{", "已移除"},
	} {
		write(pointer+"dsh_id.json", item.data)
		if d := m.Read(root, dsh); d.Current != nil || !strings.Contains(d.Issue, item.problem) {
			t.Fatal(item, d)
		}
	}
	absolute, _ := json.Marshal(map[string]string{"current_task": filepath.Join(root, ".specrune", "tasks", "a")})
	write(pointer+"dsh_id.json", string(absolute))
	if d := m.Read(root, dsh); d.Current == nil || d.Current.ID != "a" || len(d.Sessions) != 2 {
		t.Fatal(d)
	}
}

type calls map[string]evidence.Evidence

func (c calls) Read(q evidence.Query) evidence.Evidence { return c[q.Session] }

func TestGenerationAndEvidence(t *testing.T) {
	root, write := fixture(t)
	write("tasks/a/task.json", `{"status":"in_progress"}`)
	write("tasks/a/prd.md", strings.Repeat("A", 72000))
	write(pointer+"codex_id.json", `{"current_task":".specrune/tasks/a"}`)
	cmd := func(step string, at int64) evidence.Event {
		return evidence.Event{Command: "specrune context --mode phase --step " + step, At: at}
	}
	source := calls{"id": {Events: []evidence.Event{cmd("2.2", 100), cmd("2.3", 110)}}}
	m := New()
	m.reader = source
	d := m.Read(root, Selection{})
	if d.Current == nil || d.Cursor != "2.3" || d.Status["2.2"] != "done" || d.Status["2.3"] != "current" || !strings.Contains(d.Files["task-prd"].Text, "64 KiB") {
		t.Fatal(d)
	}
	pinned := Selection{Task: d.Current.Key, Full: true}
	source["id"] = evidence.Evidence{Events: []evidence.Event{cmd("2.1", 120)}}
	d = m.Read(root, pinned)
	if d.Cursor != "2.1" || d.Status["2.3"] != "done" || len(d.Conditions) == 0 {
		t.Fatal(d)
	}
	archive := filepath.Join(root, ".specrune", "tasks", "archive", "2026-12")
	if err := os.MkdirAll(archive, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, ".specrune", "tasks", "a"), filepath.Join(archive, "a")); err != nil {
		t.Fatal(err)
	}
	delete(source, "id")
	write("tasks/archive/2026-12/a/task.json", `{"status":"completed"}`)
	d = m.Read(root, Selection{Session: "codex_id"})
	if d.Current == nil || !d.Current.Archived || d.Current.Key != pinned.Task || d.Status["2.3"] != "done" || d.Cursor != "" {
		t.Fatal(d)
	}
	write("tasks/a/task.json", `{"title":"replacement","status":"reviewing"}`)
	d = m.Read(root, Selection{Session: "codex_id"})
	if d.Current == nil || d.Current.Key == pinned.Task || d.Current.Phase != "plan" || d.Status["2.3"] != "" || d.Files["task-prd"].Name != "" {
		t.Fatal(d)
	}
	if old := m.Read(root, pinned); old.Current == nil || !old.Current.Archived || old.Status["2.3"] != "done" {
		t.Fatal(old)
	}
}

func TestSymlinksAndWorkflowScope(t *testing.T) {
	root, write := fixture(t)
	write("tasks/a/task.json", `{"title":"visible","status":"planning"}`)
	write("workflow.md", "#### 1.1 需求\n\n#### 2.1 实施\n")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "prd.md"), []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	tasks := filepath.Join(root, ".specrune", "tasks")
	if err := os.Symlink(outside, filepath.Join(tasks, "escape")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(filepath.Join(outside, "prd.md"), filepath.Join(tasks, "a", "prd.md")); err != nil {
		t.Fatal(err)
	}
	write(pointer+"codex_id.json", `{"current_task":"escape"}`)
	m := New()
	d := m.Read(root, Selection{Full: true})
	if len(d.Tasks) != 1 || d.Doc == nil || len(d.Doc.Nodes) != 2 || len(d.Files) != 0 || d.Status["1.1"] != "pending" {
		t.Fatal(d)
	}
	if x := m.Read(root, Selection{Session: "codex_id"}); x.Current != nil || x.Doc != nil {
		t.Fatal(x)
	}
}

func TestStaleCursorAndInferredEvidence(t *testing.T) {
	root, write := fixture(t)
	write("tasks/a/task.json", `{"status":"in_progress"}`)
	write("tasks/a/prd.md", strings.Repeat("a", 801))
	write(pointer+"codex_abc.json", `{"current_task":"a"}`)
	write(pointer+"dsh_abc.json", `{"current_task":"a"}`)
	source := calls{"session-abc": {Steps: []evidence.Step{{ID: "2.1", At: 20}}, Cursor: "2.1", Updated: 20},
		"abc": {Events: []evidence.Event{{Tool: "specrune_check", At: 30}}}}
	m := New()
	m.reader = source
	d := m.Read(root, Selection{})
	if d.Cursor != "" || d.Status["1.1"] != "inferred" || d.Status["2.1"] != "done" || d.Observed["2.1"] != 20 || d.Status["2.2"] != "done" {
		t.Fatalf("stale cursor %q, states %v, at %v", d.Cursor, d.Status, d.Observed)
	}
	if d = m.Read(root, Selection{Session: "dsh_abc"}); d.Cursor != "2.1" {
		t.Fatal("session lock lost cursor", d.Cursor)
	}
}

func TestMonitorResearchHintFollowsOnlyLocalReports(t *testing.T) {
	root, write := fixture(t)
	write("tasks/a/task.json", `{"status":"completed"}`)
	write("tasks/a/research/nested/report.md", "nested")
	write("tasks/a/research/not-a-report.txt", "text")
	write("tasks/a/research/empty.md", "")
	write("tasks/a/research/.md", "not a report")
	write("foreign/research/report.md", "foreign")
	reports := filepath.Join(root, ".specrune/tasks/a/research")
	foreign := filepath.Join(root, ".specrune/foreign/research/report.md")
	if err := os.Symlink(foreign, filepath.Join(reports, "link.md")); err != nil {
		t.Skip(err)
	}
	if err := os.Link(foreign, filepath.Join(reports, "hardlink.md")); err != nil {
		t.Skip(err)
	}
	m := New()
	check := func(want string) {
		t.Helper()
		got := m.Read(root, Selection{})
		if got.Issue != "" || got.Status["1.2"] != want || len(got.Observed) != 0 || got.Cursor != "" {
			t.Fatalf("report hint %q: %v, %v, %s", want, got.Status, got.Observed, got.Issue)
		}
	}
	check("")
	write("tasks/a/research/report.MD", "local")
	check("inferred")
	write("tasks/a/research/report.MD", "")
	check("")
	if err := os.Rename(reports, reports+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(foreign), reports); err != nil {
		t.Fatal(err)
	}
	check("")
}

func TestRemovedTaskNeverReusesHistory(t *testing.T) {
	root, write := fixture(t)
	write("tasks/a/task.json", `{"status":"in_progress"}`)
	m := New()
	source := calls{"": {Steps: []evidence.Step{{ID: "2.3", At: 20}}}}
	m.reader = source
	first := m.Read(root, Selection{})
	if first.Status["2.3"] != "done" {
		t.Fatal(first)
	}
	if err := os.RemoveAll(filepath.Join(root, ".specrune", "tasks", "a")); err != nil {
		t.Fatal(err)
	}
	if d := m.Read(root, Selection{}); d.Doc != nil {
		t.Fatal(d)
	}
	delete(source, "")
	write("tasks/a/task.json", `{"status":"in_progress"}`)
	d := m.Read(root, Selection{})
	if d.Current == nil || d.Current.Key == first.Current.Key || !d.Current.Recreated || d.Status["2.3"] != "" {
		t.Fatal(d)
	}
	if x := m.Read(root, Selection{Task: first.Current.Key}); x.Doc != nil || x.Issue == "" {
		t.Fatal(x)
	}
}
