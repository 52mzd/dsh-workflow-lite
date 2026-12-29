//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const moonFrame core.Points = 64

func (h hud) moon(cx *core.Scope, open string) core.Node {
	b := h.button("toggle", "", h.command(open), h.moonArt(cx)...)
	b.Style.Width, b.Style.Height, b.Style.CornerRadius = core.Pt(moonFrame), core.Pt(moonFrame), moonFrame/2
	b.Style.Hover = nil
	b.OnFileDrop = h.Drop
	if h.skin == SkinOriginal {
		// Reposition without remounting: bindMoon must distinguish the
		// shrink under a stationary pointer from the next mouse move.
		b.StyleFunc = func() core.Style { return moonAt(h.floatingOrigin(cx)) }
	}
	h.hover.bindMoon(&b)
	hint := "移入预览或按住拖动"
	if h.placement.canDrag() {
		h.placement.bindDrag(&b)
	} else if h.Drag != nil && h.placement != nil {
		// The compositor consumes clicks on native drag handles. Reserve
		// only the large star so the moon itself stays clickable.
		star := h.Drag(core.Box("w-[22px] h-[22px]"))
		b.Children = append(b.Children, core.Box("absolute top-[9px] right-[9px]", star))
		hint = "移入预览，点击月亮展开，按住右上角星星拖动"
	}
	b.LabelFunc = func() string {
		s := h.State()
		name, detail := h.summary(s)
		if s.Waiting != "" {
			detail += "，" + s.Waiting
		}
		return name + "，" + detail + "，" + hint
	}
	start := b.OnPressDown
	b.OnPressDown = func(e core.PressEvent) {
		h.hover.cancel()
		if start != nil {
			start(e)
		}
	}
	v := core.Box("w-full h-full items-center justify-center", b)
	v.TestID = "launcher"
	return v
}

func (h hud) moonArt(cx *core.Scope) []core.Node {
	waiting := core.Show{When: func() bool {
		s := h.State()
		if s.Waiting != "" {
			return true
		}
		for _, p := range s.Projects {
			if p.Status == "waiting" {
				return true
			}
		}
		return false
	}, Then: func(*core.Scope) core.Node {
		return core.View{
			TestID: "launcher-lunar-waiting",
			Class:  "absolute top-[2px] right-[2px] w-[13px] h-[13px] rounded-full",
			Style:  core.Style{Background: h.danger, BorderWidth: 1, BorderColor: h.ink, PointerEvents: core.PointerEventsNone},
		}
	}}
	return []core.Node{core.Box("w-[60px] h-[60px]", lunarDial(cx)), waiting}
}

// Recheck the wall clock on the hour, independently of session activity.
func lunarDial(cx *core.Scope) core.Node {
	phase := core.NewSignal(cx, 0.0)
	var refresh func()
	refresh = func() {
		now := cx.WallTime()
		phase.Set(lunarPhase(now))
		next := now.Add(time.Hour - time.Duration(now.Minute())*time.Minute)
		cx.AfterFunc(next.Truncate(time.Minute).Sub(now), refresh)
	}
	refresh()
	disc := core.NewMemo(cx, func() *image.RGBA { return lunarDisc(phase.Get()) })
	return core.Canvas{
		TestID: "launcher-lunar-dial", Class: "absolute inset-0",
		Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, size core.Size) {
			drawLunarEmblem(d, size, disc.Get())
		},
	}
}

const (
	lunarRadius = 21
	lunarRim    = 1.15
)

var (
	lunarShade = core.MustParsePath("M-19-9A21 21 0 0 0 15.5 14C-3 22-18 9-19-9Z")
	lunarSpark = core.MustParsePath("M0-8 C1.4-2.2 2.2-1.4 8 0 C2.2 1.4 1.4 2.2 0 8 C-1.4 2.2-2.2 1.4-8 0 C-2.2-1.4-1.4-2.2 0-8Z")
)

