//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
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
func (h hud) stellarScene() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		motion := stellarMotion{
			camera:  core.NewSignal(cx, stellarCamera{tilt: .26}),
			paused:  core.NewSignal(cx, false),
			elapsed: core.NewSignal(cx, 0.0),
		}
		return workflowView(func() Project { return h.State().Current() }, func(p Project) core.Node {
			if !canPreview(p) || p.Root == "" || p.Status == "offline" || p.Generation == "" || p.Ref == "" {
				return h.empty(p)
			}
			return core.Dynamic(func(cx *core.Scope) core.Node {
				motion.animate(cx)
				return core.Box("flex-1 min-h-0",
					core.Box("flex-1 min-h-0", motion.field(h, newStellarSky(p)), motion.controls(h)), h.stellarVisits(p))
			})
		})
	})
}

type stellarMotion struct {
	camera  *core.Signal[stellarCamera]
	paused  *core.Signal[bool]
	elapsed *core.Signal[float64]
}

func (m stellarMotion) animate(cx *core.Scope) {
	win, env := desktop.CurrentWindow(cx), cx.Env()
	cx.Effect(func() {
		if m.paused.Get() || env.ReduceMotion() || env.Minimized() ||
			env.Lifecycle() == core.LifecycleBackground || win != nil && !win.Visible() {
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

func (m stellarMotion) field(h hud, sky *stellarSky) core.Node {
	var start stellarCamera
	var moved bool
	return core.View{
		Class: "flex-1 min-h-0", TestID: "launcher-stellar-field",
		Hint:  "拖动旋转星环，点击星团查看步骤对话",
		Style: core.Style{Cursor: core.CursorGrab}, PointerEvents: core.PointerEventsBoxOnly,
		PanActivation: core.PanActivation{ActiveOffsetX: 3, ActiveOffsetY: 3},
		OnPressDown:   func(core.PressEvent) { moved = false },
		OnPan: func(e core.PanEvent) {
			if e.Phase == core.GestureBegan {
				moved, start = true, m.camera.GetUntracked()
			}
			m.camera.Set(start.drag(e.Translation))
		},
		OnPress: func(e core.PressEvent) {
			if id := sky.pick(e.Position); !moved && id != "" {
				h.Act("step", id)
			}
		},
		Children: []core.Node{core.Canvas{
			Class: "absolute inset-0", TestID: "launcher-stellar-stars",
			Style: core.Style{PointerEvents: core.PointerEventsNone},
			Draw: func(d *core.Drawing, size core.Size) {
				sky.draw(d, size, m.camera.Get(), m.elapsed.Get())
			},
		}},
	}
}

func (m stellarMotion) controls(h hud) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if cx.Env().ReduceMotion() {
			return nil
		}
		label, icon := "暂停星环动画", lucide.Pause
		if m.paused.Get() {
			label, icon = "继续星环动画", lucide.Play
		}
		b := h.button("stellar-pause", label, func() { m.paused.Set(!m.paused.GetUntracked()) }, glyph(icon, 15, h.tint))
		b.Class = "absolute right-[14px] bottom-[4px] w-[32px] h-[32px]"
		b.Style.CornerRadius, b.Style.Background = 16, h.wash
		return b
	})
}

// An orbit sector represents a step. The strip represents visits, so two
// reviews can open different rounds even though they share a single sector.
func (h hud) stellarVisits(p Project) core.Node {
	row := core.Box("flex-row h-[46px] px-[10px] gap-[5px] items-center justify-center")
	if len(p.Recent) == 0 {
		row.Children = []core.Node{hudLabel(hint(p), 12, ui.Medium, h.muted)}
	}
	for i := max(0, len(p.Recent)-4); i < len(p.Recent); i++ {
		step := p.Recent[i]
		text := strings.TrimSpace(step.ID + " " + stepTitle(step))
		ink, bg := h.muted, h.wash
		if i == len(p.Recent)-1 && step.ID == p.Current {
			ink, bg = h.tint, h.selection
		}
		label := hudLabel(text, 12, ui.Semibold, ink)
		label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .84
		index := strconv.Itoa(i)
		b := h.button("stellar-visit-"+index, text, func() { h.Act("visit", index) }, label)
		b.Class = "flex-1 min-w-0 max-w-[102px] h-[32px] px-[3px]"
		b.Style.CornerRadius, b.Style.Background = 16, bg
		b.Hint = text
		row.Children = append(row.Children, b)
	}
	return row
}
