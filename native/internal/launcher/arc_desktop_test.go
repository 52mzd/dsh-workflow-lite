//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestArcDesktopLayout(t *testing.T) {
	for _, w := range []core.Points{1120, 1200, 1440, 2560, 3440} {
		for _, h := range []core.Points{640, 800, 1100, 1500, 2160} {
			l := arrangeDesktop(core.Size{Width: w, Height: h})
			if l.x-l.offset-l.wing/2 < 20 || l.diameter/2+12 > l.offset-l.wing/2 || l.diameter+220 > h || l.available > h || l.wing < 346 {
				t.Fatalf("clipped monitor at %v by %v: %+v", w, h, l)
			}
		}
	}
}

func TestArcDesktopLiveSelection(t *testing.T) {
	flow := reviewProject()
	flow.Name, flow.Host, flow.Task, flow.Generation = "Workflow Lite", "codex", "桌面监控", "v1"
	for _, id := range []string{"3.1", "3.2", "3.3", "3.4", "3.5", "3.6"} {
		flow.Steps = append(flow.Steps, Step{ID: id, Status: "pending"})
	}
	chat := Project{Root: "/other", Name: "SpecRune", Temporary: true, Host: "dsh", Status: "chat"}
	var state *core.Signal[*State]
	var command, target string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{flow, chat}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, arg string) {
			command, target = cmd, arg
			s := *state.Get()
			switch cmd {
			case "list", "graph", "settings", "compact":
				s.Page = cmd
			case "select":
				if arg == flow.Root {
					s.Selected = 0
				} else {
					s.Selected = 1
				}
			}
			state.Set(&s)
		}}.Content(cx)
	}, nsgotest.Size(1440, 900), nsgotest.ManualFrames())
	require := func(ids ...string) {
		t.Helper()
		for _, id := range ids {
			if !app.Exists("id:launcher-" + id) {
				t.Fatalf("missing %s", id)
			}
		}
	}
	require("desktop", "dial-step", "project-0", "project-1", "graph-canvas", "compact", "settings", "home", "arc-sweep")
	if app.Find("id:launcher-dial-glass").Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("the transparent corners of the dial block desktop clicks")
	}
	if app.Find("id:launcher-dial-step").Text != "2.2" || app.Find("id:launcher-arc-count").Text != "2 / 9" {
		t.Fatal("the dial must count step states, not repeated visits")
	}
	baseline := app.Find("id:launcher-graph-scroll").Frame.Size.Height
	app.Press("id:launcher-zoom")
	if app.Find("id:launcher-graph-scroll").Frame.Size.Height <= baseline {
		t.Fatal("the expanded timeline did not reveal additional steps")
	}
	app.Key("escape")
	app.Press("id:launcher-project-1")
	if target != chat.Root || app.Exists("id:launcher-graph-canvas") || app.Exists("id:launcher-dial-step") || app.Exists("id:launcher-arc-count") || app.Exists("id:launcher-manage") {
		t.Fatal("unbound chat inherited an unrelated workflow or action")
	}
	app.Press("id:launcher-project-0")
	app.Advance(1200 * time.Millisecond)
	publish := func(s State) { state.Set(&s); app.Settle() }
	s := *state.Get()
	flow.Updated++
	s.Projects = []Project{flow, chat}
	publish(s)
	if app.Exists("id:launcher-arc-sweep") {
		t.Fatal("polling replayed the sweep")
	}
	flow.Current = "2.3"
	flow.Steps = []Step{{ID: "2.3", Status: "running", Title: "修复"}}
	flow.Managed, flow.JobID = true, "run"
	s.Projects = []Project{flow, chat}
	publish(s)
	require("pause", "arc-sweep")
	if app.Find("id:launcher-dial-step").Text != "2.3" {
		t.Fatal("stale current step")
	}
	flow.Status, s.Waiting = "waiting", "待审批"
	s.Projects = []Project{flow, chat}
	publish(s)
	require("waiting", "details")
	if app.Exists("id:launcher-pause") || app.Exists("id:launcher-arc-sweep") {
		t.Fatal("approval should stop live actions and animation")
	}
	app.Press("id:launcher-details")
	if command != "waiting" || target != "" {
		t.Fatalf("approval must open the main window, got %s %s", command, target)
	}
	app.Resize(1120, 640)
	app.Press("id:launcher-settings")
	require("desktop", "skin-original", "skin-arc", "skin-arc-desktop", "graph-canvas")
	app.Key("escape")
	app.Key("escape")
	app.Advance(menuClose + time.Millisecond)
	app.Resize(Size("compact"))
	if app.Exists("id:launcher-desktop") || state.Get().Page != "compact" {
		t.Fatal("could not exit the desktop view")
	}
	require("toggle")
}

func TestArcDesktopEnvironmentAndFallback(t *testing.T) {
	for _, env := range []core.Environment{{ReduceMotion: true}, {IncreaseContrast: true, ReduceMotion: true}, {Minimized: true}} {
		var state *core.Signal[*State]
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			state = core.NewSignal(cx, &State{Skin: SkinDesktop, CanDesktop: true, Page: "list", Projects: []Project{reviewProject()}})
			return View{State: func() State { return *state.Get() }}.Content(cx)
		}, nsgotest.Size(1120, 640), nsgotest.Environment(env))
		if !app.Exists("id:launcher-dial-step") || app.Exists("id:launcher-arc-sweep") {
			t.Fatal("motion must respect the system environment")
		}
		s := *state.Get()
		s.CanDesktop = false
		state.Set(&s)
		app.Resize(Size("list"))
		if app.Exists("id:launcher-desktop") || !app.Exists("id:launcher-arc-count") || s.Skin != SkinDesktop {
			t.Fatal("unavailable display must fall back without changing preference")
		}
	}
}
