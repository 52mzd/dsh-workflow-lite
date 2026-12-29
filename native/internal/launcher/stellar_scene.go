//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

type stellarCamera struct {
	spin, tilt float64
}

func (c stellarCamera) drag(delta core.Point) stellarCamera {
	c.spin += float64(delta.X) / 88
	c.tilt = min(1.22, max(-1.22, c.tilt-float64(delta.Y)/88))
	return c
}

// Keep the camera and pause control outside the workflow snapshot. A new
// observation can change the light on a node without resetting the view.
type stellarMotion struct {
	enter   func(string)
	hover   func(bool)
	camera  *core.Signal[stellarCamera]
	paused  *core.Signal[bool]
	elapsed *core.Signal[float64]
}

func newStellarMotion(cx *core.Scope) stellarMotion {
	return stellarMotion{
		camera:  core.NewSignal(cx, stellarCamera{tilt: .26}),
		paused:  core.NewSignal(cx, false),
		elapsed: core.NewSignal(cx, 0.0),
	}
}

// An unfocused overlay can still be visible over another application.
func sceneVisible(cx *core.Scope) bool {
	win, env := desktop.CurrentWindow(cx), cx.Env()
	return !env.Minimized() && env.Lifecycle() != core.LifecycleBackground && (win == nil || win.Visible())
}

func (m stellarMotion) animate(cx *core.Scope) {
	cx.Effect(func() {
		if m.paused.Get() || cx.Env().ReduceMotion() || !sceneVisible(cx) {
			return
		}
		// Only the mesh needs new frames. Cap its redraw rate without
		// changing the display cadence of the native menu or dragging.
		last := cx.Now()
		var frame func(time.Time)
		frame = func(now time.Time) {
			if dt := now.Sub(last); dt >= time.Second/24 {
				m.elapsed.Set(m.elapsed.GetUntracked() + min(dt.Seconds(), .1))
				last = now
			}
			cx.RequestAnimationFrame(frame)
		}
		cx.RequestAnimationFrame(frame)
	})
}

func (m stellarMotion) stars(sky *stellarSky) core.Canvas {
	return core.Canvas{
		Class: "absolute inset-0", TestID: "launcher-stellar-stars",
		Style: core.Style{PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, size core.Size) {
			sky.draw(d, size, m.camera.Get())
		},
	}
}

func (m stellarMotion) gestures(h hud, current func() *stellarSky, origin core.Point) core.View {
	var start stellarCamera
	var moved bool
	v := core.View{
		Hint:  "拖动旋转星环",
		Style: core.Style{Cursor: core.CursorGrab}, PointerEvents: core.PointerEventsBoxOnly,
		PanActivation: core.PanActivation{ActiveOffsetX: 3, ActiveOffsetY: 3},
		OnPressDown:   func(core.PressEvent) { moved = false },
		OnPan: func(e core.PanEvent) {
			if e.Phase == core.GestureBegan {
				moved, start = true, m.camera.GetUntracked()
			}
			m.camera.Set(start.drag(e.Translation))
		},
	}
	if m.enter != nil || current().interactive {
		if m.enter != nil {
			v.Hint += "，点击星团进入项目"
		} else {
			v.Hint += "，点击星团查看步骤对话"
		}
		v.OnPress = func(e core.PressEvent) {
			if moved {
				return
			}
			sky := current()
			at := core.Point{X: e.Position.X + origin.X, Y: e.Position.Y + origin.Y}
			target := sky.pick(sky.localPoint(at, m.drift()))
			if m.enter != nil {
				m.enter(target)
			} else if target != "" {
				h.Act("step", target)
			}
		}
	}
	m.bindHover(&v)
	return v
}

func (m stellarMotion) bindHover(v *core.View) {
	if m.hover != nil {
		v.OnMouseEnter = func(core.MouseEvent) { m.hover(true) }
		v.OnMouseLeave = func(core.MouseEvent) { m.hover(false) }
	}
}

func (m stellarMotion) controls(h hud, diameter core.Points) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if cx.Env().ReduceMotion() {
			return nil
		}
		label, icon := "暂停星环动画", lucide.Pause
		if m.paused.Get() {
			label, icon = "继续星环动画", lucide.Play
		}
		b := h.button("stellar-pause", label, func() { m.paused.Set(!m.paused.GetUntracked()) }, glyph(icon, 15, h.tint))
		if h.hover != nil && m.hover != nil {
			h.hover.bindPreview(cx, &b)
		} else {
			m.bindHover(&b)
		}
		return h.skyControl(b, diameter, false)
	})
}
