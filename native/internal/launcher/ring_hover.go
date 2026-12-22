//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	hoverOpen  = 215 * time.Millisecond
	hoverClose = 560 * time.Millisecond
)

// The pointer may briefly leave the painted area between two glass surfaces.
// Keep one hover owner around the whole menu, independent of panel rebuilds.
type hoverMenu struct {
	peek         bool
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

func (m *hoverMenu) init(cx *core.Scope, v View) {
	page := "list"
	if core.Untracked(cx, v.State).displaySkin() == SkinDesktop {
		page = "peek"
	}
	manual := func(s State) bool { return page == "list" && s.ManualExpand }
	m.enter = func(core.MouseEvent) {
		m.cancel()
		if s := v.State(); s.Page != "compact" || manual(s) {
			return
		}
		m.stop = cx.AfterFunc(hoverOpen, func() {
			s := v.State()
			if s.Page == "compact" && !manual(s) && (v.placement == nil || v.placement.drag == nil) {
				m.peek = true
				v.Act(page, "")
			}
		})
	}
	m.leave = func(core.MouseEvent) {
		m.cancel()
		if !m.peek {
			return
		}
		m.stop = cx.AfterFunc(hoverClose, func() {
			if m.peek && v.State().Page == page && (v.placement == nil || v.placement.drag == nil) {
				m.peek = false
				v.Act("compact", "")
			}
		})
	}
	cx.Cleanup(func() { m.cancel(); m.peek = false })
	cx.Effect(func() {
		if v.State().Page != page {
			m.peek = false
		}
	})
}

// Clicking the title pins a transient preview. Any deliberate interaction
// also pins it, so that a picker or a conversation can remain open.
func (m *hoverMenu) action(act Action) Action {
	return func(command, target string) {
		m.cancel()
		pin := m.peek && command == "toggle-pin"
		m.peek = false
		if pin {
			return
		}
		if command == "toggle-pin" {
			command = "compact"
		}
		act(command, target)
	}
}
