//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

type orbitInput struct {
	Type  string      `json:"type"`
	Rev   int         `json:"rev,omitempty"`
	X     core.Points `json:"x"`
	Y     core.Points `json:"y"`
	Delta float64     `json:"delta,omitempty"`
}

// Intersect a scanline with a convex projected rim in normalized page
// coordinates. Clip the resulting span to the actual web viewport.
func orbitSpan(poly []orbitCoord, y float64) (float64, float64) {
	left, right := 1., 0.
	a := poly[len(poly)-1]
	for _, b := range poly {
		if (a[1] > y) != (b[1] > y) {
			x := a[0] + (b[0]-a[0])*(y-a[1])/(b[1]-a[1])
			left = min(left, x)
			right = max(right, x)
		}
		a = b
	}
	return max(0, left), min(1, right)
}

// Inscribe each strip at BOTH of its ends. This keeps even the short side
// of a tilted disc from intercepting clicks on the underlying application.
func projectedBands(poly []orbitCoord) [stellarBandCount]core.Bounds {
	var bands [stellarBandCount]core.Bounds
	lo, hi := 1., 0.
	for _, p := range poly {
		lo = min(lo, p[1])
		hi = max(hi, p[1])
	}
	lo, hi = max(0, lo), min(1, hi)
	if hi <= lo {
		return bands
	}
	boundary := func(i int) float64 {
		return (hi + lo - (hi-lo)*math.Cos(math.Pi*(float64(i)+.5)/(stellarBandCount+1))) / 2
	}
	for i := range bands {
		top, bottom := boundary(i), boundary(i+1)
		a, b := orbitSpan(poly, top)
		c, d := orbitSpan(poly, bottom)
		l, r := max(a, c), min(b, d)
		if r > l {
			bands[i] = core.Bounds{Origin: core.Point{X: core.Points(l), Y: core.Points(top)}, Size: core.Size{Width: core.Points(r - l), Height: core.Points(bottom - top)}}
		}
	}
	return bands
}

// The rim can be almost edge-on. Keep a stable node per label as well as
// the horizontal strips, so no projection update interrupts a gesture.
type orbitRegions [stellarBandCount + previewLimit]core.Bounds

func projectedRegions(outline, points []orbitCoord) orbitRegions {
	var regions orbitRegions
	strips := projectedBands(outline)
	copy(regions[:], strips[:])
	for i, p := range points[:min(len(points), previewLimit)] {
		// For a convex polygon each edge bounds the half-width of an
		// axis-aligned square centred at p. The absolute cross product
		// accommodates both windings as the camera passes behind the disc.
		x, y := p[0], p[1]
		left, right := orbitSpan(outline, y)
		if x <= left || x >= right {
			continue
		}
		half := min(.032, x, 1-x, y, 1-y)
		a := outline[len(outline)-1]
		for _, b := range outline {
			dx, dy := b[0]-a[0], b[1]-a[1]
			if span := math.Abs(dx) + math.Abs(dy); span > 0 {
				half = min(half, math.Abs(dx*(y-a[1])-dy*(x-a[0]))/span)
			}
			a = b
		}
		if half > 0 {
			regions[stellarBandCount+i] = core.Bounds{
				Origin: core.Point{X: core.Points(x - half), Y: core.Points(y - half)},
				Size:   core.Size{Width: core.Points(2 * half), Height: core.Points(2 * half)},
			}
		}
	}
	return regions
}

