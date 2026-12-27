// Package canvas edits freely placed workflow nodes. ui/flow.Card provides
// the native node face; the document owns positions instead of a rank layout.
package canvas

import (
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Preset is a library row's core.View.DragValue.
type Preset string

// View presents a document owned by the editor. Document and Selected
// should read the editor's signals; callbacks commit completed gestures.
// Movement and preset drops report the top left in document coordinates.
type View struct {
	State    *State
	Document func() *workflow.Document
	Selected func() string
	OnSelect func(id string)
	// ReadOnly presents a projection. Only selection, pan and zoom
	// remain available. Progress is independent of the document itself.
	ReadOnly     bool
	Status       func(id string) string       // current, done, inferred, pending, artifact or empty
	EdgeKind     func(from, to string) string // pass, fail or empty
	OnMove       func(id string, x, y float64)
	OnConnect    func(from, to string)
	OnDisconnect func(from, to string)
	OnDrop       func(key string, x, y float64)
}

// State is kept by the editor, one per document. A zero value is ready to use.
type State struct {
	view         viewport
	active       *surface
	pendingFocus string
}

func (s *State) Fit() {
	s.pendingFocus = ""
	if b := s.active; b != nil {
		b.place(s.view.fit(b.doc().Nodes))
	}
}

// FocusNode shows a specific card at reading size. The caller decides
// when to follow a new step; ordinary updates leave manual pan/zoom
// untouched. The first request may precede the window's first layout.
func (s *State) FocusNode(id string) {
	s.pendingFocus = id
	if b := s.active; b != nil && s.view.size.x > 0 {
		b.place(b.focus(s.view))
	}
}

// InsertionPoint chooses a clear spot near the visible center for a click.
// An explicit drag-and-drop always uses the precise pointer location.
func (s *State) InsertionPoint() (float64, float64) {
	if s.active == nil {
		return 0, 0
	}
	v := s.view
	p := v.freePosition(s.active.doc().Nodes)
	if !v.visible(p) {
		v.center = p.add(half)
		s.active.place(v)
	}
	return p.x, p.y
}

// Reveal moves only as far as needed to make a newly linked card readable.
func (s *State) Reveal(x, y float64) {
	if b := s.active; b != nil {
		b.place(s.view.reveal(point{x, y}))
	}
}

// DisconnectSelected lets the editor prioritize the selected wire when
// handling Delete. A stale selection after undo is ignored.
func (s *State) DisconnectSelected() bool {
	b := s.active
	if b == nil || b.ReadOnly || b.OnDisconnect == nil {
		return false
	}
	e := b.link.Get()
	if e.From == "" {
		return false
	}
	b.link.Set(workflow.Edge{})
	if !slices.Contains(b.doc().Edges, e) {
		return false
	}
	b.OnDisconnect(e.From, e.To)
	return true
}

type surface struct {
	View
	cx             *core.Scope
	colors         ui.Colors
	camera         *core.Signal[viewport]
	index          *core.Memo[map[string]workflow.Node]
	drag           *core.Signal[gesture]
	hover, pending *core.Signal[hit]
	link           *core.Signal[workflow.Edge]
	ghost          *core.Signal[*point]
	pinch          float64
}

func (b *surface) doc() *workflow.Document {
	if d := b.Document(); d != nil {
		return d
	}
	return &workflow.Document{}
}
func (b *surface) place(v viewport) { b.State.view = v; b.camera.Set(v) }

func (b *surface) focus(v viewport) viewport {
	id := b.State.pendingFocus
	b.State.pendingFocus = ""
	if id != "" {
		if n := b.doc().Node(id); n != nil {
			return v.focus(point{n.X, n.Y})
		}
	}
	return v
}

func (b *surface) initial(v viewport) viewport {
	nodes, selected := b.doc().Nodes, b.Selected()
	if !b.ReadOnly || b.State.pendingFocus != "" {
		return v.initial(nodes, selected)
	}
	for _, n := range nodes {
		if n.ID == selected || selected == "" && b.status(n.ID) == "current" {
			return v.initial(nodes, selected).focus(point{n.X, n.Y})
		}
	}
	return v.overview(nodes)
}

func (b *surface) resize(bounds core.Bounds) {
	sz := point{float64(bounds.Size.Width), float64(bounds.Size.Height)}
	if sz.x <= 0 || sz.y <= 0 {
		return
	}
	v := b.State.view
	first := v.size.x == 0
	shrinking := sz.x < v.size.x || sz.y < v.size.y
	v.size = sz
	if first {
		v = b.initial(v)
	} else if shrinking {
		if n, ok := b.index.Get()[b.Selected()]; ok {
			v = v.reveal(point{n.X, n.Y})
		}
	}
	b.place(b.focus(v))
}

func (v View) Render(cx *core.Scope) core.Node {
	if v.State == nil {
		v.State = &State{}
	}
	if v.State.view.scale == 0 {
		v.State.view.scale = 1
	}
	if v.Selected == nil {
		v.Selected = func() string { return "" }
	}
	if v.OnSelect == nil {
		v.OnSelect = func(string) {}
	}
	b := &surface{View: v, cx: cx, colors: ui.ColorsOf(cx), camera: core.NewSignal(cx, v.State.view),
		drag: core.NewSignal(cx, gesture{}), hover: core.NewSignal(cx, hit{}), pending: core.NewSignal(cx, hit{}),
		link: core.NewSignal(cx, workflow.Edge{}), ghost: core.NewSignal[*point](cx, nil)}
	b.index = core.NewMemoFunc(cx, func() map[string]workflow.Node {
		d := b.doc()
		nodes := make(map[string]workflow.Node, len(d.Nodes))
		for _, n := range d.Nodes {
			nodes[n.ID] = n
		}
		return nodes
	}, nil)
	cx.Effect(func() {
		if b.Selected() != "" {
			b.link.Set(workflow.Edge{})
		}
	})
	v.State.active = b
	cx.Cleanup(func() {
		if v.State.active == b {
			v.State.active = nil
		}
	})
	plane := core.Box("flex-1 overflow-hidden bg-[#fafbfd] dark:bg-[#171a20]",
		core.Canvas{Class: "absolute inset-0", Draw: b.grid},
		core.Canvas{Class: "absolute inset-0", Draw: b.draw},
		core.Each(func() []workflow.Node { return b.doc().Nodes }, func(n workflow.Node) string { return n.ID },
			func(cx *core.Scope, n func() workflow.Node, _ func() int) core.Node { return b.card(cx, n) }),
		b.empty(), b.toolbar())
	plane.TestID = "canvas"
	plane.Label = "工作流画布"
	plane.Role = core.RoleGroup
	plane.NoFocus = true
	plane.OnLayout = b.resize
	plane.OnPress = func(e core.PressEvent) { b.press(pt(e.Position)) }
	plane.OnMouseMove = func(e core.MouseEvent) {
		if e.PressedButton == core.MouseButtonNone {
			b.hover.Set(b.find(pt(e.Position)))
		}
	}
	plane.OnMouseLeave = func(core.MouseEvent) { b.hover.Set(hit{}) }
	plane.OnPan = b.pan
	plane.OnPinch = b.zoom
	plane.OnWheel = b.wheel
	plane.StyleFunc = b.cursor
	if v.ReadOnly {
		plane.Label = "只读任务画布"
		return plane
	}
	plane.CanDrop = func(value any) bool { _, ok := value.(Preset); return ok && b.OnDrop != nil }
	plane.OnDragOver = func(e core.DragEvent) { p := pt(e.Position); b.ghost.Set(&p) }
	plane.OnDragEnter = plane.OnDragOver
	plane.OnDragLeave = func(core.DragEvent) { b.ghost.Set(nil) }
	plane.OnDrop = func(e core.DragEvent) {
		b.ghost.Set(nil)
		if key, ok := e.Value.(Preset); ok && b.OnDrop != nil {
			at := b.camera.Get().world(pt(e.Position)).sub(half)
			b.OnDrop(string(key), at.x, at.y)
		}
	}
	return plane
}
