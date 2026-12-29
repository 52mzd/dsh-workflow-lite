//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func launcherDesktop(page string) core.Environment {
	w, h := Size(page)
	return core.Environment{
		OS: core.OSMacOS, Idiom: core.IdiomDesktop, CanPlaceWindows: true, Displays: testDisplays(),
		WindowFrame: desktop.WindowFrame{X: 1280 - w - 20, Y: 66, Width: w, Height: h, Move: true},
	}
}

func lastFrame(t *testing.T, app *nsgotest.App) desktop.WindowFrame {
	t.Helper()
	for i := len(app.Window) - 1; i >= 0; i-- {
		if app.Window[i].Action == nsgotest.WindowSetFrame {
			return app.Window[i].Frame
		}
	}
	t.Fatal("no frame requested")
	return desktop.WindowFrame{}
}

func TestHeaderClickAndPan(t *testing.T) {
	for _, page := range []string{"compact", "list"} {
		t.Run(page, func(t *testing.T) {
			env := launcherDesktop(page)
			skin := SkinOriginal
			if page == "compact" {
				skin = SkinRing
			}
			var action string
			var dropped bool
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return View{State: func() State { return State{Page: page, Skin: skin, Waiting: "待审批"} }, Act: func(id, root string) { action += id },
					Drag: DragHandle, Drop: func([]string) { dropped = true }}.WindowContent(cx)
			}, nsgotest.Environment(env), nsgotest.Size(Size(page)))
			// Hover near the top of the drag target, outside the arrow itself.
			const arrow = "id:launcher-chevron"
			app.HoverAt(arrow, core.Point{X: 8, Y: 9})
			chevron := app.Find(arrow)
			if chevron.Style.Background != 0 {
				t.Fatal("chevron hover painted the full drag target beyond the rounded bar")
			}
			if mark := chevron.Children[0]; mark.Style.Background == 0 || mark.Frame.Size.Height >= chevron.Frame.Size.Height {
				t.Fatal("expected an inset hover highlight around the arrow")
			}
			app.HoverOut()
			if app.Find(arrow).Children[0].Style.Background != 0 {
				t.Fatal("chevron highlight stayed visible after hover")
			}
			cmd, chevronX := "list", core.Points(289)
			if page == "list" {
				cmd, chevronX = "compact", 374
			}
			for _, pos := range []core.Point{{X: 39, Y: 40}, {X: 107, Y: 30}, {X: 117, Y: 53}, {X: 202, Y: 15}, {X: chevronX, Y: 40}} {
				action = ""
				app.PressAt("id:launcher", pos)
				if action != cmd {
					t.Fatalf("tap at %v dispatched %q, want %q", pos, action, cmd)
				}
				action = ""
				before := len(app.Window)
				app.DragAt("id:launcher", pos, core.Point{X: -20, Y: 18}, core.Point{X: -60, Y: 42})
				got := lastFrame(t, app)
				if len(app.Window) == before || got.X != env.WindowFrame.X-60 || got.Y != env.WindowFrame.Y+42 || action != "" {
					t.Fatalf("drag at %v moved to %+v, dispatched %q", pos, got, action)
				}
			}
			app.Press("id:launcher-waiting")
			app.Press("id:launcher-add")
			app.DropFiles("id:launcher-name", "file:///project")
			if action != "waitingadd" || !dropped {
				t.Fatalf("action=%q dropped=%t", action, dropped)
			}
			action = ""
			n := len(app.Window)
			app.Drag("id:launcher-toggle", core.Point{X: -2, Y: 2})
			if len(app.Window) != n || action != cmd {
				t.Fatalf("click with jitter moved window or failed: %v %q", app.Window[n:], action)
			}
			action = ""
			app.Drag("id:launcher-toggle", core.Point{X: -5})
			if len(app.Window) == n || action != "" {
				t.Fatalf("short drag should only move: %v %q", app.Window[n:], action)
			}
		})
	}
}

