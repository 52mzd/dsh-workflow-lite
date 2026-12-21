//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The broad inner band measures actual completion. The outer vernier and
// brackets are constant, including when the session has no workflow.
func (h hud) engrave(a dial, count progressCount) {
	ice := h.tint
	if h.dark && !h.contrast {
		ice = core.RGB(0x59e4ff)
	}
	a.stroke(.995, 0, 360, .7, ice.Faded(.30))
	a.scale(180, .953, .971, .78, ice.Faded(.67))
	a.scale(36, .925, .978, 1, ice)
	a.scale(12, .91, .986, 2, h.ink)
	a.stroke(.91, 0, 360, 1, ice.Faded(.6))
	for i := float32(0); i < 360; i += 90 {
		a.stroke(.879, i+4, i+86, a.r*.031, h.sheet.Faded(.48))
		a.stroke(.877, i+8, i+39, 2, ice)
		a.stroke(.877, i+40, i+84, 1, ice.Faded(.54))
		a.stroke(.826, i+18, i+68, 1.2, h.ink.Faded(.72))
		a.stroke(.795, i-12, i+12, 3, ice)
		a.stroke(.572, i+3, i+87, .8, ice.Faded(.42))
		a.dot(.879, i, 2.2, h.ink)
		a.dot(.572, i, 2, ice)
		for j := float32(0); j < 8; j++ {
			start := i + 9 + j*2
			a.stroke(.834, start, start+1.25, 4, ice.Faded(.72))
		}
	}
	a.stroke(.758, 0, 360, .9, ice.Faded(.67))
	a.stroke(.633, 0, 360, 1, ice.Faded(.52))
	a.scale(120, .648, .662, .85, ice.Faded(.66))
	if count.total > 0 {
		a.Save().SetShadow(ice.Faded(.68), 0, 0, 6)
		a.segments(count, .706, max(4, a.r*.032), ice)
		a.Restore()
		at := float32(count.done) * 360 / float32(count.total)
		a.SetFillColor(h.ink).BeginPath().MoveTo(a.pos(.727, at)).LineTo(a.pos(.767, at-1.6)).LineTo(a.pos(.767, at+1.6)).ClosePath().Fill()
	}
}

// One native sweep per new observation. No frame timer or polling for idle,
// paused or background sessions, or for people who reduce motion.
func (h hud) sweep() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		env, win := cx.Env(), desktop.CurrentWindow(cx)
		played := core.NewSignal(cx, false)
		return core.Show{When: func() bool {
			return !played.Get() && !env.ReduceMotion() && !env.Minimized() && env.Lifecycle() != core.LifecycleBackground && (win == nil || win.Visible())
		}, Then: func(cx *core.Scope) core.Node {
			timer := core.NewAnimatedValue(cx, 0)
			cx.StartAnimation(core.Timing(timer, 1, core.TimingConfig{Duration: 1100 * time.Millisecond}), played.Set)
			alpha := core.Interpolate(timer, core.Interpolation{Input: []float64{0, .1, .75, 1}, Output: []float64{0, 1, 1, 0}})
			return core.Canvas{Class: "absolute inset-0", TestID: "launcher-arc-sweep", Style: core.Style{PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, s core.Size) {
				a := newDial(d, s)
				d.Translate(a.x, a.y).Rotate(0).Bind(core.ArgA, core.Mul(timer, core.Constant(math.Pi*2))).Translate(-a.x, -a.y)
				d.SetAlpha(0).Bind(core.ArgA, alpha)
				for i := float32(0); i < 24; i++ {
					a.stroke(.935, -i*2-2, -i*2, 3, h.tint.Faded((24-i)/24))
				}
				a.dot(.935, 0, 4, h.ink)
			}}
		}}
	})
}

func (h hud) instrument(diameter core.Points) core.Node {
	read := func() Project { return h.State().Current() }
	surface := h.surface(diameter * .405)
	// Some compositors use rectangular input regions even for a round
	// surface. Only the readout and the controls own their hit regions.
	surface.PointerEvents = core.PointerEventsNone
	surface.Width, surface.Height = core.Pct(81), core.Pct(81)
	center := core.View{TestID: "launcher-dial-glass", Style: surface, Children: []core.Node{h.legibility(surface.CornerRadius, .46, .59)}}
	return core.Box("flex-1 items-center justify-center", center, workflowView(read, func(p Project) core.Node {
		c := completion(p)
		face := core.Canvas{Class: "absolute inset-0", Style: core.Style{PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, s core.Size) { h.engrave(newDial(d, s), c) }}
		children := []core.Node{face, h.readout(p, c, diameter)}
		if canPreview(p) && liveStep(p, focusStep(p)) {
			children = append(children, h.sweep())
		}
		return core.View{TestID: "launcher-instrument", Class: "absolute inset-0 items-center justify-center", Children: children}
	}))
}

func (h hud) readout(p Project, count progressCount, diameter core.Points) core.Node {
	compact := diameter < 430
	small := min(15, diameter*.034)
	label := func(text string, size core.Points, ink core.Color) core.Text {
		t := hudLabel(text, size, ui.Semibold, ink)
		t.AdjustsFontSizeToFit, t.MinimumFontScale = true, .68
		return t
	}
	step := focusStep(p)
	status := activityLabel(p, statusLabel(p), "")
	if p.Root == "" {
		status = "等待对话"
	}
	if p.Current == "" && step.ID != "" {
		status += " · 最近"
	}
	var body []core.Node
	badge := core.Box("flex-row items-center gap-[6px]", core.View{Class: "w-[6px] h-[6px] rounded-full", Style: core.Style{Background: h.dot(p)}}, label(status, small, h.muted))
	body = append(body, badge)
	if count.total > 0 && step.ID != "" {
		number := label(step.ID, min(88, diameter*.142), h.ink)
		number.TestID = "launcher-dial-step"
		body = append(body, number)
		if title := stepTitle(step); title != "" {
			body = append(body, label(title, min(27, diameter*.05), h.tint))
		}
	} else {
		hero, verb := lucide.Radar, "等待会话步骤"
		if p.Root == "" {
			verb = "暂无活跃项目"
		} else if count.total == 0 {
			hero, verb = lucide.MessagesSquare, "暂无工作流"
		}
		body = append(body, glyph(hero, diameter*.114, h.tint), label(verb, min(23, diameter*.048), h.ink))
	}
	if count.total > 0 {
		line := label("已完成  "+count.label(), small, h.muted)
		if !compact {
			line.Style.Margin.Top = diameter * .015
		}
		body = append(body, line)
	}
	return core.View{Class: "items-center justify-center", Style: core.Style{Gap: diameter * .009, Width: core.Pct(46)}, Children: body}
}
