//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
)

func TestLauncherHistoryKeepsVisitAcrossRowChanges(t *testing.T) {
	c, log, original, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.LivePreview = launcher.SkinDesktop, true, true
	p := s.Current()
	p.Recent, p.RecentAt = p.Steps, []int64{at}
	s.Projects = []launcher.Project{p}
	l.state.Set(s)
	h := w.host.(*capture)
	view := w.cx.Child()
	history := w.monitorHistory(view, p)
	c.WaitUntil(3*time.Second, func() bool { return len(history()) == 1 })
	if got := history()[0].Text; got != "审查中" {
		t.Fatal(got)
	}
	// Recover an earlier row as another session takes over the same visit
	// time. The old visit is no longer row zero, but its identity is fixed.
	bindingFile(t, filepath.Join(p.Root, ".specrune/.runtime/sessions/dsh_worker.json"), "{}")
	bindingFile(t, filepath.Join(p.Root, ".specrune/.runtime/sessions/dsh_next.json"), `{"current_task":"demo"}`)
	replacement := strings.ReplaceAll(strings.ReplaceAll(original, "session-worker", "session-next"), "审查中", "另一个会话")
	bindingFile(t, filepath.Join(filepath.Dir(filepath.Dir(log)), "session-next/session.v4.jsonl"), replacement)
	h.result = json.RawMessage(fmt.Sprintf(`{"steps":[{"id":"2.2"}],"visits":[{"id":"2.2","at":%d}],"owners":["dsh_next"],"canvas":{}}`, at))
	p.Recent, p.RecentAt = []launcher.Step{p.Steps[0], p.Steps[0]}, []int64{at - 1, at}
	l.publish([]launcher.Project{p}, "", nil)
	c.Advance(launcherInterval)
	c.WaitUntil(3*time.Second, func() bool { return len(history()) == 2 })
	if got := history()[1]; got != (launcher.VisitExcerpt{}) {
		t.Fatal("history replaced the confirmed session", got)
	}
	view.Dispose()
	if len(history()) != 0 {
		t.Fatal("closed tab retained excerpts")
	}
	// A newly mounted tab is allowed to establish a new identity.
	reopened := w.monitorHistory(w.cx, p)
	c.WaitUntil(3*time.Second, func() bool { return len(reopened()) == 2 })
	if got := reopened()[1].Text; got != "另一个会话" {
		t.Fatal("new tab failed to confirm the new session", got)
	}
}