func TestDragUsesScreenCoordinatesAndSnapsOnRelease(t *testing.T) {
	env := launcherDesktop("compact")
	var window *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		window = cx
		return View{State: func() State { return State{Page: "compact", Skin: SkinRing} }, Act: func(string, string) { t.Error("drag became a press") }, Drag: DragHandle}.WindowContent(cx)
	}, nsgotest.Environment(env), nsgotest.Size(Size("compact")))
	// As the native window follows the pointer, the local coordinates stay
	// near the point grabbed. Screen deltas must still move the window.
	f := app.Touch("id:launcher", core.Point{X: 39, Y: 40})
	f.Move(core.Point{X: 45, Y: 60})
	env.WindowFrame = lastFrame(t, app)
	app.SetEnvironment(env)
	f.Move(core.Point{X: 44, Y: 42})
	env.WindowFrame = lastFrame(t, app)
	app.SetEnvironment(env)
	if env.WindowFrame.X != 903 || env.WindowFrame.Y != 88 {
		t.Fatalf("position lost the initial movement: %+v", env.WindowFrame)
	}
	n := len(app.Window)
	f.Hold(time.Second)
	if len(app.Window) != n {
		t.Fatal("window snapped during drag")
	}
	f.LiftAt(core.Point{X: 39, Y: 40})
	app.Advance(90 * time.Millisecond)
	mid := lastFrame(t, app)
	if mid.X <= 903 || mid.X >= 912 || mid.Y != 88 {
		t.Fatalf("no intermediate snap frame: %+v", mid)
	}
	env.WindowFrame = mid
	app.SetEnvironment(env)
	app.Advance(400 * time.Millisecond)
	end := lastFrame(t, app)
	if end.X != 912 || end.Y != 88 {
		t.Fatalf("wrong snap destination: %+v", end)
	}
	var restored desktop.WindowFrame
	app.Post(func() { restored = InitialFrame(window, 368, 80, SkinRing) })
	app.Settle()
	if restored != end {
		t.Fatalf("restored %+v, want %+v", restored, end)
	}
}

func TestOriginalMoonDragAndRestore(t *testing.T) {
	env := launcherDesktop("compact")
	w, h := MonitorSize("compact", SkinOriginal)
	env.WindowFrame = desktop.WindowFrame{Move: true, X: 1196, Y: 66, Width: w, Height: h}
	var page *core.Signal[string]
	var window *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		window = cx
		page = core.NewSignal(cx, "compact")
		return View{State: func() State { return State{Page: page.Get()} },
			Act: func(cmd, _ string) { page.Set(cmd) }, Drag: DragHandle}.WindowContent(cx)
	}, nsgotest.Environment(env), nsgotest.Size(w, h))
	if w != moonFrame || h != moonFrame || !app.Exists(lunarImage) {
		t.Fatal("expected a tight moon window")
	}
	app.Hover(lunarButton)
	f := app.Touch(lunarButton, core.Point{X: 32, Y: 32})
	f.Hold(hoverOpen + time.Millisecond)
	f.Move(core.Point{X: 42, Y: 83})
	f.LiftAt(core.Point{X: 42, Y: 83})
	app.Advance(time.Second)
	docked := lastFrame(t, app)
	if page.Get() != "compact" || docked.X != 1216 || docked.Y != 117 {
		t.Fatalf("drag opened %q or lost edge snap: %+v", page.Get(), docked)
	}
	env.WindowFrame = docked
	app.SetEnvironment(env)
	app.HoverOut()
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	panel := lastFrame(t, app)
	if page.Get() != "list" || panel.Width != 460 || panel.Height != 500 || panel.X != 820 || panel.Y != docked.Y {
		t.Fatalf("unexpected panel after moon hover: %+v", panel)
	}
	env.WindowFrame = panel
	app.SetEnvironment(env)
	app.Resize(panel.Width, panel.Height)
	app.Advance(menuOpen)
	// A stationary pointer at the moon centre should reach a painted control.
	app.HoverAt("id:launcher", core.Point{X: docked.X + w/2 - panel.X, Y: docked.Y + h/2 - panel.Y})
	app.Advance(hoverClose + menuClose)
	if page.Get() != "list" || !app.Find("id:launcher-add").Hovered {
		t.Fatal("the open menu lost the stationary pointer")
	}
	app.HoverOut()
	app.Advance(hoverClose + menuClose + time.Millisecond)
	if page.Get() != "compact" || lastFrame(t, app) != docked || InitialFrame(window, w, h, SkinOriginal) != docked {
		t.Fatal("hover or collapse moved the docked moon")
	}
}

