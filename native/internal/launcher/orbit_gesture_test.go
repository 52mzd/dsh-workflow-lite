//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const orbitField = "id:launcher-stellar-field"

func orbitPreviewApp(t *testing.T, web bool) (*nsgotest.App, func() string) {
	t.Helper()
	env := launcherDesktop("compact")
	env.WindowFrame = desktop.WindowFrame{Y: 30, Width: 1280, Height: 770, Move: true}
	env.ReduceMotion = true
	var page *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		desktop.SetWindowTransparent(cx, true)
		page = core.NewSignal(cx, preview)
		v := View{
			State: func() State { return State{Page: page.Get(), CanDesktop: true, Skin: SkinDesktop} },
			Act:   func(cmd, _ string) { page.Set(cmd) },
		}
		if web {
			v.Orbit = func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>orbit</p>", "")} }
		}
		return v.WindowContent(cx)
	}, nsgotest.Environment(env), nsgotest.Size(1280, 770), nsgotest.ManualFrames())
	if web {
		app.PostMessage(lunarSurface, `{"type":"ready"}`)
		app.PostMessage(lunarSurface, firstProjection(1))
	}
	return app, page.GetUntracked
}

func TestOrbitPreviewGripAndAnchor(t *testing.T) {
	for _, web := range []bool{true, false} {
		t.Run(map[bool]string{true: "surface", false: "native"}[web], func(t *testing.T) {
			app, page := orbitPreviewApp(t, web)
			const desktopView = "id:launcher-desktop"
			before := len(app.Window)
			center := previewFrame(core.Size{Width: 1280, Height: 770}, orbitFrame{1228, 68, 60})
			// Grab off-centre and cross the current project column.
			finger := app.Touch(desktopView, core.Point{X: center.x + 17, Y: center.y - 7})
			finger.Move(core.Point{X: 559, Y: 369})
			if app.Exists("id:launcher-pin") {
				t.Fatal("project controls stayed in front of drag")
			}
			finger.Lift()
			if page() != preview || len(app.Window) != before {
				t.Fatalf("moving the dial moved the desktop or navigated away: %v %v", page(), app.Window[before:])
			}
			if app.Find("id:launcher-pin").Bounds().Origin.X < 542 {
				t.Fatal("project column did not switch to the roomier side")
			}
			if web {
				for _, cmd := range app.Find(lunarSurface).WebCommands {
					var input orbitInput
					if json.Unmarshal([]byte(cmd.Value), &input) == nil && slices.Contains([]string{"down", "move", "up", "click"}, input.Type) {
						t.Fatalf("grip leaked to camera: %s", input.Type)
					}
				}
			}
			// A drag which started on the rim stays a rotation over centre.
			app.DragAt(desktopView, core.Point{X: 657, Y: 376}, core.Point{X: -115})
			if web {
				commands := app.Find(lunarSurface).WebCommands
				var rotation []string
				for _, cmd := range commands {
					var input orbitInput
					if json.Unmarshal([]byte(cmd.Value), &input) == nil && slices.Contains([]string{"down", "move", "up", "click"}, input.Type) {
						rotation = append(rotation, input.Type)
					}
				}
				if len(rotation) < 3 || rotation[0] != "down" || !slices.Contains(rotation, "move") || rotation[len(rotation)-1] != "up" {
					t.Fatalf("missing rotation: %v", rotation)
				}
			}
			app.DoublePress(orbitField)
			if page() != "list" {
				t.Fatalf("double click failed to expand: %s", page())
			}
			app.DoublePress(orbitField)
			app.Advance(time.Second)
			if page() != preview {
				t.Fatalf("double click failed to return: %s", page())
			}
			app.Key("escape")
			if got := lastFrame(t, app); got.X != 510 || got.Y != 374 || got.Width != moonFrame {
				t.Fatalf("lost new moon anchor: %+v", got)
			}
		})
	}
}

func TestOrbitPreviewSnapAndContinuousZoom(t *testing.T) {
	app, page := orbitPreviewApp(t, true)
	app.Press(orbitField)
	app.Advance(time.Second)
	if page() != preview {
		t.Fatal("single press expanded preview")
	}
	app.Drag(orbitField, core.Point{X: -929, Y: 19})
	wheel := func(y core.Points) { app.Wheel(orbitField, core.Point{Y: y}, core.Modifiers{}) }
	wheel(3000)
	app.Advance(500 * time.Millisecond)
	wheel(3000)
	if page() != preview {
		t.Fatal("independent ticks expanded preview")
	}
	wheel(90)
	if page() != "list" {
		t.Fatal("continued zoom failed to expand preview")
	}
	app.Pinch(orbitField, 1, .5, .4)
	if page() != "compact" {
		t.Fatalf("continued pinch failed to fold: %s", page())
	}
	if got := lastFrame(t, app); got.X != 0 || got.Y != 30 || got.Width != moonFrame {
		t.Fatalf("preview snapped to the wrong moon corner: %+v", got)
	}
}

