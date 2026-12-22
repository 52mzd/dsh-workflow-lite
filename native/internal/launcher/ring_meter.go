//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// The compact emblem has no numeric meaning. Only a project meter shows
// completion, independently of how many visits a review loop generated.
func (h hud) stellarMark(size core.Points) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		win, env := desktop.CurrentWindow(cx), cx.Env()
		var phase core.AnimatedNode
		if !env.ReduceMotion() && !env.Minimized() && env.Lifecycle() != core.LifecycleBackground &&
			(win == nil || win.Visible()) && len(h.State().Projects) > 0 {
			spin := core.NewAnimatedValue(cx, 0)
			cx.StartAnimation(core.Loop(core.Timing(spin, 2*math.Pi, core.TimingConfig{Duration: 18 * time.Second, Easing: core.BezierEasing(core.Linear)}), 0), nil)
			phase = spin
		}
		return core.Canvas{TestID: "launcher-stellar-mark", Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, s core.Size) {
			a := newDial(d, s)
			a.stroke(.98, 0, 360, .65, h.tint.Faded(.55))
			a.scale(60, .87, .93, .65, h.tint.Faded(.62))
			a.Save().Translate(a.x, a.y)
			if phase != nil {
				d.Rotate(0).Bind(core.ArgA, phase)
			}
			d.Translate(-a.x, -a.y)
			for j, color := range []core.Color{h.tint, core.RGB(0x68afff), core.RGB(0xff92c9), core.RGB(0xffc277), h.live} {
				angle := float32(j) * 72
				a.stroke(.81, angle+5, angle+55, 1.45, h.tint)
				x, y := a.pos(.46, angle)
				r := a.r * .45
				d.SetFillGradient(core.CanvasRadial(x, y, 0, x, y, r, core.GradientStop{Color: color.Faded(.84)}, core.GradientStop{Offset: 1, Color: color.Faded(0)})).
					BeginPath().Ellipse(x, y, r, r).Fill()
				a.dot(.58, angle+4, .85, h.ink)
			}
			a.Restore()
			d.Save().Translate(a.x, a.y).Rotate(-.57).SetStrokeColor(h.tint).SetLineWidth(.8).BeginPath().Ellipse(0, 0, a.r*.8, a.r*.24).Stroke()
			d.SetFillColor(h.ink).BeginPath().Ellipse(a.r*.8, 0, 1.35, 1.35).Fill().Restore()
			d.Save().SetShadow(h.tint, 0, 0, 5).SetFillColor(h.ink).BeginPath().MoveTo(a.pos(.55, 0))
			for i := float32(0); i < 360; i += 90 {
				d.QuadTo(a.x, a.y, a.x+.55*a.r*float32(math.Cos(float64(i)*math.Pi/180)), a.y+.55*a.r*float32(math.Sin(float64(i)*math.Pi/180)))
			}
			d.ClosePath().Fill().Restore()
		}}
	})
}

func (h hud) stellarGauge(a dial, c progressCount) {
	a.stroke(.96, 0, 360, .8, h.tint.Faded(.44))
	a.scale(90, .84, .91, .85, h.tint.Faded(.74))
	a.stroke(.78, 0, 360, 2, h.tint.Faded(.14))
	if c.total > 0 {
		angle := 360 * float32(c.done) / float32(c.total)
		if angle > 0 {
			a.Save().SetShadow(h.tint.Faded(.7), 0, 0, 4)
			a.stroke(.78, 0, angle, 2.65, h.tint)
			a.dot(.78, angle, 2, h.ink)
			a.Restore()
		}
	}
	a.Save().Translate(a.x, a.y).Rotate(-.47)
	r := a.r
	a.SetLineWidth(.85).SetStrokeColor(h.tint.Faded(.75)).BeginPath().MoveTo(-.88*r, -.19*r).
		CubicTo(-1.19*r, .06*r, -1.14*r, .17*r, -.67*r, .21*r).
		MoveTo(.67*r, .21*r).CubicTo(1.14*r, .17*r, 1.19*r, .06*r, .88*r, -.19*r).Stroke()
	a.SetFillColor(h.ink).BeginPath().Ellipse(.94*r, .08*r, 1.65, 1.65).Fill().Restore()
}
