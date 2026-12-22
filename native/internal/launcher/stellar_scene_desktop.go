//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// The camera belongs to the desktop, not to a project or the open dialogue.
func (h hud) desktopSky(diameter core.Points) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		m := newStellarMotion(cx)
		m.animate(cx)
		field := workflowView(func() Project { return h.State().Current() }, func(p Project) core.Node {
			sky := newDesktopSky(p)
			v := core.Box("flex-1", m.stars(sky))
			for i, band := range stellarBands(diameter) {
				hit := m.gestures(h, sky, band.Origin)
				if i == stellarBandCount/2 {
					hit.TestID = "launcher-stellar-field"
				}
				hit.Style.Position = core.Absolute
				hit.Style.Top, hit.Style.Left = core.Pt(band.Origin.Y), core.Pt(band.Origin.X)
				hit.Style.Width, hit.Style.Height = core.Pt(band.Size.Width), core.Pt(band.Size.Height)
				v.Children = append(v.Children, hit)
			}
			return v
		})
		reset := h.button("stellar-reset", "复位星环视角", func() {
			m.camera.Set(stellarCamera{tilt: .26})
			m.elapsed.Set(0)
		}, glyph(lucide.RotateCcw, 16, h.tint))
		return core.Box("flex-1",
			core.Canvas{
				Class: "absolute inset-0", TestID: "launcher-stellar-halo",
				Style: core.Style{PointerEvents: core.PointerEventsNone},
				Draw:  stellarBackdrop,
			},
			field, h.skyControl(reset, diameter, true), m.controls(h, diameter),
		)
	})
}

func (h hud) skyControl(b core.View, diameter core.Points, left bool) core.Node {
	size := min(core.Points(42), diameter*.103)
	// Stay clear of the bezel even on a compact screen.
	offset := diameter/2 - (diameter/2+size/2+10)/math.Sqrt2 - size/2
	s := h.surface(size / 2)
	s.Position, s.Bottom = core.Absolute, core.Pt(offset)
	s.Height, s.Width = core.Pt(size), core.Pt(size)
	if left {
		s.Left = core.Pt(offset)
	} else {
		s.Right = core.Pt(offset)
	}
	b.Class, b.Hint, b.Style.CornerRadius = "flex-1", b.Label, size/2
	return core.View{Style: s, Children: []core.Node{h.legibility(size/2, .55, .67), b}}
}

// WindowPointerPainted treats a pressable as rectangular even if the canvas
// inside it only draws a circle. Chords inscribed in the static outer halo
// keep the transparent corners free and cover all the inner step labels.
const stellarBandCount = 17

func stellarBands(diameter core.Points) [stellarBandCount]core.Bounds {
	var bands [stellarBandCount]core.Bounds
	r := float64(diameter) / 2
	for i := range bands {
		a := float64(i-stellarBandCount/2) * math.Pi / (stellarBandCount + 1)
		delta := math.Pi / (2 * (stellarBandCount + 1))
		top, bottom := r*math.Sin(a-delta), r*math.Sin(a+delta)
		half := r * math.Cos(math.Abs(a)+delta)
		bands[i] = core.Bounds{
			Origin: core.Point{X: core.Points(r - half), Y: core.Points(r + top)},
			Size:   core.Size{Width: core.Points(2 * half), Height: core.Points(bottom - top)},
		}
	}
	return bands
}
