//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	springHint    = "按任意键或点击进入"
	springHandoff = .43
)

var springNight = core.RGB(0x090e24)

// Fill a normal window without stretching the 16:9 artwork. At extreme
// aspect ratios retain the greeting, seal and face inside the visible area.
func springFrame(size core.Size) core.Style {
	w, h := size.Width, size.Height
	scale := min(max(w/16, h/9), w/(16*.83), h/(9*.92))
	frame := core.Style{
		Position: core.Absolute, Width: core.Pt(16 * scale), Height: core.Pt(9 * scale),
		Left: core.Pt((w - 16*scale) / 2), Top: core.Pt((h - 9*scale) / 2),
	}
	// Feather only the exposed edges. One static mask on the parent
	// keeps the running film and its still frame exactly aligned.
	if w-16*scale > .5 || h-9*scale > .5 {
		angle := float32(90)
		if h-9*scale > .5 {
			angle = 180
		}
		frame.Mask = &core.Gradient{Angle: angle, Stops: []core.ColorStop{
			{Color: core.Transparent}, {Color: springNight, At: core.Pct(9)},
			{Color: springNight, At: core.Pct(91)}, {Color: core.Transparent},
		}}
	}
	return frame
}

func (s *springScreen) artwork(image, movie core.Node) core.Node {
	text := core.Style{FontSize: 13, FontWeight: ui.Medium, LetterSpacing: 1.5, Color: core.RGB(0xfff1cf)}
	if s.cx.Env().OS() == core.OSWindows {
		text.FontFamily = "Microsoft YaHei UI, Microsoft YaHei, Noto Sans CJK SC, Noto Sans SC, Heiti SC, Arial Unicode MS, Segoe UI"
	}
	rule := func(angle float32) core.Node {
		return core.View{Style: core.Style{
			Width: core.Pt(24), Height: core.Pt(1),
			Gradients: []core.Gradient{core.LinearGradient(angle, core.Transparent, core.RGB(0xf3c37c))},
		}}
	}
	prompt := core.View{
		Style: core.Style{
			Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
			Padding: core.Symmetric(14, 8), CornerRadius: 20, Background: core.RGBA(0x05091b, .72),
		},
		Children: []core.Node{rule(90), core.Text{TestID: "spring-prompt", Style: text, Content: springHint}, rule(270)},
	}
	return core.View{
		Class: "absolute inset-0", Style: core.Style{
			Background: springNight,
			Gradients:  []core.Gradient{core.RadialGradient(core.RGB(0x443144), core.RGB(0x1c1c35), springNight)},
			AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd,
			Padding: core.Edges{Bottom: 22},
		},
		StyleFunc: func() core.Style {
			t := core.EaseOut.At(s.progress.Get() / springHandoff)
			return core.Style{Transform: core.Transform{Scale: 1 + .025*float32(t)}}
		},
		Children: []core.Node{core.View{
			StyleFunc: func() core.Style { return springFrame(s.cx.Env().Window()) },
			Children:  []core.Node{image, movie},
		}, prompt},
	}
}

// Both the film and the workbench feature the same character. Cover the
// handoff for a few frames so their faces never dissolve into each other.
func (s *springScreen) brush() core.Node {
	return core.Show{When: func() bool { return s.progress.Get() > 0 && s.progress.Get() < 1 },
		Then: func(*core.Scope) core.Node {
			return core.Canvas{
				TestID: "spring-ink", Class: "absolute inset-0",
				Style: core.Style{Background: springNight, Gradients: []core.Gradient{
					core.LinearGradient(135, springNight, core.RGB(0x272443), core.RGB(0x111731)),
				}},
				StyleFunc: func() core.Style {
					t := s.progress.Get()
					cover := min(t/(springHandoff-.04), (1-t)/(1-springHandoff-.04))
					return core.Style{Opacity: core.Alpha(float32(core.EaseInOut.At(cover)))}
				},
				Draw: func(d *core.Drawing, size core.Size) {
					drawSpringStroke(d, size, s.progress.Get())
				},
			}
		}}
}

func drawSpringStroke(d *core.Drawing, size core.Size, t float64) {
	w, h := float32(size.Width), float32(size.Height)
	p := float32(core.EaseInOut.At(t)*1.4 - .08)
	y := func(x float32) float32 { return h * (.78 - .10*x - .5*x*x) }
	d.Save().Translate(p*w, y(p))
	radius := .32 * h
	d.SetFillGradient(core.CanvasRadial(0, 0, 0, 0, 0, radius,
		core.GradientStop{Color: core.RGB(0xffefb2)},
		core.GradientStop{Offset: .06, Color: core.RGBA(0xffbf66, .54)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0xff8854, 0)})).
		FillRect(-radius, -radius, 2*radius, 2*radius)
	d.Restore()
	d.Save().SetStrokeGradient(core.CanvasLinear((p-.52)*w, 0, (p+.03)*w, 0,
		core.GradientStop{Color: core.RGBA(0xf6bb55, 0)},
		core.GradientStop{Offset: .88, Color: core.RGB(0xffedba)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0xffdf99, 0)}))
	d.SetLineWidth(2).SetShadow(core.RGB(0xffbc51), 0, 0, 9)
	d.BeginPath().MoveTo(0, y(0)).QuadTo(.5*w, .73*h, w, y(1)).Stroke().Restore()

	d.SetStrokeColor(core.RGB(0xffdc99))
	for i := range 22 {
		age := float32(i) / 22
		x := p - .36*age
		offset := .065 * h * age * float32(math.Sin(float64(i)*2.4))
		d.SetAlpha(1 - age).SetLineWidth(1 + (1 - age))
		d.BeginPath().MoveTo(x*w, y(x)+offset).LineTo((x+.004)*w, y(x+.004)+offset).Stroke()
	}
}
