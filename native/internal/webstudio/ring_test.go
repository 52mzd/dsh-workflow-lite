//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

func TestRingObservesOnlyCurrentlyBoundTemporaryTasks(t *testing.T) {
	c := clientHarness(t)
	w := c.window
	w.host = &capture{result: []byte(`{"steps":[],"visits":[],"owners":[],"canvas":{}}`)}
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	t.Setenv("DSH_HOME", t.TempDir())
	project := t.TempDir()
	cwd := filepath.Join(project, "src")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	put := func(path, body string) { bindingFile(t, filepath.Join(project, ".specrune", path), body) }
	put("workflow.md", "#### 2.1 实现")
	put("tasks/live/task.json", `{"title":"Visible"}`)
	put("tasks/other/task.json", `{"title":"Idle"}`)
	put(".runtime/sessions/codex_owner.json", `{"current_task":"live"}`)
	put(".runtime/sessions/codex_idle.json", `{"current_task":"other"}`)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	log := filepath.Join(home, "sessions/owner.jsonl")
	start := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"owner","cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"one"}}
`, cwd, now)
	bindingFile(t, log, start)
	read := func(request string, expected bool) string {
		t.Helper()
		var result any
		var err error
		var answered bool
		w.handle(web.Request{Cmd: "studio_ring", Args: []byte(request)}, func(v any, e error) { result, err, answered = v, e, true })
		c.WaitUntil(3*time.Second, func() bool { return answered })
		if (err == nil) != expected {
			t.Fatalf("request %s: result=%v error=%v", request, result, err)
		}
		raw, err := json.Marshal(result)
		if err != nil || strings.Contains(string(raw), project) || strings.Contains(string(raw), "codex_owner") {
			t.Fatal("private fields in response", string(raw), err)
		}
		return string(raw)
	}
	var live struct {
		Items []struct{ ID, Root, Title string }
	}
	if json.Unmarshal([]byte(read(`{"route":"live"}`, true)), &live) != nil || len(live.Items) != 1 || live.Items[0].Title != "Visible" {
		t.Fatal(live)
	}
	item := live.Items[0]
	if items := read(`{"route":"roots"}`, true); items != "[]" {
		t.Fatal(items)
	}
	read(fmt.Sprintf(`{"route":"list","root":%q}`, item.Root), false)
	task := fmt.Sprintf(`{"route":"task","id":%q}`, item.ID)
	read(task, true)
	if w.ws.path != "" || len(w.recentProjects()) != 0 || len(w.grants) != 0 {
		t.Fatal("observation created project permission")
	}
	if _, err := prepareProject(projects.New(w.data), project, nil, false); err == nil {
		t.Fatal("temporary project became selectable")
	}
	if files, err := os.ReadDir(w.data); err != nil || len(files) != 0 {
		t.Fatal("preview wrote local state", files, err)
	}
	put(".runtime/sessions/codex_owner.json", `{"current_task":"other"}`)
	read(task, false)
	put(".runtime/sessions/codex_owner.json", `{"current_task":"live"}`)
	bindingFile(t, log, start+fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_complete","turn_id":"one"}}`+"\n", now))
	read(task, false)
	if json.Unmarshal([]byte(read(`{"route":"live"}`, true)), &live) != nil || len(live.Items) != 0 {
		t.Fatal(live)
	}
}

// A single managed report can span multiple clients and repeated reviews.
// The last host on the combined report is not the author of every phase.
func checkRingManagedVisits(t *testing.T, h service) {
	t.Helper()
	ws, entry := bindingProject(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), "#### 2.1 实现\n#### 2.2 审查\n#### 2.3 修复\n")
	ws.setHistoryDir(t.TempDir())
	run := managedFixture(ws, entry)
	run.Status, run.Index, run.Updated = "finished", 1, 210
	run.Steps[0].EndedAt = 150
	run.Steps[0].Phases = []runner.Phase{{ID: "2.2", At: 120}}
	run.Steps = append(run.Steps, runner.Result{Host: "dsh", Session: "session-private", SessionAt: 151, EndedAt: 210, Phases: []runner.Phase{{ID: "2.3", At: 160}, {ID: "2.2", At: 200}}})
	ws.trackManaged(run)
	ws.trackManaged(run)
	if mock, ok := h.(*capture); ok {
		owner := "dsh_managed:" + entry.Generation
		mock.result = []byte(fmt.Sprintf(`{"steps":[{"id":"2.2"},{"id":"2.3"}],"owners":[%q,%q,%q,%q],"visits":[{"id":"2.2","at":120,"kind":"phase"},{"id":"2.3","at":160,"kind":"phase"},{"id":"2.2","at":200,"kind":"phase"},{"id":"2.2","at":205,"kind":"phase"}],"canvas":{}}`, owner, owner, owner, owner))
	}
	db := ring.New(h, projects.New(t.TempDir()))
	reader := ringReader{}
	scope := reader.scope(ws, launcherRegistry{}, t.TempDir(), "dsh")
	query := func(raw string, out any) {
		t.Helper()
		v, err := db.Read(t.Context(), scope, []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(v)
		if err != nil || json.Unmarshal(data, out) != nil || strings.Contains(string(data), "managed:") || strings.Contains(string(data), "session-private") {
			t.Fatal(string(data), err)
		}
	}
	var rows []struct{ ID string }
	query(`{"route":"roots"}`, &rows)
	query(fmt.Sprintf(`{"route":"list","root":%q}`, rows[0].ID), &rows)
	var result struct {
		Visits []struct {
			ID, Host, Token string
			At              int64
			Round           int
		}
	}
	query(fmt.Sprintf(`{"route":"task","id":%q}`, rows[0].ID), &result)
	got := result.Visits
	if len(got) != 3 || got[0].Host != "codex" || got[0].At != 120 || got[1].Host != "dsh" || got[1].At != 160 || got[2].Host != "dsh" || got[2].ID != "2.2" || got[2].Round != 2 || got[2].At != 200 {
		t.Fatalf("lost confirmed managed visits: %+v", got)
	}
	var chat struct {
		Messages []any
		Note     string
	}
	query(fmt.Sprintf(`{"route":"chat","id":%q,"visit":%q}`, rows[0].ID, got[0].Token), &chat)
	if len(chat.Messages) > 0 || !strings.Contains(chat.Note, "托管") {
		t.Fatalf("managed record used as a session: %+v", chat)
	}
}

func TestRingManagedVisits(t *testing.T) {
	checkRingManagedVisits(t, new(capture))
}

func TestRingRejectsResponseAfterRecentProjectRemoval(t *testing.T) {
	c := clientHarness(t)
	w := c.window
	ws, _ := bindingProject(t)
	recent, _ := json.Marshal([]string{ws.path})
	if err := w.cx.Storage().SetItem(recentKey, string(recent)); err != nil {
		t.Fatal(err)
	}
	var answered bool
	var result any
	var failure error
	w.readRing([]byte(`{"route":"roots"}`), func(v any, err error) { result, failure, answered = v, err, true })
	// The worker captured the previous list. Revoke its sole authorization
	// before the NSGo event loop publishes the worker's result.
	if err := w.cx.Storage().SetItem(recentKey, "[]"); err != nil {
		t.Fatal(err)
	}
	c.WaitUntil(3*time.Second, func() bool { return answered })
	if !answered || failure == nil || result != nil {
		t.Fatalf("stale project response accepted, answered=%v error=%v", answered, failure)
	}
}
