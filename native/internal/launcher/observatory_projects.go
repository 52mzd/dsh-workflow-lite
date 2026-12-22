//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (o observatory) peekHover(in bool) {
	if in {
		o.hover.enter(core.MouseEvent{})
	} else {
		o.hover.leave(core.MouseEvent{})
	}
}

func (o observatory) peek(size core.Size, f, origin orbitFrame) core.Node {
	row := core.Box("flex-1 flex-row items-center")
	pin := o.desktopIcon("pin", "固定预览", lucide.Pin, "toggle-pin")
	pin.OnPress = func(core.PressEvent) {
		if o.pinned.Get() {
			o.Act("compact", "")
			return
		}
		o.hover.cancel()
		o.hover.peek = false
		o.pinned.Set(true)
	}
	pin.Hint = ""
	pin.Label = ""
	pin.LabelFunc = func() string {
		if o.pinned.Get() {
			return "取消固定并收起"
		}
		return "固定预览"
	}
	pin.Selected = o.pinned.Get
	pin.Style.Selected = &core.Style{Background: o.selection}
	row.Children = []core.Node{pin, o.desktopIcon("directory", "所有项目", lucide.Layers, "directory"), o.desktopIcon("settings", "监控设置", lucide.Settings2, "settings"), o.desktopIcon("compact", "收起", lucide.ChevronsRight, "compact")}
	dock := o.desktopGlass(22, row)
	o.hover.bind(&dock)
	root := instrumentLayer(o.projectTags(size, f, true), place(dock, f.x-88, f.y+f.d/2+14, 176, 44))
	// A snapped dial can travel farther than its radius. Keep a painted
	// return target underneath the stationary pointer, never a hit shield.
	if math.Hypot(float64(origin.x-f.x), float64(origin.y-f.y)) > float64(f.d/2+30) {
		b := o.desktopIcon("anchor", "进入全桌面", lucide.Orbit, "list")
		dock := o.desktopGlass(22, b)
		o.hover.bind(&dock)
		root.Children = append(root.Children, place(dock, origin.x-22, origin.y-22, 44, 44))
	}
	return root
}

func (o observatory) projectTags(size core.Size, f orbitFrame, small bool) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		s := o.State()
		root := instrumentLayer()
		if len(s.Projects) == 0 {
			text := o.button("standby", "查看监控项目", o.command("directory"), glyph(lucide.Radar, 16, o.live), hudLabel("暂无活跃项目", 13, ui.Medium, o.ink))
			text.Class = "flex-1"
			b := o.desktopGlass(19, text)
			if small {
				o.hover.bind(&b)
			}
			root.Children = append(root.Children, place(b, f.x-89, f.y+f.d*.29, 178, 38))
			return root
		}
		limit := 6
		if small {
			limit = 4
		}
		n := min(limit, len(s.Projects))
		start := min(max(0, s.Selected-n+1), len(s.Projects)-n)
		for i, p := range s.Projects[start : start+n] {
			index := i + start
			tone := sectorColor(index, len(s.Projects))
			side := core.Points(-1)
			if i%2 == 1 {
				side = 1
			}
			offset := core.Points(0)
			if rows := (n + 1 - i%2) / 2; rows > 1 {
				offset = (core.Points(i/2)/core.Points(rows-1) - .5) * .90
			}
			if small && n <= 2 {
				offset = side * .29
			}
			y := f.y + offset*f.d
			width := min(254, (size.Width-f.d)*.45)
			x := f.x + side*(f.d/2+width/2+14)
			if small {
				width = 164
				x = f.x + side*(f.d/2+width/2-44)
			}
			x = min(size.Width-width/2-8, max(width/2+8, x))
			a := f.x + side*core.Points(math.Sqrt(float64(.25-offset*offset)))*f.d*.89
			b := x - side*(width/2-5)
			root.Children = append(root.Children, leader(a, y-offset*58, b, y, tone))
			name := o.names.Get()[p.Root]
			meta := activityLabel(p, statusLabel(p), stageLabel(p, true))
			if small {
				meta = activityLabel(p, "", stageLabel(p, true))
				if p.Status == "waiting" || p.Current == "" {
					meta = activityLabel(p, statusLabel(p), "")
				}
			}
			lines := core.Box("flex-1 min-w-0 gap-[4px]", hudLabel(name, 15, ui.Semibold, o.ink))
			if side < 0 {
				lines.Class += " items-end"
			}
			if !small && p.Task != "" {
				lines.Children = append(lines.Children, hudLabel(p.Task, 12, ui.Medium, o.muted))
			}
			lines.Children = append(lines.Children, hudLabel(meta, 12, ui.Medium, tone))
			tag := o.button("tag-"+strconv.Itoa(index), name+"，"+meta, func() { o.enter(p.Root) }, lines)
			tag.Class = "flex-1 px-[11px]"
			tag.Style.CornerRadius = 15
			height := core.Points(74)
			if small {
				tag.Style.Background = o.sheet.Faded(.83)
				tag.Style.Hover = &core.Style{Background: o.sheet}
				height = 56
				o.hover.bind(&tag)
			}
			root.Children = append(root.Children, place(tag, x-width/2, y-height/2, width, height))
		}
		return root
	})
}

func leader(x, y, end, top core.Points, tone core.Color) core.Node {
	return core.Canvas{Class: "absolute inset-0", Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, _ core.Size) {
			d.SetStrokeColor(tone.Faded(.64)).SetLineWidth(1).BeginPath().MoveTo(float32(x), float32(y)).
				LineTo(float32((x+end)/2), float32(top)).LineTo(float32(end), float32(top)).Stroke()
			for _, r := range []float32{8, 3.4} {
				c := tone
				if r > 4 {
					c = tone.Faded(.2)
				}
				d.SetFillColor(c).BeginPath().Ellipse(float32(end), float32(top), r, r).Fill()
			}
		}}
}

func (o observatory) directory(height core.Points) core.Node {
	count := hudLabel("", 12, ui.Medium, o.muted)
	count.ContentFunc = func() string { return fmt.Sprintf("%d 个活跃项目", len(o.State().Projects)) }
	header := core.Box("h-[56px] flex-row items-center pl-[16px] pr-[8px] gap-[10px]", glyph(lucide.Layers, 16, o.tint), hudLabel("监控项目", 16, ui.Semibold, o.ink), core.Box("flex-1"), count, o.desktopIcon("list", "关闭", lucide.X, "list"))
	projects := o.hud
	projects.Act = func(cmd, arg string) {
		if cmd == "select" {
			o.enter(arg)
			return
		}
		o.Act(cmd, arg)
	}
	trail := workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
		return o.desktopTrail(p, max(2, int((height-302)/visitHeight)))
	})
	return o.desktopGlass(23, header, projects.list(), trail, o.footer())
}
