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

func testDisplays() []core.DisplayInfo {
	return []core.DisplayInfo{
		{ID: "left", Scale: 1, Frame: core.Bounds{Origin: core.Point{X: -900, Y: -30}, Size: core.Size{Width: 900, Height: 740}}},
		{ID: "primary", Scale: 2, Main: true, Frame: core.Bounds{Size: core.Size{Width: 1280, Height: 860}},
			VisibleFrame: core.Bounds{Origin: core.Point{Y: 30}, Size: core.Size{Width: 1280, Height: 770}}},
	}
}

func TestPlacementAcrossWorkAreas(t *testing.T) {
	displays := testDisplays()
	compact := core.Size{Width: moonFrame, Height: moonFrame}
	panel := core.Size{Width: 460, Height: 500}
	for _, tc := range []struct {
		name             string
		from, small, big core.Point
	}{
		{"menu bar", core.Point{X: 10, Y: 32}, core.Point{Y: 30}, core.Point{Y: 30}},
		{"bottom dock", core.Point{X: 1209, Y: 730}, core.Point{X: 1216, Y: 736}, core.Point{X: 820, Y: 300}},
		{"straddles screens", core.Point{X: -50, Y: 642}, core.Point{X: -64, Y: 646}, core.Point{X: -460, Y: 210}},
		{"negative origin", core.Point{X: -883, Y: -20}, core.Point{X: -900, Y: -30}, core.Point{X: -900, Y: -30}},
		{"free placement", core.Point{X: 180, Y: 210}, core.Point{X: 180, Y: 210}, core.Point{X: 180, Y: 210}},
		{"panel hits ceiling", core.Point{X: 1004, Y: 398}, core.Point{X: 1004, Y: 398}, core.Point{X: 608, Y: 30}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := anchorFor(desktop.WindowFrame{X: tc.from.X, Y: tc.from.Y, Move: true, Width: compact.Width, Height: compact.Height}, displays)
			check := func(size core.Size, want core.Point) {
				t.Helper()
				if f := a.frame(displays, size); !f.Move || f.X != want.X || f.Y != want.Y || f.Width != size.Width || f.Height != size.Height {
					t.Fatalf("frame from %+v = %+v, want %+v at %+v", a, f, size, want)
				}
			}
			check(compact, tc.small)
			check(panel, tc.big)
			check(compact, tc.small)
		})
	}
	a := anchor{Display: "left", Bottom: true, Right: true}
	if f := a.frame(displays[1:], panel); f.X != 820 || f.Y != 300 {
		t.Fatalf("should restore onto remaining main screen, got %+v", f)
	}
	if f := a.frame(displays, core.Size{Width: 1600, Height: 1000}); f.X != -900 || f.Y != -30 || f.Width != 900 || f.Height != 740 {
		t.Fatalf("oversize panel outside work area: %+v", f)
	}
}

