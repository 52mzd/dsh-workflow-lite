//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// Follow the current primary label, never a highlighted repetition. Its slot
// and the outline use the same angular origin even under perspective.
func (o observatory) refraction(p Project, id string, f orbitFrame, left, right func() core.Point) core.Canvas {
	testID := "launcher-projected-step"
	if id == p.Root {
		testID = "launcher-projected-project"
	}
	return core.Canvas{Class: "absolute inset-0", TestID: testID, Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, _ core.Size) {
			proj := o.projection.Get()
			if proj == nil {
				return
			}
			i := slices.Index(proj.keys, id)
			if i < 0 {
				return
			}
			slot := slices.Index(proj.hits, proj.points[i])
			if slot < 0 {
				return
			}
			x, _ := o.orbitPoint(id, f, f.x, f.y)
			dock := right()
			if x < f.x {
				dock = left()
			}
			if dock == (core.Point{}) {
				return
			}
			if o.onPanel {
				// Keep the pair of end marks outside the material on either side.
				if dock.X < f.x {
					dock.X += folioPadding
				} else {
					dock.X -= folioPadding
				}
			}
			band, wire := refractedPath(proj.outline, float64(slot)/float64(len(proj.hits)), f, dock)
			if len(wire) == 0 {
				return
			}
			ink := o.orbitFocus.projectInk(p)
			if id == p.Root && !o.orbitLit(id) {
				ink = o.muted.Faded(.65)
			}
			stroke := func(path []point, width float32, tone core.Color) {
				d.SetStrokeColor(tone).SetLineWidth(width).BeginPath().MoveTo(path[0].x, path[0].y)
				for _, q := range path[1:] {
					d.LineTo(q.x, q.y)
				}
				d.Stroke()
			}
			d.SetLineCap(core.CapRound).SetLineJoin(core.JoinRound)
			stroke(band, 2.6, ink)
			stroke(wire, 1, ink.Faded(.87))
			end := wire[len(wire)-1]
			sign := float32(1)
			if dock.X < f.x {
				sign = -1
			}
			for _, dx := range []float32{-3, 1} {
				x := end.x + dx*sign
				d.SetStrokeColor(ink).SetLineWidth(1.4).BeginPath().MoveTo(x, end.y+3).LineTo(x+3*sign, end.y-3).Stroke()
			}
		}}
}

// Trace to a visible tangent in the shorter direction before turning toward
// the text. Connecting directly to the dock cuts through a tilted disc.
func refractedPath(outline []orbitCoord, fraction float64, f orbitFrame, dock core.Point) (band, wire []point) {
	n := len(outline)
	side := float32(1)
	if dock.X < f.x {
		side = -1
	}
	guide := float32(f.x)
	var area float64
	for i, q := range outline {
		b := outline[(i+1)%n]
		area += q[0]*b[1] - q[1]*b[0]
		x := float32(f.x) + float32(q[0]-.5)*float32(f.d)
		if side*(x-guide) > 0 {
			guide = x
		}
	}
	// With the ring edge-on there is no reliable outward direction.
	if math.Abs(area) < .025 {
		return nil, nil
	}
	sample := func(t float64) point {
		i := int(math.Floor(t))
		k := (i + n) % n
		a, b := outline[k], outline[(k+1)%n]
		mix := func(j int) float32 { return float32(a[j]+(b[j]-a[j])*(t-float64(i))-.5) * float32(f.d) }
		return point{float32(f.x) + mix(0), float32(f.y) + mix(1)}
	}
	rim := func(t float64, extra float32) (point, point) {
		p, a, b := sample(t), sample(t-.88), sample(t+.88)
		dx, dy := b.y-a.y, a.x-b.x
		length := max(.001, float32(math.Hypot(float64(dx), float64(dy))))
		if area < 0 {
			length = -length
		}
		normal := point{dx / length, dy / length}
		return point{p.x + normal.x*extra, p.y + normal.y*extra}, normal
	}
	pos := fraction * float64(n)
	for i := -4; i <= 4; i++ {
		q, _ := rim(pos+float64(i)*.134, 1.8)
		band = append(band, q)
	}
	end := point{float32(dock.X), float32(dock.Y)}
	join := point{end.x - side*10, end.y}
	distance := func(a, b point) float64 { return math.Hypot(float64(a.x-b.x), float64(a.y-b.y)) }
	best := math.Inf(1)
	var normal point
	for _, dir := range []float64{-1, 1} {
		path := []point{band[4]}
		var cost float64
		for i := 0; i <= n*3/2; i++ {
			q, out := rim(pos+dir*float64(i)/3, 6)
			cost += distance(path[len(path)-1], q)
			path = append(path, q)
			if (join.x-q.x)*out.x+(join.y-q.y)*out.y > 4 {
				cost += distance(q, join)
				if cost < best {
					best, wire, normal = cost, path, out
				}
				break
			}
		}
	}
	if len(wire) == 0 {
		return nil, nil
	}
	tail := wire[len(wire)-1]
	rise := join.y - tail.y
	reach := max(0, min(float32(math.Abs(float64(rise))), side*(join.x-tail.x)*.76))
	x := tail.x + side*max(reach, side*(guide-tail.x)+8)
	x = max(min(tail.x, join.x), min(max(tail.x, join.x), x))
	y := tail.y + float32(math.Copysign(float64(reach), float64(rise)))
	if (x-tail.x)*normal.x+(y-tail.y)*normal.y < 0 {
		wire = append(wire, join)
	} else {
		wire = append(wire, point{x, y}, point{x, join.y})
	}
	return band, append(wire, end)
}
