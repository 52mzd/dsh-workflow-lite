//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	positionKey      = "studio.launcher.position"
	snapDistance     = 18
	moveSettle       = 180 * time.Millisecond
	desktopMinWidth  = 1120
	desktopMinHeight = 640
)

// Distances from the nearer edges of the usable area stay meaningful across
// size changes, different display origins and changes to the system dock.
type anchor struct {
	Display       string
	Right, Bottom bool
	X, Y          core.Points
	automatic     bool // only before the user chooses a position
}

func initialAnchor() anchor {
	return anchor{Right: true, X: 20, Y: 36, automatic: true}
}

func savedAnchor(cx *core.Scope) anchor {
	return core.Untracked(cx, func() anchor {
		var a *anchor
		raw, ok := cx.Storage().GetItem(positionKey)
		if ok && json.Unmarshal([]byte(raw), &a) == nil && a != nil && a.X >= 0 && a.Y >= 0 {
			return *a
		}
		return initialAnchor()
	})
}

func workArea(d core.DisplayInfo) core.Bounds {
	if d.VisibleFrame.Size.Width > 0 && d.VisibleFrame.Size.Height > 0 {
		return d.VisibleFrame
	}
	return d.Frame
}

func fitsDesktop(size core.Size) bool {
	return size.Width >= desktopMinWidth && size.Height >= desktopMinHeight
}

// CanDesktop reports whether the monitor can safely cover the usable screen.
// The window opens with WindowPointerPainted. On a non-compositing desktop
// the unpainted parts would still hide the other applications.
func CanDesktop(cx *core.Scope) bool {
	if !desktop.CanPlaceWindows(cx) || !desktop.Transparent(cx) {
		return false
	}
	if area := workArea(cx.Env().Display()); area.Size.Width > 0 && area.Size.Height > 0 {
		return fitsDesktop(area.Size)
	}
	// A window can mount before the platform reports its display ID.
	displays := desktop.Monitors(cx)
	if f := desktop.Frame(cx); f.Move && f.Width > 0 && f.Height > 0 {
		return fitsDesktop(anchorFor(f, displays).area(displays).Size)
	}
	return fitsDesktop(savedAnchor(cx).area(displays).Size)
}

func (a anchor) area(displays []core.DisplayInfo) core.Bounds {
	if len(displays) == 0 {
		return core.Bounds{}
	}
	d := displays[0]
	for _, candidate := range displays {
		if a.Display != "" && candidate.ID == a.Display {
			d = candidate
			break
		}
		if candidate.Main {
			d = candidate
		}
	}
	return workArea(d)
}

func (a anchor) frame(displays []core.DisplayInfo, size core.Size) desktop.WindowFrame {
	return a.frameIn(a.area(displays), size)
}

func (a anchor) monitorFrame(b core.Bounds, size core.Size, skin Skin) desktop.WindowFrame {
	// Only the desktop moon needs to start level with the ring. The
	// original moon shares the floating bar's anchor on first hover.
	if skin == SkinDesktop && a.automatic && size.Width == moonFrame && size.Height == moonFrame && fitsDesktop(b.Size) {
		a.Y = previewFrame(b.Size, orbitFrame{}).y - moonFrame/2
	}
	f := a.frameIn(b, size)
	if skin != SkinOriginal || !f.Move || size.Width == moonFrame {
		return f
	}
	// Only adjust a clamped menu. Keep both the resting moon and an
	// explicitly dragged panel at the user's chosen anchor.
	xMax, yMax := b.Size.Width-f.Width, b.Size.Height-f.Height
	moon := a.frameIn(b, core.Size{Width: moonFrame, Height: moonFrame})
	if a.X > xMax {
		// Aim for the broad card on narrow displays, away from the rail gap.
		f.X = min(b.Origin.X+xMax, max(b.Origin.X, moon.X+moonFrame/2-f.Width/2))
	}
	if a.Y > yMax {
		f.Y = floatingMenuY(moon.Y+moonFrame/2, b.Origin.Y, b.Origin.Y+yMax)
	}
	return f
}

// Choose the first visible control that can be centred under the pointer.
// On short displays allow the closest reachable part of a button instead.
func floatingMenuY(pointer, top, bottom core.Points) core.Points {
	const first = floatingInset + floatingBarHeight + floatingGap + railTop + railButton/2
	const pitch = railButton + railGap
	centres := [...]core.Points{
		floatingInset + floatingBarHeight/2,
		first, first + pitch, first + 2*pitch, first + 3*pitch, first + 4*pitch,
		first + 5*pitch - (railButton-railFold)/2,
	}
	y, best := top, core.Points(0)
	for i, centre := range centres {
		want := pointer - centre
		fit := min(bottom, max(top, want))
		distance := max(want-fit, fit-want)
		if i == 0 || distance < best {
			y, best = fit, distance
		}
	}
	return y
}

