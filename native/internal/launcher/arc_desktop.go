//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	moonFrame core.Points = 64
	modeKey               = "studio.launcher.observatory"
	atlas                 = "atlas"
	replay                = "replay"
	ambient               = "ambient"
	preview               = "peek"
)

// MonitorSize keeps the native hit window tight around the folded dial.
func MonitorSize(page string, skin Skin) (core.Points, core.Points) {
	if page == "compact" && skin == SkinDesktop {
		return moonFrame, moonFrame
	}
	return Size(page)
}

type observatory struct {
	projection *core.Signal[*orbitProjection]
	hud
	mode     *core.Signal[string]
	switchTo func(string)
	pinned   *core.Signal[bool]
}

func (h hud) observatory(cx *core.Scope) core.Node {
	saved := core.Untracked(cx, func() string { value, _ := cx.Storage().GetItem(modeKey); return value })
	if saved != atlas && saved != ambient {
		saved = replay
	}
	o := observatory{hud: h, mode: core.NewSignal(cx, saved), pinned: core.NewSignal(cx, false)}
	o.switchTo = func(mode string) {
		o.mode.Set(mode)
		_ = cx.Storage().SetItem(modeKey, mode)
	}
	cx.Effect(func() {
		if h.menu.shown.Get() != preview {
			o.pinned.Set(false)
		}
	})
	expanded := core.NewMemo(cx, func() bool { return h.menu.shown.Get() != "compact" })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if size := cx.Env().Window(); expanded.Get() && fitsDesktop(size) {
			return o.stage(cx, size)
		}
		return o.moon(cx)
	})
}

func (o observatory) moon(cx *core.Scope) core.Node {
	b := o.button("toggle", "", func() { o.Act(preview, ""); o.pinned.Set(true) }, core.Box("w-[60px] h-[60px]", lunarDial(cx)))
	b.Class = "w-[64px] h-[64px] rounded-full"
	b.Style.Hover = nil
	b.OnFileDrop = o.Drop
	b.LabelFunc = func() string {
		name, detail := o.summary(o.State())
		return name + "，" + detail + "，移入预览或按住拖动"
	}
	o.hover.bind(&b)
	if o.placement.canDrag() {
		o.placement.bindDrag(&b)
		start := b.OnPressDown
		b.OnPressDown = func(e core.PressEvent) { o.hover.cancel(); start(e) }
	}
	b.Children = append(b.Children, core.Show{When: func() bool {
		s := o.State()
		if s.Waiting != "" {
			return true
		}
		for _, p := range s.Projects {
			if p.Status == "waiting" {
				return true
			}
		}
		return false
	}, Then: func(*core.Scope) core.Node {
		return core.View{Class: "absolute top-[2px] right-[2px] w-[13px] h-[13px] rounded-full", Style: core.Style{Background: o.danger, BorderWidth: 1, BorderColor: o.ink, PointerEvents: core.PointerEventsNone}}
	}})
	v := core.Box("w-full h-full items-center justify-center", b)
	v.TestID = "launcher"
	return v
}

type orbitFrame struct{ x, y, d core.Points }

func (f orbitFrame) between(to orbitFrame, t float64) orbitFrame {
	a := core.Points(t)
	return orbitFrame{f.x + (to.x-f.x)*a, f.y + (to.y-f.y)*a, f.d + (to.d-f.d)*a}
}

func (o observatory) origin(size core.Size) orbitFrame {
	a := anchor{X: 20, Y: 36, Right: true}
	if o.placement != nil {
		a = o.placement.anchor
	}
	f := a.frameIn(core.Bounds{Size: size}, core.Size{Width: moonFrame, Height: moonFrame})
	return orbitFrame{f.X + moonFrame/2, f.Y + moonFrame/2, 60}
}

func orbitAt(mode string, size core.Size, origin orbitFrame) orbitFrame {
	w, h := size.Width, size.Height
	switch mode {
	case preview:
		d := min(410, max(296, h*.47))
		// Keep project labels, the dock and the entire ring inside the
		// usable display, including when the dial is resting in a corner.
		dx, dy := d/2+148, d/2+68
		return orbitFrame{min(w-dx, max(dx, origin.x)), min(h-dy, max(dy, origin.y)), d}
	case atlas:
		return orbitFrame{w * .5, h * .455, min(w*.57, h-118, 1090)}
	case ambient:
		return orbitFrame{w * .7, h * .443, min(w*.49, h-168, 904)}
	default:
		return orbitFrame{w * .704, h * .421, min(w*.488, h*.707, 1010)}
	}
}

// Overlay stacks only position their contents. The desktop must still
// deliver hover, drag and clicks to the actual orbit underneath.
func instrumentLayer(children ...core.Node) core.View {
	return core.View{Class: "absolute inset-0", PointerEvents: core.PointerEventsBoxNone, Children: children}
}

func place(child core.Node, x, y, w, h core.Points) core.View {
	return core.View{PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Position: core.Absolute, Left: core.Pt(x), Top: core.Pt(y), Width: core.Pt(w), Height: core.Pt(h)}, Children: []core.Node{child}}
}

