//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) stepCard(p Project, c flowCard, sel flowSelection) core.View {
	active := c.ID == sel.to
	tone, tint := o.ink, core.RGB(0xa8d9ff)
	if active {
		tone = o.tint
		tint = tone
	}
	state, status := o.cardStatus(displayStep(p, c.Step), c.w)
	title := stepTitle(c.Step)
	text := c.ID + " " + title
	size := min(13, max(11, c.w*.068))
	if o.onPanel {
		size, tone = min(14, max(12, c.w*.07)), o.ink
		tint = o.tint
		if o.contrast {
			tint = o.ink
		}
	}
	label := o.orbitText(p, c.ID, text, size, ui.Semibold, tone)
	if o.onPanel && title != "" {
		// Keep both runs in one fitting box so the number can't squeeze
		// out the title beside the status.
		label.Spans = []core.Span{
			{Content: c.ID + " ", Style: core.Style{Color: o.muted, FontWeight: ui.Medium, FontSize: size - 1.5, FontFeatures: map[string]int{"tnum": 1}}},
			{Content: title},
		}
	}
	label.TestID = "launcher-flow-title-" + c.ID
	label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .8
	glyph := flowGlyph(c.Step, tint)
	rounds := stepVisits(p, c.ID)
	hint := text + " · " + state
	open := func() { o.Act("step", c.ID) }
	if len(rounds) > 0 {
		visit := rounds[len(rounds)-1]
		for _, v := range rounds {
			if v.position == sel.position {
				visit = v
				break
			}
		}
		hint += " · " + time.UnixMilli(visit.at).Format("2006-01-02 15:04:05.000")
		open = func() { o.inspectVisit(p, visit) }
	}
	reading := active && sel.reading
	b := o.button("flow-step-"+c.ID, "查看"+text+"对话", open, glyph, core.Box("flex-1 min-w-0", label), status)
	b.Class, b.Hint = "flex-1 h-full min-w-0 pl-[10px] pr-[8px] rounded-[8px]", hint
	// Only the surface paints the highlight, in the same path as its outline.
	b.Style.Hover = nil
	b.Selected = func() bool { return reading }
	b.Style.JustifyContent = core.JustifyStart
	if c.w < 172 {
		b.Style.Gap = 3
	}
	b.Disabled = func() bool { return !inspectable(p, c.ID) }
	o.bindOrbitFocus(&b, c.ID, -1)
	card := core.Box("flex-1 flex-row items-center", o.cardSurface(c.ID, active, reading), b)
	card.PointerEvents = core.PointerEventsBoxNone
	card.TestID = "launcher-flow-card-" + c.ID
	return card
}

func (o observatory) cardStatus(s Step, width core.Points) (string, core.Node) {
	palette := darkGraph
	if o.onPanel && !o.dark {
		palette = lightGraph
	}
	state, ink := palette.state(s)
	if s.Status == "running" {
		state = "执行中"
	}
	if !o.onPanel {
		ink = o.muted
		switch s.Status {
		case "running":
			ink = core.RGB(0x87f1d9)
		case "waiting":
			ink = o.tint
		case "failed", "error":
			ink = o.danger
		}
		return state, o.lettering(state, 10, ui.Medium, ink)
	}
	label := o.lettering(state, 11, ui.Medium, ui.Mix(ink, o.ink, .42))
	label.TestID = "launcher-flow-state-" + s.ID
	if width < 146 {
		label.Style.FontSize = 10
	}
	return state, label
}

// An ambiguous timestamp cannot authorize a round. Keep step navigation
// without offering individual visits for that group.
func stepVisits(p Project, id string) []orbitVisit {
	if !inspectable(p, id) || len(p.RecentAt) != len(p.Recent) {
		return nil
	}
	var out []orbitVisit
	seen := map[int64]bool{}
	for i, v := range p.Recent {
		if v.ID != id {
			continue
		}
		at := p.RecentAt[i]
		if at <= 0 || seen[at] {
			return nil
		}
		seen[at] = true
		out = append(out, orbitVisit{position: i, at: at})
	}
	return out
}

func flowGlyph(s Step, ink core.Color) core.View {
	icon := core.Box("w-[14px] h-[14px]")
	icon.TestID = "launcher-flow-icon-" + s.ID
	icon.PointerEvents = core.PointerEventsNone
	if meta := designFor(s); meta.icon != nil {
		icon.Children = []core.Node{core.Canvas{Class: "absolute inset-0", Draw: func(d *core.Drawing, _ core.Size) {
			d.Scale(14.0/24, 14.0/24).SetStrokeColor(ink).SetLineWidth(1.85).SetLineCap(core.CapRound).SetLineJoin(core.JoinRound).StrokePath(meta.icon)
		}}}
	} else {
		icon.Children = []core.Node{glyph(lucide.CircleCheck, 14, ink)}
	}
	return icon
}

// Paint the ports on a slightly wider surface so their outside halves
// aren't clipped. Their centers coincide with the route's box boundaries.
func (o observatory) cardSurface(id string, active, reading bool) core.Canvas {
	return core.Canvas{TestID: "launcher-flow-surface-" + id, Class: "absolute -left-[4px] -right-[4px] inset-y-0", Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, size core.Size) {
			w, h := float32(size.Width)-8, float32(size.Height)
			fill, stroke := core.RGBA(0xc0deff, .075), core.RGBA(0xcde3fa, .19)
			switch {
			case o.onPanel && active:
				fill, stroke = ui.Mix(o.sheet, o.tint, .14).Faded(.65), o.tint
			case o.onPanel:
				fill, stroke = o.sheet.Faded(.38), o.ink.Faded(.22)
			case active:
				fill, stroke = o.tint.Faded(.15), o.tint.Faded(.65)
			}
			if reading {
				fill, stroke = o.tint.Faded(.15), o.tint
			}
			if o.orbitLit(id) {
				fill, stroke = o.tint.Faded(.14), o.tint.Faded(.68)
				if active {
					fill, stroke = o.tint.Faded(.23), o.tint
				}
			}
			d.SetFillColor(fill).BeginPath().RoundRect(4.5, .5, w-1, h-1, 8).Fill()
			d.SetStrokeColor(stroke).SetLineWidth(1).BeginPath().RoundRect(4.5, .5, w-1, h-1, 8).Stroke()
			if reading {
				d.BeginPath().RoundRect(5.5, 1.5, w-3, h-3, 7).Stroke()
			}
			port := core.RGB(0x9acfff)
			if o.onPanel {
				port = o.tint
			}
			d.SetFillColor(port).BeginPath().Ellipse(4, h/2, 3.5, 3.5).Fill()
			d.SetFillColor(o.sheet).BeginPath().Ellipse(4, h/2, 2.5, 2.5).Fill()
			fillBox(d, w+1.5, h/2-2.5, 5, 5, 1, port)
		}}
}
