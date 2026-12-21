//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The instrument and its two satellites have independent glass surfaces.
// Nothing paints the window root: empty space belongs to the desktop.
type desktopLayout struct {
	x, y, diameter, wing, offset, available core.Points
}

func arrangeDesktop(size core.Size) desktopLayout {
	w, h := size.Width, size.Height
	wing := min(426, max(346, w*.256))
	d := min(740, h-224, h*.68, w-2*wing-96)
	offset := min((w-wing)/2-22, d*.75+wing*.68)
	return desktopLayout{x: w / 2, y: h / 2, diameter: d, wing: wing, offset: offset, available: h - 84}
}

func (h hud) fullDesktop(size core.Size) core.Node {
	l := arrangeDesktop(size)
	stage := func(id string, child core.Node, x, y, width, height, dx, dy core.Points) core.Node {
		v := h.menu.stage(id, child, .06, float64(dx), float64(dy), .963)
		v.Style = core.Style{Position: core.Absolute, Left: core.Pt(x - width/2), Top: core.Pt(y - height/2), Width: core.Pt(width), Height: core.Pt(height)}
		return v
	}
	headerW := min(484, l.diameter+18)
	spacing := (l.diameter / 2) + min(84, (size.Height-l.diameter)/4)
	return core.View{TestID: "launcher-desktop", Class: "w-full h-full", Children: []core.Node{
		h.bridges(l),
		stage("dial", h.instrument(l.diameter), l.x, l.y, l.diameter, l.diameter, 0, 0),
		stage("identity", h.desktopHeader(), l.x, l.y-spacing, headerW, 64, 0, 14),
		stage("controls", h.desktopControls(), l.x, l.y+spacing, 354, 56, 0, -14),
		stage("projects", h.projectStation(l), l.x-l.offset, l.y, l.wing, l.available, 18, 0),
		stage("workflow", h.workflowStation(l), l.x+l.offset, l.y, l.wing, l.available, -18, 0),
	}}
}

func (h hud) bridges(l desktopLayout) core.Node {
	gap := l.offset - (l.diameter+l.wing)/2
	return core.Canvas{Class: "absolute left-0 right-0", Style: core.Style{PointerEvents: core.PointerEventsNone, Top: core.Pt(l.y - 32), Height: core.Pt(64)}, Draw: func(d *core.Drawing, _ core.Size) {
		for _, sign := range []float32{-1, 1} {
			x0 := float32(l.x) + sign*float32(l.diameter*.495)
			x1 := x0 + sign*float32(gap)
			delta := min(21, float32(gap)*.28)
			d.SetStrokeColor(h.tint.Faded(.68)).SetLineWidth(1).BeginPath().MoveTo(x0, 32).LineTo(x1-sign*delta*2, 32).LineTo(x1-sign*delta, 32-sign*delta).LineTo(x1, 32-sign*delta).Stroke()
			d.SetFillColor(h.tint).BeginPath().Ellipse(x0, 32, 2.5, 2.5).Fill()
			d.SetFillColor(h.tint).BeginPath().Ellipse(x1, 32-sign*delta, 2.5, 2.5).Fill()
		}
	}}
}

func (h hud) desktopHeader() core.Node {
	name := hudLabel("", 17, ui.Semibold, h.ink)
	name.TestID = "launcher-name"
	name.ContentFunc = func() string {
		s := h.State()
		if s.Notice != "" {
			return s.Notice
		}
		if p := s.Current(); p.Root != "" {
			return h.names.Get()[p.Root]
		}
		return "工作流监控"
	}
	bar := core.Box("flex-1 flex-row items-center pl-[9px] pr-[14px] gap-[12px]", h.legibility(32, .46, .58), h.arcMark(48),
		core.Box("flex-1 min-w-0 gap-[3px]", hudLabel("弧光   /   WORKFLOW  LITE", 10, ui.Semibold, h.tint), name))
	bar.Style = h.surface(32)
	bar.OnFileDrop = h.Drop
	bar.Children = append(bar.Children, core.Show{When: func() bool { return h.State().Waiting != "" }, Then: func(*core.Scope) core.Node {
		label := hudLabel("", 12, ui.Semibold, h.tint)
		label.ContentFunc = func() string { return h.State().Waiting }
		b := h.button("waiting", "查看待处理请求", h.command("waiting"), glyph(lucide.Bell, 15, h.tint), label)
		b.Class = "h-[44px] px-[8px] rounded-full"
		return b
	}})
	close := h.button("compact", "收起桌面监控", h.command("compact"), glyph(lucide.ChevronsUp, 16, h.ink), hudLabel("收起", 12, ui.Semibold, h.ink))
	close.Class = "h-[44px] px-[10px] rounded-full"
	close.Style.Background = h.wash
	bar.Children = append(bar.Children, close)
	return bar
}

