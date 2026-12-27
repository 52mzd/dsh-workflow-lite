//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

const (
	moonFrame core.Points = 64
	replay                = "replay"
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
	orbitFocus
	motion      *orbitMotion
	livePreview *core.Memo[bool]
	onPanel     bool
	nativeBlur  bool
}

func (o observatory) canPreviewVisit() bool {
	return o.PreviewVisit != nil && o.livePreview.Get()
}

func (h hud) observatory(cx *core.Scope) core.Node {
	o := observatory{hud: h}
	expanded := core.NewMemo(cx, func() bool { return h.menu.shown.Get() != "compact" })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if size := cx.Env().Window(); expanded.Get() && fitsDesktop(size) {
			return o.stage(cx, size)
		}
		return o.moon(cx)
	})
}

func (o observatory) moon(cx *core.Scope) core.Node {
	b := o.button("toggle", "", o.command(preview), core.Box("w-[60px] h-[60px]", lunarDial(cx)))
	b.Class = "w-[64px] h-[64px] rounded-full"
	b.Style.Hover = nil
	b.OnFileDrop = o.Drop
	b.LabelFunc = func() string {
		name, detail := o.summary(o.State())
		return name + "，" + detail + "，移入预览或按住拖动"
	}
	o.hover.bindMoon(&b)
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
	a := initialAnchor()
	if o.placement != nil {
		a = o.placement.anchor
	}
	return a.moonOrigin(size)
}

func (a anchor) moonOrigin(size core.Size) orbitFrame {
	f := a.frameIn(core.Bounds{Size: size}, core.Size{Width: moonFrame, Height: moonFrame})
	return orbitFrame{f.X + moonFrame/2, f.Y + moonFrame/2, 60}
}

// Reserve room for camera controls when the moon is docked at the top.
const orbitToolInset core.Points = 60

func previewFrame(size core.Size, origin orbitFrame) orbitFrame {
	d := min(328, size.Height*.6, size.Width*.37)
	dx, dy := d/2+2, d/2+orbitToolInset
	return orbitFrame{min(size.Width-dx, max(dx, origin.x)), min(size.Height-dy, max(dy, origin.y)), d}
}

func orbitAt(mode string, size core.Size, origin orbitFrame) orbitFrame {
	if mode == preview {
		return previewFrame(size, origin)
	}
	// Centre both the directory and the task reader on one fixed scene.
	w, h := size.Width, size.Height
	side := replayMargin(w) + min(328, max(218, w*.181)) + 44
	return orbitFrame{w / 2, h / 2, min(w-2*side, h-116, 1210)}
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
	// Only the native text panels subscribe. Changing this setting must
	// leave the mounted renderer, camera and window placement alone.
	o.livePreview = core.NewMemo(cx, func() bool { return o.State().LivePreviewEnabled() })
	view := core.NewMemo(cx, func() string {
		if o.menu.shown.Get() == preview {
			return preview
		}
		return replay
	})
	// The directory and an unbound conversation need project labels.
	// Changing the engraving must not reframe or remount the replay ring.
	subject := core.NewMemo(cx, func() string {
		if view.Get() == preview {
			return preview
		}
		s := o.State()
		if o.menu.shown.Get() == "directory" || len(s.Projects) != 0 && !hasStepSectors(s.Current()) {
			return projectScene
		}
		return replay
	})
	o.orbitFocus = newOrbitFocus(cx, o.State)
	o.motion = &orbitMotion{
		cx: cx, size: size, mode: view, origin: core.NewSignal(cx, origin),
		pose:   core.NewSignal(cx, orbitAt(view.GetUntracked(), size, origin)),
		moving: core.NewSignal(cx, false),
	}
	m := o.motion
	cx.Effect(func() {
		view.Get()
		m.zoom = orbitZoom{}
		o.choosePeek("")
		o.rimFocus.Set("")
	})
	cx.Effect(func() {
		view.Get()
		o.menu.shown.Get()
		m.cancelTap()
	})
	cx.Effect(func() {
		if m.moving.Get() {
			// Escape during a drag restores the previous position. The
			// ordinary window-level Escape binding resumes after release.
			cx.OnKey("escape", func() { m.moving.Set(false) })
		}
	})
	cx.Effect(func() {
		id := view.Get()
		if id == preview && m.moving.Get() {
			return
		}
		next := orbitAt(id, size, m.origin.Get())
		start := m.pose.GetUntracked()
		if cx.Env().ReduceMotion() || next == start {
			m.pose.Set(next)
			return
		}
		cx.Animate(390*time.Millisecond, core.EaseInOut, func(t float64) { m.pose.Set(start.between(next, t)) })
	})
	o.page = "list"
	o.projection = core.NewSignal[*orbitProjection](cx, nil)
	frameNow := o.currentOrbit
	failed := core.NewSignal(cx, false)
	var scene core.Node
	if o.Orbit != nil {
		scene = o.orbitLayer(cx, subject.Get, frameNow, size, failed)
	}
	if scene == nil {
		o.menu.previewReady.Set(true)
	}
	root := core.View{Style: o.textStyle(), TestID: "launcher-desktop", Class: "w-full h-full", PointerEvents: core.PointerEventsBoxNone}
	if scene != nil {
		root.Children = append(root.Children, core.Show{When: func() bool { return !failed.Get() }, Then: func(*core.Scope) core.Node { return scene }})
	}
	root.Children = append(root.Children, core.Dynamic(func(cx *core.Scope) core.Node {
		id := view.Get()
		frame := orbitAt(id, size, origin)
		body := instrumentLayer()
		if scene == nil || failed.Get() {
			var pointer func(bool)
			enter := o.enter
			if id == preview {
				pointer, enter = o.hover.target(cx), o.choosePeek
			}
			sky := o.nativeOrbit(frame.d, id == replay, func() bool { return subject.Get() != replay }, enter, pointer)
			body.Children = append(body.Children, o.movingOrbit(sky, frame, frameNow))
		}
		transition := intro(cx, 270*time.Millisecond)
		var layer core.Node
		if id == preview {
			// Reflow the columns once at release, never while crossing the
			// midline. The retained dial and its hit regions keep the drag.
			layer = core.Dynamic(func(cx *core.Scope) core.Node {
				if m.moving.Get() {
					return nil
				}
				at := m.origin.Get()
				return o.panelInk(cx).peek(cx, size, previewFrame(size, at))
			})
		} else {
			layer = o.workspace(cx, size, frame)
		}
		body.Children = append(body.Children, o.revealControls(layer, transition))
		return body
	}))
	root.Children = append(root.Children, o.lunarHandoff(frameNow))
	return root
}

