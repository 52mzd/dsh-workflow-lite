//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"strconv"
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
	s := displayStep(p, c.Step)
	state, _ := darkGraph.state(s)
	status := o.muted
	switch s.Status {
	case "running":
		state, status = "执行中", core.RGB(0x87f1d9)
	case "waiting":
		status = o.tint
	case "failed", "error":
		status = o.danger
	}
	text := c.ID + " " + stepTitle(c.Step)
	size := min(13, max(11, c.w*.068))
	label := o.orbitText(p, c.ID, text, size, ui.Semibold, tone)
	label.TestID = "launcher-flow-title-" + c.ID
	label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .8
	glyph := flowGlyph(c.Step, tint)
	rounds := stepVisits(p, c.ID)
	open := func() {
		if len(rounds) > 0 {
			visit := rounds[len(rounds)-1]
			for _, v := range rounds {
				if v.position == sel.position {
					visit = v
				}
			}
			o.inspectVisit(p, visit)
			return
		}
		if inspectable(p, c.ID) {
			o.Act("step", c.ID)
		}
	}
	b := o.button("flow-step-"+c.ID, "查看"+text+"对话", open, glyph, core.Box("flex-1 min-w-0", label))
	b.Class, b.Hint = "flex-1 h-full min-w-0 pl-[10px] rounded-[8px]", text+" · "+state
	b.Style.JustifyContent = core.JustifyStart
	if c.w < 172 {
		b.Style.Gap = 3
	}
	b.Disabled = func() bool { return !inspectable(p, c.ID) }
	if len(rounds) <= 1 {
		b.Children = append(b.Children, o.lettering(state, 10, ui.Medium, status))
	}
	o.bindOrbitFocus(&b, c.ID, -1)
	card := core.Box("flex-1 flex-row items-center pr-[7px]", o.cardSurface(c.ID, active), b)
	card.PointerEvents = core.PointerEventsBoxNone
	if len(rounds) > 1 {
		card.Children = append(card.Children, o.roundPicks(p, c, rounds, sel.position))
	}
	card.TestID = "launcher-flow-card-" + c.ID
	return card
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

func distinctRoundTimes(rounds []orbitVisit, layout string) bool {
	seen := make(map[string]bool, len(rounds))
	for _, v := range rounds {
		text := time.UnixMilli(v.at).Format(layout)
		if seen[text] {
			return false
		}
		seen[text] = true
	}
	return true
}

func (o observatory) roundPicks(p Project, c flowCard, rounds []orbitVisit, selected int) core.Node {
	font := min(12, max(10, c.w*.06))
	// Short trails can omit older rounds. Only label a review when the
	// host could establish its order before clipping the trail.
	layout, pickWidth := "15:04:05", font*5+6
	reviews := c.ID == "2.2" && stepTitle(c.Step) == "审查"
	previous := 0
	for _, v := range rounds {
		n := visitMeta(p, v.position).Review
		reviews = reviews && n > previous
		previous = n
	}
	if reviews {
		pickWidth = font*2 + 7
		if previous > 2 {
			pickWidth = font*4 + 3
		}
	} else if distinctRoundTimes(rounds, "15:04") {
		layout, pickWidth = "15:04", font*3+4
	} else if len(rounds) == 2 {
		for _, short := range []string{"04:05", "05.000", "01/02"} {
			if distinctRoundTimes(rounds, short) {
				layout, pickWidth = short, font*3+4
				break
			}
		}
	} else if !distinctRoundTimes(rounds, layout) {
		layout, pickWidth = "15:04:05.000", font*7+6
	}
	// Use whole points so native pixel rounding cannot shift a later
	// button relative to its scroll offset.
	pickWidth = core.Points(math.Ceil(float64(pickWidth)))
	row := core.Box("flex-row items-center")
	row.Style.Gap = 1
	selectedIndex := 0
	for i, v := range rounds {
		color := o.muted
		if selected == v.position {
			color = o.tint
		}
		at := time.UnixMilli(v.at)
		text := at.Format(layout)
		if reviews {
			text = reviewLabel(visitMeta(p, v.position).Review)
		}
		label := o.lettering(text, font, ui.Semibold, color)
		label.TestID = "launcher-flow-round-label-" + strconv.Itoa(v.position)
		label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .85
		title := c.ID + " · " + at.Format("2006-01-02 15:04:05.000") + " · 查看对话"
		if reviews {
			title = text + " · " + title
		}
		if host := visitClient(p, v.position); host != "" {
			title = host + " · " + title
		}
		pick := o.button("flow-pick-"+strconv.Itoa(v.position), title, func() { o.inspectVisit(p, v) }, label)
		pick.Hint = title
		pick.Class = "h-[26px] rounded-[5px]"
		pick.Style.Width = core.Pt(pickWidth)
		if selected == v.position {
			selectedIndex = i
			pick.Style.Background = o.tint.Faded(.14)
		}
		o.bindOrbitFocus(&pick, c.ID, len(rounds)-1-i)
		row.Children = append(row.Children, pick)
	}
	// Reserve room for the step title, then fit only whole buttons.
	// Gaps belong between buttons, never after the last one.
	stride := pickWidth + row.Style.Gap
	visible := max(1, int((c.w*.54+row.Style.Gap)/stride))
	if visible >= len(rounds) {
		return row
	}
	first := min(max(0, selectedIndex-visible/2), len(rounds)-visible)
	width := core.Points(visible)*stride - row.Style.Gap
	row.Style.Width = core.Pt(core.Points(len(rounds))*stride - row.Style.Gap)
	return core.Scroll{Horizontal: true, HideIndicator: true, Style: core.Style{Width: core.Pt(width), Height: core.Pt(26)},
		Behavior:      core.ScrollBehavior{SnapToInterval: stride},
		ContentOffset: core.Point{X: core.Points(first) * stride}, Children: []core.Node{row}}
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
func (o observatory) cardSurface(id string, selected bool) core.Canvas {
	return core.Canvas{Class: "absolute -left-[4px] -right-[4px] inset-y-0", Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, size core.Size) {
			w, h := float32(size.Width)-8, float32(size.Height)
			fill, stroke := core.RGBA(0xc0deff, .075), core.RGBA(0xcde3fa, .19)
			if selected {
				fill, stroke = o.tint.Faded(.15), o.tint.Faded(.65)
			}
			if o.orbitLit(id) {
				fill = ui.Mix(fill, core.RGBA(0xc0deff, .22), .55)
			}
			d.SetFillGradient(core.CanvasLinear(4, 0, w+4, h*.2, core.GradientStop{Color: fill}, core.GradientStop{Offset: 1, Color: fill.Faded(.42)})).
				BeginPath().RoundRect(4.5, .5, w-1, h-1, 8).Fill()
			d.SetStrokeColor(stroke).SetLineWidth(1).BeginPath().RoundRect(4.5, .5, w-1, h-1, 8).Stroke()
			port := core.RGB(0x9acfff)
			d.SetFillColor(port).BeginPath().Ellipse(4, h/2, 3.5, 3.5).Fill()
			d.SetFillColor(core.RGB(0x122941)).BeginPath().Ellipse(4, h/2, 2.5, 2.5).Fill()
			fillBox(d, w+1.5, h/2-2.5, 5, 5, 1, port)
		}}
}