func TestOriginalMoonClampedHover(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height core.Points
		dock          anchor
	}{
		{"right middle", 1280, 770, anchor{Right: true, Y: 318}},
		{"left middle", 1280, 770, anchor{Y: 318}},
		{"short top", 1024, 600, anchor{Right: true, Y: 148}},
		{"short bottom", 1024, 600, anchor{Right: true, Bottom: true, Y: 178}},
		{"narrow", 800, 600, anchor{Right: true, X: 366, Y: 148}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := launcherDesktop("compact")
			env.ReduceMotion = true
			area := core.Bounds{Origin: core.Point{Y: 30}, Size: core.Size{Width: tc.width, Height: tc.height}}
			env.Displays[1].VisibleFrame = area
			moon := tc.dock.frameIn(area, core.Size{Width: moonFrame, Height: moonFrame})
			env.WindowFrame = moon
			saved, _ := json.Marshal(tc.dock)
			var page *core.Signal[string]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page = core.NewSignal(cx, "compact")
				return View{State: func() State { return State{Page: page.Get()} },
					Act: func(cmd, _ string) { page.Set(cmd) }}.WindowContent(cx)
			}, nsgotest.Environment(env), nsgotest.Size(moonFrame, moonFrame), nsgotest.Storage(map[string]string{positionKey: string(saved)}))
			app.Hover(lunarButton)
			app.Advance(hoverOpen)
			panel := lastFrame(t, app)
			if panel.X < area.Origin.X || panel.Y < area.Origin.Y || panel.X+panel.Width > area.Origin.X+tc.width || panel.Y+panel.Height > area.Origin.Y+tc.height {
				t.Fatalf("panel outside work area: %+v", panel)
			}
			env.WindowFrame = panel
			app.SetEnvironment(env)
			app.Resize(panel.Width, panel.Height)
			at := core.Point{X: moon.X + moonFrame/2 - panel.X, Y: moon.Y + moonFrame/2 - panel.Y}
			app.HoverAt("id:launcher", at)
			app.Advance(hoverClose + menuClose)
			if page.Get() != "list" {
				t.Fatalf("stationary moon centre %+v fell in a gap of %+v", at, panel)
			}
			app.HoverOut()
			app.Advance(hoverClose + menuClose)
			after, _ := app.Storage().GetItem(positionKey)
			if lastFrame(t, app) != moon || after != string(saved) {
				t.Fatal("adjusted panel moved the resting moon")
			}
		})
	}
}

func TestSnapStopsWhenInterrupted(t *testing.T) {
	for _, interrupt := range []string{"drag", "resize", "reduce"} {
		t.Run(interrupt, func(t *testing.T) {
			env := launcherDesktop("compact")
			var page *core.Signal[string]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page = core.NewSignal(cx, "compact")
				return View{State: func() State { return State{Page: page.Get(), Skin: SkinRing} },
					Act: func(string, string) { t.Fatal("drag triggered action") }, Drag: DragHandle}.WindowContent(cx)
			}, nsgotest.Environment(env), nsgotest.Size(Size("compact")))
			app.Drag("id:launcher-drag", core.Point{X: 6})
			app.Advance(60 * time.Millisecond)
			mid := lastFrame(t, app)
			if mid.X <= 898 || mid.X >= 912 {
				t.Fatalf("expected movement before interruption, got %+v", mid)
			}
			env.WindowFrame = mid
			app.SetEnvironment(env)
			switch interrupt {
			case "drag":
				app.Drag("id:launcher-toggle", core.Point{X: -100})
			case "resize":
				app.Post(func() { page.Set("list") })
				app.Settle()
			case "reduce":
				env.ReduceMotion = true
				app.SetEnvironment(env)
			}
			end := lastFrame(t, app)
			if interrupt == "drag" && !closeEnough(end.X, mid.X-100) ||
				interrupt == "resize" && (end.Width != 460 || end.X != 820) ||
				interrupt == "reduce" && end.X != 912 {
				t.Fatalf("unexpected interruption result %+v", end)
			}
			env.WindowFrame = end
			app.SetEnvironment(env)
			n := len(app.Window)
			app.Advance(time.Second)
			if len(app.Window) != n {
				t.Fatalf("a stale animation moved the window: %v", app.Window[n:])
			}
		})
	}
}
