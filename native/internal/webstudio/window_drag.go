//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// On macOS a custom title bar can receive the press but never begin the
// AppKit window move. Track the pointer in screen coordinates instead.
// SidebarShell places each handle after the title and before its buttons.
func titleBarDrag(cx *core.Scope) core.Node {
	if cx.Env().OS() != core.OSMacOS {
		return nil
	}
	return core.Show{When: func() bool {
		return desktop.CanPlaceWindows(cx) && !desktop.FullScreen(cx)
	}, Then: func(cx *core.Scope) core.Node {
		var grab core.Point
		var moving, dragged bool
		return core.View{
			Class:         "absolute inset-0",
			NoFocus:       true,
			Desktop:       core.DesktopViewProps{WindowDrag: core.WindowDragOff},
			PanActivation: core.PanActivation{ActiveOffsetX: 4, ActiveOffsetY: 4},
			OnPressDown:   func(core.PressEvent) { dragged = false },
			OnPress: func(e core.PressEvent) {
				if dragged || e.Clicks != 2 {
					return
				}
				switch titleBarDoubleClickAction() {
				case "None":
					return
				case "Minimize":
					desktop.MinimizeWindow(cx)
				default:
					desktop.ToggleMaximize(cx)
				}
			},
			OnPan: func(e core.PanEvent) {
				if e.Phase == core.GestureBegan {
					f := desktop.Frame(cx)
					moving, dragged = f.Move, true
					// The first event already includes the threshold distance.
					grab = core.Point{
						X: e.ScreenPosition.X - e.Translation.X - f.X,
						Y: e.ScreenPosition.Y - e.Translation.Y - f.Y,
					}
				}
				if moving && e.Phase != core.GestureCancelled {
					desktop.SetWindowFrame(cx, desktop.WindowFrame{
						X: e.ScreenPosition.X - grab.X, Y: e.ScreenPosition.Y - grab.Y, Move: true,
					})
				}
				if e.Phase == core.GestureEnded || e.Phase == core.GestureCancelled {
					moving = false
				}
			},
		}
	}}
}
