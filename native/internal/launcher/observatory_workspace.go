//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) scrim(id string) core.Node {
	return core.Canvas{Class: "absolute inset-0", TestID: "launcher-observatory-dusk", Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, size core.Size) {
			w, h := float32(size.Width), float32(size.Height)
			shade := core.RGB(0x040c19)
			if o.contrast {
				shade = o.sheet
			}
			a, b := float32(.92), float32(.44)
			switch id {
			case atlas:
				a, b = .965, .935
			case ambient:
				a, b = .89, .58
			}
			if o.contrast {
				a, b = 1, 1
			}
			d.SetFillGradient(core.CanvasLinear(0, 0, w, 0, core.GradientStop{Color: shade.Faded(a)}, core.GradientStop{Offset: 1, Color: shade.Faded(b)})).BeginPath().Rect(0, 0, w, h).Fill()
			d.SetFillGradient(core.CanvasLinear(0, h*.61, 0, h, core.GradientStop{Color: shade.Faded(0)}, core.GradientStop{Offset: 1, Color: shade.Faded(.8)})).BeginPath().Rect(0, h*.61, w, h*.39).Fill()
			if id == replay || o.contrast {
				return
			}
			stars := rand.New(rand.NewPCG(58, 126))
			for i := range 3 {
				d.SetFillColor(o.ink.Faded(.16 + float32(i)*.12)).BeginPath()
				for range 145 / (i + 1) {
					r := .4 + .23*float32(i)
					d.Ellipse(w*stars.Float32(), h*stars.Float32(), r, r)
				}
				d.Fill()
			}
			if id == ambient {
				// A thin, tangential atmospheric limb along the bottom edge.
				r := w * 1.6
				x, y := w*.85, r+h*.69
				d.SetFillGradient(core.CanvasRadial(x, y, r-h*.25, x, y, r+h*.22,
					core.GradientStop{Color: shade.Faded(.72)}, core.GradientStop{Offset: .48, Color: o.tint.Faded(.21)},
					core.GradientStop{Offset: .53, Color: o.ink.Faded(.86)}, core.GradientStop{Offset: .56, Color: o.tint.Faded(.38)}, core.GradientStop{Offset: 1, Color: o.tint.Faded(0)})).BeginPath().Rect(0, 0, w, h).Fill()
			}
		}}
}

func (o observatory) workspace(size core.Size, id string, f orbitFrame, near *core.Signal[bool], hover func(bool)) core.Node {
	w, h := size.Width, size.Height
	margin := min(104, w*.055)
	title := hudLabel("", 13, ui.Medium, o.muted)
	title.ContentFunc = func() string {
		s := o.State()
		if s.Notice != "" {
			return s.Notice
		}
		if id == replay && s.Current().Root != "" {
			return o.names.Get()[s.Current().Root]
		}
		return fmt.Sprintf("符文星环   /   %02d 个活跃项目", len(s.Projects))
	}
	all := o.button("directory", "所有项目", o.command("directory"), glyph(lucide.Layers, 16, o.ink), hudLabel("所有项目", 14, ui.Semibold, o.ink))
	all.Class = "h-[38px] px-[9px] rounded-full"
	bar := core.Box("flex-1 flex-row items-center gap-[12px]", all, hudLabel("/", 13, ui.Medium, o.muted), title)
	waiting := core.Show{When: func() bool { return o.State().Waiting != "" }, Then: func(*core.Scope) core.Node {
		text := hudLabel("", 13, ui.Semibold, o.ink)
		text.ContentFunc = func() string { return o.State().Waiting }
		b := o.button("waiting", "查看待处理请求", o.command("waiting"), glyph(lucide.Bell, 16, o.live), text)
		b.Class = "flex-1 rounded-full"
		return o.desktopGlass(20, b)
	}}
	root := instrumentLayer(place(bar, margin-9, 20, w*.41, 44), place(waiting, w-margin-341, 22, 110, 40), place(o.dock(), w-margin-220, 20, 220, 44),
		place(o.modes(), w/2-149, h-58, 298, 44))
	if id == replay {
		root.Children = append(root.Children, place(o.railHistory(), margin, h-160, w-margin*2, 97))
	}
	if id == atlas {
		root.Children = append(root.Children, o.signals(size))
	}
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		page := o.menu.shown.Get()
		if page == "list" {
			switch id {
			case atlas:
				return o.projectTags(size, f, false)
			case ambient:
				return o.clock(cx, size, f, near, hover)
			default:
				return instrumentLayer(place(o.focus(), margin, h*.133, min(840, w*.392), h*.59), o.callout(f, w))
			}
		}
		width := min(610, max(392, w*.385))
		height := min(810, h-163)
		if id == replay {
			height = min(810, h-244)
		}
		if page == "settings" {
			height = min(399, height)
		}
		panel := place(o.sheetPanel(page, width, height), margin, 82, width, height)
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
	case "directory":
		return o.directory(height)
	case "settings":
		header := core.Box("h-[54px] flex-row items-center pl-[20px] pr-[7px]", hudLabel("监控设置", 16, ui.Semibold, o.ink), core.Box("flex-1"), o.desktopIcon("list", "关闭", lucide.X, "list"))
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
			header := core.Box("h-[56px] px-[9px] pl-[18px] flex-row items-center gap-[10px]", glyph(lucide.Workflow, 17, o.tint), hudLabel("实时工作流", 16, ui.Semibold, o.ink), core.Box("flex-1"), o.desktopIcon("list", "关闭", lucide.X, "list"))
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
	date := hudLabel("", 17, ui.Medium, o.muted)
	date.ContentFunc = func() string {
		t := now.Get()
		return t.Format("1月2日") + "  星期" + string([]rune("日一二三四五六")[t.Weekday()])
	}
	clock := hudLabel("", min(136, size.Width*.096), 300, o.ink)
	clock.ContentFunc = func() string { return now.Get().Format("15:04") }
	block := core.Box("flex-1 justify-center gap-[7px]", date, clock, core.Box("h-[15px]"), workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		return o.headline(p, true)
	}))
	projects := core.Show{When: near.Get, Then: func(*core.Scope) core.Node {
		return core.Dynamic(func(*core.Scope) core.Node {
			s := o.State()
			row := core.Box("flex-1 flex-row items-center justify-center gap-[6px]")
			for i, p := range s.Projects[:min(5, len(s.Projects))] {
				b := o.button("near-"+fmt.Sprint(i), p.Name, func() { o.enter(p.Root) }, hudLabel("●", 11, ui.Medium, sectorColor(i, len(s.Projects))), hudLabel(o.names.Get()[p.Root], 12, ui.Semibold, o.ink))
				b.Class = "h-[36px] shrink px-[10px] rounded-full"
				b.Style.Background = o.sheet.Faded(.78)
				b.OnMouseEnter = func(core.MouseEvent) { hover(true) }
				b.OnMouseLeave = func(core.MouseEvent) { hover(false) }
				row.Children = append(row.Children, b)
			}
			return row
		})
	}}
	return instrumentLayer(place(block, size.Width*.084, size.Height*.13, size.Width*.35, size.Height*.59), place(projects, f.x-size.Width*.27, f.y+f.d/2+8, size.Width*.54, 38))
}
