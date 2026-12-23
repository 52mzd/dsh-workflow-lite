//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// Match Workflow Lite's FlowStreaks on the native, transparent surface.
// Only observed connections animate. Hovering previews the adjacent paths
// without disturbing the selected visit, its leader, or the scene camera.
func (o observatory) flowStreaks(p Project, index map[string]int, cursor flowCursor, width float32) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		env, win := cx.Env(), desktop.CurrentWindow(cx)
		if p.Paused || p.Status == "offline" || env.ReduceMotion() || env.Minimized() ||
			env.Lifecycle() == core.LifecycleBackground || win != nil && !win.Visible() {
			return nil
		}
		key := o.menuFocus.Get().key
		if key == "" {
			key = o.rimFocus.Get()
		}
		layer := instrumentLayer()
		for i, e := range p.Edges {
			from, a := index[e.From]
			to, b := index[e.To]
			if !a || !b || !e.Taken {
				continue
			}
			active := e.From == cursor.from && e.To == cursor.to
			if key != "" {
				active = e.From == key || e.To == key
			}
			if active {
				path := flowPath(width, from, to)
				layer.Children = append(layer.Children, streak(cx, "launcher-streak-"+strconv.Itoa(i), path, o.projectInk(p)))
			}
		}
		return layer
	})
}

// Animate the dash offset in the compositor. The geometry and 7pt corner
// radius are shared with arrowLine, including on reverse edges.
func streak(cx *core.Scope, id string, path []point, ink core.Color) core.Canvas {
	length := -6.0 - float64(len(path)-2)*7*(2-math.Pi/2)
	for i, pt := range path[1:] {
		length += math.Hypot(float64(pt.x-path[i].x), float64(pt.y-path[i].y))
	}
	count := max(1, min(2, math.Round(length/200)))
	spacing := float32(length / count)
	seconds := max(1.3, min(5, length/110))
	phase := core.NewAnimatedValue(cx, 0)
	cx.StartAnimation(core.Loop(core.Timing(phase, -length, core.TimingConfig{
		Duration: time.Duration(seconds * float64(time.Second)), Easing: core.BezierEasing(core.Linear),
	}), 0), nil)
	return core.Canvas{Class: "absolute inset-0", TestID: id, Style: core.Style{PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, _ core.Size) {
		d.SetLineCap(core.CapRound)
		for _, band := range []struct {
			width float32
			tone  core.Color
		}{{6, ink.Faded(.24)}, {2.5, ink}, {1.2, core.RGB(0xffffff)}} {
			d.SetLineWidth(band.width).SetStrokeColor(band.tone).SetLineDash(20, spacing-20).SetLineDashOffset(0).Bind(core.ArgW, phase)
			arrowLine(d, path)
		}
	}}
}