func TestPlacementFollowsSettledDragsAndLayerChanges(t *testing.T) {
	env := core.Environment{
		OS: core.OSMacOS, Idiom: core.IdiomDesktop, Displays: testDisplays(),
		CanSetWindowLevel: true, CanPlaceWindows: true, ReduceMotion: true,
	}
	var window *core.Scope
	var expanded, desktopOnly *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		window = cx
		expanded, desktopOnly = core.NewSignal(cx, false), core.NewSignal(cx, false)
		BindPlacement(cx, func() (core.Points, core.Points) {
			if expanded.Get() {
				return 460, 500
			}
			return Size("compact")
		}, desktopOnly.Get)
		return DragHandle(core.Text{Content: "移动"})
	}, nsgotest.Environment(env))

	if app.Find("id:launcher-drag").Props.WindowDrag != core.WindowDragOn {
		t.Fatal("drag handle is not native")
	}
	var n int
	check := func(want ...nsgotest.WindowRequest) {
		t.Helper()
		if got := app.Window[n:]; !slices.Equal(got, want) {
			t.Fatalf("new window requests = %+v, want %+v", got, want)
		}
		n = len(app.Window)
	}
	env.WindowFrame = desktop.WindowFrame{Move: true, X: 1196, Y: 66, Width: moonFrame, Height: moonFrame}
	check(
		nsgotest.WindowRequest{Action: nsgotest.WindowSetLevel, Level: desktop.WindowLevelFloating},
		nsgotest.WindowRequest{Action: nsgotest.WindowSetFrame, Frame: env.WindowFrame},
	)
	env.WindowFrame.X, env.WindowFrame.Y = 11, 37
	app.SetEnvironment(env)
	app.Advance(moveSettle - time.Millisecond)
	env.WindowFrame.X, env.WindowFrame.Y = -61, 641
	app.SetEnvironment(env)
	app.Advance(moveSettle - time.Millisecond)
	check()
	app.Advance(time.Millisecond)
	snapped := desktop.WindowFrame{X: -64, Y: 646, Move: true, Width: moonFrame, Height: moonFrame}
	check(nsgotest.WindowRequest{Action: nsgotest.WindowSetFrame, Frame: snapped})
	env.WindowFrame = snapped
	app.SetEnvironment(env)
	var restored desktop.WindowFrame
	app.Post(func() {
		restored = InitialFrame(window, moonFrame, moonFrame, SkinOriginal)
		desktopOnly.Set(true)
	})
	app.Advance(moveSettle)
	if restored != snapped {
		t.Fatalf("restored %+v, want %+v", restored, snapped)
	}
	check(nsgotest.WindowRequest{Action: nsgotest.WindowSetLevel, Level: desktop.WindowLevelDesktop})
	app.Post(func() { expanded.Set(true) })
	app.Advance(moveSettle)
	panel := desktop.WindowFrame{X: -460, Y: 210, Move: true, Width: 460, Height: 500}
	check(nsgotest.WindowRequest{Action: nsgotest.WindowSetFrame, Frame: panel})
	env.WindowFrame = panel
	app.SetEnvironment(env)
	env.Displays = env.Displays[1:]
	app.SetEnvironment(env)
	app.Advance(moveSettle)
	panel.X, panel.Y = 820, 300
	check(nsgotest.WindowRequest{Action: nsgotest.WindowSetFrame, Frame: panel})
}

func TestPlacementRestoresDesktopAfterWindowsActivation(t *testing.T) {
	env := core.Environment{OS: core.OSWindows, CanSetWindowLevel: true, Lifecycle: core.LifecycleInactive}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bindLevel(cx, func() bool { return true })
		return core.View{}
	}, nsgotest.Environment(env))
	want := nsgotest.WindowRequest{Action: nsgotest.WindowSetLevel, Level: desktop.WindowLevelDesktop}
	env.Lifecycle = core.LifecycleActive
	app.SetEnvironment(env)
	if !slices.Equal(app.Window, []nsgotest.WindowRequest{want}) {
		t.Fatalf("unexpected layer changes while interacting: %+v", app.Window)
	}
	env.Lifecycle = core.LifecycleInactive
	app.SetEnvironment(env)
	if !slices.Equal(app.Window, []nsgotest.WindowRequest{want, want}) {
		t.Fatalf("desktop level not restored on focus loss: %+v", app.Window)
	}
}

func TestPlacementWhenCompositorOwnsPositionAndLevel(t *testing.T) {
	var initial desktop.WindowFrame
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		initial = InitialFrame(cx, moonFrame, moonFrame, SkinOriginal)
		BindPlacement(cx, func() (core.Points, core.Points) { return 460, 500 }, func() bool { return true })
		return core.View{}
	}, nsgotest.Environment(core.Environment{Displays: testDisplays(), WindowFrame: desktop.WindowFrame{Width: moonFrame, Height: moonFrame}}))
	want := nsgotest.WindowRequest{Action: nsgotest.WindowSetFrame, Frame: desktop.WindowFrame{Width: 460, Height: 500}}
	if initial.Move || len(app.Window) != 1 || app.Window[0] != want {
		t.Fatalf("expected size only, got %+v, %+v", initial, app.Window)
	}
}

