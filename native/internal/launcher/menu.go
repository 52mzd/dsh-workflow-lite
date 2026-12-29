//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	menuOpen   = 240 * time.Millisecond
	menuClose  = 160 * time.Millisecond
	lunarOpen  = 460 * time.Millisecond
	lunarClose = 390 * time.Millisecond
)

// The requested page changes immediately. Keep the outgoing panel and the
// larger native window alive together until the transition finishes.
type menuMotion struct {
	shown    *core.Signal[string]
	progress *core.Signal[float64]
	floating *core.Memo[bool]
	// The desktop window must grow before its renderer can mount. Do not
	// spend the preview animation waiting for either of those operations.
	previewReady *core.Signal[bool]
}

func newMenuMotion(cx *core.Scope, page func() string, skin func() Skin) menuMotion {
	open := core.NewMemo(cx, func() bool { return page() != "compact" })
	initial := 0.0
	if open.GetUntracked() {
		initial = 1
	}
	m := menuMotion{
		shown:        core.NewSignal(cx, core.Untracked(cx, page)),
		progress:     core.NewSignal(cx, initial),
		previewReady: core.NewSignal(cx, false),
	}
	// Placement follows shown immediately. Keep the interactive dial and
	// the full opening duration until the native content area has grown.
	ready := core.NewMemo(cx, func() bool {
		if skin() != SkinOriginal {
			return true
		}
		size := cx.Env().Window()
		return size.Width > moonFrame && size.Height > moonFrame
	})
	m.floating = core.NewMemo(cx, func() bool { return m.shown.Get() != "compact" && ready.Get() })
	cx.Effect(func() {
		if next := page(); next != "compact" {
			m.shown.Set(next)
		}
	})
	win := desktop.CurrentWindow(cx)
	cx.Effect(func() {
		// Only opening/closing changes this clock. Switching tabs, watching
		// a task advance or receiving another project must not restart it.
		expanded := open.Get()
		end, duration := 0.0, menuClose
		if expanded {
			end, duration = 1, menuOpen
		}
		start := m.progress.GetUntracked()
		source := m.shown.GetUntracked()
		if expanded {
			source = core.Untracked(cx, page)
			if start == 0 && !ready.Get() {
				return
			}
		}
		if source == preview {
			duration = lunarClose
			if expanded {
				if start == 0 && !m.previewReady.Get() {
					return
				}
				duration = lunarOpen
			}
		}
		finish := func() {
			m.progress.Set(end)
			if !expanded {
				m.previewReady.Set(false)
				m.shown.Set("compact")
			}
		}
		if cx.Env().ReduceMotion() || win != nil && !win.Visible() || start == end {
			finish()
			return
		}
		distance := max(start-end, end-start)
		cx.Animate(time.Duration(float64(duration)*distance), core.Linear, func(t float64) {
			if t == 1 {
				finish()
				return
			}
			m.progress.Set(start + (end-start)*t)
		})
	})
	return m
}

// Sample a shared, reversible timeline. Each orb starts just behind its
// predecessor, so the bottom one is the first to withdraw on close.
func (m menuMotion) stage(id string, child core.Node, delay, x, y, scale float64) core.View {
	return core.View{
		TestID: "launcher-motion-" + id, StyleFunc: func() core.Style {
			position := min(1, max(0, (m.progress.Get()-delay)/.62))
			t := core.EaseInOut.At(position)
			return core.Style{
				Opacity: core.Alpha(float32(t)),
				Transform: core.Transform{
					TranslateX: core.Points(x * (1 - t)), TranslateY: core.Points(y * (1 - t)),
					Scale: float32(scale + (1-scale)*t),
				},
			}
		}, Children: []core.Node{child},
	}
}
