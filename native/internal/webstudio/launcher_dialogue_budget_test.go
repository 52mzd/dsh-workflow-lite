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

func TestLauncherDialogueOversizedSelection(t *testing.T) {
	c, path, rows, at := dialogueHarness(t)
	w, l := c.window, c.window.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.LivePreview, s.Page = launcher.SkinDesktop, true, true, "peek"
	p := s.Current()
	p.Recent, p.RecentAt = p.Steps, []int64{at}
	s.Projects = []launcher.Project{p}
	l.state.Set(s)
	message := fmt.Sprintf(`{"type":"assistant/message","time":%d,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"超长日志"}]}}}`+"\n", at+3)
	rows += strings.Repeat(message, 8192)
	bindingFile(t, path, rows)
	owner := w.cx.Child()
	preview := w.previewVisit(owner, p, 0)
	c.WaitUntil(4*time.Second, func() bool { return !preview().Loading })
	if d := preview(); len(d.Messages) != 0 || !strings.Contains(d.Issue, "查看") {
		t.Errorf("automatic preview returned %d messages, issue=%q", len(d.Messages), d.Issue)
	}
	state := l.state.GetUntracked
	open := func(want string) {
		t.Helper()
		w.launcherAction("visit", "0")
		c.WaitUntil(4*time.Second, func() bool { return !state().Dialogue.Loading })
		d := state().Dialogue
		if len(d.Messages) != monitorMessageLimit || d.Messages[monitorMessageLimit-1].Text != want || !strings.Contains(d.Issue, "刷新") {
			t.Errorf("click returned %d messages, issue=%q", len(d.Messages), d.Issue)
		}
	}
	open("超长日志")
	owner.Dispose()
	// Recover an earlier visit. The new round number proves a real poll
	// completed even when the UI can keep its already bounded messages.
	w.host.(*capture).result = json.RawMessage(fmt.Sprintf(`{"steps":[{"id":"2.2"}],"visits":[{"id":"2.2","at":%d},{"id":"2.2","at":%d}],"owners":["dsh_worker","dsh_worker"],"canvas":{}}`, at-1, at))
	bindingFile(t, filepath.Join(p.Root, ".specrune/tasks/demo/prd.md"), "update")
	c.Advance(launcherInterval)
	c.WaitUntil(4*time.Second, func() bool { return state().Dialogue.Round == 2 })
	if d := state().Dialogue; d.At != at || len(d.Messages) != monitorMessageLimit || d.Messages[monitorMessageLimit-1].Text != "超长日志" {
		t.Fatalf("unchanged selected visit disappeared, messages=%d, issue=%q", len(d.Messages), d.Issue)
	}
	rows += strings.Replace(message, "超长日志", "追加", 1)
	bindingFile(t, path, rows)
	c.Advance(launcherInterval)
	c.WaitUntil(4*time.Second, func() bool {
		msg := state().Dialogue.Messages
		return len(msg) == 0 || msg[len(msg)-1].Text == "追加"
	})
	if d := state().Dialogue; len(d.Messages) != 0 || !strings.Contains(d.Issue, "查看") {
		t.Errorf("appended file auto-published %d messages, issue=%q", len(d.Messages), d.Issue)
	}
	open("追加")
	bindingFile(t, filepath.Join(p.Root, ".specrune/.runtime/sessions/dsh_worker.json"), "{}")
	c.Advance(launcherInterval)
	c.WaitUntil(4*time.Second, func() bool { return state().Page == "list" })
	if len(state().Dialogue.Messages) != 0 || l.dialogue.reader != nil {
		t.Fatal("lost binding retained an oversized selection")
	}
}
