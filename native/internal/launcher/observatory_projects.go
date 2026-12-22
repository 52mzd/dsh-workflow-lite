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

func (o observatory) pinPreview() {
	o.hover.cancel()
	o.hover.peek = false
	o.pinned.Set(true)
}

func (o observatory) peek(size core.Size, f, origin orbitFrame) core.Node {
	row := core.Box("flex-1 flex-row items-center")
	pin := o.desktopIcon("pin", "固定预览", lucide.Pin, "toggle-pin")
	pin.OnPress = func(core.PressEvent) {
		if o.pinned.Get() {
			o.Act("compact", "")
			return
		}
		o.pinPreview()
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
	if f.detached(origin) {
		b := o.desktopIcon("anchor", "进入全桌面", lucide.Orbit, "list")
		b.Class = "flex-1 rounded-full"
		dock := o.desktopGlass(moonFrame/2, b)
		o.hover.bind(&dock)
		root.Children = append(root.Children, place(dock, origin.x-moonFrame/2, origin.y-moonFrame/2, moonFrame, moonFrame))
	}
	return root
}

// Keep the labels still as the ring tilts. The other endpoint follows
// the projected sector, so only a thin connector needs repainting.
type projectMark struct {
	root          string
	tone          core.Color
	tab, fallback core.Point
}

func (o observatory) projectTags(size core.Size, f orbitFrame, small bool) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		s := o.State()
		if len(s.Projects) == 0 {
			text := o.button("standby", "查看监控项目", o.command("directory"), glyph(lucide.Radar, 16, o.live), hudLabel("暂无活跃项目", 13, ui.Medium, o.ink))
			text.Class = "flex-1"
			b := o.desktopGlass(19, text)
			if small {
				o.hover.bind(&b)
			}
			return place(b, f.x-89, f.y+f.d*.29, 178, 38)
		}
		limit := 6
		if small {
			limit = 4
		}
		n := min(limit, len(s.Projects))
		start := min(max(0, s.Selected-n+1), len(s.Projects)-n)
		marks := make([]projectMark, 0, n)
		labels := instrumentLayer()
		names := o.names.Get()
		origin := o.origin(size)
		for i, p := range s.Projects[start : start+n] {
			idx := start + i
			tone := sectorColor(idx, len(s.Projects))
			anchor, box := tagPosition(size, f, origin, i, n, small, o.Orbit == nil)
			west := anchor.X < f.x
			a := (anchor.Y - f.y) / f.d
			dx := f.d * core.Points(math.Sqrt(float64(.25-a*a))) * .94
			if west {
				dx = -dx
			}
			marks = append(marks, projectMark{p.Root, tone, anchor, core.Point{X: f.x + dx, Y: anchor.Y - a*58}})
			name := names[p.Root]
			meta := activityLabel(p, statusLabel(p), stageLabel(p, true))
			if small {
				meta = activityLabel(p, "", stageLabel(p, true))
				if p.Status == "waiting" || p.Current == "" {
					meta = activityLabel(p, statusLabel(p), "")
				}
			}
			lines := core.Box("flex-1 min-w-0 gap-[4px]", o.lettering(name, min(19, max(15, size.Width*.0125)), ui.Semibold, o.ink))
			if west {
				lines.Class += " items-end"
			}
			if !small && p.Task != "" {
				lines.Children = append(lines.Children, o.lettering(p.Task, 13, ui.Medium, o.muted))
			}
			lines.Children = append(lines.Children, o.lettering(meta, 13, ui.Medium, tone))
			tag := o.button("tag-"+strconv.Itoa(idx), name+"，"+meta, func() { o.enter(p.Root) }, lines)
			tag.Class = "flex-1 px-[10px] rounded-[12px]"
			tag.Style.Hover = &core.Style{Background: o.sheet.Faded(.74)}
			if small {
				o.hover.bind(&tag)
			}
			labels.Children = append(labels.Children, place(tag, box.Origin.X, box.Origin.Y, box.Size.Width, box.Size.Height))
		}
		links := core.Canvas{Class: "absolute inset-0", TestID: "launcher-projected-tags", Style: core.Style{PointerEvents: core.PointerEventsNone}, Draw: func(d *core.Drawing, _ core.Size) {
			for _, mark := range marks {
				x, y := o.orbitPoint(mark.root, f, mark.fallback.X, mark.fallback.Y)
				delta := mark.tab.X - x
				// Avoid drawing across the core when a user spins a sector to the far side.
				if (mark.tab.X-f.x)*(x-f.x) < 0 {
					continue
				}
				bend := mark.tab.X - delta*.38
				drawLead(d, x, y, mark.tab.X, mark.tab.Y, bend, mark.tone, !small)
			}
		}}
		return instrumentLayer(links, labels)
	})
}

func tagPosition(size core.Size, f, origin orbitFrame, i, n int, small, native bool) (core.Point, core.Bounds) {
	// Match the clockwise order of the scene's sector slots, starting
	// at the north-east in the atlas and north-west in the preview.
	split := (n + 1) / 2
	west := i >= split
	index, count := i, split
	if west {
		index, count = n-1-i, n-split
	}
	offset := core.Points(0)
	if count > 1 {
		offset = (core.Points(index)/core.Points(count-1) - .5) * .60
	}
	width, height := min(284, size.Width*.164), core.Points(80)
	dx := min(size.Width/2-width-22, f.d*core.Points(math.Sqrt(float64(.27-offset*offset)))+size.Width*.052)
	if small {
		west = i%2 == 0
		offset = .445
		if i == 0 || i == 3 {
			offset = -.445
		}
		width, height = 155, 60
		dx = f.d * .365
		if native && offset > 0 {
			// The native fallback places reset and pause below the rim.
			width, dx = 133, f.d*.49
		}
	}
	x := f.x + dx
	if west {
		x = f.x - dx - width
	}
	y := f.y + offset*f.d
	if !small {
		y = min(max(y, 138), size.Height-174)
	}
	x = min(size.Width-width-8, max(8, x))
	const clearance = moonFrame/2 + 4
	if small && origin.x > x-clearance && origin.x < x+width+clearance && origin.y > y-height/2-clearance && origin.y < y+height/2+clearance {
		// A snapped moon keeps a small return target under the pointer.
		if y < f.y {
			y = origin.y + height/2 + clearance
		} else {
			y = origin.y - height/2 - clearance
		}
	}
	anchor := core.Point{X: x, Y: y}
	if west {
		anchor.X += width
	}
	return anchor, core.Bounds{Origin: core.Point{X: x, Y: y - height/2}, Size: core.Size{Width: width, Height: height}}
}

func drawLead(d *core.Drawing, x, y, end, top, bend core.Points, tone core.Color, beacon bool) {
	d.SetStrokeColor(tone.Faded(.71)).SetLineWidth(1.15).BeginPath().MoveTo(float32(x), float32(y)).
		LineTo(float32(bend), float32(top)).LineTo(float32(end), float32(top)).Stroke()
	d.SetFillColor(tone.Faded(.27)).BeginPath().Ellipse(float32(x), float32(y), 8, 8).Fill()
	d.SetFillColor(tone).BeginPath().Ellipse(float32(x), float32(y), 3.5, 3.5).Fill()
	if beacon {
		d.SetFillColor(tone.Faded(.28)).BeginPath().Ellipse(float32(end), float32(top), 7, 7).Fill()
		d.SetFillColor(tone).BeginPath().Ellipse(float32(end), float32(top), 3, 3).Fill()
	}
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
