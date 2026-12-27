//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestManagedLauncherControls(t *testing.T) {
	p := reviewProject()
	p.Name, p.Host, p.Generation, p.Temporary = "App", "codex", "v1", true
	var state *core.Signal[*State]
	var action [2]string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "list", Projects: []Project{p}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, arg string) { action = [2]string{cmd, arg} }}.Content(cx)
	}, nsgotest.Size(Size("list")))
	refresh := func(page, waiting string) {
		state.Set(&State{Page: page, Projects: []Project{p}, Waiting: waiting})
		app.Settle()
	}
	press := func(id, cmd, arg string) {
		t.Helper()
		action = [2]string{}
		app.Press("id:launcher-" + id)
		if action != [2]string{cmd, arg} {
			t.Fatalf("press %s dispatched %q", id, action)
		}
	}
	if app.Exists("id:launcher-manage") {
		t.Fatal("temporary task is actionable")
	}
	p.Temporary = false
	for _, host := range []string{"pi", "opencode", "multiple"} {
		p.Host = host
		refresh("list", "")
		if app.Exists("id:launcher-manage") {
			t.Fatal("unattended management for", host)
		}
		press("sessions", "sessions", p.Root)
	}
	p.Host = "codex"
	refresh("list", "")
	press("manage", "manage", p.Root)
	p.Managed, p.JobID, p.Round, p.Phase, p.Status = true, "job-1", 2, "独立审查", "running"
	refresh("list", "")
	if !app.Exists("托管中 · 第 2 轮 · 独立审查") || app.Exists("id:launcher-manage") {
		t.Fatal(app.Texts())
	}
	press("details", "waiting", "")
	press("pause", "pause", p.JobID)
	p.Status = "waiting"
	refresh("list", "待审批")
	if app.Exists("id:launcher-return") || app.Exists("id:launcher-pause") || !app.Exists("id:launcher-details >> 待审批") {
		t.Fatal(app.Texts())
	}
	press("details", "waiting", "")
	p.Paused = true
	refresh("graph", "")
	if !app.Exists("已暂停 · 第 2 轮 · 独立审查") || app.Exists("id:launcher-graph-arrival") {
		t.Fatal(app.Texts())
	}
	press("resume", "resume", p.JobID)
	p.Paused, p.JobID, p.Status = false, "job-2", "running"
	refresh("graph", "")
	press("return", "return", p.JobID)
	p.Temporary = true
	refresh("graph", "")
	if app.Exists("id:launcher-return") || app.Exists("id:launcher-details") || app.Exists("id:launcher-manage") {
		t.Fatal("temporary project retained controls")
	}
}

func TestLauncherSurfaceFallbacks(t *testing.T) {
	h := hud{sheet: core.RGB(0x181b1d)}
	if s := h.surface(22); len(s.BackdropFilters) == 0 || s.Background == 0 || s.GlassEffect != 0 {
		t.Fatalf("fallback %+v", s)
	}
	h.glass = true
	if s := h.surface(22); len(s.BackdropFilters) != 0 || s.GlassEffect != core.GlassRegular || s.Background != 0 || s.BorderWidth != 0 {
		t.Fatalf("glass obscured %+v", s)
	}
	h.contrast, h.glass = true, false
	if s := h.surface(22); len(s.BackdropFilters) != 0 || s.Background != h.sheet || s.GlassEffect != 0 {
		t.Fatalf("contrast %+v", s)
	}
}
