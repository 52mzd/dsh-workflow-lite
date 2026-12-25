//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// The retained camera and the native controls share one settled anchor.
// Only the pose changes on each drag frame.
type orbitMotion struct {
	cx           *core.Scope
	size         core.Size
	mode         *core.Memo[string]
	origin, pose *core.Signal[orbitFrame]
	moving       *core.Signal[bool]
	zoom         orbitZoom
	tap          *orbitTap
}

func (o observatory) currentOrbit() orbitFrame {
	m := o.motion
	return m.origin.Get().between(m.pose.Get(), core.EaseInOut.At(o.menu.progress.Get()))
}

func (o observatory) settleOrbit(f orbitFrame) {
	m := o.motion
	display := ""
	if o.placement != nil {
		display = o.placement.anchor.Display
	}
	a := orbitAnchor(display, m.size, f)
	if p := o.placement; p != nil {
		p.anchor = a
		p.save()
	}
	m.origin.Set(a.moonOrigin(m.size))
}

// Pick the sector on the release frame, before the spinning labels move.
// Delay only actions which would navigate away before the second tap.
const orbitDoubleDelay = 420 * time.Millisecond

type orbitTap struct {
	at    core.Point
	until time.Time
	stop  func() bool
}

func (m *orbitMotion) cancelTap() {
	if m.tap != nil && m.tap.stop != nil {
		m.tap.stop()
	}
	m.tap = nil
}

func (o observatory) deferOrbitPick(pick func()) {
	m := o.motion
	if m == nil || m.mode.GetUntracked() == preview {
		pick()
	} else if tap := m.tap; tap != nil {
		if delay := tap.until.Sub(m.cx.Now()); delay > 0 {
			tap.stop = m.cx.AfterFunc(delay, func() {
				m.tap = nil
				pick()
			})
		} else {
			m.tap = nil
			pick()
		}
	}
}

func (g *orbitGesture) tapOrbit(e core.PressEvent) bool {
	o, m := g.o, g.o.motion
	if m == nil {
		return false
	}
	at, now := e.PagePosition, m.cx.Now()
	prev := m.tap
	m.cancelTap()
	if prev != nil && !now.After(prev.until) && math.Hypot(float64(prev.at.X-at.X), float64(prev.at.Y-at.Y)) <= 7 {
		if m.mode.GetUntracked() == preview {
			o.expandPreview()
		} else {
			o.Act(preview, "")
			// Native replay bands disappear before MouseLeave. Let the
			// retained stage own the grace period while the ring moves.
			if g.inside && g.hover == nil {
				m.cx.Run(func() { o.peekHover(false) })
			}
		}
		return true
	}
	m.tap = &orbitTap{at: at, until: now.Add(orbitDoubleDelay)}
	return false
}

// Zoom and double-click enter the project (or exact visit) being previewed.
// Without a choice, show the index instead of opening an unrelated task.
func (o observatory) expandPreview() {
	projects := o.State().Projects
	root := o.peekChoice.GetUntracked()
	for _, p := range projects {
		if p.Root != root || root == "" {
			continue
		}
		if src := o.peekVisit.GetUntracked(); src.root == root {
			for _, v := range activityVisits([]Project{p}) {
				if sourceOf(p, v) == src {
					o.openVisit(p, v)
					return
				}
			}
		}
		o.enter(root)
		return
	}
	if len(projects) > 0 {
		o.Act("directory", "")
		return
	}
	o.Act("list", "")
}

// Measure zoom in the same log-distance units as orbit.js. A single large
// wheel tick can contribute at most half the additional travel needed.
const orbitZoomRate = .0013

type orbitZoom struct {
	distance, excess float64
	last             time.Time
}

