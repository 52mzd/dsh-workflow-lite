//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func inspectable(p Project, id string) bool {
	return canPreview(p) && p.Ref != "" && p.Generation != "" && p.Status != "offline" && slices.ContainsFunc(p.Steps, func(s Step) bool { return s.ID == id })
}

func visitTime(p Project, i int) string {
	if i >= 0 && i < len(p.Recent) && len(p.RecentAt) == len(p.Recent) && p.RecentAt[i] > 0 {
		return time.UnixMilli(p.RecentAt[i]).Format("15:04:05")
	}
	return ""
}

func (o observatory) headline(p Project, small bool) core.Node {
	title := p.Task
	if title == "" {
		title = o.names.Get()[p.Root]
	}
	if title == "" {
		title = "等待活跃会话"
	}
	step := stageLabel(p, true)
	if step == "" {
		step = hint(p)
	}
	if p.Root == "" {
		step = "开始 Codex 或 DSH 对话后自动显示"
	}
	name := hudLabel(title, 36, ui.Semibold, o.ink)
	name.TestID = "launcher-name"
	name.MaxLines = 2
	name.AdjustsFontSizeToFit, name.MinimumFontScale = true, .7
	if small {
		name.Style.FontSize = 24
		b := o.button("now", "查看当前项目", func() { o.enter(p.Root) }, name, glyph(lucide.ArrowUpRight, 17, o.tint))
		b.Class = "h-[55px] rounded-[12px]"
		b.Style.JustifyContent = core.JustifyStart
		return core.Box("gap-[6px]", hudLabel("NOW    /    "+o.names.Get()[p.Root], 12, ui.Medium, o.muted), b, hudLabel(activityLabel(p, "", step), 15, ui.Medium, o.live))
	}
	meta := activityLabel(p, statusLabel(p), visitTime(p, len(p.Recent)-1))
	if p.Root == "" {
		meta = "SPECRUNE   /   符文星环"
	}
	sub := hudLabel(meta, 14, ui.Medium, o.muted)
	sub.TestID = "launcher-status"
	status := core.Box("flex-row items-center gap-[10px]", core.View{Class: "w-[8px] h-[8px] rounded-full", Style: core.Style{Background: o.dot(p)}}, sub)
	return core.Box("gap-[18px]", status, name, hudLabel(step, 19, ui.Semibold, o.live))
}

func (o observatory) callout(f orbitFrame, w core.Points) core.Node {
	return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		if !canPreview(p) || p.Status == "offline" || p.Current == "" {
			return nil
		}
		x, y := f.x-f.d*.395, f.y-f.d*.14
		width := min(185, x-w*.443-48)
		if width < 65 {
			return nil
		}
		title := stageLabel(p, true)
		b := o.button("callout", title, func() { o.Act("step", p.Current) }, hudLabel(title, 14, ui.Semibold, o.live))
		b.Class = "flex-1 rounded-full"
		b.Disabled = func() bool { return !inspectable(p, p.Current) }
		b.Style.JustifyContent = core.JustifyEnd
		return instrumentLayer(leader(x-42, y-38, x, y, o.live), place(b, x-width-48, y-57, width, 38))
	})
}

func (o observatory) focus() core.Node {
	return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		block := core.Box("flex-1 min-h-0 justify-center gap-[18px]", o.headline(p, false))
		if canPreview(p) {
			count := hudLabel(completion(p).label(), 15, ui.Semibold, o.ink)
			count.TestID = "launcher-arc-count"
			stats := core.Box("flex-row gap-[9px] items-center", count, hudLabel(fmt.Sprintf("步骤完成     /     %d 次执行记录", len(p.Recent)), 14, ui.Medium, o.muted))
			controls := core.Box("flex-row gap-[16px]")
			conversation := o.button("conversation", "步骤对话", func() { o.Act("step", focusStep(p).ID) }, glyph(lucide.MessagesSquare, 16, o.live), hudLabel("步骤对话", 14, ui.Semibold, o.live))
			conversation.Disabled = func() bool { return !inspectable(p, focusStep(p).ID) }
			conversation.Style.Disabled = &core.Style{Opacity: core.Alpha(.47), Cursor: core.CursorDefault}
			graph := o.button("graph", "查看流程图", o.command("graph"), glyph(lucide.Workflow, 16, o.tint), hudLabel("查看流程图", 14, ui.Semibold, o.tint))
			for _, b := range []core.View{conversation, graph} {
				b.Class = "h-[42px] px-[10px] rounded-[9px]"
				b.Style.Borders, b.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
				controls.Children = append(controls.Children, b)
			}
			block.Children = append(block.Children, stats, controls)
		}
		if p.Root != "" && !p.Temporary {
			block.Children = append(block.Children, o.footer())
		}
		if p.Temporary {
			block.Children = append(block.Children, hudLabel("临时项目 · 只读", 12, ui.Medium, o.muted))
		}
		return block
	})
}

