package canvas

import (
	"math"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// The projection has a vertical sequence of steps and a column of documents.
// Separate reads and writes, and route skips and retries outside the sequence.
func followRoute(from, to point) curve {
	if math.Abs(to.x-from.x) >= NodeWidth {
		side := math.Copysign(1, to.x-from.x)
		a := from.add(half).add(point{side * half.x, side * 9})
		z := to.add(half).add(point{-side * half.x, side * 9})
		mid := (a.x + z.x) / 2
		return curve{a, point{mid, a.y}, point{mid, z.y}, z}
	}
	if dy := to.y - from.y; dy > NodeHeight && dy <= 2*NodeHeight {
		a := from.add(point{half.x, NodeHeight})
		z := to.add(point{half.x, 0})
		mid := (a.y + z.y) / 2
		return curve{a, point{a.x, mid}, point{z.x, mid}, z}
	}
	side := math.Copysign(1, from.y-to.y)
	a := from.add(half).add(point{side * half.x, -side * 18})
	z := to.add(half).add(point{side * half.x, side * 18})
	bend := point{side * 56, 0}
	return curve{a, a.add(bend), z.add(bend), z}
}

func (b *surface) followEdge(d *core.Drawing, v viewport, from, to workflow.Node, selected bool) {
	path := followRoute(point{from.X, from.Y}, point{to.X, to.Y})
	start, end := b.status(from.ID), b.status(to.ID)
	resource := start == "artifact" || end == "artifact"
	label := ""
	color := b.colors.Accent()
	if resource {
		color = b.colors.Info()
		d.SetLineDash(5, 4)
	} else if b.EdgeKind != nil {
		switch b.EdgeKind(from.ID, to.ID) {
		case "pass":
			color, label = b.colors.Up(), "通过"
		case "fail":
			color, label = b.colors.Danger(), "未通过"
		}
	}
	stroke, width := color.Faded(.72), float32(1.65)
	if selected {
		stroke, width = color, 2.5
	} else if resource {
		stroke, width = color.Faded(.5), 1.25
	}
	v.trace(d, path, stroke, width)
	if resource {
		d.SetLineDash()
	}
	tip := v.screen(path.d)
	direction := path.d.sub(path.c)
	if length := math.Hypot(direction.x, direction.y); length > 0 {
		u := direction.mul(max(.55, min(v.scale, 1.5)) / length)
		base, offset := tip.sub(u.mul(9)), point{-u.y * 4, u.x * 4}
		d.SetFillColor(stroke).BeginPath().MoveTo(tip.xy()).LineTo(base.add(offset).xy()).LineTo(base.sub(offset).xy()).ClosePath().Fill()
	}
	if label != "" && v.scale >= .65 {
		x, y := v.screen(path.at(.5)).xy()
		k := float32(min(1.4, v.scale))
		d.SetFillColor(b.colors.Surface()).BeginPath().RoundRect(x-24*k, y-10*k, 48*k, 20*k, 10*k).Fill()
		d.SetFillColor(color).SetTextAlign(core.TextAlignCenter).SetTextBaseline(core.BaselineMiddle).
			FillText(label, x, y, core.Font{Size: core.Points(11 * k), Weight: ui.Medium})
	}
}