func TestOrbitZoomLimits(t *testing.T) {
	var z orbitZoom
	now := time.Unix(0, 0)
	feed := func(delta float64, canExpand bool) string {
		now = now.Add(time.Millisecond)
		return z.feed(now, delta, canExpand)
	}
	for _, d := range []float64{math.Log(1.65) / .0013, 90, 89, math.NaN(), .5} {
		if page := feed(d, true); page != "" {
			t.Fatalf("premature collapse at %v: %s", d, page)
		}
	}
	if feed(.5, true) != "compact" {
		t.Fatal("did not fold after 180 excess points")
	}
	z = orbitZoom{}
	for _, d := range []float64{-3000, -3000, -3000} {
		if feed(d, false) != "" {
			t.Fatal("expanded while already on desktop")
		}
	}
	if feed(-90, true) != "" || feed(20, true) != "" || feed(-110, true) != "" || feed(-90, true) != "list" {
		t.Fatal("wrong expansion threshold after direction reversal")
	}
}

func TestOrbitHoverBoundariesAndCancelGrip(t *testing.T) {
	app, page := orbitPreviewApp(t, true)
	const root = "id:launcher-desktop"
	latest := func() orbitInput {
		t.Helper()
		commands := app.Find(lunarSurface).WebCommands
		var got orbitInput
		if len(commands) == 0 || json.Unmarshal([]byte(commands[len(commands)-1].Value), &got) != nil {
			t.Fatal("missing input")
		}
		return got
	}
	// The WebView is transformed from the larger replay-sized square.
	// Its local position should still resolve to the projected coordinates.
	center := core.Point{X: 1114, Y: 224}
	app.HoverAt(root, core.Point{X: center.X + 82, Y: center.Y})
	if got := latest(); got.Type != "hover" || got.Rev != 1 || !closeEnough(got.X*328, 246) || !closeEnough(got.Y*328, 164) {
		t.Fatalf("incorrect normalized hover: %+v", got)
	}
	app.HoverAt(root, core.Point{X: center.X + 150, Y: center.Y + 150})
	if got := latest(); got.Type != "leave" {
		t.Fatalf("transparent corner retained hover: %+v", got)
	}
	app.HoverAt(root, center)
	finger := app.Touch(root, center)
	finger.Move(core.Point{X: 480, Y: 380})
	if got := latest(); got.Type != "leave" {
		t.Fatalf("grip retained hover: %+v", got)
	}
	app.Key("escape")
	finger.Lift()
	app.Advance(time.Second)
	if page() != preview || !app.Exists("id:launcher-pin") {
		t.Fatal("cancel folded the preview")
	}
	app.Key("escape")
	if got := lastFrame(t, app); got.X != 1196 || got.Y != 222 {
		t.Fatalf("cancel saved a partial drag: %+v", got)
	}
}

func TestOrbitDoubleTapCancelsPendingPick(t *testing.T) {
	var page *core.Signal[string]
	var events []string
	p := reviewProject()
	p.Generation = "v1"
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page = core.NewSignal(cx, "list")
		return View{
			State: func() State {
				return State{Page: page.Get(), CanDesktop: true, Skin: SkinDesktop, Projects: []Project{p}}
			},
			Act:   func(cmd, _ string) { events = append(events, cmd); page.Set(cmd) },
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>ring</p>", "")} },
		}.Content(cx)
	}, nsgotest.Size(1280, 770), nsgotest.ManualFrames())
	app.PostMessage(lunarSurface, `{"type":"ready"}`)
	app.Press(orbitField)
	app.PostMessage(lunarSurface, `{"type":"pick","rev":1,"index":1}`)
	app.Advance(250 * time.Millisecond)
	app.Press(orbitField)
	app.Advance(time.Second)
	if !slices.Equal(events, []string{preview}) {
		t.Fatalf("double tap also navigated: %v", events)
	}
	app.Hover("id:launcher-pin")
	app.HoverOut()
	app.Advance(hoverClose + lunarClose)
	if page.GetUntracked() != "compact" {
		t.Fatal("double tap pinned a temporary preview")
	}
}

func TestOrbitNativeReturnHover(t *testing.T) {
	for _, tc := range []struct {
		name, enter string
		pinned      bool
	}{
		{"leave directly", "", false},
		{"enter ring", orbitField, false},
		{"enter panel", "id:launcher-pin", false},
		{"pinned", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var page *core.Signal[string]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page = core.NewSignal(cx, "list")
				return View{
					State: func() State {
						return State{Page: page.Get(), CanDesktop: true, Skin: SkinDesktop, PreviewPinned: tc.pinned}
					},
					Act:   func(cmd, _ string) { page.Set(cmd) },
					Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>ring</p>", "")} },
				}.Content(cx)
			}, nsgotest.Size(1280, 770), nsgotest.ManualFrames())
			app.PostMessage(lunarSurface, `{"type":"error"}`)
			app.Hover(orbitField)
			app.DoublePress(orbitField)
			app.Advance(orbitDoubleDelay)
			if page.GetUntracked() != preview {
				t.Fatal("missing preview after double click")
			}
			app.HoverOut()
			if tc.enter != "" {
				app.Hover(tc.enter)
			}
			app.Advance(hoverClose)
			want := "compact"
			if tc.pinned || tc.enter != "" {
				want = preview
			}
			if got := page.GetUntracked(); got != want {
				t.Fatalf("after leaving the native replay got %s, want %s", got, want)
			}
		})
	}
}
