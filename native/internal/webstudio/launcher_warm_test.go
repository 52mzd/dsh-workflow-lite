//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestLauncherWarmBoundPrioritizesSelection(t *testing.T) {
	s := launcher.State{RegisteredOnly: true}
	for i := range warmTaskLimit + 3 {
		p := launcher.Project{Root: fmt.Sprint(i), Ref: "demo", Generation: "id", Status: "active"}
		s.Projects = append(s.Projects, p)
	}
	s.Projects[0].Temporary = true
	s.Projects[1].Status = "chat"
	s.Selected = len(s.Projects) - 1
	got := warmCandidates(s, nil)
	if len(got) != warmTaskLimit || !got[monitorTask(s.Current())] || got[monitorTask(s.Projects[0])] || got[monitorTask(s.Projects[1])] {
		t.Fatal("warm set lost its bound, authority filter or selected project")
	}
}

func startWarmMonitor(t *testing.T, w *Window, prefs string) *nsgotest.App {
	t.Helper()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		w.prepareLauncher(cx)
		w.startLauncher(paths{data: w.data})
		return core.View{}
	}, nsgotest.Environment(desktopMonitorEnvironment()), nsgotest.Storage(map[string]string{launcherKey: prefs}))
	t.Cleanup(w.monitor.stop)
	return app
}

func TestLauncherLivePreviewPreference(t *testing.T) {
	c, _, _, at := dialogueHarness(t)
	q := monitorTask(c.window.monitor.state.GetUntracked().Current())
	graph := fmt.Sprintf(`{"steps":[{"id":"2.2"}],"recent":[{"id":"2.2"}],"recentAt":[%d]}`, at)
	w := &Window{ws: c.window.ws, data: c.window.data, host: &capture{result: json.RawMessage(graph)}}
	app := startWarmMonitor(t, w, `{"skin":"arc-desktop"}`)
	l, widget := w.monitor, app.Surface("id:launcher")
	app.WaitUntil(4*time.Second, func() bool {
		p := l.state.GetUntracked().Current()
		return monitorTask(p) == q && len(p.Recent) == 1 && p.Recent[0].ID == "2.2"
	})
	if s := l.state.GetUntracked(); s.LivePreview || len(l.warm) != 0 || s.Page != "compact" {
		t.Fatal("legacy preferences should follow steps without preparing messages")
	}
	widget.Press("id:launcher-toggle")
	widget.Resize(1440, 900)
	widget.Press("id:launcher-settings")
	const option = "id:launcher-live-preview"
	if b := widget.Find(option); b.Props.Selected || b.Props.Label != "实时对话预览" {
		t.Fatal("missing or enabled default preference")
	}
	check := func(enabled bool) {
		t.Helper()
		raw, _ := w.cx.Storage().GetItem(launcherKey)
		s := l.state.GetUntracked()
		if s.Page != "settings" || s.LivePreview != enabled || widget.Find(option).Props.Selected != enabled ||
			parseLauncherPrefs(raw).LivePreview != enabled || s.Current().Root != q.Root {
			t.Fatal("toggling previews failed to preserve the page, project or setting")
		}
	}
	ready := func() bool { e := l.warm[q]; return e != nil && e.ready }
	widget.Press(option)
	check(true)
	app.WaitUntil(2*time.Second, ready)
	first := l.warm[q].reader
	widget.Press(option)
	check(false)
	app.Advance(2 * launcherInterval)
	if len(l.warm) != 0 || l.preview != nil || l.dialogue.reader != nil {
		t.Fatal("disabled preview retained a reader or timer")
	}
	widget.Press(option)
	check(true)
	app.WaitUntil(2*time.Second, ready)
	if l.warm[q].reader == first {
		t.Fatal("reopening reused a disabled reader")
	}
	app.SetWindowEnvironment(widget.Config().Title, func(env *core.Environment) { env.WindowTransparent = false })
	w.launcherAction("live-preview", "")
	if len(l.warm) != 0 || !l.state.GetUntracked().LivePreview || widget.Exists(option) {
		t.Fatal("floating fallback retained a subscription or changed the desktop preference")
	}
	app.SetEnvironment(desktopMonitorEnvironment())
	app.WaitUntil(2*time.Second, ready)
	check(true)
	start := len(widget.Window())
	w.launcherAction("compact", "")
	for _, request := range widget.Window()[start:] {
		if request.Action == nsgotest.WindowSetFrame && request.Frame == widget.Config().Frame {
			return
		}
	}
	t.Fatal("folding after the preference and skin changes lost the moon position")
}