func (a anchor) frameIn(b core.Bounds, size core.Size) desktop.WindowFrame {
	f := desktop.WindowFrame{Width: size.Width, Height: size.Height}
	if b.Size.Width <= 0 || b.Size.Height <= 0 {
		return f
	}
	f.Move = true
	f.Width = min(f.Width, b.Size.Width)
	f.Height = min(f.Height, b.Size.Height)
	xMax, yMax := b.Size.Width-f.Width, b.Size.Height-f.Height
	x, y := min(a.X, xMax), min(a.Y, yMax)
	if a.Right {
		x = xMax - x
	}
	if a.Bottom {
		y = yMax - y
	}
	f.X, f.Y = b.Origin.X+x, b.Origin.Y+y
	return f
}

func edge(near, far core.Points) (core.Points, bool) {
	distance := min(near, far)
	if distance <= snapDistance {
		distance = 0
	}
	return distance, far < near
}

// The desktop window itself never moves during a preview drag. Measure the
// grab against the visible rim, but save the resting moon's gaps on this
// display so a fold or display resize restores the same dock.
func orbitAnchor(display string, size core.Size, f orbitFrame) anchor {
	axis := func(center, span, clearance core.Points) (core.Points, bool) {
		gap := min(center, span-center)
		if gap <= f.d/2+clearance+32 {
			return 0, center > span/2
		}
		return gap - moonFrame/2, center > span/2
	}
	x, right := axis(f.x, size.Width, 0)
	y, bottom := axis(f.y, size.Height, orbitToolInset)
	return anchor{Display: display, X: x, Y: y, Right: right, Bottom: bottom}
}

func anchorFor(f desktop.WindowFrame, displays []core.DisplayInfo) anchor {
	// A window can straddle displays with different sizes and scale factors.
	// NSGo reports both the window and work areas in screen points.
	var area core.Points
	var d core.DisplayInfo
	for _, candidate := range displays {
		b := workArea(candidate)
		w := min(f.X+f.Width, b.Origin.X+b.Size.Width) - max(f.X, b.Origin.X)
		h := min(f.Y+f.Height, b.Origin.Y+b.Size.Height) - max(f.Y, b.Origin.Y)
		overlap := max(w, 0) * max(h, 0)
		if overlap > area || overlap == area && candidate.Main {
			d, area = candidate, overlap
		}
	}
	b := workArea(d)
	x, right := edge(f.X-b.Origin.X, b.Origin.X+b.Size.Width-f.X-f.Width)
	y, bottom := edge(f.Y-b.Origin.Y, b.Origin.Y+b.Size.Height-f.Y-f.Height)
	return anchor{Display: d.ID, X: x, Y: y, Right: right, Bottom: bottom}
}

// InitialFrame positions the launcher before the first paint.
func InitialFrame(cx *core.Scope, width, height core.Points, skin Skin) desktop.WindowFrame {
	if !desktop.Capabilities(cx).Place && !desktop.CanPlaceWindows(cx) {
		return desktop.WindowFrame{Width: width, Height: height}
	}
	a := savedAnchor(cx)
	return a.monitorFrame(a.area(desktop.Monitors(cx)), core.Size{Width: width, Height: height}, skin)
}

// DragHandle leaves movement to the native window manager, including Wayland.
func DragHandle(icon core.Node) core.Node {
	return core.View{
		TestID:   "launcher-drag",
		Label:    "拖动以移动启动器",
		Class:    "shrink-0 self-center",
		Style:    core.Style{Cursor: core.CursorGrab},
		Desktop:  core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Children: []core.Node{icon},
	}
}

func closeEnough(a, b core.Points) bool { return a-b < 1 && b-a < 1 }

func sameFrame(actual, target desktop.WindowFrame) bool {
	return closeEnough(actual.Width, target.Width) && closeEnough(actual.Height, target.Height) &&
		(!target.Move || actual.Move && closeEnough(actual.X, target.X) && closeEnough(actual.Y, target.Y))
}

func bindLevel(cx *core.Scope, desktopOnly func() bool) {
	layer := core.NewMemo(cx, desktopOnly)
	onDesktop := false
	cx.Effect(func() {
		if !desktop.CanSetWindowLevel(cx) {
			onDesktop = false
			return
		}
		if !layer.Get() {
			onDesktop = false
			desktop.SetWindowLevel(cx, desktop.WindowLevelFloating)
			return
		}
		// Windows raises a bottom window on activation. Let the user finish
		// interacting, then restore it behind other apps when it loses focus.
		if cx.Env().OS() == core.OSWindows && cx.Env().Lifecycle() == core.LifecycleActive && onDesktop {
			return
		}
		onDesktop = true
		desktop.SetWindowLevel(cx, desktop.WindowLevelDesktop)
	})
}