func (o observatory) orbitGestures(cx *core.Scope, d core.Points, bounds func() orbitRegions, hover func(bool), post func(orbitInput)) core.Node {
	layer := instrumentLayer()
	// The same strip nodes stay mounted during a drag, even when the camera
	// changes their geometry. Translate from the original contact point.
	var start core.Point
	diameter := d
	gesture := orbitGesture{o: o, hover: hover, leave: func() { post(orbitInput{Type: "leave"}) }}
	bands := core.NewMemo(cx, bounds)
	for i := range len(orbitRegions{}) {
		send := func(kind string, pos core.Point) {
			b := bands.GetUntracked()[i]
			post(orbitInput{Type: kind, X: b.Origin.X + pos.X/d, Y: b.Origin.Y + pos.Y/d})
		}
		hit := core.View{
			Label: "拖动外圈旋转，拖动预览中心移动，滚轮缩放，双击切换预览与全桌面", PointerEvents: core.PointerEventsBoxOnly,
			StyleFunc: func() core.Style {
				b := bands.Get()[i]
				return core.Style{Position: core.Absolute, Left: core.Pt(b.Origin.X * d), Top: core.Pt(b.Origin.Y * d), Width: core.Pt(b.Size.Width * d), Height: core.Pt(b.Size.Height * d), Cursor: core.CursorGrab}
			},
			OnMouseMove: func(e core.MouseEvent) {
				if !gesture.dragging && e.PressedButton == core.MouseButtonNone {
					send("hover", e.Position)
				}
			},
			OnPressDown: func(e core.PressEvent) {
				origin := bands.GetUntracked()[i].Origin
				start = core.Point{X: origin.X + e.Position.X/d, Y: origin.Y + e.Position.Y/d}
				diameter = d
				if o.motion != nil {
					diameter = o.currentOrbit().d
				}
			},
			OnPress:       func(e core.PressEvent) { send("click", e.Position) },
			PanActivation: core.PanActivation{ActiveOffsetX: 3, ActiveOffsetY: 3},
			OnPan: func(e core.PanEvent) {
				if e.Phase == core.GestureBegan {
					post(orbitInput{Type: "down", X: start.X, Y: start.Y})
				}
				event := orbitInput{Type: "move", X: start.X + e.Translation.X/diameter, Y: start.Y + e.Translation.Y/diameter}
				if e.Phase == core.GestureEnded || e.Phase == core.GestureCancelled {
					event.Type = "up"
				}
				post(event)
			},
		}
		gesture.bind(&hit, func(delta float64) { post(orbitInput{Type: "wheel", Delta: delta}) })
		if i == stellarBandCount/2 {
			hit.TestID = "launcher-stellar-field"
		} else {
			// All regions describe the same control to assistive technology.
			hit.AccessibilityElementsHidden = func() bool { return true }
		}
		layer.Children = append(layer.Children, hit)
	}
	return layer
}

func (o observatory) orbitControls(cx *core.Scope, mode func() string, size core.Size, paused *core.Signal[bool], hover func(bool), post func(orbitInput)) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		o := o.materialInk(cx)
		id := mode()
		command := func(what string) func() {
			return func() {
				o.motion.zoom = orbitZoom{}
				o.motion.cancelTap()
				post(orbitInput{Type: what})
			}
		}
		reset := o.button("stellar-reset", "复位星环视角", command("reset"), glyph(lucide.RotateCcw, 16, o.ink))
		camera := o.button("stellar-camera", "切换视角", command("camera"), glyph(lucide.Orbit, 17, o.tint))
		pause := core.Dynamic(func(*core.Scope) core.Node {
			label, icon := "暂停星环动画", lucide.Pause
			if paused.Get() {
				label, icon = "继续星环动画", lucide.Play
			}
			b := o.button("stellar-pause", label, func() { paused.Set(!paused.GetUntracked()) }, glyph(icon, 16, o.ink))
			b.Class, b.Hint = "flex-1 h-[36px] rounded-full", label
			return b
		})
		camera.Class, camera.Hint = "flex-1 h-[36px] rounded-full", camera.Label
		reset.Class, reset.Hint = camera.Class, reset.Label
		children := []core.Node{camera, reset}
		if !cx.Env().ReduceMotion() {
			children = append(children, pause)
		}
		dock := o.desktopGlass(22, core.Box("flex-1 flex-row items-center px-[4px]", children...))
		dock.OnMouseEnter = func(core.MouseEvent) { hover(true) }
		dock.OnMouseLeave = func(core.MouseEvent) { hover(false) }
		if id == preview {
			if o.motion.moving.Get() {
				return nil
			}
			f := previewFrame(size, o.motion.origin.Get())
			return place(dock, f.x-64, f.y-f.d/2-54, 128, 44)
		}
		margin := min(90, size.Width*.038)
		return place(dock, size.Width-margin-356, 20, 128, 44)
	})
}
