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

// Keep the labels still as the ring tilts. The other endpoint follows
// the projected sector, so only a thin connector needs repainting.
type projectMark struct {
	root          string
	tone          core.Color
	tab, fallback core.Point
}

func (o observatory) projectTags(size core.Size, f orbitFrame) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		s := o.State()
		if len(s.Projects) == 0 {
			text := o.button("standby", "查看监控项目", o.command("directory"), glyph(lucide.Radar, 16, o.live), hudLabel("暂无活跃项目", 13, ui.Medium, o.ink))
			text.Class = "flex-1"
			b := o.desktopGlass(19, text)
			return place(b, f.x-89, f.y+f.d*.29, 178, 38)
		}
		limit := 6
		n := min(limit, len(s.Projects))
		start := min(max(0, s.Selected-n+1), len(s.Projects)-n)
		marks := make([]projectMark, 0, n)
		labels := instrumentLayer()
		names := o.names.Get()

		for i, p := range s.Projects[start : start+n] {
			idx := start + i
			tone := o.projectInk(p)
			anchor, box := tagPosition(size, f, i, n)
			west := anchor.X < f.x
			a := (anchor.Y - f.y) / f.d
			dx := f.d * core.Points(math.Sqrt(float64(.25-a*a))) * .94
			if west {
				dx = -dx
			}
			marks = append(marks, projectMark{p.Root, tone, anchor, core.Point{X: f.x + dx, Y: anchor.Y - a*58}})
			name := names[p.Root]
			meta := activityLabel(p, statusLabel(p), stageLabel(p, true))
			lines := core.Box("flex-1 min-w-0 gap-[4px]", o.orbitText(p, p.Root, name, min(19, max(15, size.Width*.0125)), ui.Semibold, o.ink))
			if west {
				lines.Class += " items-end"
			}
			if p.Task != "" {
				lines.Children = append(lines.Children, o.lettering(p.Task, 13, ui.Medium, o.muted))
			}
			lines.Children = append(lines.Children, o.lettering(meta, 13, ui.Medium, tone))
			tag := o.button("tag-"+strconv.Itoa(idx), name+"，"+meta, func() { o.enter(p.Root) }, lines)
			tag.Class = "flex-1 px-[10px] rounded-[12px]"
			tag.Style.Hover = nil
			o.bindOrbitFocus(&tag, p.Root, -1)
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
				ink := o.muted.Faded(.46)
				if o.orbitLit(mark.root) {
					ink = mark.tone
				}
				drawLead(d, x, y, mark.tab.X, mark.tab.Y, bend, ink, true)
			}
		}}
		return instrumentLayer(links, labels)
	})
}

func tagPosition(size core.Size, f orbitFrame, i, n int) (core.Point, core.Bounds) {
	// Match the clockwise order of the scene's sector slots, starting
	// at the north-east in the atlas.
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
	x := f.x + dx
	if west {
		x = f.x - dx - width
	}
	y := f.y + offset*f.d
	y = min(max(y, 138), size.Height-174)
	x = min(size.Width-width-8, max(8, x))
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
