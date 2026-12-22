//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/nsgo-dev/nsgo/core"
)

func dialogueHarness(t *testing.T) (clientScreen, string, string, int64) {
	t.Helper()
	c := clientHarness(t)
	w := c.window
	ws, entry := bindingProject(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	bindingFile(t, filepath.Join(ws.path, ".specrune/.runtime/sessions/dsh_worker.json"), `{"current_task":"demo"}`)
	key := "--" + strings.ReplaceAll(strings.Trim(ws.path, "/"), "/", "-") + "--"
	log := filepath.Join(os.Getenv("DSH_HOME"), "sessions", key, "session-worker/session.v4.jsonl")
	at := time.Now().UnixMilli() - 1000
	rows := fmt.Sprintf(`{"type":"session","id":"session-worker","cwd":%q,"version":4}
{"type":"turn/start","time":%d,"data":{"turn":1}}
{"type":"tool/call","time":%d,"data":{"turn":1,"step":1,"callId":"a","name":"bash","arguments":{"command":"specrune context --mode phase --step 2.2"}}}
{"type":"tool/result","time":%d,"data":{"turn":1,"step":1,"message":{"role":"tool","toolCallId":"a"}}}
{"type":"assistant/message","time":%d,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"reasoning","text":"private"},{"type":"text","text":"审查中"}]}}}
`, ws.path, at-10, at, at+1, at+2)
	bindingFile(t, log, rows)
	w.host = &capture{result: json.RawMessage(fmt.Sprintf(`{"steps":[{"id":"2.2"}],"visits":[{"id":"2.2","at":%d}],"owners":["dsh_worker"],"canvas":{}}`, at))}
	w.monitor = &monitorWindow{cx: w.cx, state: core.NewSignalFunc(w.cx, launcher.State{Page: "list", Skin: launcher.SkinRing},
		func(a, b launcher.State) bool { return reflect.DeepEqual(a, b) })}
	w.bindLauncherDialogue()
	w.monitor.publish([]launcher.Project{{
		Root: ws.path, Ref: entry.Ref, Generation: entry.Generation, Host: "dsh", Temporary: true, Status: "active",
		Steps: []launcher.Step{{ID: "2.2", Status: "running"}},
	}}, "", nil)
	return c, log, rows, at
}

func TestLauncherDialogueDSHOnDemandAndRefresh(t *testing.T) {
	c, log, rows, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	if l.dialogue.reader != nil {
		t.Fatal("loaded dialogue without an explicit user action")
	}
	w.launcherAction("step", "2.2")
	state := l.state.GetUntracked
	c.WaitUntil(2*time.Second, func() bool { return !state().Dialogue.Loading })
	d := state().Dialogue
	if d.Total != 1 || d.Host != "dsh" || d.Round != 1 || len(d.Messages) != 1 || d.Messages[0].Text != "审查中" {
		t.Fatalf("missing visible DSH response: %+v", d)
	}
	rows += fmt.Sprintf(`{"type":"user/message","time":%d,"data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"继续"}]}}`+"\n", at+3)
	bindingFile(t, log, rows)
	c.Advance(launcherInterval)
	c.WaitUntil(2*time.Second, func() bool { return len(state().Dialogue.Messages) == 2 })
	if m := state().Dialogue.Messages[1]; m.Text != "继续" || m.Role != "user" {
		t.Fatal(m)
	}
	bindingFile(t, log, rows+fmt.Sprintf(`{"type":"turn/end","time":%d,"data":{"turn":1}}`+"\n", at+4))
	c.Advance(launcherInterval)
	c.WaitUntil(2*time.Second, func() bool { return state().Page == "list" })
	if l.dialogue.reader != nil || len(state().Dialogue.Messages) != 0 || len(w.grants) != 0 || len(w.recentProjects()) != 0 {
		t.Fatal("ended session retained dialogue or workspace authority")
	}
}

func TestLauncherDialogueCancellation(t *testing.T) {
	c, _, _, _ := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	h := &launcherBlockedHost{block: l.state.GetUntracked().Current().Root, started: make(chan struct{}), stopped: make(chan struct{})}
	w.host = h
	w.launcherAction("step", "2.2")
	wait := func(ch chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(2 * time.Second):
			t.Fatal("dialogue worker failed to start or cancel")
		}
	}
	wait(h.started)
	w.launcherAction("compact", "")
	wait(h.stopped)
	c.Settle()
	if s := l.state.GetUntracked(); l.dialogue.reader != nil || s.Page != "compact" || s.Dialogue.StepID != "" {
		t.Fatal("late worker re-opened the conversation")
	}
}

func TestLauncherDesktopDialogueNavigation(t *testing.T) {
	c, _, _, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	s := l.state.GetUntracked()
	s.CanDesktop = true
	l.state.Set(s)
	w.launcherAction("skin", string(launcher.SkinDesktop))
	project := s.Current()
	project.Recent, project.RecentAt = project.Steps, []int64{at}
	other := project
	other.Root = t.TempDir()
	l.publish([]launcher.Project{project, other}, "", nil)

	read := func(command, target string) {
		t.Helper()
		w.launcherAction(command, target)
		c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
		if s := l.state.GetUntracked(); s.Page != "dialogue" || len(s.Dialogue.Messages) != 1 || s.Dialogue.Messages[0].Text != "审查中" {
			t.Fatalf("%s opened the wrong step: %+v", command, s)
		}
	}
	w.launcherAction("graph", "")
	read("step", "2.2")
	w.launcherAction("back", "")
	if s := l.state.GetUntracked(); s.Page != "graph" || s.Dialogue.StepID != "" || l.dialogue.reader != nil {
		t.Fatal("back did not close the desktop dialogue and restore the graph")
	}
	read("visit", "0")
	w.launcherAction("select", other.Root)
	if s := l.state.GetUntracked(); s.Current().Root != other.Root || s.Page != "list" || len(s.Dialogue.Messages) != 0 || l.dialogue.reader != nil {
		t.Fatal("a project switch retained the previous conversation")
	}
	if p := l.prefs; len(p.Roots) != 0 || p.Selected != "" || len(w.grants) != 0 {
		t.Fatal("temporary desktop selection granted workspace access")
	}
}

func TestLauncherDialogueBounds(t *testing.T) {
	rows := make([]evidence.Message, 42)
	for i := range rows {
		rows[i] = evidence.Message{Text: strings.Repeat("审", 2000), At: int64(i)}
	}
	out := monitorMessages(rows)
	if len(out) != 32 || out[0].At != 10 || !utf8.ValidString(out[0].Text) || !strings.HasSuffix(out[0].Text, "（长消息已截断）") {
		t.Fatal("unbounded or broken compact transcript")
	}
}
