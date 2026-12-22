//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// One color identifies a step on the ring and across repeated visits in
// the execution list, irrespective of the number of lobes in the cloud.
func sectorColor(index, count int) core.Color {
	return core.RGB(stellarSpectrum[index*len(stellarSpectrum)/count])
}

func newDesktopSky(p Project) *stellarSky {
	if !canPreview(p) || p.Root == "" || p.Status == "offline" || p.Temporary && p.Generation == "" {
		p = Project{}
	}
	s := newStellarSky(p)
	s.desktop = true
	if len(s.steps) == 0 {
		s.clusters = standbyGalaxy(s.clusters[0])
		return s
	}
	// Several lobes can belong to the same step. Keep their hue close to
	// their engraved sector and give only its middle lobe the live beacon.
	s.steps = slices.Clone(s.steps)
	lobes := len(s.targets) / len(s.steps)
	for i, step := range s.steps {
		group := s.clusters[i*lobes : (i+1)*lobes]
		mid := group[lobes/2]
		mid.color = sectorColor(i, len(s.steps))
		if !completedStep(step) && step.ID != p.Current {
			mid.color = mid.color.Faded(.70)
		}
		group[lobes/2] = mid
		for j := range group {
			if j != lobes/2 {
				group[j].live = false
				if len(s.steps) > 1 {
					group[j].color = ui.Mix(mid.color, group[j].color, .3)
				}
			}
		}
		s.steps[i] = displayStep(p, step)
	}
	return s
}

// An unbound conversation has no step sectors or pick targets. Keep the
// rotating depth cue using a single spiral cloud instead of invented nodes.
func standbyGalaxy(coreStar stellarCluster) []stellarCluster {
	rng := rand.New(rand.NewPCG(85, 16))
	colors := [...]uint32{0x63e8ff, 0x8a9dff, 0x6effd5, 0xc490ff}
	cloud := make([]stellarCluster, len(colors), len(colors)+1)
	for i, color := range colors {
		offset := 2 * math.Pi * float64(i) / float64(len(colors))
		c := &cloud[i]
		c.color = core.RGB(color).Faded(.75)
		c.origin = stellarPoint{x: .34 * float32(math.Cos(offset+1.73)), y: .34 * float32(math.Sin(offset+1.73))}
		c.strands = make([]stellarPoint, 0, 32*filamentLength)
		for range 32 {
			phase := offset + rng.NormFloat64()*.19
			z := rng.NormFloat64() * .055
			start := rng.Float64() * .38
			for j := range filamentLength {
				r := .028 + start + float64(j)*.019 + rng.NormFloat64()*.012
				a := phase + 5.1*r + rng.NormFloat64()*.055
				c.strands = append(c.strands, stellarPoint{
					x: float32(r * math.Cos(a)), y: float32(r * math.Sin(a)),
					z: float32(z + .095*math.Sin(a*2) + rng.NormFloat64()*.022),
				})
			}
		}
	}
	return append(cloud, coreStar)
}

// Stationary glass rim and distant stars. Keeping them on a separate
// canvas means an animation frame only has to repaint the rotating mesh.
func stellarBackdrop(d *core.Drawing, size core.Size) {
	a := newDial(d, size)
	ice, blue := core.RGB(0xc9faff), core.RGB(0x68d6ff)
	d.SetFillGradient(core.CanvasRadial(a.x, a.y, 0, a.x, a.y, a.r,
		core.GradientStop{Color: core.RGBA(0x133651, .93)},
		core.GradientStop{Offset: .32, Color: core.RGBA(0x08162b, .95)},
		core.GradientStop{Offset: .72, Color: core.RGBA(0x020817, .94)},
		core.GradientStop{Offset: .93, Color: core.RGBA(0x001428, .90)},
		core.GradientStop{Offset: .985, Color: core.RGBA(0x05253d, .79)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x0f4357, .50)},
	)).BeginPath().Ellipse(a.x, a.y, a.r, a.r).Fill()
	rng := rand.New(rand.NewPCG(25, 31))
	for _, magnitude := range []float32{.32, .64, 1} {
		d.SetFillColor(ice.Faded(.62 * magnitude)).BeginPath()
		w := (.5 + a.r*.0019) * magnitude
		for range int(a.r * .45 / magnitude) {
			x, y := a.pos(.94*float32(math.Sqrt(rng.Float64())), 360*rng.Float32())
			d.Rect(x-w/2, y-w/2, w, w)
		}
		d.Fill()
	}
	a.stroke(.997, 0, 360, 1, ice.Faded(.72))
	a.stroke(.987, 0, 360, .7, blue.Faded(.5))
	a.stroke(.948, 0, 360, 1, ice.Faded(.27))
	a.scale(240, .966, .975, .85, blue.Faded(.49))
	a.scale(48, .953, .98, 1.1, ice.Faded(.7))
	for angle := float32(0); angle < 360; angle += 90 {
		a.stroke(.989, angle+4, angle+29, 2, ice.Faded(.8))
		a.stroke(.985, angle+31, angle+55, 1, blue)
		a.dot(.967, angle, 2, ice)
	}
}

