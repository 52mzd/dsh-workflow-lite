//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// The camera belongs to the desktop, not to a project or the open dialogue.
func (h hud) observatorySky(diameter core.Points, perspective, overview bool, enter func(string), hover func(bool)) core.Node {
	return observatory{hud: h}.nativeOrbit(diameter, perspective, func() bool { return overview }, enter, hover)
}

// The same step ID may exist in a different task by the time the
// double-click interval ends. Keep the binding of the rendered sky.
func (o observatory) nativeStepTarget(p Project) hud {
	target := o.hud
	target.Act = func(cmd, key string) {
		o.deferOrbitPick(func() {
			q := o.State().Current()
			if p.Root == q.Root && p.Ref == q.Ref && p.Generation == q.Generation &&
				p.Temporary == q.Temporary && inspectable(q, key) {
				o.Act(cmd, key)
			}
		})
	}
	return target
}

func (o observatory) nativeOrbit(diameter core.Points, perspective bool, overview func() bool, enter func(string), hover func(bool)) core.Node {
	h := o.hud
	return core.Dynamic(func(cx *core.Scope) core.Node {
		m := newStellarMotion(cx)
		m.hover = hover
		m.animate(cx)
		zoom := core.NewSignal(cx, float32(1))
		setZoom := func(z float32) { zoom.Set(min(1.06, max(.68, z))) }
		gesture := orbitGesture{o: o, hover: hover}
		frame := skyFrame{}
		if perspective {
			frame = obliqueFrame()
		}
		render := func(target hud, current func() *stellarSky) core.Node {
			// A snapshot changes the drawing and the pick targets, but the
			// input bands must survive the refresh under a stationary pointer.
			v := core.Box("flex-1", core.Dynamic(func(*core.Scope) core.Node {
				sky := current()
				sky.basicEffects = h.basicEffects
				sky.frame = frame
				return m.desktopMesh(sky)
			}))
			for i, band := range frame.bands(diameter) {
				hit := m.gestures(target, current, band.Origin)
				gesture.bind(&hit, func(delta float64) {
					setZoom(zoom.GetUntracked() * float32(math.Exp(-delta*orbitZoomRate)))
				})
				if i == stellarBandCount/2 {
					hit.TestID = "launcher-stellar-field"
				}
				hit.Style.Position = core.Absolute
				hit.Style.Top, hit.Style.Left = core.Pt(band.Origin.Y), core.Pt(band.Origin.X)
				hit.Style.Width, hit.Style.Height = core.Pt(band.Size.Width), core.Pt(band.Size.Height)
				v.Children = append(v.Children, hit)
			}
			return v
		}
		field := core.Dynamic(func(cx *core.Scope) core.Node {
			m.enter = nil
			if overview() {
				if enter != nil {
					m.enter = func(root string) {
						if root == "" {
							// Like a WebGL miss, the first tap of a centre
							// double-click must not replace the preview.
							if o.motion != nil && o.motion.mode.GetUntracked() == preview {
								return
							}
							root = h.State().Current().Root
						}
						o.deferOrbitPick(func() {
							if overview() && (root == "" || slices.ContainsFunc(h.State().Projects, func(p Project) bool { return p.Root == root })) {
								enter(root)
							}
						})
					}
				}
				sectors := core.NewMemoFunc(cx, func() []stellarSector { return projectSectors(h.State()) }, slices.Equal[[]stellarSector])
				sky := core.NewMemo(cx, func() *stellarSky { return desktopField(sectors.Get(), false) })
				return render(h, sky.Get)
			}
			return workflowView(func() Project { return h.State().Current() }, func(p Project) core.Node {
				sky := newDesktopSky(p)
				return render(o.nativeStepTarget(p), func() *stellarSky { return sky })
			})
		})
		reset := h.button("stellar-reset", "复位星环视角", func() {
			if o.motion != nil {
				o.motion.zoom = orbitZoom{}
				o.motion.cancelTap()
			}
			m.camera.Set(stellarCamera{tilt: .26})
			m.elapsed.Set(0)
			zoom.Set(1)
		}, glyph(lucide.RotateCcw, 16, h.tint))
		m.bindHover(&reset)
		// Transform the artwork and all its hit bands together so that
		// picking follows the same inverse transform at every zoom.
		dial := core.Box("flex-1",
			core.Canvas{
				Class: "absolute inset-0", TestID: "launcher-stellar-halo",
				Style: core.Style{PointerEvents: core.PointerEventsNone},
				Draw: func(d *core.Drawing, size core.Size) {
					a := newDial(d, size)
					frame.apply(d, a.x, a.y)
					stellarBackdrop(d, size)
				},
			},
			field)
		dial.TestID = "launcher-sky-zoom"
		dial.PointerEvents = core.PointerEventsBoxNone
		dial.StyleFunc = func() core.Style { return core.Style{Transform: core.Transform{Scale: zoom.Get()}} }
		return core.Box("flex-1", dial, h.skyControl(reset, diameter, true), m.controls(h, diameter))
	})
}

