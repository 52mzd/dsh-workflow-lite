//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDesktopTrailKeepsEarlierVisitTargets(t *testing.T) {
	p := reviewProject()
	p.Generation = "task-1"
	p.Recent = append(p.Recent, p.Recent...)
	p.Recent = append(p.Recent, p.Recent[:4]...)
	s := State{Page: "directory", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
	var action [2]string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{State: func() State { return s }, Act: func(cmd, arg string) { action = [2]string{cmd, arg} }}.Content(cx)
	}, nsgotest.Size(1120, 640), nsgotest.ManualFrames())
	const id = "id:launcher-trail-scroll"
	v := app.Find(id)
	if v.Offset.Y <= 0 || v.Offset.Y+v.Frame.Size.Height < v.Content.Height-1 {
		t.Fatalf("latest visit or project clipped: %v, %v of %v", v.Offset, v.Frame, v.Content)
	}
	if app.Exists("id:launcher-projects-scroll") || app.Find("id:launcher-project-0").Frame.Size.Height != indexPitch {
		t.Fatal("one project should have a full row without a scroll pane over the desktop")
	}
	app.Press("id:launcher-trail-visit-11")
	if action != [2]string{"visit", "11"} {
		t.Fatalf("latest visit: %v", action)
	}
	app.ScrollTo(id, core.Point{})
	app.Press("id:launcher-trail-visit-0")
	if action != [2]string{"visit", "0"} {
		t.Fatalf("earliest visit: %v", action)
	}
}
