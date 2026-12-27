//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// Screen coordinates stay stable while the window itself moves. The first
// Pan report already includes the movement that crossed the press threshold.
type windowDrag struct {
	grab  core.Point
	frame desktop.WindowFrame
}

func (p *placement) canDrag() bool {
	return p != nil && desktop.CanPlaceWindows(p.cx)
}

func (p *placement) bindDrag(b *core.View) {
	b.Style.Cursor = core.CursorGrab
	b.PointerEvents = core.PointerEventsBoxOnly
	b.PanActivation = core.PanActivation{ActiveOffsetX: 4, ActiveOffsetY: 4}
	// Some hosts still send a click after a very short pan because their
	// click tolerance is larger than the header's drag threshold.
	press := b.OnPress
	var moved bool
	b.OnPressDown = func(core.PressEvent) { moved = false }
	b.OnPan = func(e core.PanEvent) {
		moved = true
		p.pan(e)
	}
	b.OnPress = func(e core.PressEvent) {
		if !moved || e.Keyboard || e.Clicks == 0 {
			press(e)
		}
	}
}

func (p *placement) pan(e core.PanEvent) {
	if e.Phase == core.GestureBegan {
		f := desktop.Frame(p.cx)
		if !f.Move {
			return
		}
		p.cancelSnap()
		p.drag = &windowDrag{frame: f, grab: core.Point{
			X: e.ScreenPosition.X - e.Translation.X - f.X,
			Y: e.ScreenPosition.Y - e.Translation.Y - f.Y,
		}}
	}
	d := p.drag
	if d == nil {
		return
	}
	if e.Phase != core.GestureCancelled {
		f := d.frame
		f.X, f.Y = e.ScreenPosition.X-d.grab.X, e.ScreenPosition.Y-d.grab.Y
		if f != d.frame {
			desktop.SetWindowFrame(p.cx, f)
			d.frame = f
		}
	}
	if e.Phase == core.GestureEnded || e.Phase == core.GestureCancelled {
		p.release()
	}
}

func (p *placement) release() {
	d := p.drag
	if d == nil {
		return
	}
	p.drag = nil
	displays := desktop.Monitors(p.cx)
	if len(displays) == 0 {
		return
	}
	p.anchor = anchorFor(d.frame, displays)
	p.target = p.anchor.frame(displays, core.Size{Width: d.frame.Width, Height: d.frame.Height})
	p.save()
	p.snap(d.frame)
}
