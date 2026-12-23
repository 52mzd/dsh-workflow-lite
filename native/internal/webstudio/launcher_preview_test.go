//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
)

func TestNativePreviewUsesBoundTaskOnly(t *testing.T) {
	c, _, _, at := dialogueHarness(t)
	w := c.window
	l := w.monitor
	s := l.state.GetUntracked()
	s.Skin, s.CanDesktop, s.Page = launcher.SkinDesktop, true, "peek"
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
