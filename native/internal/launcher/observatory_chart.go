//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"

	"github.com/52mzd/dsh-workflow-lite/native/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Port, path, condition, hit area and the leader all use the same host boxes.
func (o observatory) flowChart(p Project, m flowMap, sel flowSelection, motion *flowMotion, offset *core.Signal[core.Points], f orbitFrame, x, y, right, top, visible core.Points) core.Node {
	changed := motion.selectVisit(sel, m)
	layer := core.View{PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Width: core.Pt(m.width), Height: core.Pt(m.height)}}
	layer.Children = append(layer.Children, o.flowLinks(m, sel.flowCursor, motion), o.flowStreaks(m, sel.flowCursor, motion))
	var current *flowCard
	for i, c := range m.cards {
		if c.ID == sel.to {
			current = &m.cards[i]
		}
		card := o.stepCard(p, c, sel)
		card.Style.Animated = motion.card(i)
		layer.Children = append(layer.Children, place(card, c.x, c.y, c.w, c.h))
	}
	start := offset.GetUntracked()
	if changed && current != nil && (current.y < start || current.y+current.h > start+visible) {
		start = current.y + current.h/2 - visible/2
	}
	start = max(0, min(m.height-visible, start))
	offset.Set(start)
	var diagram core.Node = layer
	if m.height > visible {
		diagram = core.Scroll{TestID: "launcher-flow-scroll", ContentOffset: core.Point{Y: start}, HideIndicator: true,
			OnScroll: func(e core.ScrollEvent) { offset.Set(e.Offset.Y) }, Style: ui.FillRest, Children: []core.Node{layer}}
	}
	view := instrumentLayer(place(diagram, x, y, m.width, visible))
	if current != nil && sel.to != "" && p.Status != "offline" {
		view.Children = append(view.Children, o.refraction(p, sel.to, f, func() core.Point {
			at := current.y + current.h/2 - offset.Get()
			if at < 0 || at > visible {
				return core.Point{}
			}
			return core.Point{X: x + m.width + 5, Y: y + at}
		}, func() core.Point { return core.Point{X: right - 10, Y: top + 18} }))
	}
	return view
}

func (e flowLink) selected(cursor flowCursor) bool {
	return e.taken && e.From == cursor.from && e.To == cursor.to
}

func (o observatory) wireInk(e flowLink) (core.Color, string) {
	line, pass, fail := core.RGB(0x8fc8ff), core.RGB(0x74ef99), core.RGB(0xff9e92)
	if o.onPanel && !o.dark {
		line, pass, fail = lightGraph.wire, lightGraph.success, lightGraph.danger
	}
	switch e.When {
	case "pass":
		return pass, "通过"
	case "fail":
		return fail, "未通过"
	default:
		return line, ""
	}
}

func (o observatory) flowLinks(m flowMap, cursor flowCursor, motion *flowMotion) core.Canvas {
	// Allocate animation nodes on mount, outside the canvas paint callback.
	anim := make([]wireMotion, len(m.links))
	for i, e := range m.links {
		anim[i] = motion.wire(i, e.Length, e.selected(cursor))
	}
	return core.Canvas{Class: "absolute inset-0", TestID: "launcher-flow-links", Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, _ core.Size) {
			scale := float32(math.Sqrt(float64(m.sx * m.sy)))
			for i, e := range m.links {
				ink, condition := o.wireInk(e)
				width, opacity := float32(1.05), float32(.42)
				if e.taken {
					opacity = .86
				}
				if e.selected(cursor) {
					width, opacity = 1.6, 1
				}
				ink = ink.Faded(opacity)
				d.Save().Scale(m.sx, m.sy).SetLineWidth(width / scale).SetStrokeColor(ink)
				if dash := anim[i].dash; dash != nil {
					length := float32(e.Length)
					d.SetLineDash(length, length).SetLineDashOffset(0).Bind(core.ArgW, dash)
				}
				d.StrokePath(e.path).Restore()

				d.Save()
				if tip := anim[i].tip; tip != nil {
					d.SetAlpha(0).Bind(core.ArgA, tip)
				}
				x, y := e.target.X-8, e.target.Y+e.target.H/2
				d.Save().Scale(m.sx, m.sy).SetFillColor(ink).BeginPath().MoveTo(x, y).LineTo(x-10, y-6).LineTo(x-10, y+6).ClosePath().Fill().Restore()
				if condition != "" {
					x, y = float32(e.LabelX)*m.sx, float32(e.LabelY)*m.sy
					w := float32(28)
					if e.When == "fail" {
						w = 38
					}
					fillBox(d, x-w/2, y-7, w, 14, 4, o.sheet.Faded(opacity))
					d.SetFillColor(ink).FillText(condition, x-w/2+4, y, desktopui.Font(10, ui.Semibold))
				}
				d.Restore()
			}
		}}
}