// Shared by the window's placement effect and the title bar. The anchor
// records a destination, never the intermediate frames on the way to it.
type placement struct {
	cx            *core.Scope
	anchor, saved anchor
	target        desktop.WindowFrame
	awaitRestore  bool
	drag          *windowDrag
	stopSnap      func()
}

type windowLayout struct {
	size core.Size
	fill bool
	skin Skin
}

// BindPlacement belongs to the launcher's window scope, outside its page tree.
func BindPlacement(cx *core.Scope, size func() (core.Points, core.Points), desktopOnly func() bool) *placement {
	return bindPlacement(cx, func() windowLayout {
		w, h := size()
		return windowLayout{size: core.Size{Width: w, Height: h}}
	}, desktopOnly)
}

func bindMonitorPlacement(cx *core.Scope, page func() string, skin func() Skin, desktopOnly func() bool) *placement {
	return bindPlacement(cx, func() windowLayout {
		shown, style := page(), skin()
		w, h := Size(shown)
		return windowLayout{
			size: core.Size{Width: w, Height: h},
			fill: shown != "compact" && style == SkinDesktop && desktop.Transparent(cx),
			skin: style,
		}
	}, desktopOnly)
}

func bindPlacement(cx *core.Scope, layout func() windowLayout, desktopOnly func() bool) *placement {
	bindLevel(cx, desktopOnly)
	extent := core.NewMemo(cx, layout)
	a := savedAnchor(cx)
	p := &placement{cx: cx, anchor: a, saved: a}
	cx.Cleanup(p.save)
	cx.Effect(func() {
		var displays []core.DisplayInfo
		if desktop.CanPlaceWindows(cx) {
			displays = desktop.Monitors(cx)
		}
		p.observe(desktop.Frame(cx), displays, extent.Get())
	})
	return p
}

func (p *placement) save() {
	if p.saved == p.anchor {
		return
	}
	if raw, err := json.Marshal(p.anchor); err == nil && p.cx.Storage().SetItem(positionKey, string(raw)) == nil {
		p.saved = p.anchor
	}
}

func (p *placement) observe(actual desktop.WindowFrame, displays []core.DisplayInfo, layout windowLayout) {
	reduced := p.skipMotion()
	area := p.anchor.area(displays)
	fill := layout.fill && fitsDesktop(area.Size)
	if fill {
		layout.size = area.Size
	}
	target := p.anchor.monitorFrame(area, layout.size, layout.skin)
	if p.target != target {
		// A page or monitor change supersedes any motion. Preserve the
		// original gaps even if the larger panel needs to be clamped.
		p.cancelSnap()
		p.drag = nil
		p.save()
		hadTarget := p.target != (desktop.WindowFrame{})
		// Native resize and move reports can arrive separately. Wait for
		// the whole requested frame before treating a new origin as a drag.
		if fill || hadTarget && (p.target.Width != target.Width || p.target.Height != target.Height) {
			p.awaitRestore = true
		}
		p.target = target
		// Supersede any pending fallback move, even if the native frame
		// still reports the position requested by the new layout.
		if hadTarget || !sameFrame(actual, target) {
			desktop.SetWindowFrame(p.cx, target)
		}
		return
	}
	// Desktop frames and partial resize notifications carry no information
	// about where the user wants the small window.
	if p.awaitRestore {
		if !fill && sameFrame(actual, target) {
			p.awaitRestore = false
		}
		return
	}
	// A full work-area frame can arrive before transparency is reported.
	// The launcher is not resizable, so only a frame at the requested size
	// can represent a user move of the current surface.
	if p.drag != nil || !actual.Move || !target.Move || !closeEnough(actual.Width, target.Width) || !closeEnough(actual.Height, target.Height) {
		return
	}
	if p.stopSnap != nil {
		if reduced {
			p.cancelSnap()
			desktop.SetWindowFrame(p.cx, target)
		}
		return
	}
	// System-initiated moves have no drag-end event. Wait for the stream
	// to settle. The title bar knows when it was released and snaps directly.
	if !sameFrame(actual, target) {
		// Before transparency is confirmed, the two automatic moon
		// positions can arrive out of order or be coalesced entirely.
		// Ignore only the stale position so a real move still takes effect.
		if p.anchor.automatic && layout.size.Width == moonFrame {
			other := SkinOriginal
			if layout.skin == SkinOriginal {
				other = SkinDesktop
			}
			if sameFrame(actual, p.anchor.monitorFrame(area, layout.size, other)) {
				return
			}
		}
		p.anchor = anchorFor(actual, displays)
		p.target = p.anchor.frame(displays, layout.size)
	} else if p.anchor == p.saved {
		return
	}
	settled := p.target
	p.cx.AfterFunc(moveSettle, func() {
		if p.target == settled && p.drag == nil && p.stopSnap == nil {
			p.save()
			p.snap(actual)
		}
	})
}