// Moon Orbit's 64-unit artboard fits inside the existing hit target. Only
// the light moves with the phase. The relief and stars stay in place.
func drawLunarEmblem(d *core.Drawing, size core.Size, disc *image.RGBA) {
	const side = 52
	d.Save().Translate((float32(size.Width)-side)/2, (float32(size.Height)-side)/2).Scale(side/64.0, side/64.0)
	d.Save().Translate(29.5, 34)
	const outer = lunarRadius + lunarRim/2
	d.SetFillColor(core.RGB(0xcbdef0)).BeginPath().Ellipse(0, 0, outer, outer).Fill()
	d.DrawImageIn(core.ImageSource{Pixels: disc, Frozen: true}, -lunarRadius, -lunarRadius, 2*lunarRadius, 2*lunarRadius)
	d.SetFillColor(core.RGBA(0x78a1cd, .40)).FillPath(lunarShade, core.NonZero)
	d.SetFillColor(core.RGBA(0x6489ab, .24)).BeginPath().
		Ellipse(-9, -5, 3.8, 3.8).Ellipse(-4, -11, 1.7, 1.7).Ellipse(4, 10, 2.4, 2.4).Fill()
	d.Restore()

	d.Save().Translate(46, 17).Scale(8.5/8, 8.5/8)
	d.SetStrokeColor(core.RGB(0x142944)).SetLineWidth(4.2).SetLineJoin(core.JoinRound).StrokePath(lunarSpark)
	d.SetFillColor(core.RGB(0xfff9e7)).FillPath(lunarSpark, core.NonZero)
	d.Restore()
	d.SetFillColor(core.RGB(0xe3f6ff))
	d.Save().Translate(55, 28).Scale(3.1/8, 3.1/8).FillPath(lunarSpark, core.NonZero).Restore()
	d.BeginPath().Ellipse(33, 6, 1.5, 1.5).Fill()
	d.Restore()
}

// Approximate elongation in radians, using the principal periodic terms
// from Meeus, Astronomical Algorithms §48. Keep the sign of the phase for
// the waxing and waning halves of the cycle.
func lunarPhase(t time.Time) float64 {
	const deg = math.Pi / 180
	centuries := (float64(t.Unix()) - 946728000) / (86400 * 36525) // J2000
	d := (297.8501921 + 445267.1114034*centuries) * deg
	sun := (357.5291092 + 35999.0502909*centuries) * deg
	moon := (134.9633964 + 477198.8675055*centuries) * deg
	correction := 6.289*math.Sin(moon) - 2.100*math.Sin(sun) +
		1.274*math.Sin(2*d-moon) + .658*math.Sin(2*d) +
		.214*math.Sin(2*moon) + .110*math.Sin(d)
	return math.Remainder(d+correction*deg, 2*math.Pi)
}

// The terminator is an ellipse. On each scanline its distance from the
// centre is the half chord scaled by cos(phase). Mirror it for waning.
func lunarDisc(phase float64) *image.RGBA {
	const diameter = 192
	const radius = diameter / 2
	// Only the lit side covers the inner half of the outline.
	const darkRadius = radius * (lunarRadius - lunarRim/2) / lunarRadius
	img := image.NewRGBA(image.Rect(0, 0, diameter, diameter))
	shadow := color.RGBA{0x14, 0x29, 0x44, 0xff}
	light := color.RGBA{0xff, 0xf9, 0xe7, 0xff}
	s, c := math.Sincos(phase)
	for y := range diameter {
		dy := float64(y) + .5 - radius
		half := math.Sqrt(radius*radius - dy*dy)
		width := int(math.Round(half))
		darkWidth := int(math.Round(math.Sqrt(max(0, darkRadius*darkRadius-dy*dy))))
		split := int(math.Round(half * c))
		for x := -width; x < width; x++ {
			pixel := shadow
			if x >= split {
				pixel = light
			} else if x < -darkWidth || x >= darkWidth {
				continue
			}
			col := radius + x
			if s < 0 {
				col = diameter - 1 - col
			}
			img.SetRGBA(col, y, pixel)
		}
	}
	return img
}
