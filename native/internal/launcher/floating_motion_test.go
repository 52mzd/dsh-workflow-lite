//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	floatingBody = "id:launcher-motion-floating"
	floatingMoon = "id:launcher-motion-moon"
)

func TestOriginalFloatingMotion(t *testing.T) {
	var page, waiting *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page, waiting = core.NewSignal(cx, "compact"), core.NewSignal(cx, "待审批")
		return View{
			State: func() State { return State{Page: page.Get(), Waiting: waiting.Get()} },
			Act:   func(cmd, _ string) { page.Set(cmd) },
		}.Content(cx)
	}, nsgotest.Size(Size("list")), nsgotest.ManualFrames())
	app.Press(lunarButton)
	body := app.Find(floatingBody)
	dial := app.Find(floatingMoon)
	if body.Style.Opacity != 0 || body.Props.PointerEvents != core.PointerEventsBoxOnly ||
		dial.Style.Opacity != 1 || dial.Props.PointerEvents != core.PointerEventsNone || !app.Exists("id:launcher-lunar-waiting") {
		t.Fatal("first frame must keep the moon and badge without intercepting input")
	}
	app.Advance(menuOpen / 3)
	phase := func() (float32, float32) {
		s := app.Find(floatingBody).Style
		return s.Transform.RasterScale(), s.Opacity
	}
	scale, alpha := phase()
	if scale <= 0 || scale >= 1 || alpha <= 0 || alpha >= 1 || alpha+app.Find(floatingMoon).Style.Opacity != 1 {
		t.Fatalf("missing crossfade at scale %v, opacity %v", scale, alpha)
	}
	for _, id := range []string{"toggle", "add", "waiting", "projects", "graph", "compact"} {
		v := app.Find(floatingBody + " >> id:launcher-" + id)
		if !closeEnough(v.WindowFrame().Size.Width, v.Bounds().Size.Width*core.Points(scale)) {
			t.Fatalf("%s did not scale with the rest of the monitor", id)
		}
	}
	waiting.Set("")
	page.Set("graph")
	app.Settle()
	if s, a := phase(); s != scale || a != alpha || app.Exists("id:launcher-lunar-waiting") {
		t.Fatal("refresh or navigation interrupted the transition")
	}
	app.Advance(menuOpen)
	if s, a := phase(); s != 1 || a != 1 || app.Exists(lunarImage) {
		t.Fatal("the open menu did not settle at full size")
	}
	app.Press("id:launcher-chevron")
	app.Advance(menuClose * 2 / 3)
	scale, alpha = phase()
	if scale >= 1 || alpha >= 1 || app.Find(floatingMoon).Style.Opacity != 1-alpha {
		t.Fatal("the menu did not fold back into the moon")
	}
	app.Press("id:launcher-chevron")
	if s, a := phase(); s != scale || a != alpha || page.Get() != "graph" {
		t.Fatal("reversing a close lost the phase or the page")
	}
	app.Advance(menuOpen)
	if s, a := phase(); s != 1 || a != 1 || app.Exists(lunarImage) {
		t.Fatal("an interrupted close hid the panel")
	}
}

