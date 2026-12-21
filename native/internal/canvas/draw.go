package canvas

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

func (b *surface) grid(d *core.Drawing, sz core.Size) {
	v := b.camera.Get()
	dotStep := 22 * v.scale
	for dotStep < 14 {
		dotStep *= 2
	}
	o := v.screen(point{})
	d.SetFillColor(b.colors.Muted().Faded(.21)).BeginPath()
	for x := math.Mod(o.x, dotStep); x < float64(sz.Width); x += dotStep {
		for y := math.Mod(o.y, dotStep); y < float64(sz.Height); y += dotStep {
			d.MoveTo(float32(x)+.85, float32(y)).Ellipse(float32(x), float32(y), .85, .85)
		}
	}
	d.Fill()
}

func (v viewport) trace(d *core.Drawing, c curve, color core.Color, width float32) {
	x, y := v.screen(c.a).xy()
	x1, y1 := v.screen(c.b).xy()
	x2, y2 := v.screen(c.c).xy()
	x3, y3 := v.screen(c.d).xy()
	d.SetStrokeColor(color).SetLineWidth(width).BeginPath().MoveTo(x, y).CubicTo(x1, y1, x2, y2, x3, y3).Stroke()
}

func (b *surface) draw(d *core.Drawing, _ core.Size) {
	v := b.camera.Get()
	nodes := b.index.Get()
	doc := b.doc()
	d.SetLineCap(core.CapRound)
	sel := b.Selected()
	hover, chosen := b.hover.Get(), b.link.Get()
	for _, e := range doc.Edges {
		a, z := nodes[e.From], nodes[e.To]
		if a.ID == "" || z.ID == "" {
			continue
		}
		if b.ReadOnly {
			b.followEdge(d, v, a, z, a.ID == sel || z.ID == sel)
			continue
		}
		color, width := b.colors.Accent().Faded(.60), float32(1.65)
		if e == chosen || e == hover.edge {
			color, width = b.colors.Accent(), 3
		} else if a.ID == sel || z.ID == sel {
			color, width = b.colors.Accent(), 2
		}
		path := wire(b.port(a, 1), b.port(z, -1))
		v.trace(d, path, color, width)
		q := v.screen(path.d)
		k := float32(max(.6, min(v.scale, 1.5)))
		x, y := q.xy()
		x -= float32(7 * v.scale)
		d.SetFillColor(color).BeginPath().MoveTo(x, y).LineTo(x-7*k, y-4*k).LineTo(x-7*k, y+4*k).ClosePath().Fill()
	}
	if b.ReadOnly {
		return
	}
	g := b.drag.Get()
	if n := nodes[g.id]; n.ID != "" && g.port != 0 {
		a, z := b.port(n, g.port), v.world(g.start).add(g.delta)
		if e := b.connection(g.hit, hover); e.From != "" {
			z = b.port(nodes[hover.id], -g.port)
		}
		if g.port < 0 {
			a, z = z, a
		}
		d.SetLineDash(5, 4)
		v.trace(d, wire(a, z), b.colors.Accent(), 2)
		d.SetLineDash()
	}
	if p := b.ghost.Get(); p != nil {
		x, y := p.sub(half.mul(v.scale)).xy()
		d.SetLineDash(5, 4).SetStrokeColor(b.colors.Accent()).SetLineWidth(2).BeginPath().RoundRect(x, y, NodeWidth*float32(v.scale), NodeHeight*float32(v.scale), 12).Stroke()
	}
}
