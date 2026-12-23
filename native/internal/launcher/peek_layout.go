//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import "github.com/nsgo-dev/nsgo/core"

// Reserve the list position before a project is hovered. The trail stays
// aligned with the list, only the final column tracks the visited row.
type peekColumns struct {
	list, trail, detail core.Bounds
}

func placePeek(size core.Size, f orbitFrame, projects, visits, position int) peekColumns {
	const margin, head, row, step = 12, 36, 60, 32
	h := size.Height
	right := f.x <= size.Width/2
	room := max(f.x, size.Width-f.x) - f.d/2 - 18 - margin
	wide, pair := room >= 764, room >= 476
	box := func(offset, top, width, height core.Points) core.Bounds {
		x := f.x + f.d/2 + 18 + offset
		if !right {
			x = f.x - f.d/2 - 18 - offset - width
		}
		return core.Bounds{Origin: core.Point{X: x, Y: max(margin, min(top, h-margin-height))}, Size: core.Size{Width: width, Height: height}}
	}
	listW, listH := core.Points(222), core.Points(head+row*min(5, max(1, projects)))
	trailH := core.Points(head + step*min(9, max(1, visits)))
	if !pair {
		listW = min(room, 267)
		listH = min(listH, head+row*3)
		trailH = min(trailH, head+step*5)
		// Reserve the bottom area even before a visit is selected.
		y := min(f.y-listH/2, h-margin-listH-(head+step*5)-196)
		list := box(0, y, listW, listH)
		trail := box(0, (list.Origin.Y+list.Size.Height)+12, listW, trailH)
		top := (trail.Origin.Y + trail.Size.Height) + 14
		return peekColumns{list, trail, box(0, top, listW, min(242, h-margin-top))}
	}
	list := box(0, f.y-listH/2, listW, listH)
	w := min(core.Points(222), room-listW-26)
	if !wide {
		trailH = min(trailH, head+step*7)
	}
	trail := box(listW+26, list.Origin.Y+(listH-trailH)/2, w, trailH)
	if wide {
		first := max(0, visits-9)
		middle := trail.Origin.Y + head + step/2 + core.Points(max(0, position-first)*step)
		return peekColumns{list, trail, box(listW+26+w+24, middle-119, min(266, room-listW-26-w-24), 238)}
	}
	above, below := trail.Origin.Y-margin-14, h-margin-(trail.Origin.Y+trail.Size.Height)-14
	height := min(238, max(above, below))
	y := (trail.Origin.Y + trail.Size.Height) + 14
	if below < height {
		y = trail.Origin.Y - 14 - height
	}
	return peekColumns{list, trail, box(listW+26, y, w, height)}
}

func insidePeek(node core.Node, box core.Bounds) core.View {
	return place(node, box.Origin.X, box.Origin.Y, box.Size.Width, box.Size.Height)
}
