//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestOriginalFloatingPin(t *testing.T) {
	const pin = "id:launcher-pin"
	for _, motion := range []string{"normal", "reduced"} {
		t.Run(motion, func(t *testing.T) {
			var page, waiting *core.Signal[string]
			env := launcherDesktop("list")
			env.ReduceMotion = motion == "reduced"
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page = core.NewSignal(cx, "compact")
				waiting = core.NewSignal(cx, "")
				registered := core.NewSignal(cx, false)
				return View{
					State: func() State {
						return State{Page: page.Get(), Waiting: waiting.Get(), RegisteredOnly: registered.Get(), PreviewPinned: true}
					},
					Act: func(command, _ string) {
						if command == "scope" {
							registered.Set(!registered.Get())
							return
						}
						page.Set(command)
					},
				}.Content(cx)
			}, nsgotest.Environment(env), nsgotest.Size(Size("list")))
			check := func(want string, pinned bool) {
				t.Helper()
				if page.Get() != want || app.Exists(pin) != (want != "compact") {
					t.Fatalf("expected %s, got %s with %v", want, page.Get(), app.Texts())
				}
				if want == "compact" {
					return
				}
				b := app.Find(pin)
				label := "固定展开"
				if pinned {
					label = "取消固定"
				}
				if b.Props.Pressed != pinned || b.Props.Label != label || strings.Contains(b.Props.Hint, "已固定") != pinned {
					t.Fatalf("expected %s, got %s (%s), pressed=%v", label, b.Props.Label, b.Props.Hint, b.Props.Pressed)
				}
			}
			check("compact", false)
			app.Hover(lunarButton)
			app.Advance(hoverOpen)
			app.Advance(menuOpen)
			app.Hover(pin)
			app.Advance(hoverClose)
			check("list", false)
			app.Press(pin)
			app.HoverOut()
			app.Advance(hoverClose + menuClose)
			check("list", true)

			app.Press("id:launcher-settings")
			app.Hover("id:launcher-scope")
			app.Press("id:launcher-scope")
			app.HoverOut()
			waiting.Set("待审批")
			app.Settle()
			app.Advance(hoverClose + menuClose)
			check("settings", true)
			app.Hover(pin)
			app.Press(pin)
			app.Hover("id:launcher-scope")
			app.Press("id:launcher-scope")
			app.Advance(hoverClose + menuClose)
			check("settings", false)
			app.HoverOut()
			app.Advance(hoverClose / 2)
			app.Hover("id:launcher-chevron")
			app.Advance(hoverClose)
			check("settings", false)
			app.HoverOut()
			app.Advance(hoverClose)
			if !env.ReduceMotion && app.Find(pin).Props.Pressed {
				t.Fatal("pin lit up during automatic collapse")
			}
			app.Advance(menuClose)
			check("compact", false)

			app.Press(lunarButton)
			app.Advance(menuOpen)
			check("list", true)
			app.Key("escape")
			if !env.ReduceMotion && !app.Find(pin).Props.Pressed {
				t.Fatal("pin changed before the panel finished folding")
			}
			app.Advance(menuClose)
			check("compact", false)
			app.Hover(lunarButton)
			app.Advance(hoverOpen)
			app.Advance(menuOpen)
			check("list", false)
		})
	}
}

func TestOriginalPinWhileWaitingForResize(t *testing.T) {
	var page *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page = core.NewSignal(cx, "compact")
		return View{
			State: func() State { return State{Page: page.Get()} },
			Act:   func(command, _ string) { page.Set(command) },
		}.Content(cx)
	}, nsgotest.Size(moonFrame, moonFrame))
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	app.Press(lunarButton)
	app.Resize(Size("list"))
	app.HoverOut()
	app.Advance(hoverClose + menuOpen)
	if page.Get() != "list" || !app.Find("id:launcher-pin").Props.Pressed {
		t.Fatal("clicking the moon during resize did not pin the panel")
	}
}

func TestOriginalPinHitTarget(t *testing.T) {
	const pin = "id:launcher-pin"
	var action string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{
			State: func() State { return State{Page: "list", Waiting: "待审批"} },
			Act:   func(command, _ string) { action = command },
		}.WindowContent(cx)
	}, nsgotest.Environment(launcherDesktop("list")), nsgotest.Size(Size("list")))
	button := app.Find(pin)
	box := button.Bounds()
	bell, arrow := app.Find("id:launcher-waiting").Bounds(), app.Find("id:launcher-chevron").Bounds()
	if box.Size != (core.Size{Width: 24, Height: 24}) || bell.Origin.X+bell.Size.Width >= box.Origin.X ||
		box.Origin.X+box.Size.Width >= arrow.Origin.X || button.Style.Background == 0 {
		t.Fatalf("unexpected pinned control %v between %v and %v", box, bell, arrow)
	}
	center := core.Point{X: box.Origin.X + 12, Y: box.Origin.Y + 12}
	finger := app.Touch("id:launcher", center)
	if scale := app.Find(pin).Style.Transform.Scale; scale <= 0 || scale >= 1 {
		t.Fatal("missing press feedback on pin")
	}
	finger.LiftAt(center)
	if action != "" || app.Find(pin).Props.Pressed || app.Find(pin).Style.Background != 0 {
		t.Fatalf("pin press dispatched %q or failed to unpin", action)
	}
	app.PressAt("id:launcher", center)
	app.Drag("id:launcher-toggle", core.Point{X: -30})
	app.Advance(hoverClose + menuClose)
	if action != "" || !app.Find(pin).Props.Pressed {
		t.Fatalf("drag changed pin or dispatched %q", action)
	}
}

func TestOriginalUnpinNavigationDuringLeave(t *testing.T) {
	const pin, settings = "id:launcher-pin", "id:launcher-settings"
	for _, input := range []string{"keyboard", "pointer"} {
		t.Run(input, func(t *testing.T) {
			var page *core.Signal[string]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page = core.NewSignal(cx, "compact")
				return View{
					State: func() State { return State{Page: page.Get()} },
					Act:   func(command, _ string) { page.Set(command) },
				}.Content(cx)
			}, nsgotest.Environment(launcherDesktop("list")), nsgotest.Size(Size("list")))
			app.Press(lunarButton)
			app.Advance(menuOpen)
			app.Hover(pin)
			app.Press(pin)
			app.Focus(settings)
			app.HoverOut()
			app.Advance(hoverClose / 2)
			want := "compact"
			if input == "keyboard" {
				app.Key("Return")
			} else {
				app.Hover(settings)
				app.Press(settings)
				want = "settings"
			}
			if page.Get() != "settings" || app.Find(pin).Props.Pressed {
				t.Fatal("expected navigation to unpinned settings")
			}
			app.Advance(hoverClose / 2)
			app.Advance(menuClose)
			if page.Get() != want {
				t.Fatalf("after the original leave delay got %s, want %s", page.Get(), want)
			}
		})
	}
}
