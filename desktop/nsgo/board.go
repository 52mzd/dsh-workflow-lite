package main

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Keep the document's coordinate system. At 100%, two steps 320 units
// apart have 67 points of space between their compact native cards.
const (
	boardUnit  = 0.76
	cardWidth  = 176
	cardHeight = 82
)

type boardPoint struct{ x, y float32 }
type boardCamera struct {
	center boardPoint
	zoom   float32
	size   core.Size
}

type boardViewport struct {
	owner  *graph
	count  int
	camera boardCamera
}

type boardCard struct {
	id, kind, title, summary string
	step                     int
	position                 *core.Signal[boardPoint]
}
type boardLink struct {
	from, to    *boardCard
	conditional bool
}
type boardScene struct {
	cards []*boardCard
	links []boardLink
}

// Only ordinary steps open the inspector. Include all inputs, resources,
// triggers and their real connections in the drawing as well.
func readBoard(cx *core.Scope, g *graph) boardScene {
	steps := map[string]int{}
	for i, s := range g.Steps {
		steps[s.ID] = i
	}
	byID := map[string]*boardCard{}
	var b boardScene
	nodes, _ := g.document["nodes"].([]any)
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		id, _ := n["id"].(string)
		kind, _ := n["type"].(string)
		pos, _ := n["position"].(map[string]any)
		x, _ := pos["x"].(float64)
		y, _ := pos["y"].(float64)
		data, _ := n["data"].(map[string]any)
		label, _ := data["label"].(string)
		desc, _ := data["description"].(string)
		i, ok := steps[id]
		if !ok {
			i = -1
		}
		p := boardPoint{float32(x * boardUnit), float32(y * boardUnit)}
		card := &boardCard{id: id, kind: kind, step: i, title: cmp.Or(label, id), summary: desc, position: core.NewSignal(cx, p)}
		b.cards = append(b.cards, card)
		byID[id] = card
	}
	edges, _ := g.document["edges"].([]any)
	for _, raw := range edges {
		e, _ := raw.(map[string]any)
		a, _ := e["source"].(string)
		z, _ := e["target"].(string)
		data, _ := e["data"].(map[string]any)
		if byID[a] != nil && byID[z] != nil {
			b.links = append(b.links, boardLink{byID[a], byID[z], data["when"] != nil})
		}
	}
	return b
}

func (b boardScene) fit(size core.Size) boardCamera {
	v := boardCamera{size: size, zoom: 1}
	if len(b.cards) == 0 {
		return v
	}
	lo := b.cards[0].position.Get()
	hi := lo
	for _, c := range b.cards[1:] {
		p := c.position.Get()
		lo = boardPoint{min(lo.x, p.x), min(lo.y, p.y)}
		hi = boardPoint{max(hi.x, p.x), max(hi.y, p.y)}
	}
	hi.x += cardWidth
	hi.y += cardHeight
	v.center = boardPoint{(lo.x + hi.x) / 2, (lo.y + hi.y) / 2}
	v.zoom = min(1, max(1, float32(size.Width)-56)/(hi.x-lo.x), max(1, float32(size.Height)-112)/(hi.y-lo.y))
	return v
}

func (v boardCamera) project(p boardPoint) boardPoint {
	return boardPoint{float32(v.size.Width)/2 + (p.x-v.center.x)*v.zoom, float32(v.size.Height)/2 + (p.y-v.center.y)*v.zoom}
}

func (v boardCamera) zoomAt(z float32, at core.Point) boardCamera {
	z = min(2.5, max(min(v.zoom, 0.1), z))
	d := 1/v.zoom - 1/z
	v.center.x += float32(at.X-v.size.Width/2) * d
	v.center.y += float32(at.Y-v.size.Height/2) * d
	v.zoom = z
	return v
}

func (v boardCamera) pan(d core.Point) boardCamera {
	v.center.x -= float32(d.X) / v.zoom
	v.center.y -= float32(d.Y) / v.zoom
	return v
}

