//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) workspace(cx *core.Scope, size core.Size, f orbitFrame) core.Node {
	w, h := size.Width, size.Height
	tools := o.materialInk(cx)
	margin := replayMargin(w)
	brandW := min(w*.32, f.x-f.d/2-margin)
	waiting := core.Show{When: func() bool { return o.State().Waiting != "" }, Then: func(*core.Scope) core.Node {
		text := hudLabel("", 13, ui.Semibold, tools.ink)
		text.ContentFunc = func() string { return o.State().Waiting }
		b := tools.button("waiting", "查看待处理请求", o.command("waiting"), glyph(lucide.Bell, 16, tools.tint), text)
		b.Class = "flex-1 rounded-full"
		return tools.desktopGlass(20, b)
	}}
	waitX := w - margin - 341
	if o.Orbit != nil {
		waitX -= 136
	}
	root := instrumentLayer(
		place(o.masthead(), margin-9, 16, brandW, 44),
		place(waiting, waitX, 22, 110, 40),
		place(tools.dock(), w-margin-220, 20, 220, 44),
		o.replayPanels(size, f, margin),
	)
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		page := o.menu.shown.Get()
		if page == "directory" {
			return o.panelInk(cx).directory(cx, size, f, margin)
		}
		if page == "graph" && o.Canvas != nil {
			return o.expandedCanvas(cx, size)
		}
		if page != "graph" && page != "settings" {
			return nil
		}
		width := min(610, max(392, w*.385))
		const top = 82
		height := min(810, h-top-81)
		if page == "settings" {
			height = min(447, height)
		}
		panel := place(tools.sheetPanel(page, width, height), margin, top, width, height)
		phase := intro(cx, 170*time.Millisecond)
		panel.StyleFunc = func() core.Style {
			return core.Style{Opacity: core.Alpha(float32(phase())), Transform: core.Transform{TranslateX: core.Points(-12 * (1 - phase()))}}
		}
		return panel
	})
	root.Children = append(root.Children, content)
	return root
}

func (o observatory) sheetPanel(page string, width, height core.Points) core.Node {
	switch page {
	case "settings":
		header := core.Box("h-[54px] flex-row items-center pl-[20px] pr-[7px] gap-[8px]", hudLabel("监控设置", 16, ui.Semibold, o.ink),
			core.Box("flex-1"), core.Dynamic(o.panelPicker), o.desktopIcon("list", "关闭", lucide.X, "list"))
		return o.desktopGlass(24, header, o.settings())
	case "graph":
		return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
			header := core.Box("h-[56px] px-[9px] pl-[18px] flex-row items-center gap-[10px]", glyph(lucide.Workflow, 17, o.tint), hudLabel("实时工作流", 16, ui.Semibold, o.ink),
				core.Box("flex-1"), o.desktopIcon("list", "关闭", lucide.X, "list"))
			if !canPreview(p) {
				return o.desktopGlass(23, header, o.empty(p))
			}
			caption := core.Box("h-[27px] px-[18px]", hudLabel(previewCaption(p), 13, ui.Medium, o.muted))
			return o.desktopGlass(23, header, caption, core.Box("flex-1 items-center", o.graph(p, width-24, height-94)))
		})
	}
	return nil
}