// Opacity alone does not disable NSGo hit testing. Keep tools and project
// tags out of the tree while the moon is waiting for a usable first frame.
func (o observatory) revealControls(layer core.Node, intro func() float64) core.Node {
	const start = .2
	return core.Show{When: func() bool { return o.menu.progress.Get() > start }, Then: func(*core.Scope) core.Node {
		controls := instrumentLayer(layer)
		controls.StyleFunc = func() core.Style {
			a := core.EaseInOut.At(min(1, max(0, (o.menu.progress.Get()-start)/.63)))
			if intro != nil {
				a *= intro()
			}
			return core.Style{Opacity: core.Alpha(float32(a)), Transform: core.Transform{TranslateY: core.Points(9 * (1 - a))}}
		}
		return controls
	}}
}

// Keep the dial in place across the native window resize. It shares the
// orbit's moving centre and fades through its core in both directions.
func (o observatory) lunarHandoff(now func() orbitFrame) core.Node {
	return core.Show{When: func() bool {
		return o.menu.progress.Get() < .38
	}, Then: func(cx *core.Scope) core.Node {
		origin := o.motion.origin.Get()
		content := lunarDial(cx)
		lift := func() float64 { return 0 }
		if core.Untracked(cx, o.State).Page == preview {
			// A cold WebView can take longer than the entire zoom. Give
			// immediate feedback and keep the visible moon interactive.
			if !cx.Env().ReduceMotion() {
				lift = intro(cx, 260*time.Millisecond)
			}
			b := o.button("lunar-hold", "展开预览", o.command(preview), content)
			b.Class, b.Style.Hover = "flex-1 rounded-full", nil
			o.hover.bindMoon(&b)
			content = b
		}
		dial := place(content, origin.x-origin.d/2, origin.y-origin.d/2, origin.d, origin.d)
		dial.StyleFunc = func() core.Style {
			f := now()
			opacity := 1 - core.EaseInOut.At(min(1, o.menu.progress.Get()/.38))
			return core.Style{Opacity: core.Alpha(float32(opacity)), Transform: core.Transform{
				TranslateX: f.x - origin.x, TranslateY: f.y - origin.y, Scale: float32(float64(f.d/origin.d) + .24*lift()*opacity),
			}}
		}
		return dial
	}, Else: func(*core.Scope) core.Node {
		// A removed dial cannot deliver MouseLeave. Start the normal grace
		// period only after handoff, unless the pointer already found a panel.
		if o.hover.overMoon {
			o.hover.leave(core.MouseEvent{})
		}
		return nil
	}}
}

func (o observatory) movingOrbit(child core.Node, frame orbitFrame, frameNow func() orbitFrame) core.Node {
	v := place(child, frame.x-frame.d/2, frame.y-frame.d/2, frame.d, frame.d)
	v.TestID = "launcher-orbit-zoom"
	v.StyleFunc = func() core.Style {
		f := frameNow()
		// A fully hidden WKWebView may suspend its first animation frame.
		return core.Style{Opacity: core.Alpha(float32(max(.02, min(1, o.menu.progress.Get()*3)))), Transform: core.Transform{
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
	}
	o.Act("list", "")
}

func (o observatory) desktopGlass(radius core.Points, children ...core.Node) core.View {
	if o.onPanel {
		return core.View{Class: "flex-1 min-h-0 overflow-hidden", Style: o.materialStyle(radius), OnFileDrop: o.Drop, Children: children}
	}
	return core.View{Class: "flex-1 min-h-0 overflow-hidden", Style: o.surface(radius), OnFileDrop: o.Drop,
		Children: append([]core.Node{o.legibility(radius, .38, .40)}, children...)}
}

func (o observatory) dock() core.Node {
	return o.desktopGlass(22, core.Box("flex-1 flex-row items-center",
		o.desktopIcon("home", "工作台", lucide.Monitor, "home"),
		o.desktopIcon("add", "添加项目", lucide.Plus, "add"),
		o.desktopIcon("settings", "监控设置", lucide.Settings2, "settings"),
		o.desktopIcon("hide", "隐藏", lucide.EyeOff, "hide"),
		o.desktopIcon("compact", "收起 · Esc", lucide.ChevronsRight, "compact")))
}
