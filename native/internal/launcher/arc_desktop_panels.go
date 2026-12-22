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

func (h hud) desktopIcon(id, title string, icon symbol, command string) core.View {
	b := h.button(id, title, h.command(command), glyph(icon, 17, h.tint))
	b.Class = "w-[44px] h-[44px] rounded-full"
	b.Hint = title
	return b
}

func (h hud) desktopProjects(l desktopLayout) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		settings := core.NewMemo(cx, func() bool { return h.menu.shown.Get() == "settings" })
		capacity := core.NewMemo(cx, func() int {
			s := h.State()
			// Keep the selected row, project actions and four visits visible.
			// The rest of the height can expose older visits on larger displays.
			list := 104 + 66*max(0, len(s.Projects)-1)
			available := int(l.height(l.visibleRows(s))) - (58 + 50 + 48 + list)
			return max(4, available/visitHeight)
		})
		body := core.Dynamic(func(*core.Scope) core.Node {
			if settings.Get() {
				header := core.Box("h-[58px] flex-row items-center pl-[8px] gap-[6px]",
					h.desktopIcon("list", "返回监控项目", lucide.ArrowLeft, "list"), hudLabel("启动器设置", 16, ui.Semibold, h.ink))
				return h.desktopGlass(26, header, h.settings())
			}
			count := hudLabel("", 12, ui.Medium, h.muted)
			count.ContentFunc = func() string { return fmt.Sprintf("%d 个活跃项目", len(h.State().Projects)) }
			header := core.Box("h-[58px] flex-row items-center pl-[20px] pr-[8px] gap-[10px]",
				glyph(lucide.Layers, 18, h.tint), hudLabel("监控项目", 16, ui.Semibold, h.ink), core.Box("flex-1"), count,
				h.desktopIcon("add", "添加项目", lucide.Plus, "add"))
			trail := workflowView(func() Project { return h.State().Current() }, func(p Project) core.Node {
				return h.desktopTrail(p, capacity.Get())
			})
			return h.desktopGlass(26, header, h.list(), trail, h.footer())
		})
		slot := core.Box("w-full", body)
		slot.StyleFunc = func() core.Style {
			rows := l.visibleRows(h.State())
			if settings.Get() {
				rows = 5
			}
			return core.Style{Height: core.Pt(l.height(rows))}
		}
		return core.Box("flex-1 justify-center", slot)
	})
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
		b := h.button("visit-"+n, "查看"+title+"对话", func() { h.Act("visit", n) },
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

func (h hud) desktopWorkflow(l desktopLayout) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		page := core.NewMemo(cx, func() string {
			switch h.menu.shown.Get() {
			case "dialogue", "graph":
				return h.menu.shown.Get()
			}
			return "list"
		})
		visible := core.NewMemo(cx, func() int { return l.visibleRows(h.State()) })
		return core.Dynamic(func(*core.Scope) core.Node {
			var content core.Node
			rows := visible.Get()
			if page.Get() == "dialogue" {
				title := hudLabel("", 16, ui.Semibold, h.ink)
				title.ContentFunc = h.dialogueTitle
				host := hudLabel("", 12, ui.Semibold, h.tint)
				host.ContentFunc = func() string {
					return activityLabel(Project{Host: h.State().Dialogue.Host}, "", "")
				}
				header := core.Box("h-[58px] flex-row items-center pl-[8px] pr-[20px] gap-[8px]",
					h.desktopIcon("back", "返回工作流", lucide.ArrowLeft, "back"), title, core.Box("flex-1"), host)
				content = h.desktopGlass(26, header, h.dialoguePanel())
			} else {
				expanded := page.Get() == "graph"
				if expanded {
					rows = l.maxRows
				}
				content = workflowView(func() Project { return h.State().Current() }, func(p Project) core.Node {
					return h.desktopGraph(l, p, rows, expanded)
				})
			}
			slot := core.Box("w-full", content)
			slot.Style.Height = core.Pt(l.height(rows))
			return core.Box("flex-1 justify-center", slot)
		})
	})
}

func (h hud) desktopGraph(l desktopLayout, p Project, rows int, expanded bool) core.Node {
	header := core.Box("h-[58px] flex-row items-center pl-[20px] pr-[8px] gap-[10px]",
		glyph(lucide.Workflow, 18, h.tint), hudLabel("实时工作流", 16, ui.Semibold, h.ink), core.Box("flex-1"))
	if expanded {
		header.Children = append(header.Children, h.desktopIcon("zoom", "恢复工作流大小", lucide.Minimize2, "list"))
	} else if canPreview(p) && len(p.Steps) > rows && l.maxRows > rows {
		header.Children = append(header.Children, h.desktopIcon("zoom", "展开工作流", lucide.Maximize2, "graph"))
	}
	if !canPreview(p) {
		body := h.empty(p)
		if p.Root == "" {
			body = core.Box("flex-1 items-center justify-center gap-[10px]", glyph(lucide.Orbit, 32, h.tint),
				hudLabel("等待工作流", 14, ui.Semibold, h.ink), hudLabel("会话进入 SpecRune 任务后自动绘制步骤", 12, ui.Medium, h.muted))
		}
		return h.desktopGlass(26, header, body)
	}
	caption := core.Box("h-[24px] px-[20px]", hudLabel(previewCaption(p), 13, ui.Medium, h.muted))
	chart := h.graph(p, l.wing-20, core.Points(rows)*core.Points(ringCards.pitch)+8)
	return h.desktopGlass(26, header, caption, core.Box("flex-1 items-center", chart))
}