func TestOriginalFloatingResize(t *testing.T) {
	for _, dock := range []anchor{
		{Right: true, Y: 36}, {Bottom: true}, {Right: true, Bottom: true},
		{Display: "left", X: 460, Y: 268, Right: true},
	} {
		saved, _ := json.Marshal(dock)
		t.Run(string(saved), func(t *testing.T) {
			env := launcherDesktop("compact")
			moon := dock.frame(env.Displays, core.Size{Width: moonFrame, Height: moonFrame})
			env.WindowFrame = moon
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page := core.NewSignal(cx, "compact")
				return View{State: func() State { return State{Page: page.Get()} },
					Act: func(cmd, _ string) { page.Set(cmd) }}.WindowContent(cx)
			}, nsgotest.Environment(env), nsgotest.Size(moonFrame, moonFrame),
				nsgotest.Storage(map[string]string{positionKey: string(saved)}), nsgotest.ManualFrames())
			app.Press(lunarButton)
			panel := lastFrame(t, app)
			env.WindowFrame = panel
			app.SetEnvironment(env)
			app.Advance(time.Second)
			if !app.Exists(lunarImage) || len(app.QueryMounted(floatingBody)) != 0 {
				t.Fatal("the menu was painted before its content area grew")
			}
			app.Resize(panel.Width, panel.Height)
			at := core.Point{X: moon.X + moonFrame/2 - panel.X, Y: moon.Y + moonFrame/2 - panel.Y}
			checkMoon := func(want core.Point) {
				t.Helper()
				f := app.Find(lunarImage).WindowFrame()
				if !closeEnough(f.Origin.X+f.Size.Width/2, want.X) || !closeEnough(f.Origin.Y+f.Size.Height/2, want.Y) {
					t.Fatalf("dial jumped to %+v, want centre %+v", f, want)
				}
			}
			checkMoon(at)
			app.Advance(menuOpen / 3)
			s := app.Find(floatingBody).Style
			if s.Opacity <= 0 || s.Opacity >= 1 || s.Origin.X+panel.Width/2 != at.X || s.Origin.Y+panel.Height/2 != at.Y {
				t.Fatalf("menu did not open at %+v after delayed resize: %+v", at, s.Origin)
			}
			checkMoon(at)
			app.Advance(menuOpen)
			app.Key("escape")
			app.Advance(menuClose)
			checkMoon(at)
			if lastFrame(t, app) != moon || app.Exists(floatingBody) {
				t.Fatal("menu did not return to the original frame")
			}
			app.Resize(moon.Width, moon.Height)
			checkMoon(core.Point{X: moonFrame / 2, Y: moonFrame / 2})
		})
	}
}

func TestOriginalFloatingMoonPressDuringHandoff(t *testing.T) {
	env := launcherDesktop("compact")
	moon := initialAnchor().frame(env.Displays, core.Size{Width: moonFrame, Height: moonFrame})
	env.WindowFrame = moon
	var page *core.Signal[string]
	var action string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page = core.NewSignal(cx, "compact")
		return View{State: func() State { return State{Page: page.Get()} },
			Act: func(cmd, _ string) {
				action = cmd
				if cmd == "list" || cmd == "compact" {
					page.Set(cmd)
				}
			}}.WindowContent(cx)
	}, nsgotest.Environment(env), nsgotest.Size(moonFrame, moonFrame), nsgotest.ManualFrames())
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	panel := lastFrame(t, app)
	env.WindowFrame = panel
	app.SetEnvironment(env)
	app.Resize(panel.Width, panel.Height)
	app.Advance(menuOpen / 15)
	at := core.Point{X: moon.X + moonFrame/2 - panel.X, Y: moon.Y + moonFrame/2 - panel.Y}
	action = ""
	app.PressAt("id:launcher", at)
	if action != "" || !app.Find("id:launcher-pin").Props.Pressed {
		t.Fatalf("moon click dispatched %q, pinned=%v", action, app.Find("id:launcher-pin").Props.Pressed)
	}
	if app.Find(floatingBody).Props.PointerEvents != core.PointerEventsBoxOnly {
		t.Fatal("faint controls still accept clicks behind the dominant moon")
	}
	app.HoverOut()
	app.Advance(hoverClose + menuOpen)
	if page.Get() != "list" {
		t.Fatal("moon press failed to keep the menu open")
	}
	app.PressAt("id:launcher", at)
	if action != "add" {
		t.Fatal("the settled add button was blocked")
	}
	app.Press("id:launcher-chevron")
	app.Advance(menuClose * 4 / 5)
	before := app.Find(floatingBody).Style.Opacity
	app.PressAt("id:launcher", at)
	if action != "list" || before >= .5 || app.Find(floatingBody).Style.Opacity != before || !app.Find("id:launcher-pin").Props.Pressed {
		t.Fatalf("moon press did not reverse the fold at opacity %v: %q", before, action)
	}
	app.Advance(menuOpen)
	if page.Get() != "list" || app.Exists(lunarImage) {
		t.Fatal("the interrupted fold resumed")
	}
}
