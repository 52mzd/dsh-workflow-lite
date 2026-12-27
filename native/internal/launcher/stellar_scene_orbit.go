//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"math/rand/v2"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// One color identifies a step on the ring and across repeated visits in
// the execution list, irrespective of the number of lobes in the cloud.
func sectorColor(index, count int) core.Color {
	return core.RGB(stellarSpectrum[index*len(stellarSpectrum)/count])
}

// A key is the opaque target of an interaction, never the label to paint.
// Project keys may be absolute paths. Only the display name is engraved.
type stellarSector struct {
	key, title, detail      string
	info, status            string
	tone                    core.Color
	current, live, complete bool
}

func stepSectors(p Project) []stellarSector {
	steps := previewSteps(p)
	sectors := make([]stellarSector, len(steps))
	for i, step := range steps {
		label, _ := darkGraph.state(displayStep(p, step))
		sectors[i] = stellarSector{
			key: step.ID, title: strings.TrimSpace(step.ID + " " + stepTitle(step)), detail: label,
			tone: sectorColor(i, len(steps)), current: step.ID == p.Current,
			live: liveStep(p, step), complete: completedStep(step),
		}
	}
	return sectors
}

func projectSectors(s State) []stellarSector {
	names := projectNames(s.Projects)
	count := min(previewLimit, len(s.Projects))
	start := min(max(0, s.Selected-count+1), len(s.Projects)-count)
	sectors := make([]stellarSector, 0, count)
	for i, p := range s.Projects[start : start+count] {
		stage, task := "", ""
		if canPreview(p) && p.Status != "offline" && (!p.Temporary || p.Generation != "") {
			stage = stageLabel(p, true)
			task = p.Task
		}
		if stage == "" {
			stage = statusLabel(p)
		}
		sectors = append(sectors, stellarSector{
			key: p.Root, title: names[p.Root], detail: activityLabel(p, stage, ""),
			info: task, status: statusLabel(p), tone: sectorColor(i+start, len(s.Projects)),
			current: true, live: p.Status == "waiting", complete: p.Status == "completed",
		})
	}
	return sectors
}

func hasStepSectors(p Project) bool {
	return p.Root != "" && p.Status != "offline" && canPreview(p) && (!p.Temporary || p.Generation != "")
}

func newDesktopSky(p Project) *stellarSky {
	if !hasStepSectors(p) {
		p = Project{}
	}
	return desktopField(stepSectors(p), p.Generation != "" && p.Ref != "")
}

