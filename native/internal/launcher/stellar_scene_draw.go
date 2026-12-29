//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"math/rand/v2"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Coordinates are in radii of the outer dial. Only geometry changes on a
// camera move. The local random walks stay identical across status updates.
type stellarPoint struct{ x, y, z float32 }

type stellarCluster struct {
	origin  stellarPoint
	color   core.Color
	strands []stellarPoint
	key     string
	live    bool
}

type stellarSky struct {
	interactive  bool
	basicEffects bool
	halos        []core.ImageSource
	clusters     []stellarCluster
	targets      []point
	sectors      []stellarSector
	labels       sectorLabels
	frame        skyFrame
	r            float32
	center       point
	spin         float64
	flatten      float32
}

var stellarSpectrum = [...]uint32{
	0x46ffe1, 0x929aff, 0xff689f, 0xff76dc, 0x6296ff, 0x50e6ff,
	0xffc565, 0xff8761, 0xdfff66, 0x76ffbd, 0x61f4ff, 0xc8bcff,
}

func stellarField(sectors []stellarSector, interactive bool) *stellarSky {
	segments := len(sectors)
	// Several lobes for a short workflow keep the total vertex count
	// bounded and keep each step's targets in its own dial sector.
	lobes := max(1, (len(stellarSpectrum)+segments/2)/max(1, segments))
	n := segments * lobes
	rng := rand.New(rand.NewPCG(13, 41))
	sky := &stellarSky{
		sectors: sectors, targets: make([]point, n), clusters: make([]stellarCluster, 0, n+1),
		interactive: interactive,
	}
	// The final, white nucleus is the common hub. It has no step target.
	for i := 0; i <= n; i++ {
		c := stellarCluster{color: core.RGB(0xf5fcff)}
		paths := 38
		if i < n {
			step := sectors[i/lobes]
			c.key, c.live = step.key, step.live
			c.color = core.RGB(stellarSpectrum[i*len(stellarSpectrum)/n])
			if !step.complete && !step.current {
				c.color = c.color.Faded(.70)
			}
			a := (float64(i)+.5)*2*math.Pi/float64(n) - math.Pi/2
			// Small variations in altitude break up the circular necklace.
			// Keep the colour clusters separated even in the oblique view.
			radius := float32(.416 + .061*math.Cos(5*a+.3))
			c.origin = stellarPoint{radius * float32(math.Cos(a)), radius * float32(math.Sin(a)), .16 * float32(math.Sin(3*a)) * .67}
			paths = 174 / n
		}
		c.strands = make([]stellarPoint, 0, paths*filamentLength)
		for branch := range paths {
			v := c.origin
			if i == n {
				v.x += float32(rng.NormFloat64()) * .091
				v.y += float32(rng.NormFloat64()) * .091
			}
			// Interleave faint long filaments with a tighter knot of bright
			// vertices. Both use the same deterministic random walk.
			wander := [...]float32{.039, .039, .026, .018}[branch%4]
			for k := range filamentLength {
				v.x += (c.origin.x-v.x)*.062 + wander*float32(rng.NormFloat64())
				v.y += (c.origin.y-v.y)*.062 + wander*float32(rng.NormFloat64())
				v.z += (c.origin.z-v.z)*.062 + wander*float32(rng.NormFloat64())
				q := v
				if i < n && branch%4 == 0 {
					// A few branches reach from each lobe toward the nucleus.
					reach := float32(k) / filamentLength
					q.x -= c.origin.x * reach
					q.y -= c.origin.y * reach
					q.z -= c.origin.z * reach
				}
				c.strands = append(c.strands, q)
			}
		}
		sky.clusters = append(sky.clusters, c)
	}
	return sky
}

const filamentLength = 15

// Use the same projected points for hit testing and drawing. No rounding an
// angle back to a step, which would select the wrong one at a steep tilt.
func (s *stellarSky) pick(p core.Point) string {
	if s.r <= 0 || len(s.sectors) == 0 {
		return ""
	}
	px, py := float32(p.X)-s.center.x, float32(p.Y)-s.center.y
	best, id := s.r*s.r*.24*.24, ""
	for i, target := range s.targets {
		dx, dy := target.x-s.center.x-px, target.y-s.center.y-py
		if d := dx*dx + dy*dy; d < best {
			best, id = d, s.clusters[i].key
		}
	}
	// At a steep tilt a foreground cluster can overlap a rim label.
	// Favor a direct click on the luminous core in that case.
	if best < s.r*s.r*.075*.075 {
		return id
	}
	// The engraved step numbers are also direct targets. Undo the
	// dial transform before locating a sector of the outer bezel.
	x, y := px/s.r, py/(s.r*s.flatten)
	if r2 := x*x + y*y; r2 >= .73*.73 && r2 < 1.03*1.03 {
		turns := (math.Atan2(float64(y), float64(x)) + math.Pi/2 - s.spin) / (2 * math.Pi)
		turns -= math.Floor(turns)
		return s.sectors[min(len(s.sectors)-1, int(turns*float64(len(s.sectors))))].key
	}
	return id
}