func TestLauncherWarmRecoversBetweenSnapshots(t *testing.T) {
	c, _, _, _ := dialogueHarness(t)
	q := monitorTask(c.window.monitor.state.GetUntracked().Current())
	w := &Window{ws: c.window.ws, data: c.window.data, host: c.window.host}
	app := startWarmMonitor(t, w, liveMonitorPrefs)
	l := w.monitor
	ready := func() bool { e := l.warm[q]; return e != nil && e.ready }
	app.WaitUntil(4*time.Second, func() bool { return l.state.GetUntracked().Current().Status == "active" && ready() })
	first, source, row := l.warm[q].reader, l.sources.GetUntracked()[q.Root], &l.rows[0]

	// Move only the window's clock. The real watcher never sees the brief
	// revocation and suppresses subsequent identical project snapshots.
	binding := filepath.Join(q.Root, ".specrune/.runtime/sessions/dsh_worker.json")
	bindingFile(t, binding, "{}")
	app.Advance(launcherInterval)
	app.WaitUntil(2*time.Second, func() bool { e := l.warm[q]; return e == nil || e.reader == nil && !e.ready })
	bindingFile(t, binding, `{"current_task":"demo"}`)
	app.Advance(launcherInterval)
	if e := l.warm[q]; e == nil || e.reader == nil || e.reader == first {
		t.Fatal("unchanged watcher snapshot did not restart preparation with a fresh reader")
	}
	app.WaitUntil(2*time.Second, ready)
	if len(l.rows) != 1 || &l.rows[0] != row || source == nil || l.sources.GetUntracked()[q.Root] != source || l.warm[q].reader.feed != &source.feed {
		t.Fatal("preparation depended on a replacement snapshot or lost the shared event feed")
	}
}

func TestLauncherWarmFromDiscoveryUntilHidden(t *testing.T) {
	c, _, _, _ := dialogueHarness(t)
	p := c.window.monitor.state.GetUntracked().Current()
	q := monitorTask(p)
	w := &Window{ws: c.window.ws, data: c.window.data, host: c.window.host}
	app := startWarmMonitor(t, w, liveMonitorPrefs)
	l := w.monitor
	ready := func() bool { e := l.warm[q]; return e != nil && e.ready }
	app.WaitUntil(4*time.Second, ready)
	first := l.warm[q]
	if s := l.state.GetUntracked(); s.Page != "compact" || l.preview != nil || l.dialogue.reader != nil || len(s.Dialogue.Messages) != 0 {
		t.Fatal("preparing a folded monitor opened a preview or dialogue")
	}
	w.launcherAction("step", "2.2")
	if l.dialogue.reader != first.reader {
		t.Fatal("direct dialogue did not use the prepared reader")
	}
	app.WaitUntil(2*time.Second, func() bool { return len(l.state.GetUntracked().Dialogue.Messages) == 1 })
	w.launcherAction("compact", "")
	if l.dialogue.reader != nil || l.warm[q] != first {
		t.Fatal("folding closed the task reader or retained a visit")
	}
	w.launcherAction("hide", "")
	app.Settle()
	if len(l.warm) != 0 || l.window.Visible() {
		t.Fatal("hidden monitor retained a subscription")
	}
	w.showLauncher()
	app.WaitUntil(2*time.Second, ready)
	if l.warm[q] == first || len(w.grants) != 0 || len(w.recentProjects()) != 0 || len(l.prefs.Roots) != 0 {
		t.Fatal("restoring a temporary project reused the old reader or granted access")
	}
	w.launcherAction("scope", "")
	app.Settle()
	if len(l.warm) != 0 {
		t.Fatal("registered-only scope retained a temporary conversation")
	}
	w.launcherAction("scope", "")
	app.WaitUntil(4*time.Second, ready)
	w.launcherAction("skin", string(launcher.SkinOriginal))
	if len(l.warm) != 0 {
		t.Fatal("original skin kept warming dialogues")
	}
	w.launcherAction("skin", string(launcher.SkinRing))
	app.Advance(launcherInterval)
	if len(l.warm) != 0 || !l.state.GetUntracked().LivePreview {
		t.Fatal("floating ring started warming or lost the saved desktop preference")
	}
	w.launcherAction("skin", string(launcher.SkinDesktop))
	app.WaitUntil(2*time.Second, ready)
	l.stop()
	app.Advance(2 * launcherInterval)
	if len(l.warm) != 0 {
		t.Fatal("a stopped monitor restarted a reader")
	}
}