func desktopField(sectors []stellarSector, interactive bool) *stellarSky {
	s := stellarField(sectors, interactive, true)
	if len(sectors) == 0 {
		s.clusters = standbyGalaxy(s.clusters[0])
		return s
	}
	// Multiple lobes can belong to a single sector. Keep a broad spectrum
	// even in a single-project view. Only the middle lobe traces activity.
	lobes := len(s.targets) / len(sectors)
	for i, sector := range sectors {
		group := s.clusters[i*lobes : (i+1)*lobes]
		c := sector.tone
		if !sector.complete && !sector.current {
			c = c.Faded(.70)
		}
		for j := range group {
			if j == lobes/2 {
				group[j].color = c
			} else {
				group[j].live = false
				if lobes <= 3 {
					group[j].color = ui.Mix(c, group[j].color, .66)
				}
			}
		}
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
	ice, blue := core.RGB(0xe7f2ff), core.RGB(0x93b1ce)
	d.SetFillGradient(core.CanvasRadial(a.x, a.y, 0, a.x, a.y, a.r,
		core.GradientStop{Color: core.RGBA(0x29313e, .95)},
		core.GradientStop{Offset: .32, Color: core.RGBA(0x151922, .95)},
		core.GradientStop{Offset: .72, Color: core.RGBA(0x070b12, .94)},
		core.GradientStop{Offset: .93, Color: core.RGBA(0x06090f, .93)},
		core.GradientStop{Offset: .985, Color: core.RGBA(0x06080d, .86)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x090d17, .50)},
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
	a.stroke(.997, 0, 360, .65, ice.Faded(.33))
	a.stroke(.987, 0, 360, .7, blue.Faded(.5))
	a.stroke(.948, 0, 360, 1, ice.Faded(.27))
	a.scale(360, .969, .976, .7, blue.Faded(.59))
	a.scale(48, .962, .98, .84, ice.Faded(.55))
	for angle := float32(0); angle < 360; angle += 90 {
		a.stroke(.989, angle+4, angle+29, 1, ice.Faded(.58))
		a.stroke(.985, angle+31, angle+55, .8, blue.Faded(.47))
		a.dot(.967, angle, 1.1, ice)
	}
}

func (s *stellarSky) desktopRings(d *core.Drawing) {
	a := dial{Drawing: d, r: s.r}
	ice, aqua := core.RGB(0xeaf4ff), core.RGB(0x99ecff)
	// Graduated light bars, fine separator rings and the engraved sectors
	// revolve as one dial. Reuse the same paths across colour groups.
	a.stroke(.853, 0, 360, .18*a.r, core.RGBA(0x0a0e14, .76))
	a.stroke(.95, 0, 360, .6, ice.Faded(.34))
	a.stroke(.798, 0, 360, .7, ice.Faded(.34))
	a.stroke(.694, 0, 360, .7, ice.Faded(.48))
	a.scale(120, .681, .689, .75, ice.Faded(.4))
	a.scale(60, .954, .972, 1, ice.Faded(.42))
	a.scale(84, .71, .778, a.r*.037, ice.Faded(.09))
	for tier := 0; tier < 4; tier++ {
		r := .772 - .017*float32(tier)
		for _, blue := range []bool{true, false} {
			c := ice
			if blue {
				c = aqua
			}
			d.SetStrokeColor(c.Faded(.93 - .095*float32(tier))).SetLineWidth(a.r * .034).BeginPath()
			for i := 0; i < 84; i++ {
				if (i%17 < 3) != blue || (i*29+i/7)%5 < tier {
					continue
				}
				angle := 360 * float32(i) / 84
				d.MoveTo(a.pos(r, angle)).LineTo(a.pos(r+.009, angle))
			}
			d.Stroke()
		}
	}
	if len(s.sectors) == 0 {
		for start := float32(0); start < 360; start += 90 {
			a.stroke(.896, start+4, start+74, 1.1, aqua.Faded(.55))
			a.stroke(.835, start+21, start+85, 1, ice.Faded(.42))
			a.dot(.896, start+4, 1.75, ice)
		}
		return
	}
	arc := 360 / float32(len(s.sectors))
	lobes := (len(s.clusters) - 1) / len(s.sectors)
	labels := s.fitLabels(d, arc)
	d.SetTextAlign(core.TextAlignCenter)
	for i, sector := range labels.entries {
		start, end := arc*float32(i)+1, arc*float32(i+1)-1
		cluster := s.clusters[i*lobes+lobes/2]
		c := cluster.color
		a.stroke(.822, start, end, 1.4, c)
		d.SetStrokeColor(c).SetLineWidth(1).BeginPath().MoveTo(a.pos(.822, start)).LineTo(a.pos(.905, start)).Stroke()
		a.dot(.937, start, 1.1, c)
		if cluster.live {
			a.stroke(.867, start, end, .093*a.r, c.Faded(.13))
			a.stroke(.79, start, end, 1.25, c)
			a.stroke(.943, start, end, 1.5, c)
			a.dot(.943, end, 1.9, ice)
		} else if sector.complete {
			a.stroke(.91, start, end, .7, c.Faded(.56))
		}
		middle := (start + end) / 2
		s.faceLabel(d, middle)
		y := float32(labels.font.Size) * .34
		if a.r >= 140 {
			d.SetFillColor(ui.Mix(c, ice, .48)).FillText(sector.detail, 0, float32(labels.font.Size)*.95, labels.small)
			y = -.1 * float32(labels.font.Size)
		}
		d.SetFillColor(ice).FillText(sector.title, 0, y, labels.font)
		d.Restore()
		if arc >= 120 && sector.status != "" {
			// In a small project set, use the spare space on each side of
			// its name for the task title and the client state.
			s.faceLabel(d, middle-arc*.32)
			d.SetFillColor(c).FillText(sector.status, 0, 2, labels.small).Restore()
			if sector.info != "" {
				s.faceLabel(d, middle+arc*.32)
				d.SetFillColor(ice.Faded(.8)).FillText(sector.info, 0, 2, labels.small).Restore()
			}
		}
	}
}

// Measure each immutable snapshot once per diameter, not on every frame.
// Long project names must fit within their own clickable arc.
type sectorLabels struct {
	r           float32
	font, small core.Font
	entries     []stellarSector
}

func (s *stellarSky) fitLabels(d *core.Drawing, arc float32) sectorLabels {
	if s.labels.r == s.r {
		return s.labels
	}
	font := desktopui.Font(core.Points(max(8, min(15, s.r*.036))), ui.Semibold)
	small := desktopui.Font(font.Size*.78, ui.Medium)
	labels := sectorLabels{r: s.r, font: font, small: small, entries: make([]stellarSector, len(s.sectors))}
	width := min(.48*s.r, .78*s.r*(arc-2)*math.Pi/180)
	fit := func(text string, f core.Font) string {
		if text == "" {
			return ""
		}
		line, _ := graphLabel(text, false, func(v string) bool { return d.MeasureText(v, f) <= width })
		return line
	}
	for i, v := range s.sectors {
		v.title = fit(v.title, font)
		v.detail = fit(v.detail, small)
		if arc >= 120 {
			v.info = fit(v.info, small)
		}
		labels.entries[i] = v
	}
	s.labels = labels
	return labels
}

func (s *stellarSky) faceLabel(d *core.Drawing, angle float32) {
	rad := angle * math.Pi / 180
	d.Save().Rotate(rad).Translate(0, -s.r*.868)
	if math.Cos(s.spin+float64(rad)) < 0 {
		d.Rotate(math.Pi)
	}
}

func (s *stellarSky) traceSector(d *core.Drawing, i int, center point, c core.Color, glow float32) {
	sector := i / (len(s.targets) / len(s.sectors))
	angle := s.spin + (float64(sector)+.5)*2*math.Pi/float64(len(s.sectors))
	sin, cos := math.Sincos(angle)
	x := s.center.x + s.r*.709*float32(sin)
	y := s.center.y - s.r*.709*float32(cos)*s.flatten
	a := dial{d, center.x, center.y, s.r * glow}
	a.stroke(.076, 0, 360, .85, c.Faded(.66))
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
