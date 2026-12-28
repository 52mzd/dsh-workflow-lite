//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

func TestSessionIndexTracksCurrentBindingPerStep(t *testing.T) {
	ws, entry := bindingProject(t)
	dir := t.TempDir()
	pointers := filepath.Join(ws.path, ".specrune/.runtime/sessions")
	pointer := filepath.Join(pointers, "codex_original.json")
	bindingFile(t, pointer, `{"current_task":"demo"}`)
	bindingFile(t, filepath.Join(pointers, "dsh_sibling.json"), `{"current_task":"demo"}`)
	bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2026/12/20/original.jsonl"),
		fmt.Sprintf(`{"type":"session_meta","payload":{"id":"original","cwd":%q}}`+"\n", ws.path))
	report := runner.Run{
		ID: "run-relay", Name: "交接", Engine: "codex", Workspace: ws.path, WorkspaceID: workspaceGeneration(ws),
		Task: entry.ID, Generation: entry.Generation, Status: "finished", Index: 1, Started: 10,
		Steps: []runner.Result{
			{Name: "分析", Host: "codex", Role: "research", Status: "finished", Session: "original", Output: "first reply"},
			{Name: "复核", Host: "dsh", Role: "check", Status: "finished", Session: "session-sibling"},
		},
	}
	save := func(r runner.Run) {
		t.Helper()
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		bindingFile(t, filepath.Join(dir, r.ID+".json"), string(raw))
	}
	save(report)
	independent := runner.Run{ID: "run-standalone", Name: "独立会话", Engine: "dsh", Workspace: ws.path, WorkspaceID: report.WorkspaceID,
		Status: "finished", Started: 9, Steps: []runner.Result{
			{Name: "分析", Host: "dsh", Role: "research", Status: "finished", Session: "session-standalone"},
			{Name: "未运行", Host: "codex", Role: "check", Status: "pending"},
		}}
	save(independent)
	legacy := independent
	legacy.ID, legacy.WorkspaceID = "run-legacy", ""
	save(legacy)
	rows, err := ws.recentSessions(dir)
	if err != nil || len(rows) != 2 || rows[0].Steps[0].Session != "original" {
		t.Fatal("unexpected initial session index", rows, err)
	}
	bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/next/task.json"), `{"title":"Next","status":"in_progress","decompose_reason":"small"}`)
	bindingFile(t, pointer, `{"current_task":"next"}`)
	rows, err = ws.recentSessions(dir)
	if err != nil || len(rows) != 2 || rows[0].ID != report.ID || rows[0].Index != 1 || len(rows[0].Steps) != 2 ||
		rows[0].Steps[0].Session != "" || rows[0].Steps[1].Session != "session-sibling" || rows[1].Steps[0].Session != "session-standalone" {
		t.Fatal("lost sibling, standalone session or original stage indices", rows, err)
	}
	bound, err := ws.boundSessions()
	if err != nil || len(bound) != 1 || bound[0].Task != "next" || bound[0].Session != "original" || bound[0].Unavailable != "" {
		t.Fatal("new owner should be available for takeover", bound, err)
	}
	stale := executionPlan{continuing: &continuation{Report: report.ID, Prompt: "continue"}}
	if err := stale.resolve(ws, dir); err == nil {
		t.Fatal("stale report was accepted")
	}
	plan := executionPlan{continuing: &continuation{External: &bound[0], Prompt: "continue"}}
	if err := plan.resolve(ws, dir); err != nil || plan.Task != "next" {
		t.Fatal("current binding rejected", err)
	}
	history, err := ws.history(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	list := history.([]historyEntry)
	if len(list) != 3 || !slices.Equal(list[0].Hosts, []string{"codex", "dsh"}) || !slices.Equal(list[1].Hosts, []string{"dsh"}) {
		t.Fatal("incorrect history client list", list)
	}
	detail := func(id string) *historyDetail {
		t.Helper()
		raw, err := ws.history(dir, id)
		if err != nil {
			t.Fatal(err)
		}
		return raw.(*historyDetail)
	}
	saved := detail(report.ID)
	if saved.Generation != entry.Generation || saved.Steps[0].Session != "original" || saved.Steps[0].Output != "first reply" ||
		saved.Steps[0].Unavailable == "" || saved.Steps[1].Unavailable != "" || detail(legacy.ID).Steps[0].Unavailable == "" {
		t.Fatal("history should retain original data with per-step reasons", saved)
	}
	bindingFile(t, filepath.Join(pointers, "dsh_standalone.json"), `{"current_task":"next"}`)
	rows, err = ws.recentSessions(dir)
	if err != nil || len(rows) != 1 || rows[0].ID != report.ID || detail(independent.ID).Steps[0].Unavailable != errBinding.Error() {
		t.Fatal("formerly unbound session shadowed the new binding", rows, err)
	}
}

