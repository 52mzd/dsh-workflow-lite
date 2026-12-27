//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Some Windows adapters accept an additive draw but silently discard its
// source. Test one pixel once per window, offscreen, before relying on
// effects for legibility. The probe never reads any desktop content.
func checkCompositing(cx *core.Scope) func() bool {
	if cx.Env().OS() != core.OSWindows || !cx.Env().CanRenderDrawings() {
		return func() bool { return false }
	}
	basic := core.NewSignal(cx, false)
	cx.RenderDrawing(compositeSample(), core.Size{Width: 16, Height: 16}, 1, func(img image.Image, err error) {
		basic.Set(err != nil || !compositeVisible(img))
	})
	return basic.Get
}

func compositeSample() *core.Drawing {
	return new(core.Drawing).SetFillColor(core.RGB(0x801000)).FillRect(0, 0, 16, 16).
		SetComposite(core.CompositeLighter).SetFillColor(core.RGB(0x108000)).FillRect(3, 3, 10, 10)
}

func compositeVisible(img image.Image) bool {
	if img == nil || !image.Pt(8, 8).In(img.Bounds()) {
		return false
	}
	r, g, b, a := img.At(8, 8).RGBA()
	return r > 0x5000 && g > 0x5000 && b < 0x3000 && a > 0xe000
}

// The same adapters can flatten gradient transparency into solid disks.
// Cache one small premultiplied falloff per cluster. Rotation and animation
// only change the projected position and intensity, never the texture.
func clusterHalo(tone core.Color, mid, edge float32) core.ImageSource {
	const side = 64
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	r, g, b, a := tone.Components()
	for y := range side {
		for x := range side {
			t := float32(math.Hypot(float64(x)+.5-side/2, float64(y)+.5-side/2) / (side / 2))
			if t >= 1 {
				continue
			}
			var opacity float32
			switch {
			case t < .27:
				opacity = 1 + (mid-1)*t/.27
			case t < .63:
				opacity = mid + (edge-mid)*(t-.27)/.36
			default:
				opacity = edge * (1 - t) / .37
			}
			k := float64(opacity) * a * 255
			img.SetRGBA(x, y, color.RGBA{R: byte(r * k), G: byte(g * k), B: byte(b * k), A: byte(k)})
		}
	}
	return core.ImageSource{Pixels: img}
}
