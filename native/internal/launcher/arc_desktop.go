//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Lay out the orbit first. Wider displays increase the diameter and panel
// width, not the distance between the controls and their subject.
type desktopLayout struct {
	x, y, diameter, wing, offset core.Points
	rows, maxRows                int
}

const desktopGraphChrome core.Points = 108

func arrangeDesktop(size core.Size) desktopLayout {
	w, h := size.Width, size.Height
	wing := min(452, max(342, w*.252))
	margin := min(40, w*.016)
	gap := min(64, w*.019)
	d := min(1100, h-184, w-2*(wing+margin+gap))
	pitch := core.Points(ringCards.pitch)
	maxRows := min(previewLimit, int((h-48-desktopGraphChrome)/pitch))
	rows := min(maxRows, min(8, max(6, int((d+32)/pitch)-1)))
	return desktopLayout{
		x: w / 2, y: h / 2, diameter: d, wing: wing,
		offset: (d+wing)/2 + gap, rows: rows, maxRows: maxRows,
	}
}

func (l desktopLayout) height(rows int) core.Points {
	return desktopGraphChrome + core.Points(rows)*core.Points(ringCards.pitch)
}

// The two wings share a baseline. Reserve two rows in standby and one
// more for each extra project. A bound task needs room for its recent
// visits even if the workflow itself has very few steps.
func (l desktopLayout) visibleRows(s State) int {
	p := s.Current()
	rows := 2
	if canPreview(p) {
		rows = 5
	}
	rows += max(0, len(s.Projects)-1)
	if canPreview(p) {
		rows = max(rows, len(p.Steps))
	}
	return min(l.rows, rows)
}

// Only the five visible surfaces may receive input. In particular neither
// the root nor the unpainted space beside the orbit is a drag target.
func (h hud) fullDesktop(size core.Size) core.Node {
	l := arrangeDesktop(size)
	h.page = "list"
	stage := func(id string, child core.Node, x, y, width, height, dx, dy core.Points) core.Node {
		v := h.menu.stage(id, child, .06, float64(dx), float64(dy), .963)
		v.Style = core.Style{Position: core.Absolute, Left: core.Pt(x - width/2), Top: core.Pt(y - height/2), Width: core.Pt(width), Height: core.Pt(height)}
		return v
	}
	edge := l.diameter/2 + 46
	return core.View{TestID: "launcher-desktop", Class: "w-full h-full", Children: []core.Node{
		stage("sky", h.desktopSky(l.diameter), l.x, l.y, l.diameter, l.diameter, 0, 0),
		stage("identity", h.desktopHeader(), l.x, l.y-edge, min(l.diameter, 404), 64, 0, 14),
		stage("controls", h.desktopControls(), l.x, l.y+edge, 344, 56, 0, -14),
		stage("projects", h.desktopProjects(l), l.x-l.offset, l.y, l.wing, l.height(l.rows), 18, 0),
		stage("workflow", h.desktopWorkflow(l), l.x+l.offset, l.y, l.wing, l.height(l.maxRows), -18, 0),
	}}
}

func (h hud) desktopGlass(radius core.Points, children ...core.Node) core.View {
	return core.View{Class: "flex-1 min-h-0 overflow-hidden", Style: h.surface(radius), OnFileDrop: h.Drop,
		Children: append([]core.Node{h.legibility(radius, .38, .40)}, children...)}
}

func (h hud) desktopHeader() core.Node {
	name := hudLabel("", 16, ui.Semibold, h.ink)
	name.TestID = "launcher-name"
	name.ContentFunc = func() string {
		s := h.State()
		if p := s.Current(); p.Root != "" {
			return h.names.Get()[p.Root]
		}
		return "弧光 · 全桌面"
	}
	meta := hudLabel("", 12, ui.Medium, h.muted)
	meta.TestID = "launcher-status"
	meta.ContentFunc = func() string {
		s := h.State()
		if p := s.Current(); s.Notice == "" && p.managed() {
			return activityLabel(p, managementLabel(p), "")
		}
		_, detail := h.summary(s)
		return detail
	}
	dot := core.View{Class: "w-[7px] h-[7px] rounded-full", StyleFunc: func() core.Style {
		return core.Style{Background: h.dot(h.State().Current())}
	}}
	status := core.Box("flex-1 min-w-0 gap-[4px]", name, core.Box("flex-row items-center gap-[7px]", dot, meta))
	waiting := core.Show{When: func() bool { return h.State().Waiting != "" }, Then: func(*core.Scope) core.Node {
		label := hudLabel("", 12, ui.Semibold, h.tint)
		label.ContentFunc = func() string { return h.State().Waiting }
		b := h.button("waiting", "查看待处理请求", h.command("waiting"), glyph(lucide.Bell, 15, h.tint), label)
		b.Class = "h-[44px] px-[12px] rounded-full"
		b.Style.Background = h.wash
		return b
	}}
	return h.desktopGlass(32, core.Box("flex-1 flex-row items-center pl-[9px] pr-[14px] gap-[12px]", h.stellarMark(48), status, waiting))
}

func (h hud) desktopControls() core.Node {
	control := func(id, title string, icon symbol) core.View {
		b := h.button(id, title, h.command(id), glyph(icon, 16, h.ink), hudLabel(title, 12, ui.Semibold, h.ink))
		b.Class = "flex-1 min-w-0 h-[44px] rounded-full"
		return b
	}
	settings := control("settings", "设置", lucide.Settings2)
	settings.Selected = func() bool { return h.menu.shown.Get() == "settings" }
	settings.Style.Selected = &core.Style{Background: h.selection}
	settings.OnPress = func(core.PressEvent) {
		if settings.Selected() {
			h.Act("list", "")
		} else {
			h.Act("settings", "")
		}
	}
	dock := core.Box("flex-1 flex-row items-center px-[6px]",
		control("home", "工作台", lucide.Monitor), settings,
		core.View{Class: "h-[18px] w-[1px]", Style: core.Style{Background: h.edge}},
		control("hide", "隐藏", lucide.EyeOff), control("compact", "收起", lucide.ChevronsUp))
	return h.desktopGlass(28, dock)
}
