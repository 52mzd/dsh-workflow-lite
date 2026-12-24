//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import "github.com/nsgo-dev/nsgo/core"

const (
	peekListWidth  = 222
	peekHeading    = 38 // 34pt title and 4pt below its rule
	peekProjectRow = 61
	peekStackHead  = 34
	peekStackRow   = 52
	peekVisitRow   = 32
)

// Reserve the list position before a project is hovered. The trail stays
// aligned with the list. Detail is the space available to the measured text.
type peekColumns struct {
	list, trail, detail core.Bounds
	left                bool
	rowCenter           core.Points
}

func (l peekColumns) stacked() bool { return l.list.Origin.X == l.trail.Origin.X }

func (l peekColumns) head() core.Points {
	if l.stacked() {
		return peekStackHead
	}
	return peekHeading
}

func placePeek(size core.Size, f orbitFrame, projects, visits, position int) peekColumns {
	const margin, rimGap, listGap, trailGap = 12, 18, 26, 24
	h := size.Height
	limit := h - 2*margin
	l := peekColumns{left: f.x > size.Width/2}
	room := max(f.x, size.Width-f.x) - f.d/2 - rimGap - margin
	box := func(offset, top, width, height core.Points) core.Bounds {
		x := f.x + f.d/2 + rimGap + offset
		if l.left {
			x = f.x - f.d/2 - rimGap - offset - width
		}
		return core.Bounds{Origin: core.Point{X: x, Y: max(margin, min(top, h-margin-height))}, Size: core.Size{Width: width, Height: height}}
	}
	projects, visits = max(1, projects), max(1, visits)
	if room < 476 {
		// Leave room for both scrollports before either child is mounted.
		const gap = 12
		w := min(room, 267)
		reserve := min(690, limit)
		budget := reserve - 2*gap
		trailMax := min(peekStackHead+178, budget*.35)
		listH := min(core.Points(peekStackHead+peekStackRow*projects), budget-trailMax-min(192, budget*.3))
		trailH := min(core.Points(peekStackHead+peekVisitRow*visits), trailMax)
		y := min(f.y-reserve/2, h-margin-reserve)
		l.list = box(0, y, w, listH)
		l.trail = box(0, l.list.Origin.Y+listH+gap, w, trailH)
		top := l.trail.Origin.Y + trailH + gap
		l.detail = box(0, top, w, h-margin-top)
		return l
	}
	listH := min(limit, core.Points(peekHeading+peekProjectRow*projects))
	reserve := min(limit, max(244, listH))
	l.list = box(0, min(f.y-reserve/2, h-margin-reserve), peekListWidth, listH)
	const trailX = peekListWidth + listGap
	w := core.Points(205)
	trailH := min(limit, core.Points(peekHeading+peekVisitRow*visits))
	if room < 764 {
		w = peekListWidth
		trailH = min(trailH, peekHeading+288, peekHeading+h/2-65)
	}
	l.trail = box(trailX, l.list.Origin.Y+(listH-trailH)/2, w, trailH)
	if room >= 764 {
		l.rowCenter = l.trail.Origin.Y + peekHeading + core.Points(position*peekVisitRow+peekVisitRow/2)
		l.detail = box(trailX+w+trailGap, margin, 254, limit)
		return l
	}
	// Shared column. Choose the roomier end once, independently of the row.
	y := l.trail.Origin.Y + trailH + 14
	above, below := l.trail.Origin.Y-margin-14, h-margin-y
	height := min(288, max(above, below))
	if height > below {
		y = l.trail.Origin.Y - 14 - height
	}
	l.detail = box(trailX, y, w, height)
	return l
}

func (l peekColumns) dialogue(height, offset core.Points) core.Bounds {
	b := l.detail
	b.Size.Height = min(height, b.Size.Height)
	bottom := l.detail.Origin.Y + l.detail.Size.Height
	switch {
	case l.rowCenter != 0:
		y := l.rowCenter - offset - b.Size.Height/2
		b.Origin.Y = max(b.Origin.Y, min(y, bottom-b.Size.Height))
	case b.Origin.Y < l.trail.Origin.Y:
		b.Origin.Y = bottom - b.Size.Height
	}
	return b
}

func insidePeek(node core.Node, box core.Bounds) core.View {
	return place(node, box.Origin.X, box.Origin.Y, box.Size.Width, box.Size.Height)
}

// Match the prototype's feathered ellipse behind the two side-by-side
// menus. Its overscan is paint only; the desktop still owns the gaps.
func (layout peekColumns) shade(column *core.View, box core.Bounds, id string) {
	if layout.stacked() {
		return // The stacked layout would overlay the shadows.
	}
	// Keep the two halos equally wide even when the trail is narrower.
	const shadeWidth = peekListWidth + 80
	shade := core.Canvas{
		TestID: "launcher-peek-shade-" + id,
		Style: core.Style{
			Position: core.Absolute, PointerEvents: core.PointerEventsNone,
			Left: core.Pt((box.Size.Width - shadeWidth) / 2), Top: core.Pt(-50),
			Width: core.Pt(shadeWidth), Height: core.Pt(box.Size.Height + 100),
		},
		Draw: func(d *core.Drawing, size core.Size) {
			rx, ry := float32(size.Width)/2, float32(size.Height)/2
			if rx <= 0 || ry <= 0 {
				return
			}
			d.Save().Translate(rx, ry).Scale(1, ry/rx)
			d.SetFillGradient(core.CanvasRadial(0, 0, 0, 0, 0, rx,
				core.GradientStop{Offset: .16, Color: core.RGBA(0x031124, 174.0/255)},
				core.GradientStop{Offset: .67, Color: core.RGBA(0x021125, 130.0/255)},
				core.GradientStop{Offset: 1, Color: core.RGBA(0x021125, 0)},
			)).BeginPath().Ellipse(0, 0, rx, rx).Fill().Restore()
		},
	}
	column.Children = append([]core.Node{shade}, column.Children...)
}
