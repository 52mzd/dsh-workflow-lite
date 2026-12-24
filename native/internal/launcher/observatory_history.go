//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// A host without a document subscription still offers direct visit controls.
func (o observatory) localTrail(p Project, w core.Points) core.Node {
	head := o.callout(p, focusStep(p).ID, stageLabel(p, true), w)
	return core.Box("flex-1 min-h-0 gap-[10px]", core.Box("flex-row h-[30px]", head), o.caption("最近执行", fmt.Sprintf("共 %d 次", len(p.Recent))), o.logRows(p, max(0, len(p.Recent)-4), nil))
}

func (o observatory) replayLog(p Project, w core.Points, history func() []VisitExcerpt) core.Node {
	head := core.Box("flex-row items-center h-[30px] justify-between", o.readerTitle("执行记录", w), o.lettering(fmt.Sprintf("%02d", len(p.Recent)), 12, ui.Medium, o.muted))
	body := core.Box("flex-1 min-h-0 gap-[17px]", head)
	if len(p.Recent) == 0 {
		body.Children = append(body.Children, o.lettering("暂无执行记录", 13, ui.Medium, o.muted))
		return body
	}
	rows := o.logRows(p, 0, history)
	scroll := core.Scroll{TestID: "launcher-log-scroll", Style: ui.FillRest, AnchorContent: true, Children: []core.Node{rows}}
	body.Children = append(body.Children, scroll)
	return body
}

// Update each excerpt in place. Arrival of the latest reply never replaces a
// focused button or changes the visit a pending click will inspect.
func (o observatory) logRows(p Project, first int, history func() []VisitExcerpt) core.View {
	rows := core.Box("")
	projects := []Project{p}
	ranks := visitRanks(activityVisits(projects), projects, true)
	for i := first; i < len(p.Recent); i++ {
		step := p.Recent[i]
		v := orbitVisit{position: i}
		if len(p.RecentAt) == len(p.Recent) {
			v.at = p.RecentAt[i]
		}
		title := step.ID + " " + visitTitle(p, i)
		host := visitClient(p, i)
		if host != "" {
			title = host + "  ·  " + title
		}
		at := visitTime(p, i)
		tone := o.ink
		if i == len(p.Recent)-1 {
			tone = o.projectInk(p)
		}
		label := o.orbitText(p, step.ID, title, 12, ui.Medium, tone)
		label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .8
		line := core.Box("flex-row items-center gap-[5px] h-[22px]", core.Box("flex-1 min-w-0", label), o.lettering(at, 11, ui.Regular, o.muted))
		b := o.button("visit-"+strconv.Itoa(i), "查看"+title+"对话 "+at, func() { o.inspectVisit(p, v) }, line)
		b.Class = "pr-[4px] py-[6px] gap-[4px]"
		b.Style.Direction, b.Style.AlignItems = core.Column, core.AlignStretch
		b.Style.Borders, b.Style.BorderColor = core.Edges{Top: 1}, o.edge
		b.Style.Hover = nil
		b.Disabled = func() bool { return !inspectable(p, step.ID) || (len(p.RecentAt) > 0 && at == "") }
		b.Style.Disabled = &core.Style{Opacity: core.Alpha(.5), Cursor: core.CursorDefault}
		if history != nil && v.at > 0 && inspectable(p, step.ID) {
			b.Children = append(b.Children, core.Dynamic(func(*core.Scope) core.Node {
				lines := history()
				if len(lines) != len(p.Recent) {
					return nil
				}
				r := lines[i]
				if r.At != v.at || r.StepID != step.ID || r.Text == "" || (host != "" && clientName(r.Host) != host) {
					return nil
				}
				text := o.orbitText(p, step.ID, r.Text, 13, ui.Regular, o.ink)
				text.TestID = "launcher-log-excerpt-" + strconv.Itoa(i)
				text.MaxLines, text.Style.LineHeight = 2, 22
				return text
			}))
		}
		rank, ok := ranks[v]
		if !ok {
			rank = -1
		}
		o.bindOrbitFocus(&b, step.ID, rank)
		rows.Children = append(rows.Children, b)
	}
	return rows
}