func (o observatory) railHistory() core.Node {
	return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		if !canPreview(p) || len(p.Recent) == 0 {
			return nil
		}
		all := o.button("history", "全部执行记录", o.command("directory"), hudLabel(fmt.Sprintf("最近执行     /     全部 %d 次", len(p.Recent)), 12, ui.Semibold, o.muted), glyph(lucide.ChevronUp, 13, o.muted))
		all.Class = "h-[30px] px-[8px] rounded-full"
		row := core.Box("flex-1 flex-row")
		first := max(0, len(p.Recent)-4)
		for i := first; i < len(p.Recent); i++ {
			step := p.Recent[i]
			tone := o.ink
			if i == len(p.Recent)-1 {
				tone = o.live
			}
			dot := core.View{Class: "w-[11px] h-[11px] rounded-full", Style: core.Style{BorderColor: tone, BorderWidth: 1, Background: o.sheet}}
			if i == len(p.Recent)-1 {
				dot.Style.Background = tone
			}
			marker := core.Box("flex-row items-center", dot)
			if i != len(p.Recent)-1 {
				marker.Children = append(marker.Children, core.View{Class: "h-[1px] flex-1", Style: core.Style{Background: o.muted.Faded(.48)}})
			}
			title := step.ID + " " + stepTitle(step)
			n := strconv.Itoa(i)
			b := o.button("visit-"+n, "查看"+title+"对话", func() { o.Act("visit", n) }, core.Box("flex-1 gap-[5px]", marker, hudLabel(title, 15, ui.Semibold, tone), hudLabel(visitTime(p, i), 12, ui.Medium, o.muted)))
			b.Disabled = func() bool { return !inspectable(p, step.ID) }
			b.Class = "flex-1 min-w-0 h-[66px] rounded-[10px]"
			b.Selected = func() bool {
				s := o.State()
				return s.Page == "dialogue" && s.Dialogue.StepID == step.ID && s.Dialogue.At > 0 && len(p.RecentAt) == len(p.Recent) && p.RecentAt[i] == s.Dialogue.At
			}
			b.Style.Selected = &core.Style{Background: o.selection}
			if i == len(p.Recent)-1 && i != first {
				b.Class = "w-[135px] h-[66px] rounded-[10px]"
			}
			row.Children = append(row.Children, b)
		}
		return core.Box("flex-1 pl-[6px]", core.Box("flex-row", all), row)
	})
}

// Each cell represents one recorded visit, aligned with the most recent
// observation on the right. Repeated reviews keep their original position.
func (o observatory) signals(size core.Size) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		projects := o.State().Projects
		if len(projects) == 0 {
			return nil
		}
		feed := core.Box("flex-1 justify-end gap-[5px]", hudLabel("SIGNAL FEED   /   最近执行", 11, ui.Semibold, o.muted))
		grid := core.Box("flex-1 justify-end gap-[3px]", hudLabel("ACTIVITY   /   步骤轨迹", 11, ui.Semibold, o.muted))
		for i, p := range projects[:min(len(projects), 6)] {
			tone := sectorColor(i, len(projects))
			row := core.Box("flex-row items-center gap-[3px]", core.Box("w-[77px]", hudLabel(o.names.Get()[p.Root], 10, ui.Medium, tone)))
			for j := len(p.Recent) - 12; j < len(p.Recent); j++ {
				c := o.wash
				if j >= 0 {
					c = tone.Faded(.55)
					if j == len(p.Recent)-1 {
						c = tone
					}
				}
				row.Children = append(row.Children, core.View{Class: "w-[8px] h-[8px]", Style: core.Style{Background: c}})
			}
			grid.Children = append(grid.Children, row)
			if i < 3 {
				feed.Children = append(feed.Children, hudLabel(visitTime(p, len(p.Recent)-1)+"   "+p.Name+"   "+stageLabel(p, true), 12, ui.Medium, tone))
			}
		}
		return instrumentLayer(place(feed, 40, size.Height-128, min(330, size.Width*.24), 101), place(grid, size.Width-260, size.Height-140, 227, 113))
	})
}
