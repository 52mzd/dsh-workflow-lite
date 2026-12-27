//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// As in the prototype's flow layer, a picker keeps its arrival lit. Hovering
// a different card temporarily previews only its observed adjacent paths.
func (o observatory) flowStreaks(m flowMap, cursor flowCursor, motion *flowMotion) core.Node {
	if motion.still {
		return nil
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		env, win := cx.Env(), desktop.CurrentWindow(cx)
		if env.ReduceMotion() || env.Minimized() || env.Lifecycle() == core.LifecycleBackground || win != nil && !win.Visible() {
			return nil
		}
		hover := o.menuFocus.Get()
		key := hover.key
		if key == "" {
			key = o.rimFocus.Get()
		} else if hover.rank >= 0 {
			key = ""
		}
		layer := instrumentLayer()
		for i, e := range m.links {
			if !e.taken || e.OrderOnly {
				continue
			}
			current := e.selected(cursor)
			active := current
			if key != "" && key != cursor.to {
				active = e.From == key || e.To == key
			}
			if active {
				layer.Children = append(layer.Children, o.flowStreak(cx, i, e, m, motion, current))
			}
		}
		return layer
	})
}

// The host samples Workflow Lite's actual path at equal distances. Animate
// native transforms, not a new path or a new set of views on every frame.
type streakTransform struct{ x, y, angle, scale, opacity core.AnimatedNode }

func followPath(progress core.AnimatedNode, wire DiagramWire) streakTransform {
	n := len(wire.Samples)
	var values [5][]float64
	for i := range values {
		values[i] = make([]float64, n)
	}
	input := make([]float64, n)
	for i, s := range wire.Samples {
		t := float64(i) / float64(n-1)
		room := math.Min(t, 1-t) * wire.Length
		input[i] = t
		values[0][i], values[1][i], values[2][i] = s[0], s[1], s[2]
		values[3][i] = min(1, room/10)
		values[4][i] = min(1, room/min(22, wire.Length/3))
	}
	field := func(i int) core.AnimatedNode {
		return core.Interpolate(progress, core.Interpolation{Input: input, Output: values[i]})
	}
	return streakTransform{field(0), field(1), field(2), field(3), field(4)}
}

func (o observatory) flowStreak(cx *core.Scope, i int, e flowLink, m flowMap, motion *flowMotion, current bool) core.Canvas {
	count := max(1, min(2, int(math.Round(e.Length/200))))
	duration := time.Duration(max(1.3, min(5, e.Length/110)) * float64(time.Second))
	phase := core.NewAnimatedValue(cx, 0)
	cx.StartAnimation(core.Loop(core.Timing(phase, 1, core.TimingConfig{Duration: duration, Easing: core.BezierEasing(core.Linear)}), 0), nil)
	ink, _ := o.wireInk(e)
	gradient := core.CanvasLinear(-10, 0, 10, 0,
		core.GradientStop{Color: ink.Faded(0)},
		core.GradientStop{Offset: .57, Color: ink},
		core.GradientStop{Offset: .88, Color: ui.Mix(ink, core.RGB(0xffffff), .3)},
		core.GradientStop{Offset: 1, Color: ink})
	halo, reveal := motion.streak(i, current)
	var streaks []streakTransform
	var fallback core.AnimatedNode
	if len(e.Samples) > 1 {
		for j := range count {
			var progress core.AnimatedNode = phase
			if j > 0 {
				progress = core.Mod(core.Add(phase, core.Constant(.5)), core.Constant(1))
			}
			s := followPath(progress, e.DiagramWire)
			s.opacity = core.Mul(s.opacity, reveal)
			streaks = append(streaks, s)
		}
	} else {
		// Previous host versions have no oriented samples.
		fallback = core.Mul(phase, core.Constant(-e.Length))
	}
	return core.Canvas{Class: "absolute inset-0", TestID: "launcher-streak-" + strconv.Itoa(i), Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, _ core.Size) {
			d.Save().Scale(m.sx, m.sy).SetLineCap(core.CapRound)
			d.SetAlpha(0).Bind(core.ArgA, halo).SetLineWidth(10).SetStrokeColor(ink.Faded(.16)).StrokePath(e.path)
			for _, s := range streaks {
				d.Save().Translate(0, 0).Bind(core.ArgX, s.x).Bind(core.ArgY, s.y).
					Rotate(0).Bind(core.ArgA, s.angle).Scale(1, 1).Bind(core.ArgX, s.scale).
					SetAlpha(0).Bind(core.ArgA, s.opacity).SetFillGradient(gradient).
					BeginPath().RoundRect(-10, -2, 20, 4, 2).Fill().Restore()
			}
			if fallback != nil {
				d.SetAlpha(0).Bind(core.ArgA, reveal).SetLineWidth(3).SetStrokeColor(ink).SetLineDash(20, max(1, float32(e.Length)/float32(count)-20)).
					SetLineDashOffset(0).Bind(core.ArgW, fallback).StrokePath(e.path)
			}
			d.Restore()
		}}
}
