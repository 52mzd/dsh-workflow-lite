//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// NSGo samples the spring at 60 Hz. Stop at first contact with the edge so
// the title bar never overshoots the usable area or bounces behind the Dock.
var edgeSpring = core.SampleSpring(0, 1, core.SpringConfig{Mass: 1, Stiffness: 100, Damping: 10})
var edgeContact = slices.IndexFunc(edgeSpring, func(x float64) bool { return x >= 1 })

func snapProgress(elapsed time.Duration) core.Points {
	t := max(0, elapsed.Seconds()*60)
	i := int(t)
	if i >= edgeContact {
		return 1
	}
	return min(1, core.Points(edgeSpring[i]+(t-float64(i))*(edgeSpring[i+1]-edgeSpring[i])))
}

func (p *placement) cancelSnap() {
	if p.stopSnap != nil {
		p.stopSnap()
		p.stopSnap = nil
	}
}

func (p *placement) skipMotion() bool {
	w := desktop.CurrentWindow(p.cx)
	return p.cx.Env().ReduceMotion() || w != nil && !w.Visible()
}

func (p *placement) snap(from desktop.WindowFrame) {
	to := p.target
	if sameFrame(from, to) {
		return
	}
	if p.skipMotion() {
		desktop.SetWindowFrame(p.cx, to)
		return
	}
	start := p.cx.Now()
	var tick func(time.Time)
	tick = func(now time.Time) {
		t := snapProgress(now.Sub(start))
		f := to
		p.stopSnap = nil
		if t < 1 {
			f.X = from.X + (to.X-from.X)*t
			f.Y = from.Y + (to.Y-from.Y)*t
			p.stopSnap = p.cx.RequestAnimationFrame(tick)
		}
		desktop.SetWindowFrame(p.cx, f)
	}
	// Attach to the window instead of the frame observer, which reruns on
	// every native position update.
	p.cx.Run(func() { p.stopSnap = p.cx.RequestAnimationFrame(tick) })
}
