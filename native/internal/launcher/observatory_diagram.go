//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Diagram is a read-only drawing supplied by the bundled Workflow Lite host.
// Paths, labels, oriented samples and boxes share one unscaled viewBox
// when present. Larger graphs only carry wire metadata and rounds.
// The drawing has no authority over navigation or which edges were taken.
type Diagram struct {
	Width, Height float32
	Boxes         []DiagramBox
	Wires         []DiagramWire
	Rounds        map[string]int
}

type DiagramBox struct {
	ID         string
	X, Y, W, H float32
}

type DiagramWire struct {
	From, To, Path, When   string
	Length, LabelX, LabelY float64
	OrderOnly              bool
	Samples                [][3]float64 // x, y, continuous angle (radians)
}

// Conditions and handoff flags belong to the observed edges in source order.
// Reject the entire mapping if any endpoint disagrees with the project.
func (g *Diagram) matchesEdges(edges []Edge) bool {
	if g == nil || len(g.Wires) != len(edges) {
		return false
	}
	for i, edge := range edges {
		if g.Wires[i].From != edge.From || g.Wires[i].To != edge.To {
			return false
		}
	}
	return true
}

type flowMap struct {
	width, height core.Points
	sx, sy        float32
	cards         []flowCard
	links         []flowLink
}

type flowCard struct {
	Step
	x, y, w, h core.Points
}

type flowLink struct {
	DiagramWire
	path   *core.Path
	target DiagramBox
	taken  bool
}

// Fit the horizontal gutters to the folio. The vertical rhythm is independent
// of desktop width so that a 21:9 screen doesn't stretch a short graph.
func layoutFlow(p Project, width, screenHeight core.Points) flowMap {
	scale := float32(max(.36, min(.54, (screenHeight-276)/1265)))
	if p.Diagram != nil {
		if m, ok := p.Diagram.layout(p, width, scale); ok {
			return m
		}
	}
	return legacyFlow(p, width, scale)
}

func (g *Diagram) layout(p Project, width core.Points, scale float32) (flowMap, bool) {
	if g.Width <= 0 || g.Height <= 0 || len(g.Boxes) != len(p.Steps) || !g.matchesEdges(p.Edges) {
		return flowMap{}, false
	}
	m := flowMap{width: width, height: core.Points(g.Height * scale), sx: float32(width) / g.Width, sy: scale}
	boxes := make(map[string]DiagramBox, len(g.Boxes))
	for _, b := range g.Boxes {
		if b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > g.Width || b.Y+b.H > g.Height {
			return flowMap{}, false
		}
		boxes[b.ID] = b
	}
	for _, s := range p.Steps {
		b, ok := boxes[s.ID]
		if !ok {
			return flowMap{}, false
		}
		m.cards = append(m.cards, flowCard{s, core.Points(b.X * m.sx), core.Points(b.Y * m.sy), core.Points(b.W * m.sx), core.Points(b.H * m.sy)})
	}
	for i, e := range g.Wires {
		target, ok := boxes[e.To]
		a := p.Edges[i]
		if !ok || boxes[e.From].W == 0 || e.Length <= 0 || e.Path == "" {
			return flowMap{}, false
		}
		path, err := core.ParsePath(e.Path)
		if err != nil {
			return flowMap{}, false
		}
		m.links = append(m.links, flowLink{e, path, target, a.Taken})
	}
	return m, true
}

// The scrollable folio covers every step, even without route geometry.
// Older hosts have no wire metadata. Never infer a condition or a link.
func legacyFlow(p Project, width core.Points, scale float32) flowMap {
	steps := p.Steps
	g := Diagram{Width: 438, Height: float32(max(0, len(steps)-1)*165 + 110)}
	boxes := make(map[string]DiagramBox, len(steps))
	for i, s := range steps {
		box := DiagramBox{s.ID, 50, float32(12 + i*165), 310, 86}
		boxes[s.ID] = box
		g.Boxes = append(g.Boxes, box)
	}
	visible := Project{Steps: steps}
	hasMetadata := p.Diagram.matchesEdges(p.Edges)
	for i, edge := range p.Edges {
		a, b := boxes[edge.From], boxes[edge.To]
		if a.W == 0 || b.W == 0 {
			continue
		}
		start, end := a.Y+a.H/2, b.Y+b.H/2
		lane, left, right := end-90, float32(16), float32(392)
		if start >= end {
			lane, left, right = end+68, 8, 417
			g.Height = max(g.Height, lane+15)
		}
		points := []point{{a.X + a.W, start}, {right, start}, {right, lane}, {left, lane}, {left, end}, {b.X - 8, end}}
		path := DiagramWire{From: edge.From, To: edge.To, Path: fmt.Sprintf("M%g %g", points[0].x, start)}
		if hasMetadata {
			wire := p.Diagram.Wires[i]
			path.OrderOnly = wire.OrderOnly
			if wire.When == "pass" || wire.When == "fail" {
				path.When, path.LabelX, path.LabelY = wire.When, 154, float64(lane)
				if wire.When == "fail" {
					path.LabelX = 264
				}
			}
		}
		for i, q := range points[1:] {
			last := points[i]
			path.Path += fmt.Sprintf(" L%g %g", q.x, q.y)
			path.Length += math.Hypot(float64(q.x-last.x), float64(q.y-last.y))
		}
		visible.Edges = append(visible.Edges, edge)
		g.Wires = append(g.Wires, path)
	}
	m, _ := g.layout(visible, width, scale)
	return m
}
