//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"math"
	"math/rand/v2"

	"github.com/nsgo-dev/nsgo/core"
)

type eclipseScene struct {
	lens *core.OffscreenImage
	dust [280]struct{ angle, distance float64 }
}

// Render the diffuse disc once per transition. Its 100-unit horizon, the
// orbiting filaments and the star trails all use the same optical centre.
func eclipseCanvas(cx *core.Scope, phase func() float64) core.Node {
	var scene eclipseScene
	scene.lens = cx.NewOffscreenImage(core.Size{Width: 1024, Height: 600}, 1.5, drawLens)
	rng := rand.New(rand.NewPCG(25, 31))
	for i := range scene.dust {
		scene.dust[i].angle = rng.Float64() * 2 * math.Pi
		scene.dust[i].distance = rng.Float64()
	}
	return core.Canvas{
		TestID: "studio-eclipse", Class: "absolute inset-0",
		ResolutionScaleFunc: func() float32 {
			size := cx.Env().Window()
			return min(1, 1920/(float32(max(size.Width, size.Height))*cx.Env().PixelRatio()))
		},
		StyleFunc: func() core.Style {
			p := phase()
			opacity := core.EaseInOut.At((1+p)/.36) * (1 - core.EaseInOut.At((p-.1)/.9))
			return core.Style{Background: core.RGB(0x03050a), Opacity: core.Alpha(float32(opacity))}
		},
		Draw: func(d *core.Drawing, size core.Size) {
			p := phase()
			if p == 0 || math.Abs(p) >= 1 || size.Width <= 0 || size.Height <= 0 {
				return
			}
			w, h := float64(size.Width), float64(size.Height)
			short, edge := math.Min(w, h), math.Hypot(w, h)/2
			d.Translate(float32(w/2), float32(h/2))

			horizon := 0.0
			if p < 0 {
				horizon = scene.dive(d, short, edge, 1+p)
			} else {
				drawFlare(d, short, p)
			}
			scene.trails(d, edge, horizon, p)
		},
	}
}

func (scene *eclipseScene) dive(d *core.Drawing, short, edge, t float64) float64 {
	// Interpolate magnification in log space to keep the zoom gradual
	// even when the horizon needs to reach the corners of a wide window.
	base := short * (.065 + .09*core.EaseOut.At(t/.4))
	zoom := core.EaseInOut.At((t - .3) / .7)
	radius := base * math.Pow(edge*1.08/base, zoom)
	scale := float32(radius / 100)
	light := float32(1 - core.EaseInOut.At((t-.77)/.23))
	d.Save().Rotate(float32(-.26+.15*t)).Scale(scale, scale)
	d.SetAlpha(light).DrawImageIn(scene.lens.Source(), -512, -300, 1024, 600)
	d.SetComposite(core.CompositeLighter).SetStrokeColor(core.RGB(0xc6f6ff)).SetLineWidth(.7)
	for _, g := range scene.dust {
		a := math.Mod(g.angle+(1.5+t*3.1)/(.55+g.distance), 2*math.Pi)
		// Fade at each crossing between the near and lensed arcs.
		weight := math.Min(1, 5*math.Abs(math.Sin(a)))
		d.SetAlpha(light * float32(weight*g.distance*(1-g.distance)*1.4))
		drawOrbit(d, float32(135+g.distance*230), float32(a), float32(.15+g.distance*.3), a > math.Pi)
	}
	d.Restore()
	return radius
}

func drawFlare(d *core.Drawing, short, p float64) {
	spread := core.EaseOut.At(p)
	// Bring the light up gradually from black at the handoff.
	d.Save().SetAlpha(float32(core.EaseOut.At(p/.25) * (1 - p)))
	drawGlow(d, float32(short*(.055+spread*.62)),
		core.GradientStop{Color: core.RGB(0xe0f7ff)},
		core.GradientStop{Offset: .11, Color: core.RGB(0x83c6ee)},
		core.GradientStop{Offset: .28, Color: core.RGBA(0x437dad, .4)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x4265a1, 0)})
	d.Restore()
}