func TestMonitorFillsAnchoredScreenAndRestoresSmallWindow(t *testing.T) {
	env := launcherDesktop("compact")
	env.ReduceMotion, env.CanSetWindowLevel = true, true
	env.DisplayID = "left"
	env.Displays[0] = core.DisplayInfo{
		ID: "left", Scale: 1,
		Frame:        core.Bounds{Origin: core.Point{X: -1500, Y: -80}, Size: core.Size{Width: 1500, Height: 790}},
		VisibleFrame: core.Bounds{Origin: core.Point{X: -1460, Y: -40}, Size: core.Size{Width: 1400, Height: 700}},
	}
	const saved = `{"Display":"left","Right":true,"Bottom":true,"X":72,"Y":44}`
	compact := desktop.WindowFrame{Move: true, X: -196, Y: 552, Width: moonFrame, Height: moonFrame}
	panel := desktop.WindowFrame{Move: true, X: -592, Y: 116, Width: 460, Height: 500}
	full := desktop.WindowFrame{Move: true, X: -1460, Y: -40, Width: 1400, Height: 700}
	env.WindowFrame = compact
	var page *core.Signal[string]
	var skin *core.Signal[Skin]
	var p *placement
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		desktop.SetWindowTransparent(cx, true)
		page, skin = core.NewSignal(cx, "compact"), core.NewSignal(cx, SkinDesktop)
		p = bindMonitorPlacement(cx, page.Get, skin.Get, func() bool { return true })
		return core.View{}
	}, nsgotest.Environment(env), nsgotest.Storage(map[string]string{positionKey: saved}))
	if p.target != compact || !CanDesktop(p.cx) {
		t.Fatalf("expected folded startup on the left display: %+v", p.target)
	}
	check := func(change func(), want desktop.WindowFrame) {
		t.Helper()
		before := len(app.Window)
		app.Post(change)
		app.Settle()
		req := nsgotest.WindowRequest{Action: nsgotest.WindowSetFrame, Frame: want}
		if got := app.Window[before:]; !slices.Equal(got, []nsgotest.WindowRequest{req}) {
			t.Fatalf("requests %+v, want only %+v", got, req)
		}
		env.WindowFrame = want
		app.SetEnvironment(env)
		app.Advance(moveSettle)
		if raw, _ := app.Storage().GetItem(positionKey); raw != saved {
			t.Fatalf("desktop replaced the small window anchor: %s", raw)
		}
	}
	check(func() { page.Set("list") }, full)
	// Window managers can report intermediate positions after a resize.
	// These and changes between expanded pages must never move the anchor.
	before := len(app.Window)
	env.WindowFrame.X += 47
	app.SetEnvironment(env)
	app.Post(func() { page.Set("settings") })
	app.Advance(moveSettle)
	if p.target != full || len(app.Window) != before {
		t.Fatalf("desktop followed native movement: %+v, %+v", p.target, app.Window[before:])
	}
	check(func() { skin.Set(SkinOriginal) }, panel)
	check(func() { skin.Set(SkinDesktop) }, full)
	check(func() { page.Set("compact") }, compact)
	check(func() { page.Set("graph") }, full)

	// Dock moves and screen removal reflow the expanded monitor. Reattaching
	// the original display restores the same left-screen gaps.
	original := slices.Clone(env.Displays)
	env.Displays[0].VisibleFrame.Size.Height = 650
	app.SetEnvironment(env)
	full.Height = 650
	if got := lastFrame(t, app); got != full {
		t.Fatalf("dock moved, got %+v, want %+v", got, full)
	}
	env.Displays, env.DisplayID = env.Displays[1:], "primary"
	app.SetEnvironment(env)
	if got := lastFrame(t, app); got != (desktop.WindowFrame{Move: true, Y: 30, Width: 1280, Height: 770}) {
		t.Fatalf("disconnected screen did not fall back to the main work area: %+v", got)
	}
	env.Displays, env.DisplayID = original, "left"
	app.SetEnvironment(env)
	env.WindowFrame = lastFrame(t, app)
	app.SetEnvironment(env)
	check(func() { skin.Set(SkinOriginal) }, panel)
	check(func() { page.Set("compact") }, compact)
}

