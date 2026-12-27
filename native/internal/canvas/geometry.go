package canvas

import (
	"math"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	NodeWidth  = 220
	NodeHeight = 80
	minZoom    = .15
	maxZoom    = 2.5
)

type point struct{ x, y float64 }

func pt(p core.Point) point              { return point{float64(p.X), float64(p.Y)} }
func (p point) add(q point) point        { return point{p.x + q.x, p.y + q.y} }
func (p point) sub(q point) point        { return point{p.x - q.x, p.y - q.y} }
func (p point) mul(f float64) point      { return point{p.x * f, p.y * f} }
func (p point) distance(q point) float64 { return math.Hypot(p.x-q.x, p.y-q.y) }
func (p point) xy() (float32, float32)   { return float32(p.x), float32(p.y) }

var half = point{NodeWidth / 2, NodeHeight / 2}

// Successors go in the column to the right of their parent. For a branch
// prefer the closest unoccupied row, leaving existing cards in place.
func SuccessorPosition(parent workflow.Node, nodes []workflow.Node) (float64, float64) {
	x := parent.X + NodeWidth + 64
	for i := 0; i <= len(nodes); i++ {
		for _, sign := range []float64{1, -1} {
			y := parent.Y + sign*float64(i)*(NodeHeight+48)
			if !slices.ContainsFunc(nodes, func(n workflow.Node) bool {
				return math.Abs(n.X-x) < NodeWidth+14 && math.Abs(n.Y-y) < NodeHeight+14
			}) {
				return x, y
			}
		}
	}
	return x, parent.Y
}

// The document coordinate under the viewport center survives inspector
// toggles and remounts. Fitting is explicit after the first nonzero layout.
type viewport struct {
	center, size point
	scale        float64
}

func (v viewport) screen(p point) point { return p.sub(v.center).mul(v.scale).add(v.size.mul(.5)) }
func (v viewport) world(p point) point  { return p.sub(v.size.mul(.5)).mul(1 / v.scale).add(v.center) }
func (v viewport) zoomAt(at point, factor float64) viewport {
	before := v.world(at)
	v.scale = max(minZoom, min(maxZoom, v.scale*factor))
	v.center = v.center.add(before.sub(v.world(at)))
	return v
}

// On a phone an overview can reduce a title to five points. Initially
// show the first card at reading size, with the next branch peeking in.
// An explicit Fit always shows the whole diagram.
func (v viewport) initial(nodes []workflow.Node, selected string) viewport {
	v = v.fit(nodes)
	if v.size.x < 600 && v.scale < .8 && len(nodes) > 0 {
		focus := nodes[0]
		for _, n := range nodes {
			if n.ID == selected {
				focus = n
				break
			}
		}
		v.scale = min(1, max(minZoom, (v.size.x-28)/NodeWidth))
		v = v.reveal(point{focus.X, focus.Y})
	}
	return v
}

func (v viewport) fit(nodes []workflow.Node) viewport {
	v.scale = 1
	v.center = half
	if len(nodes) == 0 {
		return v
	}
	minX, maxX, minY, maxY := nodes[0].X, nodes[0].X, nodes[0].Y, nodes[0].Y
	for _, n := range nodes {
		minX, minY = min(minX, n.X), min(minY, n.Y)
		maxX, maxY = max(maxX, n.X), max(maxY, n.Y)
	}
	v.scale = max(minZoom, min(1, (v.size.x-64)/(maxX-minX+NodeWidth), (v.size.y-112)/(maxY-minY+NodeHeight)))
	v.center = point{(minX + maxX + NodeWidth) / 2, (minY+maxY+NodeHeight)/2 + 16/v.scale}
	return v
}

// With no cursor, show the entire projection unless that would make the
// text too small. In that case begin at the top of the step column.
func (v viewport) overview(nodes []workflow.Node) viewport {
	v = v.fit(nodes)
	if len(nodes) == 0 || v.scale >= .8 {
		return v
	}
	top := point{nodes[0].X, nodes[0].Y}
	for _, n := range nodes {
		top.x, top.y = min(top.x, n.X), min(top.y, n.Y)
	}
	v.scale = min(.8, max(minZoom, (v.size.x-28)/NodeWidth))
	if v.screen(top).y < 40 {
		v.center.y = top.y + (v.size.y/2-40)/v.scale
	}
	return v.reveal(top)
}

