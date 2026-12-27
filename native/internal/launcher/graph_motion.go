//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"reflect"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// A notice, a file timestamp or another project's refresh must not replay the
// last visit. Only rebuild a preview for facts the preview actually uses.
func workflowView(read func() Project, render func(Project) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		project := core.NewMemoFunc(cx, read, func(a, b Project) bool {
			return a.Root == b.Root && a.Ref == b.Ref && a.Generation == b.Generation &&
				a.Host == b.Host && a.SpecRune == b.SpecRune && a.Managed == b.Managed && a.JobID == b.JobID &&
				a.Status == b.Status && a.Paused == b.Paused && a.Temporary == b.Temporary && a.Current == b.Current && a.Task == b.Task && a.Issue == b.Issue &&
				slices.Equal(a.Steps, b.Steps) && slices.Equal(a.Recent, b.Recent) &&
				slices.Equal(a.RecentAt, b.RecentAt) && slices.Equal(a.RecentMeta, b.RecentMeta) &&
				slices.Equal(a.Edges, b.Edges) && reflect.DeepEqual(a.Diagram, b.Diagram)
		})
		return core.Dynamic(func(*core.Scope) core.Node { return render(project.Get()) })
	})
}

func liveStep(p Project, step Step) bool {
	return !p.Paused && (p.Status == "active" || p.Status == "running") &&
		step.ID != "" && step.ID == p.Current && (step.Status == "" || step.Status == "running")
}

// A node can have both a forward and a return edge marked taken. Only
// the last two consecutive observations identify the actual arrival.
func arrivalPath(p Project, nodes []vertex, index map[string]int, w, h float32) []point {
	n := len(p.Recent)
	if n < 2 || p.Recent[n-1].ID != p.Current {
		return nil
	}
	from := p.Recent[n-2].ID
	a, ok := index[from]
	b, visible := index[p.Current]
	if !ok || !visible || !slices.Contains(p.Edges, Edge{From: from, To: p.Current, Taken: true}) {
		return nil
	}
	return route(nodes[a], nodes[b], w, h, b <= a)
}

type arrival struct {
	path               []point
	x, y, w, h, radius float32
	color              core.Color
}

// The frame clock plays just the transparent overlay. It never measures
// labels, rebuilds the graph or advances the workflow. A connected client
// may have been idle for hours, so give each arrival one sweep, not a loop.
func arrivalOverlay(id string, style core.Style, geometry func(core.Size) arrival) core.Node {
	style.Position, style.PointerEvents = core.Absolute, core.PointerEventsNone
	return core.Dynamic(func(cx *core.Scope) core.Node {
		env, win := cx.Env(), desktop.CurrentWindow(cx)
		played := core.NewSignal(cx, false)
		visible := func() bool {
			return !played.Get() && !env.ReduceMotion() && !env.Minimized() &&
				env.Lifecycle() != core.LifecycleBackground && (win == nil || win.Visible())
		}
		return core.Show{When: visible, Then: func(cx *core.Scope) core.Node {
			progress := core.NewAnimatedValue(cx, 0)
			travel := core.Timing(progress, 1, core.TimingConfig{Duration: 850 * time.Millisecond})
			cx.StartAnimation(travel, played.Set)
			return core.Canvas{TestID: id, Style: style, Draw: func(d *core.Drawing, size core.Size) {
				geometry(size).draw(d, progress)
			}}
		}}
	})
}

func (a arrival) draw(d *core.Drawing, progress core.AnimatedNode) {
	start := 0.0
	if len(a.path) > 1 {
		a.trace(d, progress)
		start = .51
	}
	flash := core.Interpolate(progress, core.Interpolation{Input: []float64{start, start + .12, 1}, Output: []float64{0, 1, 0}})
	d.SetAlpha(0).Bind(core.ArgA, flash)
	d.SetStrokeColor(a.color.Faded(.35)).SetLineWidth(5).BeginPath().RoundRect(a.x-2, a.y-2, a.w+4, a.h+4, a.radius+2).Stroke()
	d.SetStrokeColor(a.color).SetLineWidth(1.8).BeginPath().RoundRect(a.x-2, a.y-2, a.w+4, a.h+4, a.radius+2).Stroke()
}

// Pace the light by distance. Every sample of its short fading trail
// follows the same bends as the head, including on return routes.
func (a arrival) trace(d *core.Drawing, progress core.AnimatedNode) {
	const travel = .62
	times, x, y := make([]float64, len(a.path)), make([]float64, len(a.path)), make([]float64, len(a.path))
	for i, pt := range a.path {
		x[i], y[i] = float64(pt.x), float64(pt.y)
		if i > 0 {
			times[i] = times[i-1] + math.Hypot(x[i]-x[i-1], y[i]-y[i-1])
		}
	}
	length := times[len(times)-1]
	if length == 0 {
		return
	}
	for i := range times {
		times[i] *= travel / length
	}
	fade := core.Interpolate(progress, core.Interpolation{Input: []float64{0, .08, .55, travel}, Output: []float64{0, 1, 1, 0}})
	d.SetAlpha(0).Bind(core.ArgA, fade)
	for i := 5; i >= 0; i-- {
		at := progress
		if i > 0 {
			at = core.Sub(progress, core.Constant(float64(i)*2.4*travel/length))
		}
		px := core.Interpolate(at, core.Interpolation{Input: times, Output: x})
		py := core.Interpolate(at, core.Interpolation{Input: times, Output: y})
		dot := func(r float32, color core.Color) {
			d.SetFillColor(color).BeginPath().Arc(0, 0, r, 0, 2*math.Pi, false).Bind(core.ArgX, px).Bind(core.ArgY, py).Fill()
		}
		if i > 0 {
			dot(3-float32(i)*.3, a.color.Faded(1-float32(i)*.17))
			continue
		}
		dot(6, a.color.Faded(.24))
		dot(3.6, a.color)
		dot(1.8, core.RGB(0xffffff))
	}
}
