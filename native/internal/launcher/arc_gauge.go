//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (h *hud) arcAppearance() {
	if h.dark {
		h.sheet, h.ink = core.RGB(0x05273c), core.RGB(0xf1fcff)
		h.muted, h.tint, h.live = core.RGB(0xc2e1ef), core.RGB(0x84f4ff), core.RGB(0x88f7d1)
	} else {
		h.sheet, h.ink = core.RGB(0xe5f7ff), core.RGB(0x052537)
		h.muted, h.tint, h.live = core.RGB(0x1a4356), core.RGB(0x005875), core.RGB(0x00634f)
	}
	h.edge, h.wash, h.selection = h.tint.Faded(.22), h.tint.Faded(.09), h.tint.Faded(.14)
}

// Only the full step set defines completion. A review loop can visit a
// step repeatedly, and the ordered trail can omit earlier visits.
type progressCount struct{ done, total int }

func completion(p Project) progressCount {
	if !canPreview(p) {
		return progressCount{}
	}
	count := progressCount{total: len(p.Steps)}
	for _, s := range p.Steps {
		if completedStep(s) {
			count.done++
		}
	}
	return count
}

func (c progressCount) label() string {
	if c.total == 0 {
		return ""
	}
	return fmt.Sprintf("%d / %d", c.done, c.total)
}

// The small mark, buttons and desktop dial share a twelve-o'clock origin.
// Use degrees for the engraved scales, and points for stroke widths.
type dial struct {
	*core.Drawing
	x, y, r float32
}

func newDial(d *core.Drawing, s core.Size) dial {
	return dial{d, float32(s.Width) / 2, float32(s.Height) / 2, float32(min(s.Width, s.Height)) / 2}
}

func radians(degrees float32) float32 { return (degrees - 90) * math.Pi / 180 }

func (a dial) pos(radius, angle float32) (float32, float32) {
	s, c := math.Sincos(float64(radians(angle)))
	return a.x + radius*a.r*float32(c), a.y + radius*a.r*float32(s)
}

func (a dial) stroke(radius, start, end, width float32, color core.Color) {
	a.SetStrokeColor(color).SetLineWidth(width).BeginPath().Arc(a.x, a.y, a.r*radius, radians(start), radians(end), false).Stroke()
}

func (a dial) dot(radius, angle, r float32, c core.Color) {
	x, y := a.pos(radius, angle)
	a.SetFillColor(c).BeginPath().Ellipse(x, y, r, r).Fill()
}

func (a dial) scale(n int, inner, outer, width float32, c core.Color) {
	a.SetStrokeColor(c).SetLineWidth(width).BeginPath()
	for i := 0; i < n; i++ {
		angle := 360 * float32(i) / float32(n)
		a.MoveTo(a.pos(inner, angle)).LineTo(a.pos(outer, angle))
	}
	a.Stroke()
}

func (a dial) segments(c progressCount, radius, width float32, tint core.Color) {
	if c.total == 0 {
		return
	}
	// Keep long custom workflows legible with a single continuous gauge.
	n := c.total
	if n > 36 {
		a.stroke(radius, 0, 360, width, tint.Faded(.19))
		if c.done > 0 {
			a.stroke(radius, 0, 360*float32(c.done)/float32(n), width, tint)
		}
		return
	}
	step := 360 / float32(n)
	gap := min(step*.16, 75/(a.r*radius))
	for i := 0; i < n; i++ {
		color := tint.Faded(.22)
		if i < c.done {
			color = tint
		}
		a.stroke(radius, float32(i)*step+gap, float32(i+1)*step-gap, width, color)
	}
}

func (h hud) arcMeter(p Project, diameter core.Points) core.Node {
	count := completion(p)
	meter := core.Canvas{Class: "absolute inset-0", Draw: func(d *core.Drawing, s core.Size) {
		a := newDial(d, s)
		if h.skin == SkinRing {
			h.stellarGauge(a, count)
			return
		}
		a.stroke(.97, 0, 360, .8, h.edge)
		a.scale(60, .70, .745, .8, h.tint.Faded(.45))
		a.segments(count, .855, 3, h.tint)
	}}
	var center core.Node = glyph(lucide.MessagesSquare, 21, h.tint)
	if count.total > 0 {
		number := hudLabel(count.label(), 15, ui.Semibold, h.ink)
		number.TestID = "launcher-arc-count"
		number.AdjustsFontSizeToFit, number.MinimumFontScale = true, .65
		center = core.Box("items-center justify-center gap-[2px]", number, hudLabel("已完成", 10, ui.Medium, h.muted))
	}
	return core.View{Class: "shrink-0 items-center justify-center", Style: core.Style{Width: core.Pt(diameter), Height: core.Pt(diameter), Padding: core.All(diameter * .17)}, Children: []core.Node{meter, center}}
}

func (h hud) arcRim() core.Node {
	return core.Canvas{Class: "absolute inset-0", Style: core.Style{PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, s core.Size) {
		a := newDial(d, s)
		for _, start := range []float32{22, 108, 262} {
			a.stroke(.92, start, start+60, 4, h.tint.Faded(.17))
			a.stroke(.94, start, start+60, 1.25, h.tint)
		}
	}}
}

func (h hud) arcMark(size core.Points) core.Node {
	return core.Canvas{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, s core.Size) {
		a := newDial(d, s)
		a.stroke(.94, 0, 360, .8, h.tint.Faded(.42))
		a.stroke(.57, 0, 360, 1, h.tint.Faded(.8))
		a.scale(36, .69, .77, .8, h.tint.Faded(.66))
		for i := float32(0); i < 360; i += 120 {
			a.stroke(.84, i+8, i+96, 4, h.tint.Faded(.19))
			a.stroke(.84, i+8, i+96, 1.7, h.tint)
			a.dot(.84, i+104, 1.1, h.ink)
		}
		a.SetFillColor(h.tint).BeginPath().MoveTo(a.pos(.44, 60)).LineTo(a.pos(.44, 180)).LineTo(a.pos(.44, 300)).ClosePath().Fill()
	}}
}
