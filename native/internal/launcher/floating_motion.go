//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// The native frame and the content size can arrive in separate events.
// Use the placement for the size being drawn, even on the last frame
// where only the dial remains in the still-expanded window.
func (h hud) floatingOrigin(cx *core.Scope) core.Point {
	size := cx.Env().Window()
	if h.placement.canDrag() {
		a := h.placement.anchor
		area := a.area(desktop.Monitors(cx))
		if panel := a.monitorFrame(area, size, SkinOriginal); panel.Move {
			moon := a.frameIn(area, core.Size{Width: moonFrame, Height: moonFrame})
			return core.Point{X: moon.X + moon.Width/2 - panel.X, Y: moon.Y + moon.Height/2 - panel.Y}
		}
	}
	return core.Point{X: size.Width / 2, Y: size.Height / 2}
}

func moonAt(at core.Point) core.Style {
	return core.Style{
		Position: core.Absolute, Left: core.Pt(at.X - moonFrame/2), Top: core.Pt(at.Y - moonFrame/2),
		Width: core.Pt(moonFrame), Height: core.Pt(moonFrame),
	}
}

func (h hud) floatingTransition(cx *core.Scope, body core.View) core.Node {
	// A single transform keeps the bar, panel and rail together. Complete
	// the crossfade before the end so text is legible as the menu settles.
	const fade = .62
	opacity := func() float32 {
		return float32(core.EaseInOut.At(min(1, h.menu.progress.Get()/fade)))
	}
	moonActive := func() bool { return opacity() < .5 }
	body.TestID = "launcher-motion-floating"
	body.StyleFunc = func() core.Style {
		p := h.menu.progress.Get()
		if p == 1 {
			return core.Style{}
		}
		at := h.floatingOrigin(cx)
		s := core.Style{
			Opacity: core.Alpha(opacity()),
			TransformOrigin: core.ObjectPosition{
				X: core.PositionAxis{Offset: core.Pt(at.X)}, Y: core.PositionAxis{Offset: core.Pt(at.Y)},
			},
			Transform: core.Transform{Scale: float32(.12 + .88*core.EaseOut.At(p))},
		}
		if moonActive() {
			// The drag handles override inherited PointerEventsNone.
			// Stop at this unpainted, event-free box instead.
			s.PointerEvents = core.PointerEventsBoxOnly
		}
		return s
	}
	// Removing the overlay asks AppKit to hit-test the stationary pointer.
	// A transform alone does not, so wait for the controls' final positions.
	moon := core.Show{When: func() bool { return h.menu.progress.Get() < 1 }, Then: func(cx *core.Scope) core.Node {
		dial := core.Box("items-center justify-center", h.moonArt(cx)...)
		dial.TestID, dial.PointerEvents = "launcher-motion-moon", core.PointerEventsNone
		dial.StyleFunc = func() core.Style {
			s := moonAt(h.floatingOrigin(cx))
			s.Opacity = core.Alpha(1 - opacity())
			return s
		}
		return dial
	}}
	// Only the dial takes a press while it is more visible than the menu.
	// Handle down as well as activation: the handoff may finish before up.
	press := core.Show{When: moonActive, Then: func(cx *core.Scope) core.Node {
		keepOpen := func() {
			h.hover.cancel()
			h.hover.originalPeek.Set(false)
			if h.State().Page == "compact" {
				h.Act(h.page, "")
			}
		}
		b := h.button("motion-moon-action", "固定展开", keepOpen)
		b.NoFocus, b.Style.Hover = true, nil
		b.StyleFunc = func() core.Style { return moonAt(h.floatingOrigin(cx)) }
		b.OnPressDown = func(core.PressEvent) { keepOpen() }
		return b
	}}
	return core.View{Class: "w-full h-full", TestID: "launcher", PointerEvents: core.PointerEventsBoxNone,
		Children: []core.Node{body, moon, press}}
}
