//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (h hud) desktopIcon(id, title string, icon symbol, command string) core.View {
	b := h.button(id, title, h.command(command), glyph(icon, 17, h.tint))
	b.Class = "w-[44px] h-[44px] rounded-full"
	b.Hint = title
	return b
}

const visitHeight = 40

// A row is a visit, not a step. Never collapse a later review into the
// previous one or synthesize a time from the project's last modification.
func (h hud) desktopTrail(p Project, capacity int) core.Node {
	if !canPreview(p) || len(p.Recent) == 0 {
		return nil
	}
	section := core.Box("shrink-0 mx-[14px] pb-[8px]", core.Box("h-[38px] px-[6px] flex-row items-center gap-[8px]",
		glyph(lucide.Activity, 15, h.tint), hudLabel("执行轨迹", 13, ui.Semibold, h.ink)))
	section.Style.Borders, section.Style.BorderColor = core.Edges{Top: 1}, h.edge
	steps := previewSteps(p)
	visible := min(len(p.Recent), capacity)
	visits := core.Scroll{TestID: "launcher-trail-scroll",
		Style:         core.Style{Height: core.Pt(core.Points(visible * visitHeight))},
		ContentOffset: core.Point{Y: core.Points((len(p.Recent) - visible) * visitHeight)}}
	for i, step := range p.Recent {
		n := strconv.Itoa(i)
		title := step.ID + " " + stepTitle(step)
		ink := h.muted
		if i == len(p.Recent)-1 {
			ink = h.tint
		}
		mark := ink
		matches := func(s Step) bool { return s.ID == step.ID }
		if j := slices.IndexFunc(steps, matches); j >= 0 && p.Status != "offline" {
			mark = sectorColor(j, len(steps))
		}
		b := h.button("trail-visit-"+n, "查看"+title+"对话", func() { h.Act("visit", n) },
			core.View{Class: "w-[6px] h-[6px] rounded-full", Style: core.Style{Background: mark}},
			hudLabel(title, 13, ui.Medium, ink), core.Box("flex-1 min-w-0"))
		b.Class = "flex-row items-center px-[10px] gap-[10px]"
		b.Style.Height = core.Pt(visitHeight)
		b.Style.CornerRadius = 12
		if len(p.RecentAt) == len(p.Recent) && p.RecentAt[i] > 0 {
			b.Children = append(b.Children, hudLabel(time.UnixMilli(p.RecentAt[i]).Format("15:04:05"), 11, ui.Medium, h.muted))
		}
		if p.Ref == "" || p.Generation == "" || p.Status == "offline" || !slices.ContainsFunc(p.Steps, matches) {
			b.Disabled = func() bool { return true }
			b.Label = title
		} else {
			b.Children = append(b.Children, glyph(lucide.ChevronRight, 13, ink))
		}
		visits.Children = append(visits.Children, b)
	}
	section.Children = append(section.Children, visits)
	return section
}
