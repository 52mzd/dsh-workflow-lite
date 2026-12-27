//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const canvasWeb = "id:launcher-workflow-view"

type canvasFixture struct {
	*nsgotest.App
	state    *core.Signal[*State]
	selected string
}

func startCanvas(t *testing.T, p Project, page string) *canvasFixture {
	t.Helper()
	app := &canvasFixture{}
	app.App = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		app.state = core.NewSignal(cx, &State{Skin: SkinDesktop, Page: page, CanDesktop: true, Projects: []Project{p}})
		return View{
			State: func() State { return *app.state.Get() },
			Act: func(cmd, arg string) {
				if cmd == "step" {
					app.selected = arg
					return
				}
				s := *app.state.GetUntracked()
				s.Page = cmd
				app.state.Set(&s)
			},
			Canvas: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p />", "")} },
		}.Content(cx)
	}, nsgotest.Size(1120, 640), nsgotest.ManualFrames())
	return app
}

func (app *canvasFixture) frame(t *testing.T) canvasFrame {
	t.Helper()
	commands := app.Find(canvasWeb).WebCommands
	if len(commands) == 0 {
		t.Fatal("missing display frame")
	}
	raw := commands[len(commands)-1].Value
	var f canvasFrame
	if strings.Contains(raw, "private") || strings.Contains(raw, "prompt") || strings.Contains(raw, "messages") || strings.Contains(raw, "samples") || json.Unmarshal([]byte(raw), &f) != nil {
		t.Fatal("canvas received non-display data")
	}
	return f
}

func TestUnsampledFlowKeepsEveryCardAndVerifiedLink(t *testing.T) {
	p := routedReviewProject()
	p.Diagram = &Diagram{
		Rounds: map[string]int{"2.2": 2},
		Wires: []DiagramWire{
			{From: "2.1", To: "2.2"},
			{From: "2.2", To: "2.3", When: "fail"},
			{From: "2.3", To: "2.2", When: "pass"},
			{From: "2.2", To: "9.62", When: "pass", OrderOnly: true},
		},
	}
	p.Edges = append(p.Edges, Edge{"2.2", "9.62", false})
	for i := 1; i <= 62; i++ {
		p.Steps = append(p.Steps, Step{ID: fmt.Sprint("9.", i), Title: "检查"})
	}
	m := layoutFlow(p, 218, 640)
	if len(m.cards) != 65 || len(m.links) != 4 {
		t.Fatalf("unsampled flow has %d cards, %d links", len(m.cards), len(m.links))
	}
	if m.links[1].When != "fail" || m.links[2].When != "pass" || m.links[2].LabelY <= 0 ||
		m.links[3].To != "9.62" || !m.links[3].OrderOnly || m.links[3].taken {
		t.Fatal("missing or invented edge metadata")
	}
	app := startCanvas(t, p, "list")
	app.Advance(9 * time.Second)
	const scroll = "id:launcher-flow-scroll"
	inView := func(step string) bool {
		row := app.FindMounted("id:launcher-flow-step-" + step).WindowFrame()
		view := app.Find(scroll).WindowFrame()
		return row.Origin.Y >= view.Origin.Y && row.Origin.Y+row.Size.Height <= view.Origin.Y+view.Size.Height
	}
	if !inView("2.1") || inView("9.62") {
		t.Fatal("first step missing")
	}
	app.ScrollTo(scroll, core.Point{Y: m.height - app.Find(scroll).WindowFrame().Size.Height})
	if !inView("9.62") || inView("2.1") {
		t.Fatalf("last step outside viewport: row=%v scroll=%v", app.FindMounted("id:launcher-flow-step-9.62").WindowFrame(), app.Find(scroll).WindowFrame())
	}
	app.Press("id:launcher-graph")
	app.Advance(time.Second)
	app.PostMessage(canvasWeb, `{"type":"ready"}`)
	frame := app.frame(t)
	if len(frame.Nodes) != 65 || frame.Nodes[0].ID != "2.1" || frame.Nodes[64].ID != "9.62" || frame.Nodes[1].Round != 2 ||
		len(frame.Edges) != 4 || frame.Edges[1].When != "fail" || frame.Edges[2].When != "pass" ||
		frame.Edges[3] != (canvasLink{From: 1, To: 64, When: "pass", OrderOnly: true}) {
		t.Fatal("read-only canvas lost the verified graph")
	}
	app.PostMessage(canvasWeb, `{"type":"pick","index":65,"rev":1}`)
	if app.selected != "" {
		t.Fatal("accepted an unknown card")
	}
	app.PostMessage(canvasWeb, `{"type":"pick","index":64,"rev":1}`)
	if app.selected != "9.62" {
		t.Fatal("last step was not selectable")
	}
}

func TestFlowKeepsObservedEdgesWithoutTrustedMetadata(t *testing.T) {
	p := routedReviewProject()
	p.Diagram.Wires[2].To = "private"
	for _, diagram := range []*Diagram{nil, p.Diagram} {
		p.Diagram = diagram
		m := layoutFlow(p, 218, 640)
		if len(m.links) != len(p.Edges) || len(canvasSnapshot(p).Nodes) != 0 {
			t.Fatal("a legacy or conflicting diagram replaced the observed graph")
		}
		for i, link := range m.links {
			if (Edge{link.From, link.To, link.taken}) != p.Edges[i] || link.When != "" || link.OrderOnly {
				t.Fatal("unverified metadata changed a link")
			}
		}
	}
}