func TestMonitorFallsBackToSmallWindow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*core.Environment)
	}{
		{"no placement", func(e *core.Environment) { e.CanPlaceWindows = false }},
		{"opaque", func(e *core.Environment) { e.WindowTransparent = false }},
		{"no displays", func(e *core.Environment) { e.Displays = nil }},
		{"narrow", func(e *core.Environment) { e.Displays[1].VisibleFrame.Size.Width = desktopMinWidth - 1 }},
		{"short", func(e *core.Environment) { e.Displays[1].VisibleFrame.Size.Height = desktopMinHeight - 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := launcherDesktop("compact")
			env.DisplayID = "primary"
			var p *placement
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				desktop.SetWindowTransparent(cx, true)
				p = bindMonitorPlacement(cx, func() string { return "list" }, func() Skin { return SkinDesktop }, func() bool { return false })
				return core.View{}
			}, nsgotest.Environment(env))
			if !CanDesktop(p.cx) || p.target.Width != 1280 || p.target.Height != 770 {
				t.Fatalf("desktop was unavailable before capability change: %+v", p.target)
			}
			app.SetWindowEnvironment("", tc.change)
			if CanDesktop(p.cx) || p.target.Width != 460 || p.target.Height != 500 {
				t.Fatalf("expected small window after capability change: %+v", p.target)
			}
		})
	}
}

func TestMoonFirstHoverKeepsPointerInsideRing(t *testing.T) {
	for _, tc := range []struct {
		name, stored string
		wantY        core.Points
	}{
		{"first use", "", 222},
		{"user chose upper corner", `{"Right":true,"X":20,"Y":36}`, 66},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := launcherDesktop("compact")
			var moon, original desktop.WindowFrame
			var origin orbitFrame
			area := workArea(env.Displays[1])
			nsgotest.Start(t, func(cx *core.Scope) core.Node {
				moon = InitialFrame(cx, moonFrame, moonFrame, SkinDesktop)
				original = InitialFrame(cx, moonFrame, moonFrame, SkinOriginal)
				origin = savedAnchor(cx).moonOrigin(area.Size)
				return core.View{}
			}, nsgotest.Environment(env), nsgotest.Storage(map[string]string{positionKey: tc.stored}))
			if moon.Y != tc.wantY || moon.X != 1196 || original.Y != 66 || original.X != moon.X {
				t.Fatalf("desktop moon %+v, floating moon %+v", moon, original)
			}
			if origin.x != moon.X-area.Origin.X+moonFrame/2 || origin.y != moon.Y-area.Origin.Y+moonFrame/2 {
				t.Fatal("transition and native window disagree on the moon centre")
			}
			if ring := previewFrame(area.Size, origin); tc.stored == "" && (origin.y != ring.y || origin.x-ring.x >= ring.d/2) {
				t.Fatalf("first hover would lose the pointer: %+v -> %+v", origin, ring)
			}
		})
	}
}

func TestMoonReplacesPendingFallbackPosition(t *testing.T) {
	for _, report := range []string{"late", "coalesced"} {
		t.Run(report, func(t *testing.T) {
			env := launcherDesktop("compact")
			moon := desktop.WindowFrame{Move: true, X: 1196, Y: 222, Width: moonFrame, Height: moonFrame}
			env.WindowFrame = moon
			var skin *core.Signal[Skin]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				// The child can report its transparency after the first layout.
				skin = core.NewSignal(cx, SkinOriginal)
				bindMonitorPlacement(cx, func() string { return "compact" }, skin.Get, func() bool { return false })
				return core.View{}
			}, nsgotest.Environment(env))
			fallback := lastFrame(t, app)
			if fallback != (desktop.WindowFrame{Move: true, X: 1196, Y: 66, Width: moonFrame, Height: moonFrame}) {
				t.Fatalf("expected a transient move to the floating moon, got %+v", fallback)
			}
			app.Post(func() { skin.Set(SkinDesktop) })
			app.Settle()
			if got := lastFrame(t, app); got != moon {
				t.Fatalf("late desktop capability left the moon at the fallback position: %+v", got)
			}
			before := len(app.Window)
			if report == "late" {
				env.WindowFrame = fallback
				app.SetEnvironment(env)
				app.Advance(moveSettle)
				env.WindowFrame = moon
				app.SetEnvironment(env)
			}
			app.Advance(moveSettle)
			if _, saved := app.Storage().GetItem(positionKey); saved || len(app.Window) != before {
				t.Fatal("late frame notifications moved the resting moon")
			}
			// The compositor may coalesce both requests into no move at all.
			// A later system drag must still become the user's chosen anchor.
			env.WindowFrame.X, env.WindowFrame.Y = 400, 211
			app.SetEnvironment(env)
			app.Advance(moveSettle)
			if _, saved := app.Storage().GetItem(positionKey); !saved {
				t.Fatal("a subsequent system move was ignored")
			}
		})
	}
}

