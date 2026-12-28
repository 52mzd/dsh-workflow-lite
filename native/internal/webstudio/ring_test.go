//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

func TestRingReportsActiveStageClient(t *testing.T) {
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ws, entry := bindingProject(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), "#### 2.1 实现")
	c := clientHarness(t)
	w := c.window
	w.ws, w.engine = ws, "codex"
	w.host = &capture{}
	w.run = &output{State: "waiting", Generation: entry.Generation, Steps: []runner.Result{{Host: "pi"}, {Host: "opencode"}, {Host: "dsh"}}}
	for i, step := range w.run.Steps {
		w.run.Index = i
		var live struct{ Items []struct{ Hosts []string } }
		var done bool
		w.readRing([]byte(`{"route":"live"}`), func(v any, err error) {
			raw, _ := json.Marshal(v)
			if err != nil || json.Unmarshal(raw, &live) != nil {
				t.Errorf("failed to read live ring: %v", err)
			}
			done = true
		})
		c.WaitUntil(3*time.Second, func() bool { return done })
		if len(live.Items) != 1 || !slices.Equal(live.Items[0].Hosts, []string{step.Host}) {
			t.Errorf("stage %d should show only %s, got %+v", i, step.Host, live)
		}
	}
}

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
	put(".runtime/sessions/codex_idle.json", `{"current_task":"other"}`)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	log := filepath.Join(home, "sessions/owner.jsonl")
	start := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"owner","cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"one"}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"item_completed","turn_id":"one","item":{"type":"CommandExecution","command":["/bin/zsh","-lc","specrune task current"],"cwd":%q,"status":"completed","exit_code":0}}}
`, cwd, now, now, cwd)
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
		Chats []struct {
			ID, Name, Activity string
			Hosts              []string
		}
	}
	poll := func(tasks, chats int) {
		t.Helper()
		if json.Unmarshal([]byte(read(`{"route":"live"}`, true)), &live) != nil || len(live.Items) != tasks || len(live.Chats) != chats {
			t.Fatal(live)
		}
	}
	poll(0, 1)
	chat := live.Chats[0]
	if chat.Name != filepath.Base(project) || chat.Activity != "查询任务" || strings.Join(chat.Hosts, ",") != "codex" || chat.ID == "" {
		t.Fatal(chat)
	}
	read(fmt.Sprintf(`{"route":"task","id":%q}`, chat.ID), false)
	read(fmt.Sprintf(`{"route":"list","root":%q}`, chat.ID), false)
	put(".runtime/sessions/codex_owner.json", `{"current_task":"live"}`)
	poll(1, 0)
	if live.Items[0].Title != "Visible" || live.Items[0].ID == chat.ID {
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
	put(".runtime/sessions/codex_owner.json", `{"current_task":null}`)
	poll(0, 1)
	if live.Chats[0].ID != chat.ID {
		t.Fatal("unbinding changed the conversation row")
	}
	read(task, false)
	put(".runtime/sessions/codex_owner.json", `{"current_task":"live"}`)
	bindingFile(t, log, start+fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_complete","turn_id":"one"}}`+"\n", now))
	read(task, false)
	poll(0, 0)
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
	scope := reader.scope(ws, launcherRegistry{}, t.TempDir())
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

func TestRingTaskRefreshRejectsInFlightScopeChange(t *testing.T) {
	c := clientHarness(t)
	w := c.window
	defer w.Close()
	ws, _ := bindingProject(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	w.host = &capture{result: []byte(`{"steps":[{"id":"2.1"}],"canvas":{}}`)}
	recent, _ := json.Marshal([]string{ws.path})
	if err := w.cx.Storage().SetItem(recentKey, string(recent)); err != nil {
		t.Fatal(err)
	}
	read := func(req string, revoke bool) []byte {
		t.Helper()
		var done bool
		var result any
		var failure error
		w.readRing([]byte(req), func(v any, err error) { result, failure, done = v, err, true })
		if revoke {
			if err := w.cx.Storage().SetItem(recentKey, "[]"); err != nil {
				t.Fatal(err)
			}
		}
		c.WaitUntil(3*time.Second, func() bool { return done })
		raw, err := json.Marshal(result)
		if !done || failure != nil || err != nil {
			t.Fatalf("read %s: done=%v failure=%v marshal=%v", req, done, failure, err)
		}
		return raw
	}
	first := func(req string) string {
		t.Helper()
		var rows []struct{ ID string }
		if json.Unmarshal(read(req, false), &rows) != nil || len(rows) != 1 || rows[0].ID == "" {
			t.Fatal("missing ring identity", rows)
		}
		return rows[0].ID
	}
	root := first(`{"route":"roots"}`)
	id := first(fmt.Sprintf(`{"route":"list","root":%q}`, root))
	req := fmt.Sprintf(`{"route":"task-refresh","id":%q}`, id)
	var ready struct {
		State string
		Task  struct{ ID string }
	}
	if json.Unmarshal(read(req, false), &ready) != nil || ready.State != "ready" || ready.Task.ID != id {
		t.Fatal(ready)
	}
	if got := string(read(req, true)); got != `{"state":"missing"}` {
		t.Fatal("stale task reached the scene", got)
	}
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