func TestLauncherWarmSharedByPreviewAndExplicitVisits(t *testing.T) {
	c, h := dialogueRounds(t)
	close(h.release)
	w, l := c.window, c.window.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.LivePreview, s.Page = launcher.SkinDesktop, true, true, "compact"
	l.state.Set(s)
	p := s.Current()
	q := monitorTask(p)
	w.bindLauncherWarm()
	c.WaitUntil(2*time.Second, func() bool { return l.warm[q] != nil && l.warm[q].ready })
	first := l.warm[q]
	if h.calls.Load() != 0 {
		t.Fatal("background preparation issued a host request")
	}
	l.setPage("peek")
	owner := w.cx.Child()
	preview := w.previewVisit(owner, p, 0)
	if l.preview != first.reader {
		t.Fatal("hover opened a second reader")
	}
	c.WaitUntil(2*time.Second, func() bool { return !preview().Loading })
	if d := preview(); d.At != p.RecentAt[0] || len(d.Messages) != 1 || d.Messages[0].Text != "审查中" {
		t.Fatal(d)
	}
	owner.Dispose()
	p.Updated++
	l.publish([]launcher.Project{p}, "", nil)
	w.launcherAction("visit", "1")
	c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
	d := l.state.GetUntracked().Dialogue
	if l.dialogue.reader != first.reader || d.Round != 2 || len(d.Messages) != 1 || d.Messages[0].Text != "复审中" || h.calls.Load() != 1 {
		t.Fatal("reopened visit lost the reader or inherited the previous round", d, h.calls.Load())
	}
	w.launcherAction("back", "")
	bindingFile(t, filepath.Join(p.Root, ".specrune/.runtime/sessions/dsh_worker.json"), "{}")
	c.Advance(launcherInterval)
	c.WaitUntil(2*time.Second, func() bool { e := l.warm[q]; return e == nil || e.reader == nil && !e.ready })
	if l.preview != nil || l.dialogue.reader != nil || h.calls.Load() != 1 {
		t.Fatal("unbound task retained dialogue state or projected on a timer")
	}
}

func TestLauncherWarmJoinsExistingVisit(t *testing.T) {
	c, h := dialogueRounds(t)
	w, l := c.window, c.window.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.LivePreview = launcher.SkinDesktop, true, true
	l.state.Set(s)
	q := monitorTask(s.Current())
	w.launcherAction("step", "2.2")
	c.WaitUntil(2*time.Second, func() bool { return h.calls.Load() == 1 })
	w.bindLauncherWarm()
	if e := l.warm[q]; e == nil || e.reader != l.dialogue.reader {
		t.Fatal("promoting an open project started another cold scan")
	}
	close(h.release)
	c.WaitUntil(2*time.Second, func() bool {
		return l.warm[q] != nil && l.warm[q].ready && !l.state.GetUntracked().Dialogue.Loading
	})
	if h.calls.Load() != 1 || len(l.state.GetUntracked().Dialogue.Messages) != 1 {
		t.Fatal("joining a visit interrupted it or repeated the projection")
	}
}

