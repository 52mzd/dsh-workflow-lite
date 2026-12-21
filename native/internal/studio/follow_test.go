//go:build windows || (darwin && !ios) || (linux && !android)

package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Exercise the NSGo controls, polling worker, client readers and original
// projection together. No refresh actions, external clients or real homes.
func TestFollowSessionInWindow(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	codex, dsh := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", codex)
	t.Setenv("DSH_HOME", dsh)
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	spec := filepath.Join(root, ".specrune")
	for _, id := range []string{"alpha", "beta"} {
		write(filepath.Join(spec, "tasks", id, "task.json"), fmt.Sprintf(`{"title":%q,"status":"in_progress"}`, id))
	}
	write(filepath.Join(spec, "tasks/alpha/prd.md"), "任务说明")
	pointer := filepath.Join(spec, ".runtime/sessions/codex_test.json")
	write(pointer, `{"current_task":"alpha","last_seen_at":"2026-12-20T03:00:00Z"}`)
	write(filepath.Join(spec, ".runtime/sessions/dsh_example.json"), `{"current_task":"beta","last_seen_at":"2026-12-20T01:00:00Z"}`)
	log := filepath.Join(codex, "sessions/2026/12/20/rollout-2026-12-20T03-00-00-test.jsonl")
	line := func(step string, minute int) string {
		args := fmt.Sprintf(`{"cmd":"specrune context --mode phase --step %s"}`, step)
		return fmt.Sprintf(`{"timestamp":"2026-12-20T03:%02d:00Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":%q}}`+"\n", minute, args)
	}
	write(log, fmt.Sprintf(`{"type":"session_meta","payload":{"id":"test","cwd":%q}}`+"\n", root)+line("2.1", 1))
	saveProjection := func(step string, at int) {
		write(filepath.Join(dsh, "workflow-lite/projections/beta.json"), fmt.Sprintf(`{
			"task":{"repoRoot":%q,"taskRef":".specrune/tasks/beta"},
			"savedAt":%q,"session":"session-example","currentStep":%q,
			"steps":[{"id":%q,"at":%d}],"cursor":{"seq":2,"time":%d},
			"document":{"nodes":[],"edges":[]}
		}`, root, time.Now().UTC().Format(time.RFC3339Nano), step, step, at, at))
	}
	saveProjection("2.3", 1000)

	a, screen, store := editorScreen(t)
	id := a.lib.Current
	screen.Press("follow")
	screen.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: root}} }
	screen.Press("follow-folder")
	wait := func(task, step string) {
		t.Helper()
		screen.WaitUntil(5*time.Second, func() bool {
			s := a.live.snapshot.Get()
			return s != nil && s.Doc != nil && s.Current.Title == task && s.Cursor == step
		})
	}
	wait("alpha", "2.1")
	screen.Press("show-task-prd")
	screen.Find("text:任务说明")
	f, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString(line("2.2", 2)); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	wait("alpha", "2.2")
	if a.live.selected.Get() != "task-prd" || a.live.snapshot.Get().Status["2.1"] != "done" {
		t.Fatal("lost the selection or history")
	}
	screen.Press("task-overview")
	screen.Press("show-2.2")
	if screen.Exists("node-name") || screen.Exists("run") || screen.Exists("add") {
		t.Fatal("editable controls on a derived graph")
	}
	screen.Press("jump-2.1")
	if a.live.selected.Get() != "2.1" {
		t.Fatal("linked step did not open")
	}
	screen.Press("follow-locate")
	screen.Press("follow-mode")
	screen.WaitUntil(3*time.Second, func() bool { return a.live.snapshot.Get().Selection.Full })
	screen.Find("show-3.4")
	if d := a.live.snapshot.Get(); d.Status["3.4"] != "pending" || len(d.Doc.Nodes) != 15 {
		t.Fatal("full view missing definition steps", d.Status)
	}
	screen.Press("follow-source")
	screen.Press("bind-dsh_example")
	wait("beta", "2.3")
	if a.live.snapshot.Get().Status["2.2"] != "pending" {
		t.Fatal("leaked Codex progress to DSH")
	}
	saveProjection("2.1", 2000)
	wait("beta", "2.1")
	if d := a.live.snapshot.Get(); d.Status["2.3"] != "done" || d.Status["2.1"] != "current" {
		t.Fatal("review loop dropped evidence", d.Status)
	}
	screen.Press("follow-mode")
	screen.WaitUntil(3*time.Second, func() bool { return !a.live.snapshot.Get().Selection.Full })
	if screen.Exists("show-3.4") || !screen.Exists("show-2.3") || !screen.Exists("show-2.1") {
		t.Fatal("follow view did not restore the observed steps")
	}
	screen.Press("follow-source")
	screen.Press("bind-codex_test")
	wait("alpha", "2.2")
	write(pointer, `{"current_task":"beta","last_seen_at":"2026-12-20T04:00:00Z"}`)
	wait("beta", "")
	screen.Press("task-alpha")
	wait("alpha", "")
	if a.live.snapshot.Get().Selection.Task == "" {
		t.Fatal("missing task lock")
	}
	screen.Press("workflow-" + id)
	if a.page.Get() != "editor" || a.lib.Current != id || strings.Contains(store.data, "任务说明") || strings.Contains(store.data, "alpha") {
		t.Fatal("task was persisted or editor changed")
	}
	files, err := os.ReadDir(filepath.Join(spec, "tasks/alpha"))
	if err != nil || len(files) != 2 {
		t.Fatal("unexpected task writes", files, err)
	}
}