func TestWriterErrorUsesCurrentStepHostAndExactMessage(t *testing.T) {
	const conflict = "thread 01234567-89ab-7cde-8f01-23456789abcd already has an active writer"
	r := runner.Run{Engine: "dsh", Index: 1, Status: "failed", Error: conflict,
		Steps: []runner.Result{{Host: "dsh"}, {Host: "codex"}}}
	if !strings.Contains(runEntry(r).Error, "占用") {
		t.Fatal("missed Codex step after a DSH handoff")
	}
	for _, other := range []string{"thread not found", "server log: " + conflict, conflict + "\nother failure"} {
		r.Error = other
		if got := runEntry(r).Error; got != other {
			t.Errorf("unexpected translation of %q: %q", other, got)
		}
	}
	r.Engine, r.Error = "codex", conflict
	r.Steps[0], r.Steps[1] = r.Steps[1], r.Steps[0]
	if got := runEntry(r).Error; got != conflict {
		t.Fatal("unexpected Codex message for a DSH step", got)
	}
}

func TestProjectHistoryIsReadOnlyAndScoped(t *testing.T) {
	c := clientHarness(t)
	first, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(c.window.data, "runs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	seed := func(value runner.Run) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, value.ID+".json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	seed(runner.Run{ID: "run-old", Name: "遗留记录", Started: 10, Engine: "codex", Workspace: first.path, Status: "running", Steps: []runner.Result{{Name: "阶段", Output: "中断的回答"}}})
	seed(runner.Run{ID: "run-known", Started: 11, Engine: "dsh", Workspace: first.path, Status: "failed", Error: "失败原因", Instance: "inst", Steps: []runner.Result{{Name: "阶段", Output: "历史回答"}}})
	seed(runner.Run{ID: "run-private", Started: 12, Engine: "dsh", Workspace: second.path, Status: "finished", Steps: []runner.Result{{Name: "阶段", Output: "另一个项目"}}})
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(dir, "run-known.json"), filepath.Join(dir, "run-symlink.json")); err != nil {
			t.Fatal(err)
		}
	}
	c.window.ws = first
	root := fmt.Sprintf(`{"root":%q}`, first.path)
	request := func(id string) string { return fmt.Sprintf(`{"root":%q,"id":%q}`, first.path, id) }
	rows, err := c.command(t, "studio_history", root)
	if err != nil {
		t.Fatal(err)
	}
	list := rows.([]historyEntry)
	if len(list) != 2 || list[0].ID != "run-known" || list[1].ID != "run-old" || list[1].Status != "interrupted" || list[1].Instance != "" {
		t.Fatal(list)
	}
	listJSON, _ := json.Marshal(list)
	if strings.Contains(string(listJSON), "回答") || strings.Contains(string(listJSON), first.path) {
		t.Fatal("list contains full output or file paths", string(listJSON))
	}
	saved, err := os.ReadFile(filepath.Join(dir, "run-old.json"))
	if err != nil || !strings.Contains(string(saved), `"status":"running"`) {
		t.Fatal("opening history mutated the original", err)
	}
	value, err := c.command(t, "studio_history_detail", request("run-known"))
	if err != nil {
		t.Fatal(err)
	}
	detail, _ := json.Marshal(value)
	for _, snippet := range []string{`"host":"dsh"`, `"instance":"inst"`, `"error":"失败原因"`, "历史回答"} {
		if !strings.Contains(string(detail), snippet) {
			t.Fatal(string(detail))
		}
	}
	for _, id := range []string{"", "run-private", "run-symlink", "../run-known", "run-foo/../run-known", "run-known.json"} {
		if _, err := c.command(t, "studio_history_detail", request(id)); err == nil {
			t.Fatal("accepted unrelated or invalid ID", id)
		}
	}
	if _, err := c.command(t, "studio_history", fmt.Sprintf(`{"root":%q}`, second.path)); err == nil {
		t.Fatal("accepted another project")
	}
	var got any
	var failure error
	var answered bool
	c.window.historyCommand(web.Request{Cmd: "studio_history_detail", Args: []byte(request("run-known"))}, func(r any, e error) {
		got, failure, answered = r, e, true
	})
	// A project switch before the UI reply invalidates the stale result.
	c.window.ws = second
	c.WaitUntil(3*time.Second, func() bool { return answered })
	if got != nil || failure == nil {
		t.Fatal("stale output after project switch", got, failure)
	}
}