func TestOriginalMoonFirstHoverAndLateResize(t *testing.T) {
	env := launcherDesktop("compact")
	moon := desktop.WindowFrame{Move: true, X: 1196, Y: 66, Width: moonFrame, Height: moonFrame}
	env.WindowFrame = moon
	var page *core.Signal[string]
	var p *placement
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w, h := Size("compact")
		if got := InitialFrame(cx, w, h, SkinOriginal); got != moon {
			t.Fatalf("wrong initial moon placement: %+v", got)
		}
		page = core.NewSignal(cx, "compact")
		p = bindMonitorPlacement(cx, page.Get, func() Skin { return SkinOriginal }, func() bool { return false })
		return core.View{}
	}, nsgotest.Environment(env))
	if p.target != moon {
		t.Fatalf("initial placement changed after mounting: %+v", p.target)
	}
	app.Post(func() { page.Set("list") })
	app.Settle()
	panel := lastFrame(t, app)
	if panel.Y != moon.Y || panel.X+panel.Width != moon.X+moon.Width {
		t.Fatalf("opening would lose the pointer: %+v -> %+v", moon, panel)
	}
	app.Post(func() { page.Set("compact") })
	app.Settle()
	// A stale panel origin can arrive together with the restored moon size.
	env.WindowFrame.X = panel.X
	app.SetEnvironment(env)
	app.Advance(moveSettle)
	if _, ok := app.Storage().GetItem(positionKey); ok || p.target != moon {
		t.Fatal("a partial resize was saved as a moon drag")
	}
}

func TestMonitorFoldsBeforeDesktopResizeArrives(t *testing.T) {
	env := launcherDesktop("compact")
	compact := desktop.WindowFrame{Move: true, X: 1196, Y: 222, Width: moonFrame, Height: moonFrame}
	env.WindowFrame = compact
	var page *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		desktop.SetWindowTransparent(cx, true)
		page = core.NewSignal(cx, "compact")
		bindMonitorPlacement(cx, page.Get, func() Skin { return SkinDesktop }, func() bool { return false })
		return core.View{}
	}, nsgotest.Environment(env))
	app.Post(func() { page.Set("list") })
	app.Settle()
	full := lastFrame(t, app)
	app.Post(func() { page.Set("compact") })
	app.Settle()
	if restored := lastFrame(t, app); restored != compact {
		t.Fatalf("pending desktop request was not superseded: %+v", restored)
	}
	// Native resize and move notifications can arrive separately, after
	// the next request has already been sent.
	env.WindowFrame = full
	app.SetEnvironment(env)
	env.WindowFrame.Width, env.WindowFrame.Height = compact.Width, compact.Height
	app.SetEnvironment(env)
	app.Advance(moveSettle)
	if raw, ok := app.Storage().GetItem(positionKey); ok {
		t.Fatalf("a late desktop frame replaced the anchor: %s", raw)
	}
	env.WindowFrame = compact
	app.SetEnvironment(env)
	env.WindowFrame.X, env.WindowFrame.Y = 400, 211
	app.SetEnvironment(env)
	app.Advance(moveSettle)
	if _, ok := app.Storage().GetItem(positionKey); !ok {
		t.Fatal("the small window stopped tracking moves after folding")
	}
}
