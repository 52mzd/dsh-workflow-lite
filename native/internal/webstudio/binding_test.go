//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

const bindingTask = `{"title":"Relay","status":"in_progress","decompose_reason":"single purpose"}`

func bindingFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func bindingProject(t *testing.T) (*workspace, follow.Entry) {
	t.Helper()
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("DSH_HOME", t.TempDir())
	ws, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/demo/task.json"), bindingTask)
	rows, err := ws.entries()
	if err != nil || len(rows) != 1 || rows[0].Generation == "" {
		t.Fatal(rows, err)
	}
	return ws, rows[0]
}

func TestBindingTracksOriginalDirectory(t *testing.T) {
	ws, entry := bindingProject(t)
	rootID := workspaceGeneration(ws)
	if rootID == "" {
		t.Fatal("missing project identity")
	}
	for _, id := range []string{"../demo", "archive/2026-01/demo", ".", "demo/."} {
		if _, err := ws.relayTask(id, entry.Generation); err == nil {
			t.Fatalf("accepted %q", id)
		}
	}
	if _, err := ws.relayTask("demo", ""); err == nil {
		t.Fatal("empty generation accepted")
	}
	dir := filepath.Join(ws.path, entry.Ref)
	for _, raw := range []string{`{}`, `{"decompose_reason":" "}`, `{"children":["a"],"status":"completed"}`} {
		bindingFile(t, filepath.Join(dir, "task.json"), raw)
		if _, err := ws.relayTask(entry.ID, entry.Generation); err == nil {
			t.Fatal("invalid task allowed", raw)
		}
	}
	bindingFile(t, filepath.Join(dir, "updated"), `{"title":"Updated","children":["part"]}`)
	if err := os.Rename(filepath.Join(dir, "updated"), filepath.Join(dir, "task.json")); err != nil {
		t.Fatal(err)
	}
	if e, err := ws.relayTask(entry.ID, entry.Generation); err != nil || e.Title != "Updated" {
		t.Fatal(e, err)
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(dir, "task.json"), bindingTask)
	if _, err := ws.relayTask(entry.ID, entry.Generation); err == nil {
		t.Fatal("reused task path accepted")
	}
	old := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(ws.path, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(ws.path, 0700); err != nil {
		t.Fatal(err)
	}
	other, err := openWorkspace(ws.path)
	if err != nil || workspaceGeneration(ws) != "" || workspaceGeneration(other) == rootID {
		t.Fatal("reused project path accepted", err)
	}
}

func TestBindingChecksPrimaryAndRejectsLinks(t *testing.T) {
	ws, entry := bindingProject(t)
	if err := ws.verifyBinding(follow.Entry{}, "codex", "local"); err != nil {
		t.Fatal(err)
	}
	pointers := filepath.Join(ws.path, ".specrune/.runtime/sessions")
	bindingFile(t, filepath.Join(pointers, "dsh_session-local.json"), `{"current_task":"tasks/demo"}`)
	if err := ws.verifyBinding(entry, "dsh", "session-local"); err != nil {
		t.Fatal(err)
	}
	if ws.verifyBinding(follow.Entry{}, "dsh", "local") == nil {
		t.Fatal("unbound claim succeeded")
	}
	primary := filepath.Join(pointers, "dsh_local.json")
	for _, text := range []string{`{"current_task":""}`, `{"current_task":"stale"}`, `{"current_task":"tasks/../demo"}`, `[]`, `null`, `!`} {
		bindingFile(t, primary, text)
		if ws.verifyBinding(entry, "dsh", "session-local") == nil {
			t.Fatal("legacy key shadowed primary", text)
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Remove(primary); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("dsh_session-local.json", primary); err != nil {
			t.Fatal(err)
		}
		if ws.verifyBinding(entry, "dsh", "session-local") == nil || ws.verifyBinding(follow.Entry{}, "dsh", "session-local") == nil {
			t.Fatal("pointer link accepted")
		}
		if err := os.Symlink(t.TempDir(), filepath.Join(ws.path, ".specrune/.state")); err != nil {
			t.Fatal(err)
		}
		if _, err := ws.cliTask(entry); err == nil {
			t.Fatal("snapshot link accepted")
		}
	}
}

func TestExternalBindingRequiresRealSession(t *testing.T) {
	ws, entry := bindingProject(t)
	pointer := filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_demo.json")
	bindingFile(t, pointer, `{"current_task":"demo"}`)
	load := func(n int) {
		t.Helper()
		rows, err := ws.boundSessions()
		if err != nil || len(rows) != n {
			t.Fatalf("sessions=%+v, want %d; %v", rows, n, err)
		}
		if n > 0 && (rows[0].Generation != entry.Generation || rows[0].Session != "demo" || rows[0].Host != "codex") {
			t.Fatal(rows)
		}
		if ok := ws.verifyExternal(entry, "codex", "demo") == nil; ok != (n > 0) {
			t.Fatalf("verifyExternal=%v, count=%d", ok, n)
		}
	}
	load(0)
	header := func(root, session string) {
		line, _ := json.Marshal(map[string]any{"type": "session_meta", "payload": map[string]any{"id": session, "cwd": root}})
		bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/demo.jsonl"), string(line)+"\n")
	}
	header(t.TempDir(), "demo")
	load(0)
	header(ws.path, "not-demo")
	load(0)
	header(ws.path, "demo")
	load(1)
	bindingFile(t, pointer, `{"current_task":"other"}`)
	load(0)
	bindingFile(t, pointer, `{"current_task":"demo"}`)
	bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/archive/2026-11/demo/task.json"), bindingTask)
	load(0)
}

func TestVerifiedExternalSessionCanBeUnavailable(t *testing.T) {
	ws, task := bindingProject(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_demo.json"), `{"current_task":"demo"}`)
	subdir := filepath.Join(ws.path, "client")
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	writeHeader := func(cwd string) {
		t.Helper()
		bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/demo.jsonl"),
			fmt.Sprintf(`{"type":"session_meta","payload":{"id":"demo","cwd":%q}}`+"\n", cwd))
	}
	checkDisabled := func(reason string) {
		t.Helper()
		rows, err := ws.boundSessions()
		if err != nil || len(rows) != 1 || !strings.Contains(rows[0].Unavailable, reason) || rows[0].Generation != task.Generation {
			t.Fatal("verified unavailable session missing", rows, err)
		}
		// A stale or manipulated picker must not enable the launch.
		rows[0].Unavailable = ""
		plan := executionPlan{continuing: &continuation{External: &rows[0], Prompt: "resume"}}
		if err := plan.resolve(ws, t.TempDir()); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatal("launch did not verify current availability", err)
		}
	}
	writeHeader(subdir)
	checkDisabled("子目录")
	writeHeader(ws.path)
	bindingFile(t, filepath.Join(ws.path, task.Ref, "task.json"), `{"title":"Relay","status":"planning"}`)
	checkDisabled("拆分")
	writeHeader(t.TempDir())
	if rows, err := ws.boundSessions(); err != nil || len(rows) != 0 {
		t.Fatal("unverified session revealed while task unavailable", rows, err)
	}
}

const mockSpec = `#!/bin/sh
set -eu
test -z "${DSH_SESSION_ID-}${CODEX_THREAD_ID-}${SPECRUNE_CONTEXT_ID-}"
test "$3 $4" = "--repo ."
case "$1 $2" in
  "task start")
    test "$5 $6 $7 $8" = "--json --context-key dsh_local .specrune/tasks/demo"
    mkdir -p .specrune/.runtime/sessions
    echo '{"current_task":".specrune/tasks/demo"}' > .specrune/.runtime/sessions/dsh_local.json
    echo '{"taskRef":".specrune/tasks/demo","degraded":false}'
    ;;
  "context compile")
    test "$5 $6 $7 $8" = "--role check --task .specrune/tasks/demo"
    echo '{"task":".specrune/tasks/demo","role":"check","context":"the task","warnings":["warning"]}'
    ;;
  *) exit 1 ;;
esac
if test -f replace; then
    mv .specrune/tasks/demo .specrune/tasks/before
    cp -R .specrune/tasks/before .specrune/tasks/demo
fi
`

func TestBindingCLIRechecksBothBoundaries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	for _, mode := range []string{"ok", "context", "task"} {
		t.Run(mode, func(t *testing.T) {
			ws, e := bindingProject(t)
			trusted := t.TempDir()
			for path, text := range map[string]string{ws.path: "#!/bin/sh\nexit 1", trusted: mockSpec} {
				if err := os.WriteFile(filepath.Join(path, "specrune"), []byte(text), 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", strings.Join([]string{".", ws.path, trusted, "/bin", "/usr/bin"}, ":"))
			for _, v := range []string{"CODEX_THREAD_ID", "DSH_SESSION_ID", "SPECRUNE_CONTEXT_ID"} {
				t.Setenv(v, "outside")
			}
			ctx := context.Background()
			swap := func() { bindingFile(t, filepath.Join(ws.path, "replace"), "") }
			if mode == "context" {
				swap()
			}
			block, err := ws.taskPrompt(ctx, e, "check")
			if mode == "context" {
				if err == nil || block != "" {
					t.Fatal("context after replacement", block, err)
				}
				return
			}
			if err != nil || block != "[SpecRune] warning\n\nthe task" {
				t.Fatal(block, err)
			}
			if mode == "task" {
				swap()
			}
			err = ws.bindTask(ctx, e, "dsh", "session-local")
			if (err != nil) != (mode == "task") {
				t.Fatal("bind result", err)
			}
			if mode == "ok" && ws.bindTask(ctx, e, "dsh", "session-local") == nil {
				t.Fatal("overwrote an existing session")
			}
		})
	}
}

func TestBindingInstalledSpecRune(t *testing.T) {
	if os.Getenv("WL_REAL_SPECRUNE") != "1" {
		t.Skip("requires a local SpecRune CLI")
	}
	ws, e := bindingProject(t)
	t.Setenv("HOME", t.TempDir())
	write := func(rel, content string) { bindingFile(t, filepath.Join(ws.path, ".specrune", rel), content) }
	write(".developer", "name=relay-test\n")
	write("workflow.md", "# Workflow\n")
	write("spec/index.md", "# Disposable test guidance\n")
	for _, role := range []string{"implement", "check"} {
		write("tasks/demo/"+role+".jsonl", `{"file":".specrune/spec/index.md","reason":"Fixture"}`+"\n")
	}
	ctx := context.Background()
	for _, host := range []string{"codex", "dsh"} {
		session := fmt.Sprintf("local-%s", host)
		if host == "dsh" {
			session = "session-" + session
		}
		if err := ws.bindTask(ctx, e, host, session); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{"implement", "check", "research"} {
		block, err := ws.taskPrompt(ctx, e, role)
		if err != nil || block == "" || role != "research" && !strings.Contains(block, "Disposable test guidance") {
			t.Fatal(role, err)
		}
	}
}
