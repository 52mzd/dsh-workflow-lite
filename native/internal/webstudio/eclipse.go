//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Keep the eclipse above both layouts. The WebView changes bounds when the
// sidebar goes away, but the horizon stays at the centre of the window.
func (w *Window) eclipse(ring func() bool) core.Node {
	return core.Show{
		When: func() bool { return w.chrome.Get().Eclipse },
		Then: func(cx *core.Scope) core.Node {
			if cx.Env().ReduceMotion() || cx.Env().Minimized() {
				cx.AfterFunc(0, w.action("eclipse-done"))
				return nil
			}
			// -1 is the workbench, 0 is fully obscured, +1 is the ring.
			entering := !w.chrome.GetUntracked().Ring
			const handoff = 750 * time.Millisecond
			direction := 1.0
			cover, reveal := 1050*time.Millisecond, handoff
			if !entering {
				direction = -1
				cover, reveal = reveal, cover
			}
			phase := core.NewSignal(cx, -direction)
			covered := core.NewSignal(cx, false)
			requested := false
			cx.Animate(cover, core.Linear, func(t float64) {
				phase.Set(direction * (t - 1))
				// Both directions are opaque at 750 ms. The last 300 ms
				// of the dive can overlap the first WebGL scene setup.
				if !requested && t >= float64(handoff)/float64(cover) {
					requested = true
					w.send("eclipse-swap", "")
				}
				if t == 1 {
					covered.Set(true)
				}
			})
			// A slow first render must not expose the old layout. The ring
			// memo ignores toolbar updates while the animation is running.
			cx.Effect(func() {
				if !covered.Get() || ring() != entering {
					return
				}
				cx.Animate(reveal, core.Linear, func(t float64) {
					phase.Set(direction * t)
					if t == 1 {
						w.send("eclipse-done", "")
					}
				})
			})
			return eclipseCanvas(cx, phase.Get)
		},
	}
}