// Keep one timeline for the ring's centre and diameter. Changes to the
// selected visit, dialogue contents or monitor feed don't reset the camera.
func (o observatory) stage(cx *core.Scope, size core.Size) core.Node {
	origin := o.origin(size)
	view := core.NewMemo(cx, func() string {
		if o.menu.shown.Get() == preview {
			return preview
		}
		return o.mode.Get()
	})
	pose := core.NewSignal(cx, orbitAt(view.GetUntracked(), size, origin))
	near := core.NewSignal(cx, false)
	var leave func() bool
	hover := func(in bool) {
		if leave != nil {
			leave()
			leave = nil
		}
		if in {
			near.Set(true)
		} else {
			leave = cx.AfterFunc(470*time.Millisecond, func() { near.Set(false) })
		}
	}
	cx.Cleanup(func() {
		if leave != nil {
			leave()
		}
	})
	cx.Effect(func() {
		id := view.Get()
		next := orbitAt(id, size, origin)
		if id != ambient {
			near.Set(false)
		}
		if id == ambient && !near.Get() {
			next.d *= .61
		}
		start := pose.GetUntracked()
		if cx.Env().ReduceMotion() || next == start {
			pose.Set(next)
			return
		}
		cx.Animate(390*time.Millisecond, core.EaseInOut, func(t float64) { pose.Set(start.between(next, t)) })
	})
	o.page = "list"
	o.projection = core.NewSignal[*orbitProjection](cx, nil)
	frameNow := func() orbitFrame { return origin.between(pose.Get(), core.EaseInOut.At(o.menu.progress.Get())) }
	failed := core.NewSignal(cx, false)
	var scene core.Node
	if o.Orbit != nil {
		scene = o.orbitLayer(cx, view.Get, frameNow, size, failed, hover)
	}
	root := core.View{TestID: "launcher-desktop", Class: "w-full h-full", PointerEvents: core.PointerEventsBoxNone}
	if scene != nil {
		root.Children = append(root.Children, core.Show{When: func() bool { return !failed.Get() }, Then: func(*core.Scope) core.Node { return scene }})
	}
	root.Children = append(root.Children, core.Dynamic(func(cx *core.Scope) core.Node {
		id := view.Get()
		frame := orbitAt(id, size, origin)
		body := instrumentLayer()
		if scene == nil || failed.Get() {
			var pointer func(bool)
			if id == ambient {
				pointer = hover
			}
			if id == preview {
				pointer = o.peekHover
			}
			sky := o.observatorySky(frame.d, id == replay, id != replay, o.enter, pointer)
			body.Children = append(body.Children, o.movingOrbit(sky, frame, frameNow))
		}
		transition := intro(cx, 270*time.Millisecond)
		var layer core.Node
		if id == preview {
			layer = o.peek(size, frame, origin)
		} else {
			layer = o.workspace(size, id, frame, near, hover)
		}
		controls := instrumentLayer(layer)
		controls.StyleFunc = func() core.Style {
			faded := core.EaseInOut.At(min(1, max(0, (o.menu.progress.Get()-.2)/.63))) * transition()
			return core.Style{Opacity: core.Alpha(float32(faded)), Transform: core.Transform{TranslateY: core.Points(9 * (1 - faded))}}
		}
		body.Children = append(body.Children, controls)
		return body
	}))
	return root
}

func (o observatory) movingOrbit(child core.Node, frame orbitFrame, frameNow func() orbitFrame) core.Node {
	v := place(child, frame.x-frame.d/2, frame.y-frame.d/2, frame.d, frame.d)
	v.StyleFunc = func() core.Style {
		f := frameNow()
		return core.Style{Opacity: core.Alpha(float32(min(1, o.menu.progress.Get()*3))), Transform: core.Transform{
			TranslateX: f.x - frame.x, TranslateY: f.y - frame.y, Scale: float32(f.d / frame.d),
		}}
	}
	return v
}

// Scoped to a view transition, never to a live project refresh.
func intro(cx *core.Scope, duration time.Duration) func() float64 {
	if cx.Env().ReduceMotion() {
		return func() float64 { return 1 }
	}
	t := core.NewSignal(cx, 0.0)
	cx.Animate(duration, core.EaseOut, t.Set)
	return t.Get
}

func (o observatory) enter(root string) {
	if root != "" {
		o.Act("select", root)
		o.switchTo(replay)
	}
	o.Act("list", "")
}

func (h hud) desktopGlass(radius core.Points, children ...core.Node) core.View {
	return core.View{Class: "flex-1 min-h-0 overflow-hidden", Style: h.surface(radius), OnFileDrop: h.Drop,
		Children: append([]core.Node{h.legibility(radius, .38, .40)}, children...)}
}

func (o observatory) modes() core.Node {
	row := core.Box("flex-1 flex-row items-center p-[4px]")
	for _, v := range []struct{ id, label string }{{atlas, "01 · 星图"}, {replay, "02 · 回溯"}, {ambient, "03 · 伴随"}} {
		b := o.button("mode-"+v.id, v.label, func() { o.switchTo(v.id) }, hudLabel(v.label, 12, ui.Semibold, o.ink))
		b.Class = "flex-1 h-[34px] rounded-full"
		b.Selected = func() bool { return o.mode.Get() == v.id }
		b.Style.Selected = &core.Style{Background: o.selection}
		row.Children = append(row.Children, b)
	}
	return o.desktopGlass(22, row)
}

func (o observatory) dock() core.Node {
	return o.desktopGlass(22, core.Box("flex-1 flex-row items-center",
		o.desktopIcon("home", "工作台", lucide.Monitor, "home"),
		o.desktopIcon("add", "添加项目", lucide.Plus, "add"),
		o.desktopIcon("settings", "监控设置", lucide.Settings2, "settings"),
		o.desktopIcon("hide", "隐藏", lucide.EyeOff, "hide"),
		o.desktopIcon("compact", "收起 · Esc", lucide.ChevronsRight, "compact")))
}
