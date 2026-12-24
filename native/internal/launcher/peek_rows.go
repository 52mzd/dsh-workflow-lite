//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"cmp"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func bindPreviewDelay(cx *core.Scope, b *core.View, delay time.Duration, show func()) {
	var stop func() bool
	cancel := func() {
		if stop != nil {
			stop()
			stop = nil
		}
	}
	cx.Cleanup(cancel)
	b.OnMouseEnter = func(core.MouseEvent) { cancel(); stop = cx.AfterFunc(delay, show) }
	b.OnMouseLeave = func(core.MouseEvent) { cancel() }
}

func (o observatory) peekProject(cx *core.Scope, layout peekColumns, p Project, i int) core.View {
	name := o.names.Get()[p.Root]
	task, stage := p.Task, p.Current
	if task == "" || p.Status == "offline" || (p.Temporary && p.Generation == "") {
		task = detail(p)
		stage = ""
	}
	if p.Status == "waiting" || stage == "" {
		stage = statusLabel(p)
	}
	tone := o.projectInk(p)
	label := o.lettering(name, 14, ui.Semibold, o.ink)
	lit := func() bool { return o.orbitLit(p.Root) }
	label.StyleFunc = func() core.Style {
		if lit() && !o.contrast {
			return core.Style{Color: ui.Mix(tone, core.RGB(0xffffff), .15)}
		}
		return core.Style{}
	}
	summary := o.lettering(task, 11.5, ui.Regular, o.muted)
	summary.Style.LineHeightMultiple = 1.5
	beacon := o.beacon(tone)
	beacon.Class = "w-[6px] h-[6px] rounded-full"
	beacon.Style.Margin = core.Edges{Left: 2, Right: 4}
	height := core.Points(peekProjectRow)
	if layout.stacked() {
		height = peekStackRow
	}
	b := o.button("tag-"+strconv.Itoa(i), name+"，"+task, func() { o.enter(p.Root) },
		core.Box("flex-1 min-w-0 gap-[4px]", label, summary),
		o.lettering(stage, 11, ui.Regular, ui.Mix(tone, core.RGB(0xffffff), .30)))
	if layout.left && !layout.stacked() {
		beacon.Style.Margin = core.Edges{Left: 4, Right: 2}
		b.Children = append(b.Children, beacon)
	} else {
		b.Children = append([]core.Node{beacon}, b.Children...)
	}
	o.peekArrow(layout, &b)
	layout.row(&b, height, tone, o.muted, lit, func() bool { return o.peekChoice.Get() == p.Root })
	bindPreviewDelay(cx, &b, 135*time.Millisecond, func() { o.choosePeek(p.Root) })
	o.bindOrbitFocus(&b, p.Root, -1)
	return b
}

func (o observatory) peekVisitRow(cx *core.Scope, layout peekColumns, p Project, v orbitVisit, rank int) core.View {
	tone := o.projectInk(p)
	lit := func() bool { return o.menuFocus.Get() == (orbitTarget{p.Root, rank}) }
	src := sourceOf(p, v)
	num := o.peekMeta(src.step, 11)
	num.Style.Margin = core.Edges{Left: 4, Right: 4}
	if rank == 0 {
		num.Style.FontWeight = ui.Semibold
	}
	num.StyleFunc = func() core.Style {
		if lit() && !o.contrast {
			return core.Style{Color: tone}
		}
		return core.Style{}
	}
	title := visitTitle(p, v.position)
	label := o.lettering(title, 12, ui.Medium, o.ink)
	label.StyleFunc = func() core.Style {
		if lit() && !o.contrast {
			return core.Style{Color: ui.Mix(tone, core.RGB(0xffffff), .42)}
		}
		return core.Style{}
	}
	meta := cmp.Or(visitClient(p, v.position), visitTime(p, v.position))
	b := o.button("peek-visit-"+strconv.Itoa(v.position), "查看"+title+"对话", func() { o.openVisit(p, v) }, num,
		core.Box("flex-1 min-w-0", label), o.peekMeta(meta, 10))
	if o.canPreviewVisit() {
		o.peekArrow(layout, &b)
	}
	layout.row(&b, peekVisitRow, tone, o.muted, lit, func() bool { return o.peekVisit.Get() == src })
	// Keep the visit as the target for a double-click or zoom even when
	// hovering it doesn't open a third column.
	bindPreviewDelay(cx, &b, 105*time.Millisecond, func() { o.peekVisit.Set(src) })
	o.bindOrbitFocus(&b, p.Root, rank)
	return b
}

func (o observatory) peekArrow(l peekColumns, b *core.View) {
	icon := lucide.ChevronRight
	if l.stacked() {
		icon = lucide.ChevronDown
	} else if l.left {
		icon = lucide.ChevronLeft
	}
	tone := o.muted.Faded(.85)
	if o.contrast {
		tone = o.muted.Faded(.6)
	}
	arrow := o.peekGlyph(icon, 13, tone)
	arrow.Style.Margin.Right = 3
	if l.left && !l.stacked() {
		b.Children = append([]core.Node{arrow}, b.Children...)
	} else {
		b.Children = append(b.Children, arrow)
	}
}

// Keep the expanded path visible after hover ends, but only the row under
// the pointer and its project may light up in the project's colour.
func (l peekColumns) row(b *core.View, height core.Points, tone, muted core.Color, lit, expanded func() bool) {
	b.Style.Height, b.Style.Gap, b.Style.Hover = core.Pt(height), 6, nil
	b.Style.FlexShrink = core.Shrink(0)
	line := core.View{Class: "absolute left-0 right-0 bottom-[1px] h-[1px]", PointerEvents: core.PointerEventsNone}
	line.StyleFunc = func() core.Style {
		if !expanded() {
			return core.Style{Gradients: []core.Gradient{core.LinearGradient(90, muted.Faded(.06), muted.Faded(.11), muted.Faded(.025))}}
		}
		if !lit() {
			return core.Style{Background: muted.Faded(.145)}
		}
		angle := float32(90)
		if l.left {
			angle = 270
		}
		return core.Style{Gradients: []core.Gradient{core.LinearGradient(angle, core.Transparent, tone.Faded(.85))}}
	}
	b.Children = append(b.Children, line)
}
