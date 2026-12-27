//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// This port can publish a display snapshot and take an index back. Keep
// filesystem keys, evidence, documents and execution controls in Go.
type canvasFrame struct {
	Rev      int          `json:"rev"`
	Current  int          `json:"current"`
	Incoming int          `json:"incoming"` // Edge index for this visit, or -1 without a unique arrival.
	Paused   bool         `json:"paused"`
	Nodes    []canvasStep `json:"nodes"`
	Edges    []canvasLink `json:"edges"`
}
type canvasStep struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Round  int    `json:"round"`
}
type canvasLink struct {
	From      int    `json:"from"`
	To        int    `json:"to"`
	Taken     bool   `json:"taken"`
	When      string `json:"when,omitempty"`
	OrderOnly bool   `json:"orderOnly,omitempty"`
}

func canvasSnapshot(p Project) canvasFrame {
	if !p.Diagram.matchesEdges(p.Edges) {
		return canvasFrame{}
	}
	frame := canvasFrame{Current: -1, Incoming: -1, Paused: p.Paused, Edges: []canvasLink{}}
	visit := selectedFlow(p, Dialogue{})
	index := make(map[string]int, len(p.Steps))
	for i, s := range p.Steps {
		index[s.ID] = i
		if s.ID == visit.to {
			frame.Current = i
		}
		status := displayStep(p, s).Status
		if completedStep(s) {
			status = "done"
		}
		switch status {
		case "done", "failed", "skipped", "running", "waiting":
		case "paused":
			status = "waiting"
		default:
			status = "pending"
		}
		frame.Nodes = append(frame.Nodes, canvasStep{s.ID, stepTitle(s), status, p.Diagram.Rounds[s.ID]})
	}
	following := !p.Paused && visit.from != "" && visit.to == p.Current &&
		frame.Current >= 0 && frame.Nodes[frame.Current].Status == "running"
	arrivals := 0
	for i, e := range p.Edges {
		a, ok := index[e.From]
		b, exists := index[e.To]
		if !exists || !ok {
			return canvasFrame{}
		}
		w := p.Diagram.Wires[i]
		link := canvasLink{From: a, To: b, Taken: e.Taken, OrderOnly: w.OrderOnly}
		if w.When == "pass" || w.When == "fail" {
			link.When = w.When
		}
		if following && e.From == visit.from && e.To == visit.to && e.Taken && !w.OrderOnly {
			frame.Incoming = i
			arrivals++
		}
		frame.Edges = append(frame.Edges, link)
	}
	// An ordered pair of visits cannot distinguish parallel taken branches.
	if arrivals > 1 {
		frame.Incoming = -1
	}
	return frame
}

func (f canvasFrame) matches(g canvasFrame) bool {
	return f.Current == g.Current && f.Incoming == g.Incoming && f.Paused == g.Paused &&
		slices.Equal(f.Nodes, g.Nodes) && slices.Equal(f.Edges, g.Edges)
}

type canvasSource struct {
	root, ref, generation string
	temporary             bool
}

func sourceForCanvas(s State) canvasSource {
	p := s.Current()
	if s.Page != "graph" || s.Skin != SkinDesktop || !s.CanDesktop || p.Root == "" || p.Ref == "" || p.Generation == "" ||
		p.Status == "offline" || !canPreview(p) || p.Diagram == nil || p.Temporary && s.RegisteredOnly {
		return canvasSource{}
	}
	return canvasSource{p.Root, p.Ref, p.Generation, p.Temporary}
}

// Mount only on expansion. A live step change updates the same WorkflowView,
// retaining its pan/zoom; changing the binding disposes the entire surface.
func (o observatory) expandedCanvas(cx *core.Scope, size core.Size) core.Node {
	owner := core.NewMemo(cx, func() canvasSource { return sourceForCanvas(o.State()) })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		key := owner.Get()
		failed := core.NewSignal(cx, false)
		return core.Dynamic(func(cx *core.Scope) core.Node {
			if key.root == "" || failed.Get() {
				w, h := min(610, size.Width*.48), min(810, size.Height-170)
				return place(o.sheetPanel("graph", w, h), (size.Width-w)/2, (size.Height-h)/2, w, h)
			}
			w, h := min(1320, size.Width*.92), min(1100, size.Height*.90)
			heading := o.lettering("", 14, ui.Semibold, o.ink)
			heading.MaxLines = 1
			heading.ContentFunc = func() string { return o.State().Current().Task }
			closeButton := o.desktopIcon("list", "关闭流程图", lucide.X, "list")
			header := core.Box("h-[50px] pl-[20px] pr-[8px] flex-row items-center gap-[14px]",
				core.Box("min-w-0", heading), o.lettering("Workflow Lite · 只读", 12, ui.Medium, o.tint),
				core.Box("flex-1"), o.lettering("点选步骤查看对话", 12, ui.Medium, o.muted), closeButton)
			header.Style.Borders, header.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
			form := core.Box("flex-1 min-h-0 overflow-hidden rounded-[14px]", header, o.canvasPage(cx, key, failed))
			form.TestID = "launcher-original-canvas"
			form.Style.Background = core.RGB(0x081522)
			form.Style.Borders, form.Style.BorderColor = core.All(1), o.tint.Faded(.26)
			phase := intro(cx, 220*time.Millisecond)
			panel := place(form, (size.Width-w)/2, (size.Height-h)/2, w, h)
			panel.StyleFunc = func() core.Style {
				t := phase()
				return core.Style{Opacity: core.Alpha(float32(t)), Transform: core.Transform{TranslateY: core.Points((1 - t) * 8)}}
			}
			return panel
		})
	})
}

func (o observatory) canvasPage(cx *core.Scope, key canvasSource, failed *core.Signal[bool]) core.Node {
	var ref core.Ref
	var sent canvasFrame
	ready := core.NewSignal(cx, false)
	fail := func() { failed.Set(true) }
	stop := cx.AfterFunc(8*time.Second, fail)
	cx.Cleanup(func() { stop() })
	cx.Effect(func() {
		if !ready.Get() {
			return
		}
		state := o.State()
		if sourceForCanvas(state) != key {
			return
		}
		next := canvasSnapshot(state.Current())
		if len(next.Nodes) == 0 {
			fail()
			return
		}
		if sent.matches(next) {
			return
		}
		next.Rev = sent.Rev + 1
		raw, err := json.Marshal(next)
		if err != nil {
			fail()
			return
		}
		sent = next
		ref.PostMessage(string(raw))
	})
	return core.Dynamic(func(scope *core.Scope) core.Node {
		v := o.Canvas(scope)
		v.Ref, v.TestID = &ref, "launcher-workflow-view"
		v.Class = "flex-1"
		v.OnError = func(error) { fail() }
		v.OnMessage = func(raw string) {
			var msg struct {
				Type  string
				Rev   int
				Index *int
			}
			if len(raw) > 256 || json.Unmarshal([]byte(raw), &msg) != nil || scope.Context().Err() != nil {
				return
			}
			state := core.Untracked(scope, o.State)
			if sourceForCanvas(state) != key {
				return
			}
			switch msg.Type {
			case "ready":
				stop()
				ready.Set(true)
			case "error":
				fail()
			case "exit":
				o.Act("list", "")
			case "pick":
				if msg.Index == nil || msg.Rev != sent.Rev || *msg.Index < 0 || *msg.Index >= len(sent.Nodes) {
					return
				}
				p := state.Current()
				id := sent.Nodes[*msg.Index].ID
				if inspectable(p, id) && sent.matches(canvasSnapshot(p)) {
					o.Act("step", id)
				}
			}
		}
		return v
	})
}
