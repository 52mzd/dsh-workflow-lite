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
	key := evidence.DSHProjectKey(ws.path)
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
	w.monitor = &monitorWindow{cx: w.cx, state: core.NewSignalFunc(w.cx, launcher.State{Page: "list", Skin: launcher.SkinDesktop, CanDesktop: true},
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

func dialogueRounds(t *testing.T) (clientScreen, *previewGate) {
	t.Helper()
	c, log, rows, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	p := l.state.GetUntracked().Current()
	p.Recent = []launcher.Step{p.Steps[0], p.Steps[0]}
	p.RecentAt = []int64{at, at + 3}
	l.publish([]launcher.Project{p}, "", nil)
	bindingFile(t, log, rows+fmt.Sprintf(`{"type":"assistant/message","time":%d,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"复审中"}]}}}
`, at+4))
	result := fmt.Sprintf(`{"steps":[{"id":"2.2"}],"visits":[{"id":"2.2","at":%d},{"id":"2.2","at":%d}],"owners":["dsh_worker","dsh_worker"],"canvas":{}}`, at, at+3)
	h := &previewGate{service: &capture{result: json.RawMessage(result)}, release: make(chan struct{}), canceled: make(chan struct{})}
	w.host = h
	return c, h
}

func TestLauncherDialogueReusesTaskAcrossRounds(t *testing.T) {
	c, h := dialogueRounds(t)
	close(h.release)
	w, l := c.window, c.window.monitor
	p := l.state.GetUntracked().Current()
	read := func(command, arg string, round int, text string) {
		t.Helper()
		w.launcherAction(command, arg)
		if d := l.state.GetUntracked().Dialogue; !d.Loading || len(d.Messages) != 0 {
			t.Fatal("switch retained the previous visit", d)
		}
		c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
		d := l.state.GetUntracked().Dialogue
		if d.Round != round || d.Total != 2 || d.At != p.RecentAt[round-1] || len(d.Messages) != 1 || d.Messages[0].Text != text {
			t.Fatal("wrong round", d)
		}
	}
	read("step", "2.2", 2, "复审中")
	read("round", "1", 1, "审查中")
	read("visit", "1", 2, "复审中")
	if h.calls.Load() != 1 {
		t.Fatalf("switch repeated cold projection, calls = %d", h.calls.Load())
	}
	w.launcherAction("back", "")
	read("visit", "0", 1, "审查中")
	if h.calls.Load() != 2 {
		t.Fatal("reopening reused a closed reader")
	}
	// A cached projection cannot substitute for a live task binding.
	bindingFile(t, filepath.Join(p.Root, ".specrune/.runtime/sessions/dsh_worker.json"), "{}")
	w.launcherAction("round", "2")
	c.WaitUntil(2*time.Second, func() bool { return l.state.GetUntracked().Page == "list" })
	if l.dialogue.reader != nil || len(l.state.GetUntracked().Dialogue.Messages) != 0 {
		t.Fatal("revoked task retained a dialogue")
	}
}

func TestLauncherDialogueReselectAfterStaleVisit(t *testing.T) {
	c, h := dialogueRounds(t)
	close(h.release)
	w, l := c.window, c.window.monitor
	p := l.state.GetUntracked().Current()
	p.RecentAt = []int64{p.RecentAt[0] - 1, p.RecentAt[1]}
	l.publish([]launcher.Project{p}, "", nil)
	w.launcherAction("visit", "0")
	c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
	if d := l.state.GetUntracked().Dialogue; d.Round != 0 || d.At != 0 || d.Issue == "" || len(d.Messages) != 0 {
		t.Fatal("an unconfirmed visit must not fall back to another round", d)
	}
	// The title asks for the latest round, even though the stale visit's
	// rendered step, round and time are identical to this fresh request.
	w.launcherAction("step", "2.2")
	c.Advance(launcherInterval)
	c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
	d := l.state.GetUntracked().Dialogue
	if d.Round != 2 || d.At != p.RecentAt[1] || len(d.Messages) != 1 || d.Messages[0].Text != "复审中" || h.calls.Load() != 1 {
		t.Fatal("reselecting the title did not open the latest round on the warm reader", d, h.calls.Load())
	}
}

func TestLauncherDialogueReselectBlockedStep(t *testing.T) {
	for _, phase := range []string{"after-timeout", "while-loading"} {
		t.Run(phase, func(t *testing.T) {
			c, h := dialogueRounds(t)
			w, l := c.window, c.window.monitor
			drain := make(chan struct{})
			defer close(drain)
			h.drain = drain
			w.launcherAction("step", "2.2")
			c.WaitUntil(2*time.Second, func() bool { return h.calls.Load() == 1 })
			reader := l.dialogue.reader
			if phase == "after-timeout" {
				c.Advance(previewTimeout)
				if d := l.state.GetUntracked().Dialogue; d.Loading || d.Issue != dialogueTimeoutIssue {
					t.Fatal("the first read did not time out", d)
				}
			} else {
				c.Advance(time.Second)
			}
			w.launcherAction("step", "2.2")
			c.Advance(previewTimeout - time.Second)
			if d := l.state.GetUntracked().Dialogue; !d.Loading || d.Issue != "" {
				t.Fatal("the previous timeout reached the new selection", d)
			}
			// A monitor refresh must not restart the user's timeout.
			p := l.state.GetUntracked().Current()
			p.Updated++
			l.publish([]launcher.Project{p}, "", nil)
			c.Advance(time.Second)
			d := l.state.GetUntracked().Dialogue
			if d.Loading || d.Issue != dialogueTimeoutIssue || reader != l.dialogue.reader || h.calls.Load() != 1 {
				t.Fatal("reselecting the same step did not get an independent timeout on the same reader", d, h.calls.Load())
			}
		})
	}
}

func TestLauncherDialogueRapidSwitch(t *testing.T) {
	c, h := dialogueRounds(t)
	w, l := c.window, c.window.monitor
	// Simulate an uninterruptible section of the first read. Superseded
	// selections should leave the queue without starting another projection.
	drain := make(chan struct{})
	h.drain = drain
	w.launcherAction("visit", "0")
	c.WaitUntil(2*time.Second, func() bool { return h.calls.Load() == 1 })
	first := l.dialogue.reader
	c.Advance(time.Second)
	for _, i := range []string{"1", "0", "1"} {
		w.launcherAction("visit", i)
	}
	c.Advance(previewTimeout - time.Second)
	d := l.state.GetUntracked().Dialogue
	close(drain)
	if first != l.dialogue.reader || !d.Loading || d.Issue != "" || len(d.Messages) != 0 {
		t.Fatal("a superseded selection replaced the reader or timed out the last visit", d)
	}
	select {
	case <-h.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("the first visit was not canceled")
	}
	c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
	d = l.state.GetUntracked().Dialogue
	if h.calls.Load() != 2 || d.Round != 2 || len(d.Messages) != 1 || d.Messages[0].Text != "复审中" {
		t.Fatal("rapid switch delivered the wrong visit or ran extra projections", d, h.calls.Load())
	}
}

func TestLauncherDialogueTimeoutRetries(t *testing.T) {
	c, _, _, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	p := l.state.GetUntracked().Current()
	p.Recent, p.RecentAt = p.Steps, []int64{at}
	l.publish([]launcher.Project{p}, "", nil)
	h := &previewGate{service: w.host, release: make(chan struct{}), canceled: make(chan struct{})}
	w.host = h
	w.launcherAction("visit", "0")
	c.WaitUntil(2*time.Second, func() bool { return h.calls.Load() == 1 })
	p.Updated++
	l.publish([]launcher.Project{p}, "", nil)
	c.Advance(previewTimeout)
	if d := l.state.GetUntracked().Dialogue; d.Loading || d.At != at || !strings.Contains(d.Issue, "超时") {
		t.Fatal("stalled read did not leave loading on the selected visit", d)
	}
	c.WaitUntil(2*time.Second, func() bool {
		c.Advance(100 * time.Millisecond)
		return len(l.state.GetUntracked().Dialogue.Messages) > 0
	})
	d := l.state.GetUntracked().Dialogue
	if d.At != at || d.Issue != "" || d.Messages[0].Text != "审查中" || h.calls.Load() != 2 {
		t.Fatal("unexpected retry", d, h.calls.Load())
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

func TestLauncherDialogueStopsOnDisplayFallback(t *testing.T) {
	c, gate := dialogueRounds(t)
	close(gate.release)
	w, l := c.window, c.window.monitor
	w.launcherAction("visit", "1")
	c.WaitUntil(2*time.Second, func() bool { return len(l.state.GetUntracked().Dialogue.Messages) != 0 })
	s := l.state.GetUntracked()
	s.CanDesktop = false
	l.state.Set(s)
	c.Settle()
	if s = l.state.GetUntracked(); s.Page != "list" || s.Dialogue.StepID != "" || len(s.Dialogue.Messages) != 0 || l.dialogue.reader != nil {
		t.Fatal("falling back to the floating monitor retained a dialogue")
	}
	w.launcherAction("step", "2.2")
	w.launcherAction("visit", "0")
	c.Advance(launcherInterval)
	if s = l.state.GetUntracked(); s.Skin != launcher.SkinDesktop || s.Page != "list" || l.dialogue.reader != nil || gate.calls.Load() != 1 {
		t.Fatal("a stale desktop action reopened a conversation after fallback")
	}
}

func TestLauncherDesktopDialogueRoundSwitch(t *testing.T) {
	c, gate := dialogueRounds(t)
	close(gate.release)
	w, l := c.window, c.window.monitor
	w.launcherAction("visit", "1")
	c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
	for _, round := range []int{1, 2} {
		w.launcherAction("round", fmt.Sprint(round))
		d := l.state.GetUntracked().Dialogue
		if !d.Loading || d.Round != round || d.Total != 2 || d.At != 0 || d.Host != "" || len(d.Messages) > 0 {
			t.Fatalf("round choices disappeared or old content remained during switch: %+v", d)
		}
		c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
		s := l.state.GetUntracked()
		d = s.Dialogue
		if d.Round != round || d.Total != 2 || d.At != s.Current().RecentAt[round-1] || len(d.Messages) != 1 || d.Messages[0].Text != []string{"审查中", "复审中"}[round-1] {
			t.Fatalf("round selection and visit disagree: %+v", d)
		}
	}
}

func TestLauncherDesktopDialogueNavigation(t *testing.T) {
	c, _, _, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	project := l.state.GetUntracked().Current()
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