func TestExpandedFlowPublishesPauseWithoutStepChanges(t *testing.T) {
	p := routedReviewProject()
	p.Paused, p.Current = true, "2.3" // Already completed, so pausing cannot change its status.
	app := startCanvas(t, p, "graph")
	app.PostMessage(canvasWeb, `{"type":"ready"}`)
	id := app.Find(canvasWeb).ID
	for i, paused := range []bool{true, false, true} {
		if i != 0 {
			p.Paused = paused
			s := *app.state.Get()
			s.Projects = []Project{p}
			app.state.Set(&s)
			app.Advance(30 * time.Millisecond)
		}
		frame := app.frame(t)
		if id != app.Find(canvasWeb).ID || frame.Rev != i+1 || frame.Paused != paused {
			t.Fatalf("expected pause=%t at revision %d on the same canvas, got %t at %d", paused, i+1, frame.Paused, frame.Rev)
		}
	}
}

func TestExpandedFlowPublishesOnlyConfirmedArrival(t *testing.T) {
	p := routedReviewProject()
	app := startCanvas(t, p, "graph")
	app.PostMessage(canvasWeb, `{"type":"ready"}`)
	check := func(rev, incoming int) {
		t.Helper()
		f := app.frame(t)
		if len(f.Edges) != 3 || !f.Edges[0].Taken || !f.Edges[2].Taken {
			t.Fatal("arrival replaced historical edges")
		}
		if f.Incoming != incoming || f.Rev != rev {
			t.Fatalf("expected incoming edge %d at revision %d, got %d at %d", incoming, rev, f.Incoming, f.Rev)
		}
	}
	check(1, 2)
	// Only the trail changes. All taken links and step statuses stay the same.
	p.Recent = p.Recent[:2]
	p.RecentAt = p.RecentAt[:2]
	s := *app.state.Get()
	s.Projects = []Project{p}
	app.state.Set(&s)
	app.Advance(30 * time.Millisecond)
	check(2, 0)
}

func TestExpandedFlowRejectsUnconfirmedArrival(t *testing.T) {
	for name, change := range map[string]func(*Project){
		"first":      func(p *Project) { p.Recent, p.RecentAt = p.Recent[3:], p.RecentAt[3:] },
		"ambiguous":  func(p *Project) { p.RecentAt[1] = p.RecentAt[3] },
		"stale":      func(p *Project) { p.Recent, p.RecentAt = p.Recent[:3], p.RecentAt[:3] },
		"untaken":    func(p *Project) { p.Edges[2].Taken = false },
		"order only": func(p *Project) { p.Diagram.Wires[2].OrderOnly = true },
		"paused":     func(p *Project) { p.Paused = true },
		"parallel": func(p *Project) {
			p.Edges = append(p.Edges, p.Edges[2])
			p.Diagram.Wires = append(p.Diagram.Wires, DiagramWire{From: "2.3", To: "2.2", When: "fail"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := routedReviewProject()
			change(&p)
			if f := canvasSnapshot(p); f.Incoming != -1 || len(f.Edges) != len(p.Edges) {
				t.Fatalf("expected no confirmed incoming edge, got %+v", f)
			}
		})
	}
}

func TestExpandedFlowKeepsVisitAuthorityNative(t *testing.T) {
	p := routedReviewProject()
	p.Root, p.Ref, p.Generation, p.Task = "/private/path", "private-ref", "private-binding", "private-title"
	p.Temporary = true
	app := startCanvas(t, p, "list")
	if app.Exists(canvasWeb) {
		t.Fatal("canvas mounted before expansion")
	}
	app.Press("id:launcher-graph")
	app.Advance(time.Second)
	if app.Exists("id:launcher-flow-links") || app.Exists("id:launcher-open") || !app.Exists(canvasWeb) {
		t.Fatal("not an isolated read-only canvas")
	}
	stamp := app.Find(canvasWeb).ID
	app.PostMessage(canvasWeb, `{"type":"ready"}`)
	first := app.frame(t)
	if first.Rev != 1 || first.Current != 1 || first.Nodes[1].Round != 2 || first.Edges[2].When != "pass" || !first.Edges[2].Taken {
		t.Fatalf("missing review: %+v", first)
	}
	s := *app.state.Get()
	p.Current = "2.3"
	s.Projects = []Project{p}
	app.state.Set(&s)
	app.Advance(time.Second)
	if next := app.frame(t); stamp != app.Find(canvasWeb).ID || next.Current != 2 || next.Rev != 2 {
		t.Fatal("live update lost viewport or left stale progress")
	}
	for _, input := range []string{`{"type":"pick","index":0,"rev":1}`, `{"type":"pick","rev":2}`, `{"type":"pick","index":98,"rev":2}`, `{"type":"open","rev":2,"index":1}`} {
		app.PostMessage(canvasWeb, input)
	}
	if app.selected != "" {
		t.Fatal("invalid pick escaped the canvas")
	}
	app.PostMessage(canvasWeb, `{"type":"pick","index":1,"rev":2}`)
	if app.selected != "2.2" {
		t.Fatal("step was not opened")
	}
	revoked := s
	revoked.RegisteredOnly = true
	app.state.Set(&revoked)
	app.Advance(time.Second)
	if app.Exists(canvasWeb) {
		t.Fatal("canvas survived a revoked project")
	}
}

func TestExpandedFlowHasNativeFallback(t *testing.T) {
	p := routedReviewProject()
	app := startCanvas(t, p, "graph")
	app.Advance(9 * time.Second)
	if app.Exists(canvasWeb) || !app.Exists("id:launcher-graph-canvas") {
		t.Fatal("a missing renderer must not leave a blank window")
	}
}