func TestLauncherWarmIndependentProjectsAndRevocation(t *testing.T) {
	c, _, _, _ := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.LivePreview = launcher.SkinDesktop, true, true
	l.state.Set(s)
	a := s.Current()
	ws, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/demo/task.json"), bindingTask)
	binding := filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_other.json")
	bindingFile(t, binding, `{"current_task":"demo"}`)
	bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/other.jsonl"), fmt.Sprintf(`{"type":"session_meta","payload":{"id":"other","cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"current"}}
`, ws.path, time.Now().Format(time.RFC3339Nano)))
	rows, err := ws.entries()
	if err != nil || len(rows) != 1 {
		t.Fatal(err, rows)
	}
	b := launcher.Project{Root: ws.path, Temporary: true, Status: "active", Host: "codex", Ref: rows[0].Ref, Generation: rows[0].Generation}
	qa, qb := monitorTask(a), monitorTask(b)
	l.publish([]launcher.Project{a, b}, "", nil)
	w.bindLauncherWarm()
	c.WaitUntil(2*time.Second, func() bool {
		return l.warm[qa] != nil && l.warm[qa].ready && l.warm[qb] != nil && l.warm[qb].ready
	})
	// Hold one reader as if a slow filesystem call were draining. The other
	// project must still follow its live binding without any row change.
	first := l.warm[qa]
	first.reader.slot <- struct{}{}
	defer func() { <-first.reader.slot }()
	bindingFile(t, binding, "{}")
	c.Advance(launcherInterval)
	c.WaitUntil(2*time.Second, func() bool { e := l.warm[qb]; return e == nil || e.reader == nil && !e.ready })
	w.launcherAction("step", "2.2")
	for range 3 {
		a.Updated++
		l.publish([]launcher.Project{a}, "", nil)
	}
	if l.warm[qa] != first || l.dialogue.reader != first.reader || !l.state.GetUntracked().Dialogue.Loading {
		t.Fatal("early selection or monitor refresh restarted a blocked reader")
	}
	a.Status = "offline"
	l.publish([]launcher.Project{a}, "", nil)
	c.Advance(previewTimeout)
	if len(l.warm) != 0 || l.dialogue.reader != nil || l.state.GetUntracked().Dialogue.StepID != "" {
		t.Fatal("expired project retained its selection, timer or cache")
	}
}

// The read should already be underway when the first graph arrives. Until
// the projection is confirmed, the row stays a conversation with no controls.
func TestLauncherWarmBeforeFirstProjection(t *testing.T) {
	c, _, _, _ := dialogueHarness(t)
	q := monitorTask(c.window.monitor.state.GetUntracked().Current())
	h := &previewGate{service: c.window.host, release: make(chan struct{}), canceled: make(chan struct{})}
	w := &Window{ws: c.window.ws, data: c.window.data, host: h}
	app := startWarmMonitor(t, w, liveMonitorPrefs)
	l := w.monitor
	app.WaitUntil(4*time.Second, func() bool { return h.calls.Load() == 1 && l.warm[q] != nil && l.warm[q].ready })
	first := l.warm[q]
	p := l.state.GetUntracked().Current()
	if p.Status != "chat" || p.Ref != "" || p.Generation != "" || len(p.Recent) > 0 || first.reader.feed == nil || l.preview != nil || l.dialogue.reader != nil {
		t.Fatal("provisional discovery exposed actions, or missed the shared cursor", p.Status)
	}
	close(h.release)
	app.WaitUntil(2*time.Second, func() bool { return l.state.GetUntracked().Current().Status == "active" })
	if l.warm[q] != first || l.sources.GetUntracked()[q.Root] == nil || first.reader.feed != &l.sources.GetUntracked()[q.Root].feed {
		t.Fatal("first snapshot replaced a prepared reader")
	}
}