func (b boardScene) draw(d *core.Drawing, v boardCamera, dark bool) {
	line, condition := core.RGB(0x4986ee), core.RGB(0x9068da)
	if dark {
		line, condition = core.RGB(0x74aaff), core.RGB(0xb597ed)
	}
	for _, link := range b.links {
		a := v.project(link.from.position.Get())
		z := v.project(link.to.position.Get())
		a.x += cardWidth * v.zoom
		a.y += cardHeight * v.zoom / 2
		z.x -= 5 * v.zoom
		z.y += cardHeight * v.zoom / 2
		ink := line
		if link.conditional {
			ink = condition
		}
		arm := max(18*v.zoom, (z.x-a.x)/2)
		d.SetStrokeColor(ink).SetLineWidth(max(1, 1.8*v.zoom)).BeginPath().MoveTo(a.x, a.y)
		if z.x <= a.x {
			bend := max(a.y, z.y) + (cardHeight/2+22)*v.zoom
			mid := (a.x + z.x) / 2
			d.CubicTo(a.x+2*arm, a.y, a.x+2*arm, bend, mid, bend).CubicTo(z.x-2*arm, bend, z.x-2*arm, z.y, z.x, z.y)
		} else {
			d.CubicTo(a.x+arm, a.y, z.x-arm, z.y, z.x, z.y)
		}
		d.Stroke()
		h := max(2, 4*v.zoom)
		d.SetFillColor(ink).BeginPath().MoveTo(z.x, z.y).LineTo(z.x-2*h, z.y-h).LineTo(z.x-2*h, z.y+h).ClosePath().Fill()
	}
}

func (w *workbench) board(cx *core.Scope, g *graph) core.Node {
	scene := readBoard(cx, g)
	if w.viewport.owner != g || w.viewport.count != len(scene.cards) {
		w.viewport = boardViewport{owner: g, count: len(scene.cards)}
	}
	view := core.NewSignal(cx, boardCamera{zoom: 1})
	set := func(v boardCamera) { w.viewport.camera = v; view.Set(v) }
	fit := func() { w.viewport.camera = boardCamera{}; view.Set(scene.fit(view.Get().size)) }
	zoom := func(by float32) {
		v := view.Get()
		set(v.zoomAt(v.zoom*by, core.Point{X: v.size.Width / 2, Y: v.size.Height / 2}))
	}
	canvas := core.Canvas{Class: "flex-1", Draw: func(d *core.Drawing, _ core.Size) { scene.draw(d, view.Get(), cx.Dark()) }}
	paper := core.Box("absolute inset-0", canvas)
	paper.TestID = "board-paper"
	paper.Style.Cursor = core.CursorGrab
	paper.OnPress = func(core.PressEvent) {
		if !w.busy.Get() {
			w.selectStep(-1)
		}
	}
	var start boardCamera
	paper.OnPan = func(e core.PanEvent) {
		if e.Phase == core.GestureBegan {
			start = view.Get()
		}
		if e.Phase == core.GestureCancelled {
			set(start)
			return
		}
		set(start.pan(e.Translation))
	}
	// Leave the editor's dot grid continuous behind the board and panels.
	frame := core.Box("flex-1 overflow-hidden", paper)
	frame.TestID = "board"
	frame.OnLayout = func(bounds core.Bounds) {
		v := w.viewport.camera
		// An inspector or library can take space from a manually panned
		// canvas. Fit the new content area so the selection stays visible.
		if v.zoom == 0 || v.size != bounds.Size {
			w.viewport.camera = boardCamera{}
			v = scene.fit(bounds.Size)
		}
		view.Set(v)
	}
	frame.OnWheel = func(e core.WheelEvent) {
		v := view.Get()
		if e.Touchpad {
			set(v.pan(e.Delta))
			return
		}
		set(v.zoomAt(v.zoom*float32(math.Exp(float64(e.Delta.Y)/500)), e.Position))
	}
	frame.OnPinch = func(e core.GestureEvent) {
		if e.Phase == core.GestureBegan {
			start = view.Get()
		}
		if e.Phase == core.GestureCancelled {
			set(start)
			return
		}
		set(start.zoomAt(start.zoom*e.Value, e.Position))
	}
	for _, card := range scene.cards {
		frame.Children = append(frame.Children, w.nodeCard(g, card, view))
	}
	ink := w.colors.Text
	button := func(id, label string, icon func() *core.SVG, f func()) core.Node {
		return ui.IconButton{TestID: id, Label: label, Icon: icon, Size: 28, IconSize: 16, Tint: ink, OnPress: f}
	}
	controls := core.Box("absolute left-4 bottom-4 flex-row gap-1 p-1 items-center bg-white dark:bg-zinc-900 rounded-lg border border-slate-200 dark:border-zinc-700 shadow-sm",
		button("zoom-out", "缩小", lucide.Minus, func() { zoom(0.8) }),
		core.Box("w-12 items-center", ui.Tabular(ui.Textf(func() string { return fmt.Sprintf("%.0f%%", view.Get().zoom*100) }, 12, ui.Medium, ink))),
		button("zoom-in", "放大", lucide.Plus, func() { zoom(1.25) }), core.Box("w-px h-4 bg-slate-200 dark:bg-zinc-700"),
		button("zoom-fit", "适应全图", lucide.Maximize, fit))
	controls.Style.ZIndex = 2
	frame.Children = append(frame.Children, controls)
	return frame
}