// Let the compositor move the retained canvas between gestures. The mesh
// contains thousands of connected vertices, so only a drag or a new live
// snapshot warrants reprojecting it. Gentle libration keeps labels legible.
func (m stellarMotion) drift() float64 { return .24 * math.Sin(m.elapsed.Get()*.31) }

func (m stellarMotion) desktopMesh(sky *stellarSky) core.Node {
	mesh := m.stars(sky)
	mesh.StyleFunc = func() core.Style {
		return core.Style{Transform: core.Transform{Rotate: float32(m.drift() * 180 / math.Pi)}}
	}
	f := sky.frame
	if f.shear == 0 {
		return mesh
	}
	return core.View{Class: "absolute inset-0", Style: core.Style{PointerEvents: core.PointerEventsNone, Transform: core.Transform{
		ScaleX: f.width, ScaleY: f.height, SkewX: float32(math.Atan(float64(f.shear/f.height)) * 180 / math.Pi),
	}}, Children: []core.Node{mesh}}
}

func (s *stellarSky) localPoint(at core.Point, drift float64) core.Point {
	x, y := s.frame.unproject(float32(at.X)-s.center.x, float32(at.Y)-s.center.y)
	sin, cos := math.Sincos(drift)
	return core.Point{
		X: core.Points(s.center.x + x*float32(cos) + y*float32(sin)),
		Y: core.Points(s.center.y + y*float32(cos) - x*float32(sin)),
	}
}

// Tilt the entire assembly around a fixed axis. The same affine projection
// is used for the transparent window's input bands and the canvas artwork.
type skyFrame struct{ width, height, shear float32 }

func obliqueFrame() skyFrame { return skyFrame{width: .77, height: .975, shear: .148} }

func (f skyFrame) apply(d *core.Drawing, x, y float32) {
	if f.shear != 0 {
		d.Transform(f.width, 0, f.shear, f.height, x*(1-f.width)-y*f.shear, y*(1-f.height))
	}
}

func (f skyFrame) unproject(x, y float32) (float32, float32) {
	if f.shear != 0 {
		y /= f.height
		x = (x - f.shear*y) / f.width
	}
	return x, y
}

func (f skyFrame) bands(diameter core.Points) [stellarBandCount]core.Bounds {
	bands := stellarBands(diameter)
	if f.shear != 0 {
		r := diameter / 2
		for i := range bands {
			b := &bands[i]
			x, y := b.Origin.X-r, b.Origin.Y-r
			// Inscribe each rectangle between its sheared top and bottom.
			inset := b.Size.Height * core.Points(f.shear)
			b.Origin.X = r + x*core.Points(f.width) + y*core.Points(f.shear) + inset
			b.Origin.Y = r + y*core.Points(f.height)
			b.Size.Width = b.Size.Width*core.Points(f.width) - inset
			b.Size.Height *= core.Points(f.height)
		}
	}
	return bands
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