func (h hud) desktopControls() core.Node {
	return core.Box("flex-1 flex-row items-center justify-center gap-[10px]",
		h.orb("home", "打开工作台", lucide.Monitor, 48, false),
		h.orb("list", "监控项目", lucide.Layers, 48, h.page == "list"),
		h.orb("add", "添加项目", lucide.Plus, 56, false),
		h.orb("graph", "展开工作流", lucide.Workflow, 48, h.page == "graph"),
		h.orb("settings", "启动器设置", lucide.Settings2, 48, h.page == "settings"),
		h.orb("hide", "隐藏桌面监控", lucide.EyeOff, 48, false))
}

func (h hud) projectStation(l desktopLayout) core.Node {
	slot := core.Box("w-full", h.panel())
	slot.StyleFunc = func() core.Style {
		s := h.State()
		height := core.Points(220)
		if n := len(s.Projects); n > 0 {
			height += core.Points(min(6, n-1)) * 68
			if canPreview(s.Current()) {
				height += 82
			}
		}
		if h.page == "settings" {
			height = 424
		}
		return core.Style{Height: core.Pt(min(l.available, height))}
	}
	return core.Box("flex-1 justify-center", slot)
}

func (h hud) workflowStation(l desktopLayout) core.Node {
	closeUp := h.page == "graph"
	// Fit a whole number of cards, including the current step. Preserve the
	// same scrollable graph when the user asks for a taller preview.
	maxRows := min(previewLimit, int((l.available-112)/core.Points(stepPitch)))
	rows := min(maxRows-1, max(3, int((l.diameter-66)/core.Points(stepPitch))))
	body := workflowView(func() Project { return h.State().Current() }, func(p Project) core.Node {
		header := core.Box("h-[54px] flex-row items-center pl-[20px] pr-[8px] gap-[10px]",
			glyph(lucide.Workflow, 18, h.tint), hudLabel("实时工作流", 16, ui.Semibold, h.ink), core.Box("flex-1"))
		frame := core.View{Class: "w-full overflow-hidden", Style: h.surface(26), OnFileDrop: h.Drop, Children: []core.Node{h.legibility(26, .37, .48)}}
		if !canPreview(p) {
			frame.Style.Height = core.Pt(192)
			content := h.empty(p)
			if p.Root == "" {
				content = core.Box("flex-1 items-center justify-center gap-[8px] pb-[20px]", glyph(lucide.Workflow, 30, h.tint),
					hudLabel("等待工作流", 14, ui.Semibold, h.ink), hudLabel("会话进入 SpecRune 任务后自动绘制步骤", 12, ui.Medium, h.muted))
			}
			frame.Children = append(frame.Children, header, content)
			return frame
		}
		visible := min(rows, len(p.Steps))
		if closeUp {
			visible = min(maxRows, len(p.Steps))
		}
		if len(p.Steps) > rows || closeUp {
			command, title, icon := "graph", "展开工作流", lucide.Maximize2
			if closeUp {
				command, title, icon = "list", "恢复工作流大小", lucide.Minimize2
			}
			toggle := h.button("zoom", title, h.command(command), glyph(icon, 16, h.tint))
			toggle.Class = "w-[44px] h-[44px] rounded-full"
			header.Children = append(header.Children, toggle)
		}
		height := core.Points(visible)*core.Points(stepPitch) + 8
		frame.Style.Height = core.Pt(height + 104)
		frame.Children = append(frame.Children, header, core.Box("flex-1 items-center gap-[10px]", core.Box("h-[22px] w-full justify-center items-center px-[20px]", hudLabel(previewCaption(p), 13, ui.Medium, h.muted)), h.graph(p, l.wing-28, height)))
		return frame
	})
	return core.Box("flex-1 justify-center", body)
}
