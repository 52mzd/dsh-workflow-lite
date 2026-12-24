//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) workspace(cx *core.Scope, size core.Size, id string, f orbitFrame, near *core.Signal[bool], hover func(bool)) core.Node {
	w, h := size.Width, size.Height
	tools := o.materialInk(cx)
	margin := min(90, w*.038)
	brandW, brandH := min(298, w*.182), min(112, w*.068+16)
	if id == replay {
		margin = replayMargin(w)
		brandW, brandH = min(w*.32, f.x-f.d/2-margin), 44
	}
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
	root := instrumentLayer(place(o.masthead(id, w), margin-9, 16, brandW, brandH), place(waiting, waitX, 22, 110, 40), place(tools.dock(), w-margin-220, 20, 220, 44),
		place(tools.modes(), w/2-149, h-58, 298, 44))
	if id == replay {
		root.Children = append(root.Children, o.replayPanels(size, f, margin))
	}

	content := core.Dynamic(func(cx *core.Scope) core.Node {
		page := o.menu.shown.Get()
		if page == "directory" {
			return o.panelInk(cx).directory(cx, size, f, margin)
		}
		if id == replay && page == "graph" && o.Canvas != nil {
			return o.expandedCanvas(cx, size)
		}
		if id == replay && (page == "list" || page == "dialogue") {
			return nil
		}
		if page == "list" {
			switch id {
			case atlas:
				return instrumentLayer(o.signals(size), o.projectTags(size, f))
			case ambient:
				return o.clock(cx, size, f, near, hover)
			}
		}
		width := min(610, max(392, w*.385))
		top := max(82, brandH+24)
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
	case "dialogue":
		title := hudLabel("", 16, ui.Semibold, o.ink)
		title.ContentFunc = o.dialogueTitle
		host := hudLabel("", 12, ui.Medium, o.muted)
		host.ContentFunc = func() string { return activityLabel(Project{Host: o.State().Dialogue.Host}, "", "") }
		header := core.Box("h-[56px] flex-row items-center px-[7px] gap-[7px]", o.desktopIcon("back", "返回", lucide.ArrowLeft, "back"), title, host, core.Box("flex-1"), o.desktopIcon("graph", "查看流程图", lucide.Workflow, "graph"), o.desktopIcon("list", "关闭", lucide.X, "list"))
		return o.desktopGlass(23, header, o.dialoguePanel())
	case "graph":
		return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
			header := core.Box("h-[56px] px-[9px] pl-[18px] flex-row items-center gap-[10px]", glyph(lucide.Workflow, 17, o.tint), hudLabel("实时工作流", 16, ui.Semibold, o.ink), core.Box("flex-1"))
			if id := focusStep(p).ID; inspectable(p, id) && o.mode.Get() != replay {
				chat := o.button("conversation", "查看当前步骤对话", func() { o.Act("step", id) }, glyph(lucide.MessagesSquare, 15, o.tint), hudLabel("步骤对话", 13, ui.Medium, o.tint))
				chat.Class = "h-[36px] px-[8px] rounded-full"
				header.Children = append(header.Children, chat)
			}
			header.Children = append(header.Children, o.desktopIcon("list", "关闭", lucide.X, "list"))
			if !canPreview(p) {
				return o.desktopGlass(23, header, o.empty(p))
			}
			caption := core.Box("h-[27px] px-[18px]", hudLabel(previewCaption(p), 13, ui.Medium, o.muted))
			return o.desktopGlass(23, header, caption, core.Box("flex-1 items-center", o.graph(p, width-24, height-94)))
		})
	}
	return nil
}

// The clock changes on the minute. It never rebuilds the sky or repolls the host.
func (o observatory) clock(cx *core.Scope, size core.Size, f orbitFrame, near *core.Signal[bool], hover func(bool)) core.Node {
	now := core.NewSignal(cx, cx.WallTime())
	cx.Effect(func() {
		at := now.Get()
		cx.AfterFunc(time.Minute-at.Sub(at.Truncate(time.Minute)), func() { now.Set(cx.WallTime()) })
	})
	date := o.lettering("", min(22, size.Width*.014), ui.Medium, o.ink)
	date.Style.LetterSpacingEm = .075
	date.ContentFunc = func() string {
		t := now.Get()
		return t.Format("1月2日") + "  星期" + string([]rune("日一二三四五六")[t.Weekday()])
	}
	clock := o.lettering("", min(160, size.Width*.098, size.Height*.18), 200, o.ink)
	clock.Style.LetterSpacingEm = -.04
	clock.Style.FontFeatures = map[string]int{"tnum": 1}
	clock.ContentFunc = func() string { return now.Get().Format("15:04") }
	block := core.Box("flex-1 justify-center gap-[7px]", core.Box("gap-[7px]", date, clock), core.Box("h-[15px]"), workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		return o.headline(p, size)
	}))
	hint := core.Show{When: func() bool { return !near.Get() }, Then: func(*core.Scope) core.Node {
		return core.View{Class: "flex-row items-center justify-center gap-[7px]", PointerEvents: core.PointerEventsNone, Children: []core.Node{
			glyph(lucide.MousePointer2, 14, o.muted), o.lettering("靠近星环展开  ·  点击星团进入项目", 12, ui.Medium, o.muted)}}
	}}
	projects := core.Show{When: near.Get, Then: func(cx *core.Scope) core.Node {
		phase := intro(cx, 200*time.Millisecond)
		return core.Dynamic(func(*core.Scope) core.Node {
			s := o.State()
			row := core.Box("flex-row items-center justify-center gap-[6px]")
			for i, p := range s.Projects[:min(5, len(s.Projects))] {
				b := o.button("near-"+fmt.Sprint(i), p.Name, func() { o.enter(p.Root) }, o.beacon(o.projectInk(p)), o.orbitText(p, p.Root, o.names.Get()[p.Root], 13, ui.Semibold, o.ink))
				b.Class = "h-[34px] shrink px-[9px] rounded-full"
				b.OnMouseEnter = func(core.MouseEvent) { hover(true) }
				b.OnMouseLeave = func(core.MouseEvent) { hover(false) }
				o.bindOrbitFocus(&b, p.Root, -1)
				row.Children = append(row.Children, b)
			}
			t := o.lettering(fmt.Sprintf("%02d 个项目", len(s.Projects)), 12, ui.Medium, o.ink)
			all := o.button("near-all", "所有项目", o.command("directory"), t, glyph(lucide.ChevronDown, 12, o.muted))
			all.Class = "px-[9px] h-[24px] rounded-full"
			all.OnMouseEnter = func(core.MouseEvent) { hover(true) }
			all.OnMouseLeave = func(core.MouseEvent) { hover(false) }
			reveal := core.Box("flex-1", core.Box("items-center", all), row)
			reveal.PointerEvents = core.PointerEventsBoxNone
			reveal.StyleFunc = func() core.Style {
				return core.Style{Opacity: core.Alpha(float32(phase())), Transform: core.Transform{TranslateY: core.Points((1 - phase()) * 8)}}
			}
			return reveal
		})
	}}
	return instrumentLayer(place(block, size.Width*.092, size.Height*.145, size.Width*.325, size.Height*.59),
		place(hint, f.x-132, f.y+f.d*.31+28, 264, 24),
		place(projects, f.x-size.Width*.27, min(f.y+f.d/2+6, size.Height-121), size.Width*.54, 58))
}