func (scene *eclipseScene) trails(d *core.Drawing, edge, horizon, p float64) {
	t := math.Min(1, 1+p)
	offset, spread := .65*(1-t), 1.0
	trail, brightness := .004+.07*t*t*t, .85
	if p > 0 {
		offset, spread = .5, core.EaseOut.At(p)
		trail, brightness = .12*(1-spread), .85*core.EaseOut.At(p/.2)
	}
	d.SetStrokeColor(core.RGB(0xbfeaff)).SetLineWidth(1)
	for _, g := range scene.dust {
		r := edge * spread * (g.distance + offset)
		if r < horizon || r > edge {
			continue
		}
		sin, cos := math.Sincos(g.angle + .25*t)
		x, y := float32(r*cos), float32(r*sin)
		k := float32(1 + trail)
		d.SetAlpha(float32(g.distance*brightness)).BeginPath().MoveTo(x, y).LineTo(x*k, y*k).Stroke()
	}
}

func drawGlow(d *core.Drawing, radius float32, stops ...core.GradientStop) {
	d.SetFillGradient(core.CanvasRadial(0, 0, 0, 0, 0, radius, stops...)).
		FillRect(-radius, -radius, 2*radius, 2*radius)
}

// Project the near side flat and bend the far side over the silhouette.
func drawOrbit(d *core.Drawing, radius, angle, length float32, far bool) {
	x, y := radius, radius*.157
	if far {
		x, y = 100+radius*.21, 96+radius*.12
	}
	d.BeginPath().EllipseArc(0, 0, x, y, 0, angle, angle+length, false).Stroke()
}

func drawLens(d *core.Drawing) {
	d.Translate(512, 300)
	drawGlow(d, 290,
		core.GradientStop{Color: core.RGB(0x000000)},
		core.GradientStop{Offset: .34, Color: core.RGB(0xcafaff)},
		core.GradientStop{Offset: .36, Color: core.RGB(0x589aca)},
		core.GradientStop{Offset: .54, Color: core.RGBA(0x285a94, .27)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x18334c, 0)})
	d.SetFillColor(core.RGB(0x010205)).BeginPath().Ellipse(0, 0, 99, 99).Fill()
	d.Save().Scale(1, .157).SetComposite(core.CompositeLighter)
	drawGlow(d, 500,
		core.GradientStop{Color: core.RGB(0x060a14)},
		core.GradientStop{Offset: .23, Color: core.RGB(0x203545)},
		core.GradientStop{Offset: .36, Color: core.RGB(0x87cfea)},
		core.GradientStop{Offset: .46, Color: core.RGB(0x35649a)},
		core.GradientStop{Offset: .68, Color: core.RGBA(0x365f86, .27)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x09182a, 0)})
	d.Restore()
	d.SetFillGradient(core.CanvasLinear(0, -5, 0, 24,
		core.GradientStop{Color: core.RGB(0x010205)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x010205, 0)})).
		BeginPath().Ellipse(0, 0, 99, 99).Fill()

	d.SetComposite(core.CompositeLighter).SetStrokeGradient(core.CanvasLinear(-350, 0, 350, 0,
		core.GradientStop{Color: core.RGB(0x3588cb)},
		core.GradientStop{Offset: .33, Color: core.RGB(0xc7faff)},
		core.GradientStop{Offset: .62, Color: core.RGB(0xe4a059)},
		core.GradientStop{Offset: 1, Color: core.RGB(0xf28347)}))
	rng := rand.New(rand.NewPCG(14, 83))
	for i := range 500 {
		u := rng.Float32()
		angle, alpha := rng.Float32()*2.6, float32(.18)
		far := i%2 == 0
		if far {
			angle += math.Pi
			alpha *= .5
		}
		d.SetLineWidth(.4 + 3*rng.Float32()).SetAlpha(alpha * (1 - u*u))
		drawOrbit(d, 132+290*u*u, angle, .2+rng.Float32()*.45, far)
	}
	d.SetAlpha(.9).SetLineWidth(1.7).BeginPath().Ellipse(0, 0, 100, 100).Stroke()
	d.Translate(136, 0)
	drawGlow(d, 156,
		core.GradientStop{Color: core.RGBA(0xff985e, .8)},
		core.GradientStop{Offset: .38, Color: core.RGBA(0xe36937, .10)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0xffa245, 0)})
	d.Scale(1, .045)
	drawGlow(d, 360,
		core.GradientStop{Color: core.RGB(0xfff4c3)},
		core.GradientStop{Offset: .25, Color: core.RGBA(0xffa969, .25)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0xffa245, 0)})
}
