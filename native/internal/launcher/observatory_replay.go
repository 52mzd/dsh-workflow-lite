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

func (o observatory) headline(p Project, size core.Size, small bool) core.Node {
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
	name := o.lettering(title, min(64, size.Width*.032, size.Height*.06), ui.Semibold, o.ink)
	name.TestID = "launcher-name"
	name.MaxLines = 2
	name.AdjustsFontSizeToFit, name.MinimumFontScale = true, .75
	if small {
		name.Style.FontSize = min(32, size.Width*.021)
		b := o.button("now", "查看当前项目", func() {
			if p.Root == "" {
				o.Act("directory", "")
				return
			}
			o.enter(p.Root)
		}, name, glyph(lucide.ArrowUpRight, 17, o.tint))
		b.Class = "h-[62px] rounded-[12px]"
		b.Style.JustifyContent = core.JustifyStart
		divider := core.View{Class: "flex-1 h-[1px]", Style: core.Style{Background: o.muted.Faded(.4)}}
		label := core.Box("flex-row gap-[12px] items-center", o.lettering("NOW", 12, ui.Medium, o.muted), divider, o.lettering(o.names.Get()[p.Root], 13, ui.Medium, o.muted))
		return core.Box("gap-[6px]", label, b, o.lettering(activityLabel(p, "", step), 15, ui.Medium, o.live))
	}
	sub := o.lettering(statusLabel(p), 16, ui.Semibold, o.dot(p))
	sub.TestID = "launcher-status"
	meta := activityLabel(p, "", visitTime(p, len(p.Recent)-1))
	if p.Root == "" {
		sub.Content = "符文星环"
		meta = "SPECRUNE RING"
	}
	status := core.Box("flex-row items-center gap-[12px]", o.beacon(o.dot(p)), sub, o.lettering(meta, 14, ui.Medium, o.ink))
	stage := o.lettering(step, min(27, size.Width*.016), ui.Medium, o.live)
	stage.Style.LetterSpacingEm = .035
	return core.Box("gap-[18px]", status, name, stage)
}

func (o observatory) callout(f orbitFrame, size core.Size) core.Node {
	return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		if !canPreview(p) || p.Status == "offline" || p.Current == "" {
			return nil
		}
		const width, height = 122, 35
		// The current step label is tied to the orbit as it rotates.
		// Update only its position and the short connector.
		anchor := func() (core.Points, core.Points, core.Points, core.Points) {
			x, y := o.orbitPoint(p.Current, f, f.x-f.d*.395, f.y-f.d*.14)
			left := x + 32
			if x < f.x {
				left = x - 32 - width
			}
			left = min(size.Width-width-18, max(size.Width*.437, left))
			top := y + 26
			if y < f.y {
				top = y - height - 26
			}
			top = min(size.Height-172-height, max(78, top))
			return x, y, left, top
		}
		title := stageLabel(p, true)
		b := o.button("callout", title, func() { o.Act("step", p.Current) }, o.lettering(title, 14, ui.Semibold, o.live))
		b.Class = "flex-1 rounded-full"
		b.Disabled = func() bool { return !inspectable(p, p.Current) }
		tag := place(b, 0, 0, width, height)
		tag.StyleFunc = func() core.Style {
			_, _, left, top := anchor()
			return core.Style{Transform: core.Transform{TranslateX: left, TranslateY: top}}
		}
		line := core.Canvas{Class: "absolute inset-0", TestID: "launcher-projected-step", Style: core.Style{PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, _ core.Size) {
			x, y, left, top := anchor()
			end := left
			if x > left+width/2 {
				end += width
			}
			drawLead(d, x, y, end, top+height/2, (x+end)/2, o.live, false)
		}}
		return instrumentLayer(line, tag)
	})
}

