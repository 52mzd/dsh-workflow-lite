//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// The bezel tracks the Moon clockwise from new at noon to full at six.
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
			a := newDial(d, size)
			silver, gold := core.RGB(0xd2e5fd), core.RGB(0xffd395)
			d.SetFillGradient(core.CanvasLinear(0, 0, 2*a.r, 2*a.r,
				core.GradientStop{Color: core.RGB(0x466183)},
				core.GradientStop{Offset: .43, Color: core.RGB(0x0a1527)},
				core.GradientStop{Offset: .72, Color: core.RGB(0x070e1d)},
				core.GradientStop{Offset: 1, Color: core.RGB(0x354b62)},
			)).BeginPath().Ellipse(a.x, a.y, a.r*.98, a.r*.98).Fill()
			a.stroke(.965, 0, 360, .75, silver.Faded(.54))
			a.stroke(.965, 278, 354, .95, silver)
			a.stroke(.965, 103, 147, .95, silver.Faded(.84))
			a.scale(60, .872, .916, .65, silver.Faded(.57))
			a.scale(12, .827, .922, .85, silver)
			a.scale(4, .807, .928, 1.35, gold)
			angle := float32(phase.Get() * 180 / math.Pi)
			a.dot(.865, angle, 2.7, core.RGB(0x091322))
			a.dot(.865, angle, 1.8, gold)
			a.dot(.865, angle, .8, core.RGB(0xfffae0))
			r := a.r * .735
			d.DrawImageIn(core.ImageSource{Pixels: disc.Get(), Frozen: true}, a.x-r, a.y-r, 2*r, 2*r)
			a.stroke(.735, 0, 360, .65, silver.Faded(.56))
		},
	}
}

// Approximate elongation in radians, using the principal periodic terms
// from Meeus, Astronomical Algorithms §48. Keep the sign of the phase for
// the waxing and waning halves of the watch.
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

// Shade a sphere, with the lit limb on the right while waxing. The fixed
// maria and grain stay put as the terminator crosses the same landscape.
func lunarDisc(phase float64) *image.RGBA {
	const diameter = 132 // 44 pt at 3x
	img := image.NewRGBA(image.Rect(0, 0, diameter, diameter))
	rng := rand.New(rand.NewPCG(51, 31))
	s, c := math.Sincos(phase)
	channel := func(v float64) uint8 { return uint8(min(255, v)) }
	for i := range diameter {
		y := (2*float64(i)+1)/diameter - 1
		for j := range diameter {
			x := (2*float64(j)+1)/diameter - 1
			z2 := 1 - x*x - y*y
			if z2 <= 0 {
				continue
			}
			z := math.Sqrt(z2)
			light := s*x - c*z
			grain := rng.Float64() - .5
			rock := lunarAlbedo(x, y, grain)
			// Blue earthshine on the shadowed hemisphere and a warm
			// ivory highlight on the sunlit side of the terminator.
			v := rock * (.76 + .24*z)
			pixel := color.RGBA{channel(46 * v), channel(64 * v), channel(91 * v), 255}
			if light > 0 {
				v = rock * (.58 + .42*math.Sqrt(light))
				pixel = color.RGBA{channel(255 * v), channel(248 * v), channel(230 * v), 255}
			}
			img.SetRGBA(j, i, pixel)
		}
	}
	return img
}

func lunarAlbedo(x, y, grain float64) float64 {
	// A small fan of pale rays from Tycho across the southern highlands.
	dx, dy := x+.14, y-.68
	distance := math.Sqrt(dx*dx + dy*dy)
	ray := math.Cos(14 * math.Atan2(dy, dx))
	rock := .97 + .18*grain + max(0, .96-distance)*(.07+.17*max(0, 2*ray-1))
	if distance < .044 {
		return .78 + distance*11
	}
	// Distort the shorelines at two scales so the seas remain legible
	// when the disc is reduced to a few dozen screen pixels.
	x += .05*math.Sin(19*y+5*x) + .065*grain
	y += .035*math.Sin(26*x-7*y) + .08*grain
	rock += .06*math.Sin(37*x+19*y) + .041*math.Cos(29*y-7*x)
	albedo := 1.0
	for _, sea := range [...]struct{ x, y, r float64 }{
		{-.25, -.49, .30}, {-.56, -.25, .29}, {-.71, .03, .23},
		{-.33, .30, .19}, {-.54, .42, .095}, {.22, -.42, .205},
		{.47, -.13, .205}, {.72, .065, .125}, {.56, .22, .075},
		{.79, -.31, .098}, {-.395, -.06, .107}, {-.55, .09, .105},
	} {
		dx, dy := x-sea.x, y-sea.y
		albedo = min(albedo, .62+.29*(dx*dx+dy*dy)/(sea.r*sea.r))
	}
	return rock * albedo
}
