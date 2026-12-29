//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// A filtered trail may omit later rounds. Only a successful read from a
// legacy host with no timestamps can use offsets from the end of the trail.
func dialoguePosition(p Project, d Dialogue) int {
	if d.Loading || d.Round <= 0 || d.Round > d.Total || len(p.Recent) < 2 || !inspectable(p, d.StepID) {
		return -1
	}
	if len(p.RecentAt) > 0 || d.At != 0 {
		return selectedFlow(p, d).position
	}
	if d.Issue != "" {
		return -1
	}
	skip := d.Total - d.Round
	for i := len(p.Recent) - 1; i >= 0; i-- {
		if p.Recent[i].ID != d.StepID {
			continue
		}
		if skip == 0 {
			return i
		}
		skip--
	}
	return -1
}

func (h hud) adjacentButton(p Project, pos, delta int, title string, children ...core.Node) core.View {
	i := pos + delta
	v := orbitVisit{position: i}
	enabled := i >= 0 && i < len(p.Recent) && inspectable(p, p.Recent[i].ID)
	if enabled && len(p.RecentAt) > 0 {
		v.at = p.RecentAt[i]
		enabled = selectedFlow(p, Dialogue{StepID: p.Recent[i].ID, At: v.at}).position == i
	}
	b := h.button("adjacent-"+strconv.Itoa(delta), title, func() {
		if enabled {
			h.inspectVisit(p, v)
		}
	}, children...)
	b.Disabled = func() bool { return !enabled }
	b.Style.Disabled = &core.Style{Opacity: core.Alpha(.35), Cursor: core.CursorDefault}
	return b
}

func (h hud) visitNavigation(p Project, pos int) core.View {
	link := func(delta int, title string, icon symbol) core.Node {
		btn := h.adjacentButton(p, pos, delta, title, glyph(icon, 13, h.tint), hudLabel(title, 12, ui.Medium, h.tint))
		btn.Class = "w-[86px] h-[34px]"
		btn.Style.CornerRadius = 12
		return btn
	}
	return core.Box("h-[42px] px-[12px] flex-row items-center justify-between",
		link(-1, "上一步", lucide.ArrowLeft), hudLabel(fmt.Sprintf("%d / %d", pos+1, len(p.Recent)), 11, ui.Semibold, h.muted), link(1, "下一步", lucide.ArrowRight))
}
