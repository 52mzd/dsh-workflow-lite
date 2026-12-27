//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestArcDesktopLayout(t *testing.T) {
	for _, w := range []core.Points{1120, 1200, 1440, 2560, 3440} {
		for _, h := range []core.Points{640, 800, 1100, 1500, 2160} {
			size := core.Size{Width: w, Height: h}
			for _, mode := range []string{preview, replay} {
				for _, origin := range []orbitFrame{{32, 32, 60}, {w - 32, h - 32, 60}} {
					f := orbitAt(mode, size, origin)
					if f.x-f.d/2 < 0 || f.x+f.d/2 > w || f.y-f.d/2 < 0 || f.y+f.d/2 > h-58 {
						t.Fatalf("clipped %s on %v: %+v", mode, size, f)
					}
				}
			}
		}
	}
}

func requireReplayOnly(t *testing.T, app *nsgotest.App) {
	t.Helper()
	for _, id := range []string{"mode-atlas", "mode-replay", "mode-ambient", "now", "near-all", "projected-tags"} {
		if app.Exists("id:launcher-" + id) {
			t.Fatalf("obsolete desktop control %s", id)
		}
	}
}

func TestDesktopReplayIgnoresLegacyLayout(t *testing.T) {
	const legacyKey = "studio.launcher.observatory"
	for _, saved := range []string{"", "atlas", "ambient", "replay"} {
		t.Run("saved="+saved, func(t *testing.T) {
			storage := map[string]string{panelMaterialKey: "clear"}
			if saved != "" {
				storage[legacyKey] = saved
			}
			p := reviewProject()
			p.Generation = "live"
			s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
			app, state := directoryApp(t, core.Size{Width: 1440, Height: 900}, s, nsgotest.Storage(storage))
			check := func() {
				t.Helper()
				requireReplayOnly(t, app)
				if !app.Exists("id:launcher-flow-step-2.2") || !app.Exists("id:launcher-directory") || !app.Exists("id:launcher-history") {
					t.Fatal("missing replay workflow, directory or reader")
				}
				if material, _ := app.Storage().GetItem(panelMaterialKey); material != "clear" {
					t.Fatal("unrelated material preference changed")
				}
			}
			check()
			app.Press("id:launcher-compact")
			app.Advance(time.Second)
			if state.Get().Page != "compact" || !app.Exists("id:launcher-toggle") {
				t.Fatal("collapse did not return to the moon")
			}
			app.Press("id:launcher-toggle")
			// On reopen force the native fallback as well.
			app.PostMessage(lunarSurface, `{"type":"error"}`)
			app.Advance(time.Second)
			if state.Get().Page != preview || !app.Exists("id:launcher-tag-0") {
				t.Fatal("moon did not open project preview")
			}
			app.Press("id:launcher-tag-0")
			app.Advance(time.Second)
			check()
		})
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
			s := State{Page: "graph", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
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
			case "peek", "directory", "list", "graph", "settings", "compact":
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
	requireReplayOnly(t, app)
	require("desktop", "stellar-stars", "directory", "graph", "compact", "settings", "home", "add", "hide", "visit-1", "visit-3")
	if app.Exists("id:launcher-observatory-dusk") {
		t.Fatal("a desktop-wide background would obscure the wallpaper")
	}
	if app.Find("id:launcher-stellar-halo").Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("decorative backdrop blocks desktop clicks")
	}
	if app.Find("id:launcher-arc-count").Text != "2 / 9" {
		t.Fatal("must count step states, not repeated visits")
	}
	app.Press("id:launcher-graph")
	require("graph-canvas", "step-2.2")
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
		require("dialogue", "round-1", "round-2", "back")
		checkCamera()
		app.Press("id:launcher-back")
		app.Press("id:launcher-graph")
		require("graph-canvas")
		checkCamera()
	}
	app.Press("id:launcher-settings")
	require("skin-original", "skin-arc-ring", "skin-arc-desktop", "list")
	checkCamera()
	app.Press("id:launcher-list")
	app.Press("id:launcher-directory")
	require("project-0", "project-1")
	app.Press("id:launcher-project-1")
	if state.Get().Current().Root != chat.Root || state.Get().Page != "list" {
		t.Fatal("directory selection didn't enter the project")
	}
	if app.Exists("id:launcher-graph-canvas") || app.Exists("id:launcher-visit-1") || app.Exists("id:launcher-arc-count") || app.Exists("id:launcher-manage") {
		t.Fatal("unbound chat inherited an unrelated workflow or action")
	}
	require("stellar-stars", "stellar-reset")
	if app.Exists("id:launcher-open") {
		t.Fatal("temporary project exposed workspace controls")
	}
	app.Press("id:launcher-directory")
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
	require("pause")
	app.Press("id:launcher-graph")
	require("step-2.3")
	if !app.Find("id:launcher-visit-3").Props.Disabled {
		t.Fatal("removed step still advertises dialogue")
	}
	if app.Exists("id:launcher-step-2.2") {
		t.Fatal("stale current step")
	}
	s.Page = "graph"
	flow.Status, s.Waiting = "waiting", "待审批"
	s.Projects = []Project{flow, chat}
	publish(s)
	require("waiting")
	app.Press("id:launcher-list")
	require("details")
	if app.Exists("id:launcher-pause") || app.Exists("id:launcher-graph-arrival") {
		t.Fatal("approval should stop live actions and animation")
	}
	app.Press("id:launcher-details")
	if command != "waiting" || target != "" {
		t.Fatalf("approval must open the main window, got %s %s", command, target)
	}
	app.Resize(1120, 640)
	app.Press("id:launcher-settings")
	require("desktop", "skin-original", "skin-arc-ring", "skin-arc-desktop")
	app.Key("escape")
	app.Advance(menuClose + time.Millisecond)
	app.Resize(MonitorSize("compact", SkinDesktop))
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

func TestMoonHoverReplayAndDirectEscape(t *testing.T) {
	var state *core.Signal[*State]
	flow := reviewProject()
	flow.Name, flow.Generation = "Flow", "v1"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Skin: SkinDesktop, CanDesktop: true, Page: "compact", ManualExpand: true, Projects: []Project{flow}})
		return View{State: func() State { return *state.Get() }, Act: func(cmd, arg string) {
			next := *state.Get()
			switch cmd {
			case "select":
				return
			case "pin-preview":
				next.PreviewPinned = !next.PreviewPinned
			case "step":
				next.Page = "dialogue"
				next.Dialogue = Dialogue{StepID: arg}
			default:
				next.Page = cmd
			}
			state.Set(&next)
		}}.Content(cx)
	}, nsgotest.Size(1440, 850), nsgotest.ManualFrames())
	page := func(want string) {
		t.Helper()
		if s := state.Get(); s.Page != want {
			t.Fatalf("got %s want %s", s.Page, want)
		}
	}
	const dial = "id:launcher-toggle"
	if frame := app.Find(dial).Bounds(); frame.Size.Width != moonFrame || frame.Size.Height != moonFrame {
		t.Fatal(frame)
	}
	app.Hover(dial)
	app.Advance(hoverOpen / 2)
	app.HoverOut()
	app.Advance(hoverOpen)
	page("compact")
	app.Hover(dial)
	app.Advance(hoverOpen + lunarOpen)
	page(preview)
	app.Hover("id:launcher-tag-0")
	app.HoverOut()
	app.Advance(hoverClose)
	app.Advance(lunarClose + time.Millisecond)
	page("compact")
	app.Hover(dial)
	app.Advance(hoverOpen + lunarOpen)
	app.Press("id:launcher-pin")
	app.HoverOut()
	app.Advance(hoverClose)
	app.Advance(menuClose + time.Millisecond)
	page(preview)
	app.Press("id:launcher-tag-0")
	app.Advance(time.Second)
	page("list")
	app.Press("id:launcher-conversation")
	page("dialogue")
	requireReplayOnly(t, app)
	if !app.Exists("id:launcher-dialogue") || state.Get().Dialogue.StepID != flow.Current {
		t.Fatal("replay lost selection")
	}
	app.Key("escape")
	app.Advance(menuClose + time.Millisecond)
	page("compact")
	if !app.Exists("id:launcher-lunar-dial") {
		t.Fatal("escape did not restore moon")
	}
	app.Press(dial)
	app.Advance(lunarOpen)
	app.Press("id:launcher-anchor")
	app.Advance(time.Second)
	page("directory")
	requireReplayOnly(t, app)
	app.Press("id:launcher-project-0")
	app.Advance(time.Second)
	page("list")
	if !app.Exists("id:launcher-flow-step-2.2") {
		t.Fatal("returning from the directory lost the replay flow")
	}
}

