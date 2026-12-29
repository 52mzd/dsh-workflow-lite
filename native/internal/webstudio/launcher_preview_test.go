//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestNativePreviewUsesBoundTaskOnly(t *testing.T) {
	c, _, _, at := dialogueHarness(t)
	w := c.window
	l := w.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.LivePreview, s.Page = launcher.SkinDesktop, true, true, "peek"
	p := s.Current()
	p.Recent, p.RecentAt = p.Steps, []int64{at}
	bindingFile(t, filepath.Join(p.Root, ".specrune/tasks/demo/prd.md"), "# 原任务")
	l.state.Set(s)
	docs := w.monitorDocuments(w.cx, p)
	visit := w.previewVisit(w.cx, p, 0)
	c.WaitUntil(3*time.Second, func() bool { return len(docs()) > 0 && !visit().Loading })
	if docs()[0].Text != "# 原任务" || len(visit().Messages) != 1 || visit().Messages[0].Text != "审查中" {
		t.Fatal(docs(), visit())
	}
	if l.dialogue.reader != nil || l.state.GetUntracked().Page != "peek" || l.selection != "" {
		t.Fatal("preview changed the open project or dialogue")
	}
	s.RegisteredOnly = true
	l.state.Set(s)
	if len(docs()) > 0 || len(visit().Messages) > 0 {
		t.Fatal("revoked preview retained content")
	}
	s.RegisteredOnly = false
	change := p
	change.Generation = "other"
	s.Projects = []launcher.Project{change}
	l.state.Set(s)
	if len(docs()) > 0 || len(visit().Messages) > 0 {
		t.Fatal("new task inherited old content")
	}
}

// Hold just the first projection, after discovery and before delivery. A
// restarted subscription would bypass the gate and hide the cancellation.
type previewGate struct {
	service
	calls    atomic.Int32
	release  chan struct{}
	canceled chan struct{}
	drain    <-chan struct{}
}

func (h *previewGate) Call(ctx context.Context, req upstream.Request) (json.RawMessage, error) {
	if h.calls.Add(1) == 1 {
		select {
		case <-ctx.Done():
			close(h.canceled)
			if h.drain != nil {
				<-h.drain
			}
			return nil, ctx.Err()
		case <-h.release:
		}
	}
	return h.service.Call(ctx, req)
}

// Mount the actual monitor child window. Calling previewVisit on the editor
// scope alone cannot catch a read that is disposed with a changing menu row.
func hoverVisit(t *testing.T, prefs string) (clientScreen, *nsgotest.Surface, *previewGate) {
	t.Helper()
	c, _, _, at := dialogueHarness(t)
	p := c.window.monitor.state.GetUntracked().Current()
	p.Steps = append(p.Steps, launcher.Step{ID: "2.3"})
	p.Recent, p.RecentAt, p.Current = p.Steps, []int64{at, at + 3}, "2.2"
	result := fmt.Sprintf(`{"steps":[{"id":"2.2"},{"id":"2.3"}],
		"visits":[{"id":"2.2","at":%d},{"id":"2.3","at":%d}],
		"owners":["dsh_worker","dsh_worker"],"canvas":{}}`, at, at+3)
	h := &previewGate{service: &capture{result: json.RawMessage(result)}, release: make(chan struct{}), canceled: make(chan struct{})}
	w := &Window{ws: c.window.ws, data: c.window.data, host: h}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		w.prepareLauncher(cx)
		w.bindLauncherDialogue()
		w.monitor.window.Show()
		return core.View{}
	}, nsgotest.Environment(desktopMonitorEnvironment()), nsgotest.Storage(map[string]string{launcherKey: prefs}))
	widget := app.Surface("id:launcher")
	w.monitor.publish([]launcher.Project{p}, "", nil)
	widget.Press("id:launcher-toggle")
	widget.Resize(1440, 900)
	widget.Hover("id:launcher-tag-0")
	app.Advance(150 * time.Millisecond)
	widget.Hover("id:launcher-peek-visit-0")
	app.Advance(120 * time.Millisecond)
	return clientScreen{app, w}, widget, h
}

const liveMonitorPrefs = `{"skin":"arc-desktop","livePreview":true}`

func hoverPreview(t *testing.T) (clientScreen, *nsgotest.Surface, *previewGate) {
	t.Helper()
	app, widget, h := hoverVisit(t, liveMonitorPrefs)
	if !widget.Exists("id:launcher-peek-pending") || widget.Exists("text:正在读取步骤对话…") {
		t.Fatal("a fast preview should not flash a loading message")
	}
	app.Advance(150 * time.Millisecond)
	app.WaitUntil(2*time.Second, func() bool { return h.calls.Load() > 0 })
	if !widget.Exists("text:正在读取步骤对话…") {
		t.Fatal("missing initial loading state")
	}
	return app, widget, h
}