func (w *workbench) nodeCard(g *graph, card *boardCard, view *core.Signal[boardCamera]) core.View {
	i := card.step
	selected := w.inspector && i >= 0 && i == w.selected
	icon, kind := lucide.SquareTerminal, "步骤"
	switch card.kind {
	case "wfInput":
		icon, kind = lucide.FileInput, "输入"
	case "wfTrigger":
		icon, kind = lucide.Bolt, "触发器"
	case "wfResource":
		icon, kind = lucide.Folder, "资源"
	}
	title := func() string {
		w.edits.Get()
		if i >= 0 && i < len(g.Steps) {
			return g.Steps[i].Title()
		}
		return card.title
	}
	summary := func() string {
		w.edits.Get()
		if i >= 0 && i < len(g.Steps) {
			s := g.Steps[i]
			description, _ := g.stepData(s)["description"].(string)
			return cmp.Or(strings.TrimSpace(description), strings.TrimSpace(s.Prompt), "填写提示词…")
		}
		return kind + " · " + cmp.Or(card.summary, "在完整画布中查看")
	}
	ink, muted := w.colors.Text, w.colors.Muted
	var badge core.Node
	if i >= 0 {
		badge = w.stepBadge(g, g.Steps[i], false)
	} else {
		badge = core.Box("w-6 h-6 rounded-md bg-slate-100 dark:bg-zinc-700 items-center justify-center", ui.Icon(icon, 15, muted))
	}
	name := ui.Textf(title, 14, ui.Semibold, ink)
	name.MaxLines = 1
	name.Style.FlexShrink = core.Shrink(1)
	prompt := ui.Textf(summary, 12, ui.Regular, muted)
	prompt.MaxLines = 2
	prompt.Style.LineHeight = 16
	node := core.Box("absolute bg-white dark:bg-[#282d36] rounded-[10px] px-3 py-2 gap-1",
		core.Box("flex-row items-center gap-2 h-6", badge, name),
		prompt,
		core.Box("absolute top-[36px] left-[-5px] w-2 h-2 bg-blue-500 dark:bg-blue-400 rounded-full border border-white dark:border-zinc-800"),
		core.Box("absolute top-[36px] right-[-5px] w-2 h-2 bg-blue-500 dark:bg-blue-400 rounded-full border border-white dark:border-zinc-800"))
	node.TestID = "step-" + card.id
	node.Role = core.RoleButton
	node.LabelFunc = title
	node.Disabled = w.busy.Get
	node.Style = core.Style{Width: core.Pt(cardWidth), Height: core.Pt(cardHeight), BorderWidth: 1,
		ShadowColor: ui.Alpha(core.RGB(0x344764), 0.13), ShadowRadius: 4, ShadowOffset: core.Point{Y: 2}, Cursor: core.CursorGrab,
		Hover: &core.Style{BorderColor: core.RGB(0x80adf5)}}
	if selected {
		node.Style.ZIndex = 1
		node.Style.BorderWidth = 2
		node.Style.Hover = nil
	}
	node.StyleFunc = func() core.Style {
		v := view.Get()
		p := v.project(card.position.Get())
		border := core.RGB(0xd0d9e5)
		if w.cx.Dark() {
			border = core.RGB(0x414b5a)
		}
		if selected {
			border = core.RGB(0x4287f5)
		}
		return core.Style{BorderColor: border, Left: core.Pt(core.Points(p.x + (v.zoom-1)*cardWidth/2)), Top: core.Pt(core.Points(p.y + (v.zoom-1)*cardHeight/2)), Transform: core.Transform{Scale: v.zoom}}
	}
	node.OnPress = func(core.PressEvent) {
		if w.busy.Get() {
			return
		}
		if i < 0 {
			w.save(w.canvas)
			return
		}
		w.selectStep(i)
	}
	if i >= 0 {
		var initial boardPoint
		node.PanActivation = core.PanActivation{ActiveOffsetX: 4, ActiveOffsetY: 4}
		node.OnPan = func(e core.PanEvent) {
			if w.busy.Get() {
				return
			}
			if e.Phase == core.GestureBegan {
				initial = card.position.Get()
			}
			if e.Phase == core.GestureCancelled {
				card.position.Set(initial)
				return
			}
			v := view.Get()
			p := boardPoint{initial.x + float32(e.Translation.X)/v.zoom, initial.y + float32(e.Translation.Y)/v.zoom}
			card.position.Set(p)
			if e.Phase == core.GestureEnded && p != initial {
				w.viewport.camera = v
				g.setStepPosition(i, float64(p.x)/boardUnit, float64(p.y)/boardUnit)
				w.changed()
			}
		}
	}
	return node
}
