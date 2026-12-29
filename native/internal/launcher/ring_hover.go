//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	hoverOpen  = 215 * time.Millisecond
	hoverClose = 560 * time.Millisecond
)

// The pointer may briefly leave the painted area between two glass surfaces.
// Keep one hover owner around the whole menu, independent of panel rebuilds.
type hoverMenu struct {
	originalPeek *core.Signal[bool]
	ringPeek     bool
	overSurface  bool
	overMoon     bool
	active       *core.Scope
	enter        func(moon bool)
	leave        func()
	stop         func() bool
}

func (m *hoverMenu) cancel() {
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
}

// Only painted surfaces receive events. A handler on the root would turn
// the transparent gaps into a rectangular input shield on the desktop.
func (m *hoverMenu) bind(surface *core.View) {
	if m != nil {
		surface.OnMouseEnter = func(core.MouseEvent) { m.enter(false) }
		surface.OnMouseLeave = func(core.MouseEvent) { m.leave() }
	}
}

// A removed surface gets no MouseLeave. Only the last surface entered can
// release the pointer, even if an older panel is disposed after the handoff.
func (m *hoverMenu) target(cx *core.Scope) func(bool) {
	if m == nil {
		return nil
	}
	leave := func() {
		if m.active == cx {
			m.active = nil
			m.leave()
		}
	}
	cx.Cleanup(leave)
	return func(in bool) {
		if in {
			// Only the moon opens a collapsed desktop. The retained WebView
			// can still receive events during its closing transition.
			m.cancel()
			m.active, m.overMoon = cx, false
		} else {
			leave()
		}
	}
}

func (m *hoverMenu) bindPreview(cx *core.Scope, surface *core.View) {
	if hover := m.target(cx); hover != nil {
		surface.OnMouseEnter = func(core.MouseEvent) { hover(true) }
		surface.OnMouseLeave = func(core.MouseEvent) { hover(false) }
	}
}

func (m *hoverMenu) bindMoon(dial *core.View) {
	if m.originalPeek != nil {
		// Leave the outgoing pin unchanged until the moon replaces it.
		m.originalPeek.Set(false)
		press := dial.OnPress
		dial.OnPress = func(e core.PressEvent) {
			// A hover can have requested the larger frame already.
			m.originalPeek.Set(false)
			press(e)
		}
	}
	// A window folding under a stationary pointer produces an enter alone.
	// A real move can start the next hover immediately, even mid-resize.
	waitForMove := m.overSurface
	m.overSurface = false
	dial.OnMouseEnter = func(core.MouseEvent) {
		m.active = nil
		if !waitForMove {
			m.enter(true)
		}
	}
	if waitForMove {
		dial.OnMouseMove = func(e core.MouseEvent) {
			if waitForMove {
				waitForMove = false
				if e.PressedButton == core.MouseButtonNone {
					m.enter(true)
				}
			}
		}
	}
	dial.OnMouseLeave = func(core.MouseEvent) {
		waitForMove = false
		m.leaveMoon()
	}
}

// Unmounting the dial may skip MouseLeave. Start the grace period at
// handoff unless the pointer has already entered another surface.
func (m *hoverMenu) leaveMoon() {
	if m.overMoon {
		m.leave()
	}
}

func (m *hoverMenu) init(cx *core.Scope, v View, skin Skin) {
	page := "list"
	if skin == SkinDesktop {
		page = preview
	} else if skin == SkinOriginal {
		// A manual open stays up. Only a hover or an explicit unpin opts
		// this expansion into auto-close, across pages and data refreshes.
		m.originalPeek = core.NewSignal(cx, false)
	}
	manual := func(s State) bool { return skin == SkinRing && s.ManualExpand }
	// AfterFunc normally belongs to the event's surface. A refresh can
	// dispose that surface before the grace period has elapsed.
	schedule := func(delay time.Duration, fn func()) {
		if !cx.Disposed() {
			cx.Run(func() { m.stop = cx.AfterFunc(delay, fn) })
		}
	}
	autoClose := func() bool {
		s := v.State()
		switch skin {
		case SkinOriginal:
			return s.Page != "compact" && m.originalPeek.GetUntracked()
		case SkinDesktop:
			return s.Page == preview && !s.PreviewPinned
		}
		return s.Page == page && m.ringPeek
	}
	m.enter = func(moon bool) {
		m.cancel()
		m.overSurface = !moon && skin == SkinOriginal
		m.overMoon = moon
		// A departing panel is still visible while it folds. Only a
		// compact bar or the moon can request another preview.
		if s := v.State(); s.Page != "compact" || manual(s) || !moon && skin != SkinRing {
			return
		}
		schedule(hoverOpen, func() {
			s := v.State()
			if s.Page == "compact" && !manual(s) && (v.placement == nil || v.placement.drag == nil) {
				if skin == SkinOriginal {
					m.originalPeek.Set(true)
				}
				m.ringPeek = skin == SkinRing
				v.Act(page, "")
			}
		})
	}
	m.leave = func() {
		m.cancel()
		// A panel can report a leave as soon as it stops accepting input
		// during the closing animation. Preserve the position at dismissal.
		if m.overSurface && v.State().Page != "compact" {
			m.overSurface = false
		}
		m.overMoon = false
		if !autoClose() {
			return
		}
		schedule(hoverClose, func() {
			if autoClose() && (v.placement == nil || v.placement.drag == nil) {
				m.ringPeek = false
				v.Act("compact", "")
			}
		})
	}
	cx.Cleanup(m.cancel)
	win := desktop.CurrentWindow(cx)
	cx.Effect(func() {
		// Hiding the window need not deliver a leave event for the moon.
		if win != nil && !win.Visible() {
			m.cancel()
			m.active = nil
			m.overSurface = false
			m.overMoon = false
		}
		if v.State().Page != page {
			m.ringPeek = false
		}
	})
}

// Only the floating ring pins a transient list on title or panel clicks.
// The desktop preview keeps the explicit pin preference across navigation.
func (m *hoverMenu) action(act Action) Action {
	return func(command, target string) {
		// Keyboard navigation outside an unpinned panel gets no second
		// MouseLeave. Preserve its deadline until the pointer returns.
		if m.originalPeek == nil || m.overSurface || !m.originalPeek.GetUntracked() {
			m.cancel()
		}
		pin := m.ringPeek && command == "toggle-pin"
		m.ringPeek = false
		if pin {
			return
		}
		if command == "toggle-pin" {
			command = "compact"
		}
		act(command, target)
	}
}
