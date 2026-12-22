//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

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
			r := a.r * .8
			d.DrawImageIn(core.ImageSource{Pixels: disc.Get(), Frozen: true}, a.x-r, a.y-r, 2*r, 2*r)
			// A mid-tone hairline keeps both new and full moons visible on wallpaper.
			a.stroke(.8, 0, 360, 1, core.RGB(0x8496ac))
		},
	}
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
	const diameter = 192 // 48 pt at 4x
	const radius = diameter / 2
	img := image.NewRGBA(image.Rect(0, 0, diameter, diameter))
	shadow := color.RGBA{0x20, 0x2c, 0x40, 0xff}
	light := color.RGBA{0xf4, 0xf7, 0xfc, 0xff}
	s, c := math.Sincos(phase)
	for y := range diameter {
		dy := float64(y) + .5 - radius
		half := math.Sqrt(radius*radius - dy*dy)
		width := int(math.Round(half))
		split := int(math.Round(half * c))
		for x := -width; x < width; x++ {
			pixel := shadow
			if x >= split {
				pixel = light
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
