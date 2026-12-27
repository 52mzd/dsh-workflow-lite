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
	floatingPeek bool
	overMoon     bool
	active       *core.Scope
	enter, leave func(core.MouseEvent)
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
		surface.OnMouseEnter, surface.OnMouseLeave = m.enter, m.leave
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
			m.leave(core.MouseEvent{})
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
	dial.OnMouseEnter = func(e core.MouseEvent) {
		m.active = nil
		m.enter(e)
		m.overMoon = true
	}
	dial.OnMouseLeave = func(e core.MouseEvent) {
		if m.overMoon {
			m.leave(e)
		}
	}
}

func (m *hoverMenu) init(cx *core.Scope, v View) {
	page := "list"
	if core.Untracked(cx, v.State).displaySkin() == SkinDesktop {
		page = preview
	}
	manual := func(s State) bool { return page == "list" && s.ManualExpand }
	// AfterFunc normally belongs to the event's surface. A refresh can
	// dispose that surface before the grace period has elapsed.
	schedule := func(delay time.Duration, fn func()) {
		if !cx.Disposed() {
			cx.Run(func() { m.stop = cx.AfterFunc(delay, fn) })
		}
	}
	autoClose := func() bool {
		s := v.State()
		if page == preview {
			return s.Page == preview && !s.PreviewPinned
		}
		return s.Page == page && m.floatingPeek
	}
	m.enter = func(core.MouseEvent) {
		m.cancel()
		m.overMoon = false
		if s := v.State(); s.Page != "compact" || manual(s) {
			return
		}
		schedule(hoverOpen, func() {
			s := v.State()
			if s.Page == "compact" && !manual(s) && (v.placement == nil || v.placement.drag == nil) {
				m.floatingPeek = page == "list"
				v.Act(page, "")
			}
		})
	}
	m.leave = func(core.MouseEvent) {
		m.cancel()
		m.overMoon = false
		if !autoClose() {
			return
		}
		schedule(hoverClose, func() {
			if autoClose() && (v.placement == nil || v.placement.drag == nil) {
				m.floatingPeek = false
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
			m.overMoon = false
		}
		if v.State().Page != page {
			m.floatingPeek = false
		}
	})
}

// Only the floating ring pins a transient list on title or panel clicks.
// The desktop preview keeps the explicit pin preference across navigation.
func (m *hoverMenu) action(act Action) Action {
	return func(command, target string) {
		m.cancel()
		pin := m.floatingPeek && command == "toggle-pin"
		m.floatingPeek = false
		if pin {
			return
		}
		if command == "toggle-pin" {
			command = "compact"
		}
		act(command, target)
	}
}