// A shrinking viewport can hide the selected card. Pan just far enough
// to keep it clear of the sides and of the zoom control, without zooming.
func (v viewport) reveal(p point) viewport {
	return v.revealWithMargin(p, 14)
}

func (v viewport) revealWithMargin(p point, horizontal float64) viewport {
	at := v.screen(p.add(half))
	shift := func(x, span, padding float64) float64 {
		padding = min(span/2, padding)
		return x - max(padding, min(span-padding, x))
	}
	dx := shift(at.x, v.size.x, half.x*v.scale+horizontal)
	dy := shift(at.y, max(0, v.size.y-52), half.y*v.scale+14)
	v.center = v.center.add(point{dx, dy}.mul(1 / v.scale))
	return v
}

func (v viewport) visible(p point) bool {
	center := v.screen(p.add(half))
	return center.x >= half.x*v.scale && center.x <= v.size.x-half.x*v.scale &&
		center.y >= half.y*v.scale && center.y <= v.size.y-half.y*v.scale-52
}

// A long projection can fit only at thumbnail size. On explicit location,
// restore a readable scale and leave room above and below for neighbours.
// Keep both columns in view when possible.
func (v viewport) focus(p point) viewport {
	if v.scale < .85 {
		v.scale = min(1, max(minZoom, (v.size.x-28)/NodeWidth))
	}
	at := v.screen(p.add(half))
	margin := half.y*v.scale + 66
	if at.y < margin || at.y > v.size.y-margin {
		v.center.y = p.y + half.y
	}
	// A conditional route and its caption can use 66 points beside the card.
	return v.revealWithMargin(p, 70*v.scale)
}

// Search in rings. Prefer a visible, horizontal neighbor and only pan if
// there is no room near the center.
func (v viewport) freePosition(nodes []workflow.Node) point {
	center := v.center.sub(half)
	var fallback point
	haveFallback := false
	for r := 0; ; r++ {
		for i := 0; i <= r; i++ {
			x, y := float64(r-i)*(NodeWidth+64), float64(i)*(NodeHeight+48)
			for _, offset := range []point{{x, y}, {-x, y}, {x, -y}, {-x, -y}} {
				p := center.add(offset)
				if slices.ContainsFunc(nodes, func(n workflow.Node) bool {
					return math.Abs(n.X-p.x) < NodeWidth+14 && math.Abs(n.Y-p.y) < NodeHeight+14
				}) {
					continue
				}
				if v.visible(p) {
					return p
				}
				if !haveFallback {
					fallback = p
					haveFallback = true
				}
			}
		}
		if haveFallback && float64(r)*128*v.scale >= v.size.x+v.size.y {
			return fallback
		}
	}
}

// Geometry for drawing and hit-testing a connector uses the same cubic.
type curve struct{ a, b, c, d point }

func wire(start, end point) curve {
	bend := max(36, min(160, math.Abs(end.x-start.x)*.48))
	out, in := start.add(point{bend, 0}), end.sub(point{bend, 0})
	if end.x <= start.x && math.Abs(start.y-end.y) < NodeHeight {
		out.y -= NodeHeight + 24
		in.y -= NodeHeight + 24
	}
	return curve{start, out, in, end}
}
func (c curve) at(t float64) point {
	u := 1 - t
	return c.a.mul(u * u * u).add(c.b.mul(3 * t * u * u)).add(c.c.mul(3 * t * t * u)).add(c.d.mul(t * t * t))
}
func (c curve) hits(p point, tolerance float64) bool {
	// A cubic lies inside its control points' bounds. Most pointer moves
	// miss these entirely, so avoid subdividing every edge on hover.
	if p.x < min(c.a.x, c.b.x, c.c.x, c.d.x)-tolerance || p.x > max(c.a.x, c.b.x, c.c.x, c.d.x)+tolerance ||
		p.y < min(c.a.y, c.b.y, c.c.y, c.d.y)-tolerance || p.y > max(c.a.y, c.b.y, c.c.y, c.d.y)+tolerance {
		return false
	}
	a := c.a
	for i := 1; i <= 32; i++ {
		b := c.at(float64(i) / 32)
		d := b.sub(a)
		q := p.sub(a)
		if l := d.x*d.x + d.y*d.y; l > 0 {
			k := max(0, min(1, (q.x*d.x+q.y*d.y)/l))
			if p.distance(a.add(d.mul(k))) <= tolerance {
				return true
			}
		}
		a = b
	}
	return false
}
