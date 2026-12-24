//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strconv"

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

const visitHeight = 29

// A row is a visit, not a step. Never collapse a later review into the
// previous one or synthesize a time from the project's last modification.
func (o observatory) desktopTrail(p Project, capacity int) core.Node {
	if !canPreview(p) || len(p.Recent) == 0 {
		return nil
	}
	section := core.Box("shrink-0 mt-[16px]", o.caption("执行轨迹", strconv.Itoa(len(p.Recent))+" 次"))
	section.PointerEvents = core.PointerEventsBoxNone
	projects := []Project{p}
	ranks := visitRanks(activityVisits(projects), projects, false)
	var rows []core.Node
	for i, step := range p.Recent {
		v := orbitVisit{position: i}
		if len(p.RecentAt) == len(p.Recent) {
			v.at = p.RecentAt[i]
		}
		title := step.ID + " " + visitTitle(p, i)
		ink := o.muted
		if i == len(p.Recent)-1 {
			ink = o.projectInk(p)
		}
		b := o.button("trail-visit-"+strconv.Itoa(i), "查看"+title+"对话", func() { o.inspectVisit(p, v) },
			core.Box("flex-1 min-w-0", o.lettering(title, 12, ui.Medium, ink)),
			o.lettering(visitTime(p, i), 11, ui.Medium, o.muted))
		b.Class = "pr-[4px]"
		b.Style.Height = core.Pt(visitHeight)
		if !inspectable(p, step.ID) || (len(p.RecentAt) != 0 && v.at <= 0) {
			b.Disabled = func() bool { return true }
			b.Label = title
		} else {
			b.Children = append(b.Children, glyph(lucide.ChevronRight, 13, ink))
			if rank, ok := ranks[v]; ok {
				o.bindOrbitFocus(&b, p.Root, rank)
			}
		}
		rows = append(rows, b)
	}
	if len(rows) > capacity {
		rows = []core.Node{core.Scroll{TestID: "launcher-trail-scroll", Children: rows,
			Style:         core.Style{Height: core.Pt(core.Points(capacity * visitHeight))},
			ContentOffset: core.Point{Y: core.Points((len(rows) - capacity) * visitHeight)}}}
	}
	section.Children = append(section.Children, rows...)
	return section
}