func (z *orbitZoom) feed(now time.Time, delta float64, canExpand bool) string {
	if delta == 0 || math.IsNaN(delta) || math.IsInf(delta, 0) {
		return ""
	}
	const threshold = 180
	near, far := math.Log(.94)/orbitZoomRate, math.Log(1.65)/orbitZoomRate
	if dt := now.Sub(z.last); dt < 0 || dt > 400*time.Millisecond || z.excess*delta < 0 || !canExpand && z.excess < 0 {
		z.excess = 0
	}
	next := z.distance + delta
	if next > far {
		z.excess += min(next-far, threshold/2)
	} else if canExpand && next < near {
		z.excess -= min(near-next, threshold/2)
	}
	z.last, z.distance = now, min(far, max(near, next))
	if z.excess >= threshold {
		return "compact"
	}
	if z.excess <= -threshold {
		return "list"
	}
	return ""
}

// All strips share one gesture. Choose its owner at contact and keep that
// choice even when a projected label or the centre passes under the pointer.
type orbitGesture struct {
	o                             observatory
	hover                         func(bool)
	leave                         func()
	inside, dragging, moved, grip bool
	start                         orbitFrame
	pinch                         float32
}

func (g *orbitGesture) bind(hit *core.View, wheel func(float64)) {
	o, m := g.o, g.o.motion
	down, press, pan := hit.OnPressDown, hit.OnPress, hit.OnPan
	hit.OnMouseEnter = func(core.MouseEvent) {
		g.inside = true
		if g.hover != nil {
			g.hover(true)
		}
	}
	depart := func() {
		if g.hover != nil {
			g.hover(false)
		}
		if g.leave != nil {
			g.leave()
		}
	}
	hit.OnMouseLeave = func(core.MouseEvent) {
		g.inside = false
		if !g.dragging {
			depart()
		}
	}
	hit.OnPressDown = func(e core.PressEvent) {
		g.moved, g.grip = false, false
		if m != nil {
			m.zoom.excess = 0
			g.start = o.currentOrbit()
			distance := math.Hypot(float64(e.PagePosition.X-g.start.x), float64(e.PagePosition.Y-g.start.y))
			g.grip = m.mode.GetUntracked() == preview && distance <= min(24, float64(g.start.d)*.1)
		}
		if down != nil {
			down(e)
		}
	}
	hit.OnPress = func(e core.PressEvent) {
		if g.moved && !e.Keyboard || g.tapOrbit(e) {
			return
		}
		if press != nil {
			press(e)
		}
	}
	hit.OnPan = func(e core.PanEvent) {
		if e.Phase == core.GestureBegan {
			g.dragging, g.moved = true, true
			if m != nil {
				m.cancelTap()
				m.moving.Set(g.grip)
			}
			if g.hover != nil {
				g.hover(true)
			}
			if g.leave != nil {
				g.leave()
			}
		}
		if g.grip {
			if m.moving.GetUntracked() && e.Phase != core.GestureCancelled {
				f := g.start
				f.x += e.Translation.X
				f.y += e.Translation.Y
				f = previewFrame(m.size, f)
				m.pose.Set(f)
				if e.Phase == core.GestureEnded {
					o.settleOrbit(f)
				}
			}
		} else {
			pan(e)
		}
		if e.Phase == core.GestureEnded || e.Phase == core.GestureCancelled {
			g.dragging = false
			if g.grip {
				m.moving.Set(false)
			}
			if !g.inside {
				depart()
			}
		}
	}
	zoom := func(delta float64) {
		if g.dragging || delta == 0 {
			return
		}
		wheel(delta)
		if m != nil {
			m.cancelTap()
			if page := m.zoom.feed(m.cx.Now(), delta, m.mode.GetUntracked() == preview); page != "" {
				m.zoom = orbitZoom{}
				if page == "list" {
					o.expandPreview()
				} else {
					o.Act(page, "")
				}
			}
		}
	}
	hit.OnWheel = func(e core.WheelEvent) { zoom(-float64(e.Delta.Y)) }
	hit.OnPinch = func(e core.GestureEvent) {
		if e.Phase == core.GestureBegan {
			g.pinch = 1
		}
		if e.Value > 0 && g.pinch > 0 && e.Phase != core.GestureCancelled {
			zoom(math.Log(float64(g.pinch)/float64(e.Value)) / orbitZoomRate)
			g.pinch = e.Value
		}
	}
}