func (s *stellarSky) draw(d *core.Drawing, size core.Size, cam stellarCamera) {
	a := newDial(d, size)
	if a.r <= 0 {
		s.r = 0
		return
	}
	a.r *= .965
	s.r = a.r
	spin, tilt := cam.spin, cam.tilt
	sx, cx := float32(math.Sin(spin)), float32(math.Cos(spin))
	sy, cy := float32(math.Sin(tilt)), float32(math.Cos(tilt))
	s.center, s.spin, s.flatten = point{a.x, a.y}, spin, cy
	project := func(v stellarPoint) point {
		x, y := cx*v.x-sx*v.y, sx*v.x+cx*v.y
		scale := a.r / (1 - .24*(sy*y+cy*v.z))
		y = cy*y - sy*v.z
		// Perspective can push a strand into the text track. Bring only
		// its outer tip back to the luminous field without clipping it.
		if d2 := (x*x + y*y) * scale * scale; d2 > a.r*a.r*.674*.674 {
			scale *= a.r * .674 / float32(math.Sqrt(float64(d2)))
		}
		return point{a.x + x*scale, a.y + y*scale}
	}
	d.Save().Translate(a.x, a.y).Scale(1, cy).Rotate(float32(spin))
	s.desktopRings(d)
	d.Restore()
	d.Save()
	if !s.basicEffects {
		d.SetComposite(core.CompositeLighter)
	} else if s.halos == nil {
		s.halos = make([]core.ImageSource, len(s.clusters))
	}
	width, spark := min(.62, .28+a.r*.00082), min(.84, .35+a.r*.0012)
	for i, cluster := range s.clusters {
		center := project(cluster.origin)
		if i < len(s.targets) {
			s.targets[i] = center
		}
		c := cluster.color
		glow := float32(.88)
		if cluster.live {
			glow += .06
		}
		r, mid, edge := a.r*.283, float32(.196), float32(.045)
		if i == len(s.clusters)-1 {
			r, mid = a.r*.386, .37
		}
		if s.basicEffects {
			if s.halos[i].Pixels == nil {
				s.halos[i] = clusterHalo(c, mid, edge)
			}
			d.SetAlpha(glow).DrawImageIn(s.halos[i], center.x-r, center.y-r, 2*r, 2*r).SetAlpha(1)
		} else {
			d.SetFillGradient(core.CanvasRadial(center.x, center.y, 0, center.x, center.y, r,
				core.GradientStop{Color: c.Faded(glow)},
				core.GradientStop{Offset: .27, Color: c.Faded(mid)},
				core.GradientStop{Offset: .63, Color: c.Faded(edge)},
				core.GradientStop{Offset: 1, Color: c.Faded(0)},
			)).BeginPath().Ellipse(center.x, center.y, r, r).Fill()
		}
		// Batch all filaments of a cluster into one path. Add sparks only
		// at the junctions, leaving the filigree visible between them.
		d.SetStrokeColor(c.Faded(.55)).SetLineWidth(width).BeginPath()
		for j, v := range cluster.strands {
			q := project(v)
			if j%filamentLength == 0 {
				d.MoveTo(q.x, q.y)
			} else {
				d.LineTo(q.x, q.y)
				if j%4 == 3 {
					next := project(cluster.strands[j-3])
					d.LineTo(next.x, next.y).MoveTo(q.x, q.y)
				}
			}
		}
		d.Stroke().SetFillColor(ui.Mix(c, core.RGB(0xffffff), .28)).BeginPath()
		for j := 1; j < len(cluster.strands); j += 5 {
			q := project(cluster.strands[j])
			d.Rect(q.x-spark, q.y-spark, 2*spark, 2*spark)
		}
		d.Fill()
		if cluster.live {
			s.traceSector(d, i, center, c, glow)
		} else if i == len(s.clusters)-1 {
			stellarFlare(d, center, c, a.r*glow*.31)
		}
	}
	d.Restore()
}
