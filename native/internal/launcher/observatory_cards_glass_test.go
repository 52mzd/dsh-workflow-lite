//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestGlassCardReviewSelection(t *testing.T) {
	for _, mode := range []string{"dark", "light high contrast"} {
		t.Run(mode, func(t *testing.T) {
			p := folioProject()
			var action string
			var o observatory
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				o.State = func() State { return State{Projects: []Project{p}} }
				o.Act = func(command, target string) { action = command + " " + target }
				if mode == "light high contrast" {
					o.contrast = true
					o.sheet, o.ink, o.muted = core.RGB(0xffffff), core.RGB(0), core.RGB(0)
				}
				o = o.panelInk(cx)
				return o.stepCard(p, flowCard{Step: p.Steps[1], w: 130, h: 31}, selectedFlow(p, Dialogue{}))
			}, nsgotest.Size(130, 31))
			title := app.Find("id:launcher-flow-title-2.2")
			number, name := app.SpanStyle("text:2.2"), app.SpanStyle("text:审查")
			if title.Text != "2.2 审查" || title.Frame.Size.Width < 40 || number.Font.Size >= name.Font.Size {
				t.Fatalf("step number and title lost their space or hierarchy: %q %v", title.Text, title.Frame)
			}
			const id = "id:launcher-flow-step-2.2"
			if app.Find(id).WindowFrame() != app.Find("id:launcher-flow-card-2.2").WindowFrame() {
				t.Fatal("title and trailing status must share one target")
			}
			app.Press(id)
			if action != "visit 3" {
				t.Fatalf("step opened %q instead of the latest review", action)
			}
		})
	}
}

func TestFlowClearCardKeepsDesktopText(t *testing.T) {
	p := folioProject()
	o := observatory{hud: hud{dark: true, skin: SkinDesktop}}
	o.arcAppearance()
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return o.stepCard(p, flowCard{Step: p.Steps[1], w: 170, h: 31}, selectedFlow(p, Dialogue{}))
	}, nsgotest.Size(170, 31))
	title := app.Find("id:launcher-flow-title-2.2")
	state := app.Find("id:launcher-flow-step-2.2 >> 执行中")
	if title.TextShadow.Radius == 0 || title.TextStyle.Color != o.tint || state.TextShadow.Radius == 0 {
		t.Fatal("clear card lost its desktop outline or selected ink")
	}
}

func TestGlassCardStatusFits(t *testing.T) {
	p := folioProject()
	p.Paused, p.RecentAt = true, nil
	for _, width := range []core.Points{130, 170, 253} {
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			o := observatory{}.panelInk(cx)
			return o.stepCard(p, flowCard{Step: p.Steps[1], w: width, h: 31}, selectedFlow(p, Dialogue{}))
		}, nsgotest.Size(width, 31))
		title := app.Find("id:launcher-flow-title-2.2").WindowFrame()
		state := app.Find("id:launcher-flow-state-2.2")
		frame := state.WindowFrame()
		if state.Text != "已暂停" || title.Size.Width < 40 || title.Origin.X+title.Size.Width > frame.Origin.X || frame.Origin.X+frame.Size.Width > width-5 {
			t.Errorf("width %g: paused step or state clipped: %v %q %v", width, title, state.Text, frame)
		}
	}
}

func TestCardHoverMatchesRoundRectThroughTrailingStatus(t *testing.T) {
	for _, variant := range []string{"clear", "glass", "selected"} {
		t.Run(variant, func(t *testing.T) {
			p := folioProject()
			var action string
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				o := observatory{hud: hud{dark: true, skin: SkinDesktop}}
				o.State = func() State { return State{Projects: []Project{p}} }
				o.Act = func(command, target string) { action = command + " " + target }
				o.arcAppearance()
				o.orbitFocus = newOrbitFocus(cx, o.State)
				if variant != "clear" {
					o = o.panelInk(cx)
				}
				d := Dialogue{}
				if variant == "selected" {
					d = Dialogue{StepID: "2.2", At: p.RecentAt[1]}
				}
				return o.stepCard(p, flowCard{Step: p.Steps[1], w: 253, h: 46}, selectedFlow(p, d))
			}, nsgotest.Size(253, 46))
			const id = "id:launcher-flow-step-2.2"
			fill := func() core.Color {
				t.Helper()
				var color core.Color
				var rects int
				for _, op := range app.Find("id:launcher-flow-surface-2.2").Ops {
					if op.Kind == core.DrawFillColor && rects == 0 {
						color = op.Color
					}
					if op.Kind != core.DrawRoundRect {
						continue
					}
					if op.X != 4.5 || op.Y != .5 || op.W != 252 || op.H != 45 || op.R != 8 {
						t.Fatalf("hover and border must use the full card path: %+v", op)
					}
					rects++
					if rects == 2 {
						return color
					}
				}
				t.Fatal("full surface was not drawn")
				return 0
			}
			base := fill()
			app.HoverAt(id, core.Point{X: 25, Y: 23})
			hovered := fill()
			if hovered == base || app.Find(id).Style.Background != 0 {
				t.Fatal("hover did not paint exactly one surface")
			}
			if variant == "clear" && hovered&0xff <= base&0xff {
				t.Fatal("hover made the live transparent card fainter")
			}
			at := core.Point{X: 243, Y: 23}
			app.HoverAt(id, at)
			if fill() != hovered {
				t.Fatal("highlight changed over the trailing status")
			}
			app.HoverOut()
			if fill() != base {
				t.Fatal("hover stayed active")
			}
			app.PressAt(id, at)
			want := "visit 3"
			if variant == "selected" {
				want = "visit 1"
			}
			if action != want {
				t.Fatalf("status opened %q, want %q", action, want)
			}
		})
	}
}
