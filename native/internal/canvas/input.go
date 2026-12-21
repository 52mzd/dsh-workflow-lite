package canvas

import (
	"math"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
)

type hit struct {
	id   string
	port int // -1 input, +1 output, 0 body
	edge workflow.Edge
}
type gesture struct {
	hit
	start, delta point
	v            viewport
}

func (b *surface) origin(n workflow.Node) point {
	p := point{n.X, n.Y}
	if g := b.drag.Get(); g.id == n.ID && g.port == 0 {
		p = p.add(g.delta)
	}
	return p
}
func (b *surface) port(n workflow.Node, side int) point {
	return b.origin(n).add(point{float64(1+side) * NodeWidth / 2, NodeHeight / 2})
}
func (b *surface) find(at point) hit {
	v := b.camera.Get()
	p := v.world(at)
	d := b.doc()
	for i := len(d.Nodes) - 1; i >= 0; i-- {
		n := d.Nodes[i]
		q := p.sub(b.origin(n))
		if !b.ReadOnly && n.Kind != workflow.Note {
			r := max(10, 13/v.scale)
			if n.Kind != workflow.Input && p.distance(b.port(n, -1)) <= r {
				return hit{id: n.ID, port: -1}
			}
			if p.distance(b.port(n, 1)) <= r {
				return hit{id: n.ID, port: 1}
			}
		}
		if q.x >= 0 && q.x <= NodeWidth && q.y >= 0 && q.y <= NodeHeight {
			return hit{id: n.ID}
		}
	}
	if b.ReadOnly {
		return hit{}
	}
	nodes := b.index.Get()
	for _, e := range d.Edges {
		a, z := nodes[e.From], nodes[e.To]
		if a.ID != "" && z.ID != "" && wire(b.port(a, 1), b.port(z, -1)).hits(p, 7/v.scale) {
			return hit{edge: e}
		}
	}
	return hit{}
}

func (b *surface) cursor() core.Style {
	c := core.CursorGrab
	switch h := b.hover.Get(); {
	case b.drag.Get().port != 0 || b.pending.Get().port != 0 || h.port != 0:
		c = core.CursorCrosshair
	case b.drag.Get().v.scale != 0:
		c = core.CursorGrabbing
	case h.edge.From != "" || b.ReadOnly && h.id != "":
		c = core.CursorPointer
	case h.id != "":
		c = core.CursorMove
	}
	return core.Style{Cursor: c}
}

// A wire can be drawn in either direction, including by two taps.
func (b *surface) connection(a, z hit) workflow.Edge {
	if a.id == "" || z.id == "" || a.id == z.id || a.port == 0 || a.port == z.port {
		return workflow.Edge{}
	}
	from, to := a.id, z.id
	if a.port < 0 {
		from, to = to, from
	}
	d := b.doc()
	src, dst := d.Node(from), d.Node(to)
	if src == nil || dst == nil || src.Kind == workflow.Note || dst.Kind != workflow.Step {
		return workflow.Edge{}
	}
	return workflow.Edge{From: from, To: to}
}
func (b *surface) connect(a, z hit) {
	e := b.connection(a, z)
	b.pending.Set(hit{})
	if e.From != "" && b.OnConnect != nil {
		b.OnConnect(e.From, e.To)
	}
}
func (b *surface) press(p point) {
	h := b.find(p)
	b.link.Set(h.edge)
	if a := b.pending.Get(); a.port != 0 {
		b.connect(a, h)
		return
	}
	if h.port != 0 {
		b.pending.Set(h)
		return
	}
	// A connector and a card cannot both own the Delete action.
	b.OnSelect(h.id)
}
func (b *surface) pan(e core.PanEvent) {
	g := b.drag.Get()
	switch e.Phase {
	case core.GestureBegan:
		start := pt(e.Position).sub(pt(e.Translation))
		g = gesture{start: start, v: b.camera.Get()}
		if !b.ReadOnly {
			g.hit = b.find(start)
		}
		b.link.Set(workflow.Edge{})
		b.pending.Set(hit{})
	case core.GestureCancelled:
		b.drag.Set(gesture{})
		return
	}
	if g.v.scale == 0 {
		return
	}
	g.delta = pt(e.Translation).mul(1 / g.v.scale)
	switch {
	case g.id == "":
		v := g.v
		v.center = v.center.sub(g.delta)
		b.place(v)
	case g.port != 0:
		b.hover.Set(b.find(pt(e.Position)))
	}
	if e.Phase != core.GestureEnded {
		b.drag.Set(g)
		return
	}
	b.drag.Set(gesture{})
	b.hover.Set(hit{})
	if g.port != 0 {
		b.connect(g.hit, b.find(pt(e.Position)))
		return
	}
	if g.id != "" && g.delta != (point{}) && b.OnMove != nil {
		if n := b.doc().Node(g.id); n != nil {
			b.OnMove(n.ID, n.X+g.delta.x, n.Y+g.delta.y)
		}
	}
}
func (b *surface) wheel(e core.WheelEvent) {
	if e.Phase == core.GestureEnded || e.Phase == core.GestureCancelled {
		return
	}
	v := b.camera.Get()
	if (e.Touchpad || e.Delta.Y == 0) && !e.Modifiers.Platform && !e.Modifiers.Control {
		v.center = v.center.sub(pt(e.Delta).mul(1 / v.scale))
	} else {
		v = v.zoomAt(pt(e.Position), math.Exp(float64(e.Delta.Y)/285))
	}
	b.place(v)
}
func (b *surface) zoom(e core.GestureEvent) {
	switch e.Phase {
	case core.GestureBegan:
		b.pinch = 1
	case core.GestureChanged:
		if b.pinch > 0 && e.Value > 0 {
			b.place(b.camera.Get().zoomAt(pt(e.Position), float64(e.Value)/b.pinch))
			b.pinch = float64(e.Value)
		}
	}
}
