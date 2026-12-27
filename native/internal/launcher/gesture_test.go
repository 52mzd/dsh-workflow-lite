//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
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
			var action string
			var dropped bool
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return View{State: func() State { return State{Page: page, Waiting: "待审批"} }, Act: func(id, root string) { action += id },
					Drag: DragHandle, Drop: func([]string) { dropped = true }}.WindowContent(cx)
			}, nsgotest.Environment(env), nsgotest.Size(Size(page)))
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
		return View{State: func() State { return State{Page: "compact"} }, Act: func(string, string) { t.Error("drag became a press") }, Drag: DragHandle}.WindowContent(cx)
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
	app.Post(func() { restored = InitialFrame(window, 368, 80) })
	app.Settle()
	if restored != end {
		t.Fatalf("restored %+v, want %+v", restored, end)
	}
}

func TestSnapStopsWhenInterrupted(t *testing.T) {
	for _, interrupt := range []string{"drag", "resize", "reduce"} {
		t.Run(interrupt, func(t *testing.T) {
			env := launcherDesktop("compact")
			var page *core.Signal[string]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page = core.NewSignal(cx, "compact")
				return View{State: func() State { return State{Page: page.Get()} },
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
