//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestOriginalMoonHover(t *testing.T) {
	for _, tc := range []struct {
		name    string
		skin    Skin
		reduced bool
	}{
		{"normal", SkinOriginal, false},
		{"reduced", SkinOriginal, true},
		{"desktop fallback", SkinDesktop, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var page *core.Signal[string]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				page = core.NewSignal(cx, "compact")
				return View{
					State: func() State { return State{Page: page.Get(), Skin: tc.skin, PreviewPinned: true} },
					Act:   func(cmd, arg string) { page.Set(cmd) },
				}.Content(cx)
			}, nsgotest.Size(Size("list")), nsgotest.Environment(core.Environment{ReduceMotion: tc.reduced}))
			check := func(want string) {
				t.Helper()
				if page.Get() != want || app.Exists(lunarImage) != (want == "compact") ||
					app.Exists("id:launcher-chevron") != (want == "list") || app.Exists("id:launcher-add") != (want == "list") {
					t.Fatalf("expected %s, got %s with %v", want, page.Get(), app.Texts())
				}
			}
			check("compact")
			// Transparent space around a folded moon must not start a hover
			// while the native window is still at its expanded size.
			app.HoverAt("id:launcher", core.Point{X: 200, Y: 83})
			app.Advance(hoverOpen + menuOpen)
			check("compact")
			app.Hover(lunarButton)
			app.Advance(hoverOpen / 2)
			app.HoverOut()
			app.Advance(hoverOpen)
			check("compact")

			app.Hover(lunarButton)
			// Finish the hover timer before advancing the animation clock.
			// A single advance can deliver the timer on the next display frame.
			app.Advance(hoverOpen)
			app.Advance(menuOpen)
			check("list")
			app.Hover("id:launcher-toggle")
			app.Advance(hoverClose)
			check("list")
			app.HoverAt("id:launcher", core.Point{X: 200, Y: 83})
			app.Advance(hoverClose / 2)
			app.Hover("id:launcher-settings")
			app.Advance(hoverClose)
			check("list")
			app.HoverOut()
			app.Advance(hoverClose)
			app.Advance(menuClose)
			check("compact")

			// Leaving immediately after expansion may never send the removed
			// dial a MouseLeave. A preview with no new hover must still fold.
			app.Hover(lunarButton)
			app.Advance(hoverOpen)
			app.HoverOut()
			app.Advance(hoverClose)
			app.Advance(menuClose)
			check("compact")

			app.Press(lunarButton)
			app.Hover("id:launcher-add")
			app.HoverOut()
			app.Advance(hoverClose + menuOpen)
			check("list")
			app.Key("escape")
			app.Advance(menuClose)
			check("compact")

			app.Hover(lunarButton)
			app.Advance(hoverOpen + menuOpen)
			app.Press("id:launcher-chevron")
			app.Advance(menuClose + hoverOpen)
			check("compact")
		})
	}
}

func TestFoldedMoonDistinguishesResizeFromMovement(t *testing.T) {
	var enters int
	m := hoverMenu{overSurface: true, enter: func(bool) { enters++ }}
	var dial core.View
	m.bindMoon(&dial)
	// AppKit sends only an enter when the window moves under the pointer.
	dial.OnMouseEnter(core.MouseEvent{})
	if enters != 0 {
		t.Fatal("a native resize reopened the dial without mouse movement")
	}
	dial.OnMouseMove(core.MouseEvent{})
	dial.OnMouseMove(core.MouseEvent{})
	if enters != 1 {
		t.Fatalf("one real hover started %d timers", enters)
	}
}

func TestOriginalMoonEscapeUnderPointer(t *testing.T) {
	var page *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page = core.NewSignal(cx, "compact")
		return View{
			State: func() State { return State{Page: page.Get()} },
			Act:   func(cmd, _ string) { page.Set(cmd) },
		}.Content(cx)
	}, nsgotest.Size(Size("list")))
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	app.Hover("id:launcher-add")
	app.Advance(menuOpen)
	app.Key("escape")
	app.HoverOut() // The closing panel stops receiving input before it unmounts.
	app.Advance(menuClose)
	// Hover also sends a move. The enter-only case is covered separately
	// above and in the macOS TestOriginalMoonNativeHover.
	app.Advance(hoverOpen + menuOpen)
	if page.Get() != "compact" || !app.Exists(lunarImage) {
		t.Fatal("the moon reopened automatically after Escape")
	}
	app.HoverOut()
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	if page.Get() != "list" {
		t.Fatal("leaving and re-entering the moon did not reopen the list")
	}
	// The chevron is outside the restored dial. Moving onto it immediately
	// after closing must open the list on the first real hover.
	app.Hover("id:launcher-chevron")
	app.Advance(menuOpen)
	app.Press("id:launcher-chevron")
	app.Advance(menuClose)
	app.Advance(hoverOpen / 2)
	app.Hover(lunarButton)
	app.Advance(hoverOpen)
	if page.Get() != "list" {
		t.Fatal("a quick hover was lost after closing from the arrow")
	}
}

func TestRingAdjacentVisitRechecksTrail(t *testing.T) {
	p := folioProject()
	current := p
	var action string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h := hud{View: View{
			State: func() State {
				return State{Projects: []Project{current}, Dialogue: Dialogue{StepID: "2.2", Round: 1, Total: 2, At: 2000}}
			},
			Act: func(cmd, target string) { action = cmd + " " + target },
		}}
		return h.visitNavigation(p, dialoguePosition(p, h.State().Dialogue))
	}, nsgotest.Size(360, 320))
	// A recovered record shifts the target after render but before the click.
	current.Recent = append([]Step{p.Recent[0]}, p.Recent...)
	current.RecentAt = append([]int64{900}, p.RecentAt...)
	app.Press("id:launcher-adjacent-1")
	if action != "visit 3" {
		t.Errorf("after insertion got %q, want visit 3", action)
	}
	action = ""
	current.Generation = "replaced"
	app.Press("id:launcher-adjacent-1")
	if action != "" {
		t.Errorf("opened %q after task replacement", action)
	}
}