func (s *stellarSky) desktopRings(d *core.Drawing) {
	a := dial{Drawing: d, r: s.r}
	ice, aqua := core.RGB(0xe5fbff), core.RGB(0x72e4ff)
	// A double glass track with a graduated inner light bar.
	a.stroke(.86, 0, 360, .17*a.r, core.RGBA(0x021224, .83))
	a.stroke(.95, 0, 360, 1, aqua.Faded(.52))
	a.stroke(.775, 0, 360, .8, ice.Faded(.44))
	a.stroke(.71, 0, 360, .8, aqua.Faded(.42))
	a.scale(120, .724, .764, a.r*.013, ice.Faded(.44))
	a.scale(120, .736, .753, a.r*.013, ice.Faded(.91))
	a.scale(60, .957, .981, 1.1, ice.Faded(.6))
	if len(s.steps) == 0 {
		for start := float32(0); start < 360; start += 90 {
			a.stroke(.896, start+4, start+74, 1.1, aqua.Faded(.55))
			a.stroke(.835, start+21, start+85, 1, ice.Faded(.42))
			a.dot(.896, start+4, 1.75, ice)
		}
		return
	}
	arc := 360 / float32(len(s.steps))
	lobes := (len(s.clusters) - 1) / len(s.steps)
	for i, step := range s.steps {
		start, end := arc*float32(i)+1, arc*float32(i+1)-1
		cluster := s.clusters[i*lobes+lobes/2]
		c := cluster.color
		a.stroke(.937, start, end, 1.85, c)
		a.dot(.937, start, 1.55, c)
		if cluster.live {
			a.stroke(.859, start, end, .15*a.r, c.Faded(.15))
			a.stroke(.79, start, end, 2, c)
			a.stroke(.987, start, end, 2.5, c)
			a.dot(.987, end, 2.4, ice)
		} else if completedStep(step) {
			a.stroke(.79, start, end, 1.2, c.Faded(.76))
		}
		angle := radians((start+end)/2) + math.Pi/2
		d.Save().Rotate(angle).Translate(0, -s.r*.86)
		if math.Cos(s.spin+float64(angle)) < 0 {
			d.Rotate(math.Pi)
		}
		font := core.Font{Size: core.Points(max(10, min(16, a.r*.048))), Weight: ui.Semibold}
		width := min(.74*a.r, .84*a.r*(end-start)*math.Pi/180)
		text, _ := graphLabel(strings.TrimSpace(step.ID+" "+stepTitle(step)), false, func(label string) bool {
			return d.MeasureText(label, font) <= width
		})
		d.SetTextAlign(core.TextAlignCenter)
		y := float32(font.Size) * .34
		if a.r >= 270 {
			label, _ := darkGraph.state(step)
			small := core.Font{Size: font.Size * .75, Weight: ui.Medium}
			d.SetFillColor(ui.Mix(c, ice, .48)).FillText(label, 0, float32(font.Size)*1.04, small)
			y = -.07 * float32(font.Size)
		}
		d.SetFillColor(ice).FillText(text, 0, y, font)
		d.Restore()
	}
}

func (s *stellarSky) traceSector(d *core.Drawing, i int, center point, c core.Color, glow float32) {
	sector := i / (len(s.targets) / len(s.steps))
	angle := s.spin + (float64(sector)+.5)*2*math.Pi/float64(len(s.steps))
	sin, cos := math.Sincos(angle)
	x := s.center.x + s.r*.709*float32(sin)
	y := s.center.y - s.r*.709*float32(cos)*s.flatten
	a := dial{d, center.x, center.y, s.r * glow}
	a.stroke(.09, 0, 360, 1, c.Faded(.66))
	a.stroke(.102, 225, 310, 1, c)
	d.SetStrokeColor(c.Faded(.87)).SetLineWidth(.9).BeginPath().MoveTo(x, y).LineTo(center.x, center.y).Stroke()
	d.SetFillColor(core.RGB(0xffffff)).BeginPath().Ellipse(x, y, 2, 2).Fill()
}

func stellarFlare(d *core.Drawing, center point, c core.Color, radius float32) {
	a := dial{d, center.x, center.y, radius}
	d.SetFillColor(c.Faded(.79)).BeginPath().MoveTo(a.pos(.107, 0))
	for _, v := range []float32{90, 180, 270, 360} {
		x, y := a.pos(.107, v)
		d.QuadTo(center.x, center.y, x, y)
	}
	d.ClosePath().Fill()
}