func (o observatory) focus(size core.Size) core.Node {
	return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		block := core.Box("min-h-0 gap-[18px]", o.headline(p, size, false))
		if canPreview(p) {
			count := o.lettering(completion(p).label(), 15, ui.Semibold, o.ink)
			count.TestID = "launcher-arc-count"
			stats := core.Box("flex-row gap-[9px] items-center", count, o.lettering(fmt.Sprintf("步骤完成     /     %d 次执行记录", len(p.Recent)), 14, ui.Medium, o.muted))
			controls := core.Box("flex-row gap-[16px]")
			conversation := o.button("conversation", "步骤对话", func() { o.Act("step", focusStep(p).ID) }, o.lettering("步骤对话", 15, ui.Semibold, o.live), glyph(lucide.ArrowUpRight, 15, o.live))
			conversation.Disabled = func() bool { return !inspectable(p, focusStep(p).ID) }
			conversation.Style.Disabled = &core.Style{Opacity: core.Alpha(.47), Cursor: core.CursorDefault}
			graph := o.button("graph", "查看流程图", o.command("graph"), o.lettering("查看流程图", 15, ui.Semibold, o.live), glyph(lucide.ArrowUpRight, 15, o.live))
			for _, b := range []core.View{conversation, graph} {
				b.Class = "h-[36px] px-[3px] rounded-[4px]"
				b.Style.Borders, b.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
				controls.Children = append(controls.Children, b)
			}
			block.Children = append(block.Children, stats, controls)
		}
		if p.Root != "" && !p.Temporary {
			block.Children = append(block.Children, core.Box("h-[50px]", o.desktopGlass(18, o.footer())))
		}
		if p.Temporary {
			block.Children = append(block.Children, o.lettering("临时项目 · 只读", 12, ui.Medium, o.muted))
		}
		return core.Box("flex-1 min-h-0 justify-center", block)
	})
}

func (o observatory) railHistory() core.Node {
	return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		if !canPreview(p) || len(p.Recent) == 0 {
			return nil
		}
		all := o.button("history", "全部执行记录", o.command("directory"), o.lettering("最近执行", 14, ui.Semibold, o.ink), o.lettering(fmt.Sprintf("  全部 %d 次", len(p.Recent)), 12, ui.Medium, o.muted), glyph(lucide.ChevronUp, 13, o.muted))
		all.Class = "h-[30px] px-[8px] rounded-full"
		row := core.Box("flex-1 flex-row justify-between")
		if len(p.Recent) > 1 {
			row.Children = append(row.Children, core.View{Class: "absolute top-[10px] left-[12px] right-[142px] h-[1px]", Style: core.Style{Background: o.ink.Faded(.68), Shadows: []core.BoxShadow{{Blur: 3, Color: o.sheet}}, PointerEvents: core.PointerEventsNone}})
		}
		first := max(0, len(p.Recent)-4)
		for i := first; i < len(p.Recent); i++ {
			step := p.Recent[i]
			tone := o.ink
			if i == len(p.Recent)-1 {
				tone = o.live
			}
			dot := core.View{Class: "w-[13px] h-[13px] rounded-full", Style: core.Style{BorderColor: tone, BorderWidth: 1, Background: o.sheet}}
			if i == len(p.Recent)-1 {
				dot.Style.Background = tone
				dot.Style.Shadows = []core.BoxShadow{{Blur: 9, Spread: 1, Color: tone.Faded(.72)}}
			}
			title := step.ID + " " + stepTitle(step)
			n := strconv.Itoa(i)
			b := o.button("visit-"+n, "查看"+title+"对话", func() { o.Act("visit", n) }, core.Box("flex-1 gap-[5px]", dot, o.lettering(title, 16, ui.Semibold, tone), o.lettering(activityLabel(p, "", visitTime(p, i)), 12, ui.Medium, o.muted)))
			b.Disabled = func() bool { return !inspectable(p, step.ID) }
			b.Class = "w-[154px] min-w-0 h-[66px] px-[6px] rounded-[10px]"
			b.Selected = func() bool {
				s := o.State()
				return s.Page == "dialogue" && s.Dialogue.StepID == step.ID && s.Dialogue.At > 0 && len(p.RecentAt) == len(p.Recent) && p.RecentAt[i] == s.Dialogue.At
			}
			b.Style.Selected = &core.Style{Background: o.selection}
			row.Children = append(row.Children, b)
		}
		return core.Box("flex-1 pl-[6px]", core.Box("flex-row", all), row)
	})
}
