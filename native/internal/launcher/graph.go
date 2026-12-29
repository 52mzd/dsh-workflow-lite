//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	previewLimit         = 14
	cardHeight   float32 = 56
	stepPitch    float32 = 82
)

type vertex struct {
	Step
	x, y float32
}

type point struct{ x, y float32 }

type graphMetrics struct{ pitch, height float32 }

var standardCards = graphMetrics{pitch: stepPitch, height: cardHeight}
var ringCards = graphMetrics{pitch: 70, height: 48}

func (m graphMetrics) canvasHeight(count int, viewport float32) float32 {
	return max(viewport, float32(min(count, previewLimit))*m.pitch+8)
}

func previewSteps(p Project) []Step {
	start := max(0, len(p.Steps)-previewLimit)
	if start > 0 {
		focus := focusStep(p).ID
		for i, s := range p.Steps {
			if s.ID == focus {
				start = min(start, max(0, i-previewLimit/2))
				break
			}
		}
	}
	return p.Steps[start:min(len(p.Steps), start+previewLimit)]
}

// Preserve the source order and the same input/output sides at every zoom.
// Three full cards fit at reading size. Longer guides scroll to the current
// visit and remain scrollable, including steps before the visible window.
func (m graphMetrics) layout(p Project, w, h float32) ([]vertex, float32, float32) {
	steps := previewSteps(p)
	nodes := make([]vertex, len(steps))
	top := (h - float32(len(steps)-1)*m.pitch - m.height) / 2
	for i, s := range steps {
		nodes[i] = vertex{Step: s, x: 49, y: top + float32(i)*m.pitch}
	}
	return nodes, w - 98, m.height
}

// Every wire leaves the square output and lands at the round input. Use
// separate outside lanes for a return, including a repeat of the same step.
func route(a, b vertex, w, h float32, back bool) []point {
	start := point{a.x + w, a.y + h/2}
	end := point{b.x, b.y + h/2}
	lane, across := float32(22), b.y-13
	if back {
		lane, across = 35, b.y+h+6
	}
	right, left := start.x+lane, end.x-lane
	return []point{start, {right, start.y}, {right, across}, {left, across}, {left, end.y}, end}
}

func arrowLine(d *core.Drawing, path []point) {
	d.BeginPath().MoveTo(path[0].x, path[0].y)
	for i := 1; i < len(path)-1; i++ {
		a, b := path[i], path[i+1]
		d.ArcTo(a.x, a.y, b.x, b.y, 7)
	}
	end := path[len(path)-1]
	d.LineTo(end.x-6, end.y).Stroke().SetLineDash()
}

func arrow(d *core.Drawing, path []point, c core.Color, taken bool) {
	d.SetStrokeColor(c).SetLineWidth(1.55)
	if !taken {
		d.SetLineDash(4, 4)
	}
	arrowLine(d, path)
	end := path[len(path)-1]
	x := end.x - 6
	d.SetFillColor(c).BeginPath().MoveTo(x, end.y).LineTo(x-5, end.y-3.4).LineTo(x-5, end.y+3.4).Fill()
}

func Graph(project Project, width, height core.Points) core.Node {
	return hud{}.graph(project, width, height)
}

// Host controls can change before the next step observation. Only overlay
// the current in-flight step, leaving recorded outcomes and history intact.
func displayStep(p Project, step Step) Step {
	if step.ID == "" || step.ID != p.Current || (step.Status != "" && step.Status != "running") {
		return step
	}
	switch {
	case p.Paused:
		step.Status = "paused"
	case p.Status == "waiting":
		step.Status = "waiting"
	case liveStep(p, step):
		step.Status = "running"
	}
	return step
}

