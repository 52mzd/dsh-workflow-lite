//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"math/rand/v2"
	"unicode/utf8"

	"github.com/52mzd/dsh-workflow-lite/native/internal/desktopui"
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
	desktop, interactive bool
	basicEffects         bool
	halos                []core.ImageSource
	clusters             []stellarCluster
	targets              []point
	sectors              []stellarSector
	labels               sectorLabels
	frame                skyFrame
	r                    float32
	center               point
	spin                 float64
	flatten              float32
}

var stellarSpectrum = [...]uint32{
	0x46ffe1, 0x929aff, 0xff689f, 0xff76dc, 0x6296ff, 0x50e6ff,
	0xffc565, 0xff8761, 0xdfff66, 0x76ffbd, 0x61f4ff, 0xc8bcff,
}

func newStellarSky(p Project) *stellarSky {
	// Use the same focus window as the adjacent workflow preview.
	return stellarField(stepSectors(p), p.Generation != "" && p.Ref != "", false)
}

func stellarField(sectors []stellarSector, interactive, desktop bool) *stellarSky {
	segments := len(sectors)
	// Several lobes for a short workflow keep the total vertex count
	// bounded and keep each step's targets in its own dial sector.
	lobes := max(1, (len(stellarSpectrum)+segments/2)/max(1, segments))
	n := segments * lobes
	rng := rand.New(rand.NewPCG(13, 41))
	sky := &stellarSky{
		sectors: sectors, targets: make([]point, n), clusters: make([]stellarCluster, 0, n+1),
		interactive: interactive, desktop: desktop,
	}
	// The final, white nucleus is the common hub. It has no step target.
	for i := 0; i <= n; i++ {
		c := stellarCluster{color: core.RGB(0xf5fcff)}
		paths := 28
		if i < n {
			step := sectors[i/lobes]
			c.key, c.live = step.key, step.live
			c.color = core.RGB(stellarSpectrum[i*len(stellarSpectrum)/n])
			if !step.complete && !step.current {
				c.color = c.color.Faded(.70)
			}
			a := (float64(i)+.5)*2*math.Pi/float64(n) - math.Pi/2
			c.origin = stellarPoint{.414 * float32(math.Cos(a)), .414 * float32(math.Sin(a)), .16 * float32(math.Sin(3*a))}
			paths = 144 / n
			if desktop {
				// Small variations in altitude break up the circular necklace.
				// Keep the colour clusters separated even in the oblique view.
				radius := float32(.416 + .061*math.Cos(5*a+.3))
				c.origin.x, c.origin.y = radius*float32(math.Cos(a)), radius*float32(math.Sin(a))
				c.origin.z *= .67
				paths = 174 / n
			}
		} else if desktop {
			paths = 38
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
			wander := float32(.037)
			if desktop {
				wander = [...]float32{.039, .039, .026, .018}[branch%4]
			}
			for k := range filamentLength {
				v.x += (c.origin.x-v.x)*.062 + wander*float32(rng.NormFloat64())
				v.y += (c.origin.y-v.y)*.062 + wander*float32(rng.NormFloat64())
				v.z += (c.origin.z-v.z)*.062 + wander*float32(rng.NormFloat64())
				q := v
				if desktop && i < n && branch%4 == 0 {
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

func (s *stellarSky) draw(d *core.Drawing, size core.Size, cam stellarCamera, t float64) {
	a := newDial(d, size)
	if a.r <= 0 || !s.desktop && len(s.sectors) == 0 {
		s.r = 0
		return
	}
	if s.desktop {
		a.r *= .965
	} else {
		a.r *= .98
	}
	s.r = a.r
	spin, tilt := cam.spin+t*.085, cam.tilt+.075*math.Sin(t*.64)
	sx, cx := float32(math.Sin(spin)), float32(math.Cos(spin))
	sy, cy := float32(math.Sin(tilt)), float32(math.Cos(tilt))
	s.center, s.spin, s.flatten = point{a.x, a.y}, spin, cy
	project := func(v stellarPoint) point {
		x, y := cx*v.x-sx*v.y, sx*v.x+cx*v.y
		scale := a.r / (1 - .24*(sy*y+cy*v.z))
		y = cy*y - sy*v.z
		if s.desktop {
			// Perspective can push a strand into the text track. Bring only
			// its outer tip back to the luminous field without clipping it.
			if d2 := (x*x + y*y) * scale * scale; d2 > a.r*a.r*.674*.674 {
				scale *= a.r * .674 / float32(math.Sqrt(float64(d2)))
			}
		}
		return point{a.x + x*scale, a.y + y*scale}
	}
	d.Save().Translate(a.x, a.y).Scale(1, cy).Rotate(float32(spin))
	if s.desktop {
		s.desktopRings(d)
	} else {
		s.engrave(d)
	}
	d.Restore()
	d.Save()
	if !s.basicEffects {
		d.SetComposite(core.CompositeLighter)
	} else if s.halos == nil {
		s.halos = make([]core.ImageSource, len(s.clusters))
	}
	width, spark := float32(.31), float32(.37)
	if s.desktop {
		width, spark = min(.62, .28+a.r*.00082), min(.84, .35+a.r*.0012)
	}
	for i, cluster := range s.clusters {
		center := project(cluster.origin)
		if i < len(s.targets) {
			s.targets[i] = center
		}
		c := cluster.color
		glow := float32(.88)
		if cluster.live {
			glow += .06 * (1 + float32(math.Sin(t*3)))
		}
		r, mid, edge := a.r*.32, float32(.37), float32(.085)
		if s.desktop {
			r, mid, edge = a.r*.283, .196, .045
			if i == len(s.clusters)-1 {
				r, mid = a.r*.386, .37
			}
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
				if s.desktop && j%4 == 3 {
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
		if s.desktop && cluster.live {
			s.traceSector(d, i, center, c, glow)
		} else if s.desktop && i == len(s.clusters)-1 {
			stellarFlare(d, center, c, a.r*glow*.31)
		}
	}
	d.Restore()
}

func (s *stellarSky) engrave(d *core.Drawing) {
	a := dial{Drawing: d, r: s.r}
	ice := core.RGB(0xcbf3ff)
	d.SetFillColor(core.RGBA(0x020917, .7)).BeginPath().Ellipse(0, 0, a.r, a.r).Fill()
	a.stroke(.99, 0, 360, .5, ice.Faded(.5))
	a.stroke(.92, 0, 360, .45, ice.Faded(.35))
	a.stroke(.73, 0, 360, .8, ice.Faded(.36))
	a.scale(144, .75, .80, 1.55, ice.Faded(.66))
	a.scale(144, .765, .78, 2.0, ice.Faded(.85))
	a.scale(120, .935, .946, .62, ice.Faded(.43))
	a.scale(36, .955, .99, 1, ice.Faded(.5))
	arc := float32(360) / float32(len(s.sectors))
	for i, v := range s.sectors {
		start := arc * float32(i)
		cluster := s.clusters[i*(len(s.clusters)-1)/len(s.sectors)]
		c := cluster.color
		a.stroke(.915, start+1, start+arc-1, 1, c.Faded(.65))
		a.stroke(.805, start+2, start+arc-2, 1, c.Faded(.45))
		a.dot(.96, start, .86, c)
		if cluster.live {
			a.stroke(.95, start+1, start+arc-1, 2.4, c)
			a.dot(.95, start+arc-1, 1.7, ice)
		}
		title := v.key
		if utf8.RuneCountInString(v.title) <= min(12, int(arc/6)) {
			title = v.title
		}
		if utf8.RuneCountInString(v.key) <= 6 {
			angle := radians(start+arc/2) + math.Pi/2
			d.Save().Rotate(angle).Translate(0, -s.r*.86)
			if math.Cos(s.spin+float64(angle)) < 0 {
				d.Rotate(math.Pi)
			}
			d.SetFillColor(ice).SetTextAlign(core.TextAlignCenter).FillText(title, 0, 2, desktopui.Font(8, ui.Semibold))
			d.Restore()
		}
	}
}
