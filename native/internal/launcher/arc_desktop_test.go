//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestArcDesktopLayout(t *testing.T) {
	for _, w := range []core.Points{1120, 1200, 1440, 2560, 3440} {
		for _, h := range []core.Points{640, 800, 1100, 1500, 2160} {
			l := arrangeDesktop(core.Size{Width: w, Height: h})
			if l.x-l.offset-l.wing/2 < 15 || l.diameter/2+16 > l.offset-l.wing/2 || l.diameter+180 > h ||
				l.height(l.maxRows) > h-48 || l.wing < 340 || l.diameter < 350 || l.rows < 5 || l.rows > l.maxRows {
				t.Fatalf("clipped monitor at %v by %v: %+v", w, h, l)
			}
		}
	}
}

func TestDesktopStepStatusMatchesAcrossCanvases(t *testing.T) {
	for _, tc := range []struct {
		name, project, step string
		paused              bool
		want                string
	}{
		{"approval", "waiting", "running", false, "等待中"},
		{"paused", "active", "running", true, "已暂停"},
		{"implicit-active", "active", "", false, "运行中"},
		{"implicit-wait", "waiting", "", false, "等待中"},
		{"implicit-pause", "active", "", true, "已暂停"},
		{"completed", "waiting", "done", true, "完成"},
		{"failed", "active", "failed", false, "失败"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := reviewProject()
			p.Status, p.Paused, p.Generation = tc.project, tc.paused, "v1"
			p.Steps = []Step{{ID: p.Current, Title: "审查", Status: tc.step}}
			p.Recent, p.Edges = nil, nil
			s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return View{State: func() State { return s }}.Content(cx)
			}, nsgotest.Size(1440, 900), nsgotest.ManualFrames())
			for _, id := range []string{"launcher-stellar-stars", "launcher-graph-canvas"} {
				var labels []string
				for _, op := range app.Find("id:" + id).Ops {
					if op.Kind == core.DrawFillText {
						labels = append(labels, op.Text)
					}
				}
				if !slices.Contains(labels, tc.want) {
					t.Errorf("%s drew %v, want %q", id, labels, tc.want)
				}
			}
			if p.Steps[0].Status != tc.step {
				t.Fatal("rendering changed the observed step")
			}
		})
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
			case "step", "visit":
				s.Page = "dialogue"
				s.Dialogue = Dialogue{Host: "codex", StepID: "2.2", Round: 1, Total: 2}
			case "back":
				s.Page = "list"
				s.Dialogue = Dialogue{}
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
	require("desktop", "stellar-stars", "project-0", "project-1", "graph-canvas", "compact", "settings", "home", "add", "hide", "step-2.2", "visit-1", "visit-3")
	if app.Find("id:launcher-stellar-halo").Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("decorative backdrop blocks desktop clicks")
	}
	if app.Find("id:launcher-arc-count").Text != "2 / 9" {
		t.Fatal("must count step states, not repeated visits")
	}
	const pause = "id:launcher-stellar-pause"
	app.Press(pause)
	original := app.Find("id:launcher-stellar-stars").Bounds()
	checkCamera := func() {
		t.Helper()
		if app.Find("id:launcher-stellar-stars").Bounds() != original || app.Find(pause).Props.Label != "继续星环动画" {
			t.Fatal("switching panels moved or restarted the orbit")
		}
	}
	for _, action := range []struct{ button, cmd, arg string }{
		{"step-2.2", "step", "2.2"}, {"visit-1", "visit", "1"}, {"visit-3", "visit", "3"},
	} {
		app.Press("id:launcher-" + action.button)
		if command != action.cmd || target != action.arg {
			t.Fatalf("wrong dialogue %s %s", command, target)
		}
		require("dialogue", "round-1", "round-2", "back", "project-0")
		checkCamera()
		app.Press("id:launcher-back")
		require("graph-canvas")
		checkCamera()
	}
	app.Press("id:launcher-settings")
	require("skin-original", "skin-arc-ring", "skin-arc-desktop", "graph-canvas", "list")
	checkCamera()
	app.Press("id:launcher-settings")
	checkCamera()
	baseline := app.Find("id:launcher-graph-scroll").Frame.Size.Height
	app.Press("id:launcher-zoom")
	if app.Find("id:launcher-graph-scroll").Frame.Size.Height <= baseline {
		t.Fatal("the expanded timeline did not reveal additional steps")
	}
	checkCamera()
	app.Key("escape")
	app.Press("id:launcher-project-1")
	if target != chat.Root || app.Exists("id:launcher-graph-canvas") || app.Exists("id:launcher-visit-1") || app.Exists("id:launcher-arc-count") || app.Exists("id:launcher-manage") {
		t.Fatal("unbound chat inherited an unrelated workflow or action")
	}
	require("stellar-stars", "stellar-reset")
	if app.Exists("id:launcher-open") {
		t.Fatal("temporary project exposed workspace controls")
	}
	app.Press("id:launcher-project-0")
	app.Advance(1200 * time.Millisecond)
	publish := func(s State) { state.Set(&s); app.Settle() }
	s := *state.Get()
	flow.Updated++
	s.Projects = []Project{flow, chat}
	publish(s)
	checkCamera()
	flow.Current = "2.3"
	flow.Steps = []Step{{ID: "2.3", Status: "running", Title: "修复"}}
	flow.Managed, flow.JobID = true, "run"
	s.Projects = []Project{flow, chat}
	publish(s)
	require("pause", "step-2.3")
	if !app.Find("id:launcher-visit-3").Props.Disabled {
		t.Fatal("removed step still advertises dialogue")
	}
	if app.Exists("id:launcher-step-2.2") {
		t.Fatal("stale current step")
	}
	flow.Status, s.Waiting = "waiting", "待审批"
	s.Projects = []Project{flow, chat}
	publish(s)
	require("waiting", "details")
	if app.Exists("id:launcher-pause") || app.Exists("id:launcher-graph-arrival") {
		t.Fatal("approval should stop live actions and animation")
	}
	app.Press("id:launcher-details")
	if command != "waiting" || target != "" {
		t.Fatalf("approval must open the main window, got %s %s", command, target)
	}
	app.Resize(1120, 640)
	app.Press("id:launcher-settings")
	require("desktop", "skin-original", "skin-arc-ring", "skin-arc-desktop", "graph-canvas")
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
		if !app.Exists("id:launcher-stellar-stars") || env.ReduceMotion && app.Exists("id:launcher-stellar-pause") {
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

func TestDesktopPanelHeightFollowsContent(t *testing.T) {
	l := arrangeDesktop(core.Size{Width: 3440, Height: 1304})
	p := reviewProject()
	s := State{Projects: []Project{p}}
	if empty, one := l.visibleRows(State{}), l.visibleRows(s); empty >= one || one >= l.rows {
		t.Fatalf("short projects should shrink both panels: empty=%d one=%d max=%d", empty, one, l.rows)
	}
	for range 20 {
		s.Projects = append(s.Projects, p)
	}
	if l.visibleRows(s) != l.rows {
		t.Fatal("crowded list must scroll within the available height")
	}
}
