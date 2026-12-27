//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDesktopPeekShowsOperationUntilBinding(t *testing.T) {
	p := Project{Root: "/project", Name: "Project", Status: "chat", Host: "codex", Temporary: true}
	s := State{Page: preview, Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
	app, state := directoryApp(t, core.Size{Width: 1440, Height: 900}, s)
	const row = "id:launcher-tag-0 >> "
	if !app.Exists(row + "未绑定 SpecRune 任务") {
		t.Fatal("unexpected task in plain conversation")
	}
	update := func(project Project) {
		next := s
		next.Projects = []Project{project}
		state.Set(&next)
		app.Advance(time.Second)
	}
	p.SpecRune = "读取上下文"
	update(p)
	app.Hover("id:launcher-tag-0")
	app.Advance(450 * time.Millisecond)
	if !app.Exists(row+"SpecRune · 读取上下文") || !app.Exists("text:尚未绑定任务") || app.Exists("id:launcher-peek-visit-0") {
		t.Fatal("invocation should be visible without implying any visit")
	}
	p.SpecRune, p.Task, p.Ref, p.Generation, p.Status = "", "Current task", "tasks/live", "v1", "active"
	update(p)
	if !app.Exists(row+"Current task") || app.Exists("text:读取上下文") {
		t.Fatal("operation did not give way to the bound task")
	}
}