func TestNativePreviewOffKeepsVisitsOnDemand(t *testing.T) {
	c, widget, h := hoverVisit(t, `{"skin":"arc-desktop"}`)
	l := c.window.monitor
	const row = "id:launcher-peek-visit-0"
	for _, id := range []string{row, "id:launcher-peek-visit-1", row} {
		widget.Hover(id)
		c.Advance(launcherInterval)
		if h.calls.Load() != 0 || l.preview != nil || widget.Exists("id:launcher-peek-detail") ||
			widget.Exists("id:launcher-peek-pending") || widget.Exists("id:launcher-peek-open") {
			t.Fatal("a hover read or displayed a disabled preview")
		}
		for _, child := range widget.Find(id).Children {
			if child.Kind == nsgotest.KindCanvas {
				t.Fatal("step points to an unavailable preview")
			}
		}
	}
	close(h.release)
	widget.Press(row)
	c.WaitUntil(2*time.Second, func() bool { return len(l.state.GetUntracked().Dialogue.Messages) == 1 })
	s := l.state.GetUntracked()
	if h.calls.Load() != 1 || s.Page != "dialogue" || s.Dialogue.At != s.Current().RecentAt[0] ||
		s.Dialogue.Messages[0].Text != "审查中" {
		t.Fatal("press did not load exactly the clicked visit")
	}
	c.window.launcherAction("back", "")
	if l.preview != nil || l.dialogue.reader != nil || len(l.warm) > 0 {
		t.Fatal("closing the explicit dialogue retained a reader")
	}
}

func TestNativePreviewSurvivesMonitorRefresh(t *testing.T) {
	c, widget, h := hoverPreview(t)
	l := c.window.monitor
	p := l.state.GetUntracked().Current()
	other := launcher.Project{Root: t.TempDir(), Status: "chat", Temporary: true}
	for i := range 4 {
		p.Updated++
		p.Current = []string{"", "2.2"}[i%2]
		other.Name += "更新"
		if i == 2 {
			// An older occurrence arrives, moving the selected one to row 1.
			p.Recent = []launcher.Step{p.Steps[0], p.Steps[0]}
			p.RecentAt = []int64{p.RecentAt[0] - 1, p.RecentAt[0]}
		}
		c.Post(func() { l.publish([]launcher.Project{p, other}, "", nil) })
		c.Settle()
	}
	close(h.release)
	widget.WaitUntil(2*time.Second, func() bool { return widget.Exists("text:审查中") })
	if h.calls.Load() != 1 || widget.Exists("text:正在读取步骤对话…") || l.dialogue.reader != nil || l.selection != "" {
		t.Fatalf("preview interrupted or selected a dialogue, calls = %d", h.calls.Load())
	}
	p.RecentAt = []int64{p.RecentAt[1], p.RecentAt[1]}
	l.publish([]launcher.Project{p}, "", nil)
	c.Settle()
	if widget.Exists("text:审查中") || !widget.Exists("text:同一时刻有多条执行记录，请从步骤中选择轮次。") {
		t.Fatal("ambiguous visit kept the previous conversation")
	}
}

func TestNativePreviewTimeoutRetries(t *testing.T) {
	c, widget, h := hoverPreview(t)
	c.Advance(previewTimeout)
	if !widget.Exists("text:读取步骤对话超时，稍后自动重试。") || widget.Exists("text:正在读取步骤对话…") {
		t.Fatal("slow read left the monitor loading")
	}
	c.WaitUntil(2*time.Second, func() bool {
		c.Advance(100 * time.Millisecond)
		return widget.Exists("text:审查中")
	})
	if h.calls.Load() != 2 {
		t.Fatal("unexpected retries", h.calls.Load())
	}
}

func TestNativePreviewOpenReusesDialogue(t *testing.T) {
	c, widget, h := hoverPreview(t)
	w := c.window
	l := w.monitor
	close(h.release)
	widget.WaitUntil(2*time.Second, func() bool { return widget.Exists("text:审查中") })
	if l.dialogue.reader != nil || l.selection != "" {
		t.Fatal("hover opened the dialogue")
	}
	// Press the actual menu button: openVisit selects the project and enters
	// the list before opening the visit, unmounting the original preview.
	widget.Press("id:launcher-peek-open")
	c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
	s := l.state.GetUntracked()
	if s.Page != "dialogue" || s.Dialogue.At != s.Current().RecentAt[0] ||
		len(s.Dialogue.Messages) != 1 || s.Dialogue.Messages[0].Text != "审查中" {
		t.Fatal("wrong visit after opening the preview", s.Dialogue)
	}
	w.launcherAction("step", "2.3")
	c.WaitUntil(2*time.Second, func() bool { return !l.state.GetUntracked().Dialogue.Loading })
	d := l.state.GetUntracked().Dialogue
	if d.At != s.Current().RecentAt[1] || len(d.Messages) != 0 || d.Issue != "该次执行只有步骤信号，未找到可归属的用户或助手消息。" {
		t.Fatal("a different step inherited the preview", d)
	}
	if h.calls.Load() != 1 {
		t.Fatalf("opening or changing steps repeated the cold projection, calls = %d", h.calls.Load())
	}
	w.launcherAction("back", "")
	if l.dialogue.reader != nil || l.preview != nil || len(l.state.GetUntracked().Dialogue.Messages) != 0 {
		t.Fatal("leaving dialogue retained the preview reader or messages")
	}
}