func (view hud) graph(project Project, width, height core.Points) core.Node {
	metrics := standardCards
	if view.skin == SkinDesktop {
		metrics = ringCards
		// Short flows can use the spare vertical space between cards.
		// Long ones retain the exact row pitch used for scroll snapping.
		if n := len(project.Steps); n > 0 {
			metrics.pitch = max(metrics.pitch, min(96, (float32(height)-8)/float32(n)))
		}
	}
	h := metrics.canvasHeight(len(project.Steps), float32(height))
	nodes, bw, bh := metrics.layout(project, float32(width), h)
	index := make(map[string]int, len(nodes))
	for i, n := range nodes {
		index[n.ID] = i
	}
	var offset float32
	if focus, ok := index[focusStep(project).ID]; ok {
		offset = min(h-float32(height), max(0, nodes[focus].y+(bh-float32(height))/2))
		if view.skin == SkinDesktop {
			// Start at a row boundary so the status labels of both edge
			// cards remain readable when an even number of rows fits.
			offset = float32(int((offset+.5)/metrics.pitch)) * metrics.pitch
		}
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		dark := cx.Dark() || view.skin == SkinDesktop && !view.contrast
		p := lightGraph
		if dark {
			p = darkGraph
		}
		if view.skin == SkinDesktop && !view.contrast {
			p.panel, p.text, p.subtle = view.sheet.Faded(.75), view.ink, view.muted
			p.accent, p.wire, p.success = view.tint, view.tint, view.live
		}
		frame := core.Style{Width: core.Pt(width), Height: core.Pt(core.Points(h))}
		// The monitor panel provides the only backdrop, including on hosts
		// that fall back to a solid surface. Keep the scrolling layers clear.
		graph := core.Canvas{TestID: "launcher-graph-canvas", Style: frame, Draw: func(d *core.Drawing, _ core.Size) {
			for _, e := range project.Edges {
				a, from := index[e.From]
				b, to := index[e.To]
				if !from || !to {
					continue
				}
				color := p.wire
				if !e.Taken {
					color = color.Faded(.8)
				} else if view.skin == SkinDesktop && b <= a {
					color = p.warn
				}
				arrow(d, route(nodes[a], nodes[b], bw, bh, b <= a), color, e.Taken)
			}
			for _, n := range nodes {
				n.Step = displayStep(project, n.Step)
				p.card(d, n, bw, bh, n.ID == project.Current, dark)
			}
		}}
		// Keep the arrival glow behind the cards so it cannot cross a status badge.
		layers := make([]core.Node, 0, 2)
		if current, ok := index[project.Current]; ok && liveStep(project, nodes[current].Step) {
			target := nodes[current]
			path := arrivalPath(project, nodes, index, bw, bh)
			layers = append(layers, arrivalOverlay("launcher-graph-arrival", frame, func(core.Size) arrival {
				return arrival{path, target.x, target.y, bw, bh, 7, p.accent}
			}))
		}
		layers = append(layers, graph)
		if view.skin == SkinDesktop && project.Ref != "" && project.Generation != "" && project.Status != "offline" {
			for _, n := range nodes {
				card := view.button("step-"+n.ID, "查看"+n.ID+" "+stepTitle(n.Step)+"对话", func() { view.Act("step", n.ID) })
				card.Style.Position, card.Style.CornerRadius = core.Absolute, 8
				card.Style.Left, card.Style.Top = core.Pt(core.Points(n.x)), core.Pt(core.Points(n.y))
				card.Style.Width, card.Style.Height = core.Pt(core.Points(bw)), core.Pt(core.Points(bh))
				layers = append(layers, card)
			}
		}
		return core.Scroll{TestID: "launcher-graph-scroll", ContentOffset: core.Point{Y: core.Points(offset)},
			Style:    core.Style{Width: core.Pt(width), Height: core.Pt(height)},
			Children: []core.Node{core.View{Style: frame, Children: layers}},
		}
	})
}

// Prefer a word boundary on a two-line card, but keep unspaced languages
// readable as well. Bound measurement work even for long custom headings.
func graphLabel(label string, twoLines bool, fits func(string) bool) (string, string) {
	chars := []rune(label)
	if len(chars) <= 32 && fits(label) {
		return label, ""
	}
	if twoLines {
		for i := min(len(chars)-1, 32); i > 0; i-- {
			if !fits(string(chars[:i])) {
				continue
			}
			for j := i; j > i/2; j-- {
				if chars[j] == ' ' {
					i = j
					break
				}
			}
			first := strings.TrimSpace(string(chars[:i]))
			last, _ := graphLabel(strings.TrimSpace(string(chars[i:])), false, fits)
			return first, last
		}
	}
	for i := min(len(chars), 32); i > 0; i-- {
		truncated := strings.TrimSpace(string(chars[:i])) + "…"
		if fits(truncated) {
			return truncated, ""
		}
	}
	return "…", ""
}