func TestMoonSnapsBeforeHoverAndReturnsToEdge(t *testing.T) {
	env := launcherDesktop("compact")
	env.WindowFrame = desktop.WindowFrame{X: 1196, Y: 66, Width: moonFrame, Height: moonFrame, Move: true}
	var state *core.Signal[State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		desktop.SetWindowTransparent(cx, true)
		state = core.NewSignalFunc(cx, State{Skin: SkinDesktop, Page: "compact", CanDesktop: true}, func(a, b State) bool { return a.Page == b.Page })
		return View{State: state.Get, Act: func(cmd, target string) {
			s := state.GetUntracked()
			s.Page = cmd
			state.Set(s)
		}}.WindowContent(cx)
	}, nsgotest.Environment(env), nsgotest.Storage(map[string]string{positionKey: `{"Right":true,"X":20,"Y":36}`}), nsgotest.Size(moonFrame, moonFrame), nsgotest.ManualFrames())
	const button = "id:launcher-toggle"
	app.Hover(button)
	app.Drag(button, core.Point{X: 10, Y: 76})
	app.Advance(85 * time.Millisecond)
	mid := lastFrame(t, app)
	if mid.X <= 1206 || mid.X >= 1216 {
		t.Fatalf("no snap animation: %+v", mid)
	}
	app.Advance(time.Second)
	saved := lastFrame(t, app)
	if state.Get().Page != "compact" || saved.X != 1216 || saved.Y != 142 {
		t.Fatalf("drag triggered preview or lost position: %+v", saved)
	}
	env.WindowFrame = saved
	app.SetEnvironment(env)
	app.HoverOut()
	app.Hover(button)
	app.Advance(hoverOpen)
	full := lastFrame(t, app)
	if full.Width != 1280 || full.Height != 770 || state.Get().Page != preview {
		t.Fatalf("no preview: %+v", full)
	}
	env.WindowFrame = full
	app.SetEnvironment(env)
	app.Resize(full.Width, full.Height)
	app.Advance(lunarOpen + time.Millisecond)
	sky := app.Find("id:launcher-stellar-stars").Bounds()
	if sky.Origin.X+sky.Size.Width >= full.Width || sky.Size.Width < 290 {
		t.Fatalf("preview did not detach: %+v", sky)
	}
	app.Key("escape")
	app.Advance(lunarClose + time.Millisecond)
	if got := lastFrame(t, app); got != saved {
		t.Fatalf("expected saved edge %+v got %+v", saved, got)
	}
}