func TestNativePreviewOpenRechecksBinding(t *testing.T) {
	c, widget, h := hoverPreview(t)
	l := c.window.monitor
	close(h.release)
	widget.WaitUntil(2*time.Second, func() bool { return widget.Exists("text:审查中") })
	root := l.state.GetUntracked().Current().Root
	bindingFile(t, filepath.Join(root, ".specrune/.runtime/sessions/dsh_worker.json"), "{}")
	widget.Press("id:launcher-peek-open")
	c.WaitUntil(2*time.Second, func() bool { return l.state.GetUntracked().Page == "list" })
	if l.preview != nil || l.dialogue.reader != nil || len(l.state.GetUntracked().Dialogue.Messages) != 0 {
		t.Fatal("opening a revoked preview retained its reader or messages")
	}
}

func TestNativePreviewSwitchReusesOnlySameTask(t *testing.T) {
	c, widget, h := hoverPreview(t)
	widget.Hover("id:launcher-peek-visit-1")
	c.Advance(120 * time.Millisecond)
	const empty = "text:该次执行只有步骤信号，未找到可归属的用户或助手消息。"
	widget.WaitUntil(2*time.Second, func() bool { return widget.Exists(empty) })
	select {
	case <-h.canceled:
	default:
		t.Fatal("switch did not cancel the first read")
	}
	widget.Hover("id:launcher-peek-visit-0")
	c.Advance(120 * time.Millisecond)
	widget.WaitUntil(2*time.Second, func() bool { return widget.Exists("text:审查中") })
	if widget.Exists(empty) || h.calls.Load() != 2 {
		t.Fatalf("stale messages or repeated cold projection, calls = %d", h.calls.Load())
	}
	l := c.window.monitor
	p := l.state.GetUntracked().Current()
	other := launcher.Project{Root: t.TempDir(), Status: "chat", Temporary: true}
	l.publish([]launcher.Project{p, other}, "", nil)
	c.Settle()
	widget.Hover("id:launcher-tag-1")
	c.Advance(150 * time.Millisecond)
	if widget.Exists("text:审查中") || widget.Exists("id:launcher-peek-open") {
		t.Fatal("project switch retained the last conversation")
	}
	widget.Hover("id:launcher-tag-0")
	c.Advance(150 * time.Millisecond)
	widget.Hover("id:launcher-peek-visit-0")
	c.Advance(120 * time.Millisecond)
	widget.WaitUntil(2*time.Second, func() bool { return widget.Exists("text:审查中") })
	if h.calls.Load() != 3 {
		t.Fatal("left the task but retained its projection")
	}
}

func TestNativePreviewCancelsOnChange(t *testing.T) {
	for _, change := range []string{"task", "ref", "registration", "scope", "close", "offline", "disable", "fallback", "skin"} {
		t.Run(change, func(t *testing.T) {
			c, widget, h := hoverPreview(t)
			l := c.window.monitor
			s := l.state.GetUntracked()
			p := s.Current()
			switch change {
			case "task":
				p.Generation = "replacement"
			case "ref":
				p.Ref = "another-task"
			case "registration":
				p.Temporary = !p.Temporary
			case "scope":
				s.RegisteredOnly = true
			case "close":
				s.Page = "compact"
			case "offline":
				p.Status = "offline"
			case "disable":
				s.LivePreview = false
			case "fallback":
				s.CanDesktop = false
			case "skin":
				s.Skin = launcher.SkinOriginal
			}
			s.Projects = []launcher.Project{p}
			l.state.Set(s)
			c.Settle()
			select {
			case <-h.canceled:
			case <-time.After(2 * time.Second):
				t.Fatal("read not canceled")
			}
			c.Advance(previewTimeout)
			if h.calls.Load() != 1 || l.preview != nil || widget.Exists("id:launcher-peek-open") {
				t.Fatal("invalid preview remained active")
			}
		})
	}
}
