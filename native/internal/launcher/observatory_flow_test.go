//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFlowReturnStaysWithProject(t *testing.T) {
	for _, size := range []core.Size{{Width: 1120, Height: 640}, {Width: 1440, Height: 900}, {Width: 3440, Height: 1304}} {
		t.Run(fmt.Sprint(size.Width), func(t *testing.T) {
			p := reviewProject()
			p.Name, p.Generation, p.Host = "SpecRune", "v1", "codex"
			p.RecentAt = []int64{1, 2, 3, 4}
			s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{{Root: "/first", Name: "A"}, p}, Selected: 1}
			app, state := directoryApp(t, size, s)
			near := func(a, b string, maxY core.Points) {
				t.Helper()
				ra, rb := app.Find("id:launcher-"+a).WindowFrame(), app.Find("id:launcher-"+b).WindowFrame()
				gap := rb.Origin.Y - ra.Origin.Y - ra.Size.Height
				if math.Abs(float64(ra.Origin.X-rb.Origin.X)) > 2 || gap < -1 || gap > maxY {
					t.Fatalf("%s and %s must share the left folio, got %v and %v", a, b, ra, rb)
				}
			}
			check := func() {
				t.Helper()
				near("directory", "name", 19)
				if !app.Exists("text:SPECRUNE RING") || !app.Exists("id:launcher-directory >> /  02") {
					t.Fatal("missing fixed brand or return ordinal")
				}
			}
			check()
			if !app.Exists("id:launcher-flow-redraw") || !app.Exists("id:launcher-flow-icon-2.2") || !app.Exists("id:launcher-flow-pick-1") || !app.Exists("id:launcher-flow-pick-3") {
				t.Fatal("diagram is missing tools, step glyphs or repeat visits")
			}
			if !app.Exists("id:launcher-flow-step-2.1 >> 完成") || app.Exists("id:launcher-flow-step-2.2 >> 执行中") {
				t.Fatal("show the state on a single visit and the pickers on a repeat")
			}
			app.Press("id:launcher-flow-pick-1")
			app.Advance(500 * time.Millisecond)
			if state.Get().Page != "dialogue" {
				t.Fatal("round picker did not open a visit")
			}
			check()
			s.Projects = []Project{s.Projects[0], {Root: p.Root, Name: p.Name, Host: p.Host, Status: "chat"}}
			state.Set(&s)
			app.Advance(time.Second)
			check()
			near("name", "status", 18)
			near("hint", "project-tools", 32)
			if app.Exists("id:launcher-flow-redraw") || app.Exists("id:launcher-flow-links") {
				t.Fatal("unbound conversation kept a stale diagram")
			}
			app.Press("id:launcher-directory")
			app.Advance(time.Second)
			if !app.Exists("id:launcher-directory-index") || app.Exists("id:launcher-directory") {
				t.Fatal("return button did not navigate to index")
			}
		})
	}
}

func routedReviewProject() Project {
	p := reviewProject()
	p.Generation = "task-v1"
	p.RecentAt = []int64{1, 2, 3, 4}
	g := &Diagram{Width: 438, Height: 440, Rounds: map[string]int{"2.2": 2}}
	for i, s := range p.Steps {
		g.Boxes = append(g.Boxes, DiagramBox{s.ID, 50, float32(12 + i*165), 310, 86})
	}
	for i, e := range p.Edges {
		a, b := g.Boxes[i], g.Boxes[[]int{1, 2, 1}[i]]
		path := fmt.Sprintf("M 360 %g L 385 %g Q 395 %g 395 %g L 42 %g", a.Y+43, a.Y+43, a.Y+43, a.Y+53, b.Y+43)
		g.Wires = append(g.Wires, DiagramWire{
			From: e.From, To: e.To, Path: path, Length: 655, When: []string{"", "fail", "pass"}[i],
			LabelX: float64(100 + i*70), LabelY: float64(120 + i*77),
			Samples: [][3]float64{{360, float64(a.Y) + 43, 0}, {395, 135, 1.57}, {42, float64(b.Y) + 43, 3.14}},
		})
	}
	p.Diagram = g
	return p
}

func TestFlowDrawingKeepsRealRoutesAndRedrawsInOrder(t *testing.T) {
	p := routedReviewProject()
	m := layoutFlow(p, 295, 1032)
	if len(m.links) != 3 || m.links[2].When != "pass" || m.links[1].When != "fail" || m.links[2].Path != p.Diagram.Wires[2].Path {
		t.Fatalf("host route replaced by a fallback: %v", m.links)
	}
	if m.cards[2].y <= m.cards[1].y || m.cards[2].x != m.cards[0].x || m.links[2].target.ID != "2.2" {
		t.Fatal("wire and card coordinates diverged")
	}
	s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
	app, state := directoryApp(t, core.Size{Width: 1440, Height: 900}, s)
	const first, last = "id:launcher-flow-card-2.1", "id:launcher-flow-card-2.3"
	opacity := func(id string) float32 { return app.Animated(id).Opacity }
	app.Press("id:launcher-flow-redraw")
	app.Advance(138 * time.Millisecond)
	if a, b := opacity(first), opacity(last); a <= b || b > .16 {
		t.Fatalf("no stagger after redraw: first=%.2f last=%.2f", a, b)
	}
	app.Advance(2 * time.Second)
	if a, b := opacity(first), opacity(last); a < .99 || b < .99 {
		t.Fatalf("cards did not settle: %.2f,%.2f", a, b)
	}
	check := func(current, other int) {
		t.Helper()
		if !app.Exists(fmt.Sprint("id:launcher-streak-", current)) || app.Exists(fmt.Sprint("id:launcher-streak-", other)) {
			t.Fatalf("wrong incoming edge, expected %d", current)
		}
	}
	check(2, 0)
	s.Page = "dialogue"
	s.Dialogue = Dialogue{StepID: "2.2", At: 2, Round: 1}
	state.Set(&s)
	app.Advance(320 * time.Millisecond)
	check(0, 2)
	if opacity(last) < .99 {
		t.Fatal("picking a visit replayed all cards")
	}
	app.Hover("id:launcher-flow-pick-1")
	check(0, 2)
	app.HoverOut()
	prev := app.Find("id:launcher-flow-links").ID
	next := s
	next.Projects = []Project{p}
	next.Projects[0].Updated++
	state.Set(&next)
	app.Advance(180 * time.Millisecond)
	if prev != app.Find("id:launcher-flow-links").ID {
		t.Fatal("poll rebuilt visible links")
	}
	next.Projects[0].Paused = true
	paused := next
	state.Set(&paused)
	app.Advance(time.Second)
	if app.Exists("id:launcher-streak-0") {
		t.Fatal("a paused project kept flowing")
	}
}

func TestFlowIgnoresConflictingEvidence(t *testing.T) {
	p := routedReviewProject()
	p.RecentAt[1] = p.RecentAt[3]
	if stepVisits(p, "2.2") != nil || selectedFlow(p, Dialogue{StepID: "2.2", At: 4}).from != "" {
		t.Fatal("ambiguous timestamp selected an arbitrary review")
	}
	p.Diagram.Wires[0].To = "private"
	m := layoutFlow(p, 280, 900)
	if len(m.links) != 3 || m.links[0].To != "2.2" || len(canvasSnapshot(p).Nodes) != 0 {
		t.Fatal("geometry replaced observed edges")
	}
}

func TestFlowFollowingLongerTaskDoesNotFreezeLastCards(t *testing.T) {
	p := reviewProject()
	p.Generation = "g"
	s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
	app, state := directoryApp(t, core.Size{Width: 1440, Height: 900}, s)
	app.Advance(2 * time.Second)
	for i := 0; i < 13; i++ {
		p.Steps = append(p.Steps, Step{ID: fmt.Sprint("4.", i), Title: "检查"})
	}
	p.Current = "4.12"
	p.Edges = nil
	p.Diagram = &Diagram{Width: 438, Height: float32(len(p.Steps) * 165)}
	for i, s := range p.Steps {
		p.Diagram.Boxes = append(p.Diagram.Boxes, DiagramBox{s.ID, 50, float32(12 + i*165), 310, 86})
	}
	latest := s
	latest.Projects = []Project{p}
	state.Set(&latest)
	app.Advance(time.Second)
	if alpha := app.Animated("id:launcher-flow-card-4.12").Opacity; alpha < .99 {
		t.Fatalf("last card still entering after live extension: %f", alpha)
	}
}

func TestFlowNoArrivalWithoutEvidence(t *testing.T) {
	for _, tc := range []struct {
		name string
		d    Dialogue
		tied bool
	}{
		{"first", Dialogue{StepID: "2.1", At: 1}, false},
		{"expired", Dialogue{StepID: "2.2", At: 99}, false},
		{"ambiguous", Dialogue{StepID: "2.2", At: 4}, true},
		{"ambiguous-live", Dialogue{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := routedReviewProject()
			if tc.tied {
				p.RecentAt = []int64{1, 4, 4, 4}
			}
			s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}, Dialogue: tc.d}
			if tc.d.StepID != "" {
				s.Page = "dialogue"
			}
			app, _ := directoryApp(t, core.Size{Width: 1440, Height: 900}, s)
			check := func(hover bool) {
				t.Helper()
				for i := range p.Edges {
					if lit := app.Exists(fmt.Sprint("id:launcher-streak-", i)); lit != (hover && i != 0) {
						t.Errorf("hover=%v, edge %d lit=%v without an arrival", hover, i, lit)
					}
				}
			}
			check(false)
			app.Hover("id:launcher-flow-step-2.3")
			check(true)
			app.HoverOut()
			check(false)
		})
	}
}

func TestFlowPicksShowAndOpenObservedTime(t *testing.T) {
	p := routedReviewProject()
	// Twelve recent visits start at the repair before the second of seven reviews.
	p.Recent, p.RecentAt = nil, nil
	for i := 3; i <= 14; i++ {
		p.Recent = append(p.Recent, p.Steps[1+i%2])
		p.RecentAt = append(p.RecentAt, int64(i)*1000+123)
	}
	for _, pos := range []int{1, 11} {
		t.Run(strconv.Itoa(pos), func(t *testing.T) {
			at := p.RecentAt[pos]
			s := State{Page: "dialogue", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}, Dialogue: Dialogue{StepID: "2.2", At: at}}
			var opened int64
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				return View{State: func() State { return s },
					Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>orbit</p>", "")} },
					Act: func(command, target string) {
						i, err := strconv.Atoi(target)
						if command != "visit" || err != nil || i < 0 || i >= len(p.Recent) || p.Recent[i].ID != "2.2" {
							t.Fatalf("unexpected action %q %q", command, target)
						}
						opened = p.RecentAt[i]
					}}.Content(cx)
			}, nsgotest.Size(1120, 640), nsgotest.ManualFrames())
			app.Advance(time.Second)
			id := fmt.Sprint("id:launcher-flow-pick-", pos)
			label := app.Find(id).Props.Label
			stamp := time.UnixMilli(at).Format("15:04:05")
			if !app.Exists(id+" >> text:"+stamp) || !strings.Contains(label, stamp) || strings.Contains(label, "轮") {
				t.Errorf("wanted observed time %s in picker and accessible label, got %q", stamp, label)
			}
			card, button := app.Find("id:launcher-flow-card-2.2").WindowFrame(), app.Find(id).WindowFrame()
			if button.Origin.X < card.Origin.X || button.Origin.X+button.Size.Width > card.Origin.X+card.Size.Width {
				t.Errorf("selected time extends beyond card: %v / %v", button, card)
			}
			app.Press(id)
			if opened != at {
				t.Fatalf("opened visit at %d, want %d", opened, at)
			}
		})
	}
}

func TestFlowBackfillPreservesArrivalAndScroll(t *testing.T) {
	p := routedReviewProject()
	for i := 3; i < 14; i++ {
		id := fmt.Sprint("4.", i)
		p.Steps = append(p.Steps, Step{ID: id, Title: "检查"})
		p.Diagram.Boxes = append(p.Diagram.Boxes, DiagramBox{id, 50, float32(12 + i*165), 310, 86})
	}
	p.Diagram.Height = float32(len(p.Steps) * 165)
	short := p
	short.Recent, short.RecentAt = p.Recent[1:], p.RecentAt[1:]
	s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{short}}
	app, state := directoryApp(t, core.Size{Width: 1120, Height: 640}, s)
	const scroll = "id:launcher-flow-scroll"
	redrawing := func() bool {
		t.Helper()
		var offsets []float32
		for _, op := range app.Find("id:launcher-flow-links").Ops {
			if op.Kind == core.DrawLineDashOffset {
				offsets = append(offsets, op.W)
			}
		}
		if len(offsets) != 3 || offsets[0] != 0 || offsets[1] != 0 {
			t.Fatalf("unexpected wire offsets %v", offsets)
		}
		return offsets[2] > 0
	}
	app.Advance(2 * time.Second)
	if redrawing() || !app.Exists("id:launcher-flow-pick-2") {
		t.Fatal("latest review did not settle")
	}
	app.ScrollTo(scroll, core.Point{Y: 400})
	s.Projects = []Project{p}
	state.Set(&s)
	app.Advance(80 * time.Millisecond)
	if y := app.Find(scroll).Offset.Y; y != 400 {
		t.Errorf("backfill moved the manual scroll to %g", y)
	}
	if redrawing() {
		t.Error("backfill replayed the same arrival")
	}
	if len(app.QueryMounted("id:launcher-flow-pick-3")) != 1 || len(app.QueryMounted("id:launcher-flow-pick-2")) != 0 {
		t.Fatal("backfill kept stale picker positions")
	}
	next := p
	next.Recent = append(p.Recent, p.Steps[2], p.Steps[1])
	next.RecentAt = append(p.RecentAt, 5, 6)
	state.Set(&State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{next}})
	app.Advance(80 * time.Millisecond)
	if !redrawing() || !app.Exists("id:launcher-flow-pick-5") {
		t.Fatal("new visit on the same route did not replay and scroll into view")
	}
}

func TestFlowPairFitsBesideTitle(t *testing.T) {
	for _, tc := range []struct {
		width, height core.Points
		unit          int64
		layout        string
	}{
		{1120, 640, 1, "05.000"},
		{1440, 900, 1000, "04:05"},
		{3440, 1304, 60000, "15:04"},
	} {
		t.Run(fmt.Sprint(tc.width), func(t *testing.T) {
			p := routedReviewProject()
			for i := range p.RecentAt {
				p.RecentAt[i] *= tc.unit
			}
			s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
			app, _ := directoryApp(t, core.Size{Width: tc.width, Height: tc.height}, s)
			card := app.Find("id:launcher-flow-card-2.2").WindowFrame()
			title := app.Find("id:launcher-flow-title-2.2").WindowFrame()
			if title.Size.Width < 40 {
				t.Errorf("missing space for step title: %v", title)
			}
			start := title.Origin.X + title.Size.Width
			for _, pos := range []int{1, 3} {
				id := fmt.Sprint("id:launcher-flow-pick-", pos)
				pick := app.Find(id)
				frame := pick.WindowFrame()
				if frame.Origin.X < start-1 || frame.Origin.X+frame.Size.Width > card.Origin.X+card.Size.Width {
					t.Errorf("clipped picker: %v between %g and %g", frame, start, card.Origin.X+card.Size.Width)
				}
				start = frame.Origin.X + frame.Size.Width
				stamp := time.UnixMilli(p.RecentAt[pos])
				if app.Find(id+" >> text:"+stamp.Format(tc.layout)).Text != stamp.Format(tc.layout) || !strings.Contains(pick.Props.Label, stamp.Format("15:04:05.000")) || pick.Props.Hint != pick.Props.Label {
					t.Errorf("picker lost the visit time: %s / %s", pick.Props.Label, pick.Props.Hint)
				}
			}
		})
	}
}

func TestFlowStreakWaitsForItsWire(t *testing.T) {
	for _, route := range []string{"sampled", "fallback"} {
		t.Run(route, func(t *testing.T) {
			p := Project{Root: "/project", Ref: "task", Generation: "g", Status: "active", Current: "9.20"}
			g := &Diagram{Width: 438, Height: 3300}
			for i := range 20 {
				id := fmt.Sprint("9.", i+1)
				y := float32(12 + i*165)
				p.Steps = append(p.Steps, Step{ID: id, Title: "检查"})
				g.Boxes = append(g.Boxes, DiagramBox{id, 50, y, 310, 86})
				if i > 0 {
					from := p.Steps[i-1].ID
					p.Edges = append(p.Edges, Edge{from, id, true})
					g.Wires = append(g.Wires, DiagramWire{From: from, To: id,
						Path: fmt.Sprintf("M360 %g L42 %g", y-122, y+43), Length: 358,
						Samples: [][3]float64{{360, float64(y) - 122, 2.66}, {201, float64(y) - 39.5, 2.66}, {42, float64(y) + 43, 2.66}},
					})
				}
			}
			if route == "sampled" {
				p.Diagram = g
			}
			p.Recent, p.RecentAt = p.Steps[18:], []int64{19, 20}
			s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
			app, state := directoryApp(t, core.Size{Width: 1440, Height: 900}, s)

			// Read the alpha in force for the moving fill or dashed stroke.
			// SetAlpha replaces the halo's alpha, even inside Save/Restore.
			check := func(stage string, edge int, visible bool) float32 {
				t.Helper()
				var offsets []float32
				for _, op := range app.Find("id:launcher-flow-links").Ops {
					if op.Kind == core.DrawLineDashOffset {
						offsets = append(offsets, op.W)
					}
				}
				var alpha, light, position float32
				var sampled, dashed bool
				for _, op := range app.Find(fmt.Sprint("id:launcher-streak-", edge)).Ops {
					switch op.Kind {
					case core.DrawAlpha:
						alpha = op.A
					case core.DrawTranslate:
						position = op.Y
					case core.DrawFill:
						sampled = true
						light = max(light, alpha)
					case core.DrawLineDashOffset:
						dashed = true
						position, light = op.W, alpha
					}
				}
				if sampled != (route == "sampled") || dashed != (route == "fallback") {
					t.Fatalf("%s: expected %s drawing, got sampled=%t dashed=%t", stage, route, sampled, dashed)
				}
				if len(offsets) != len(p.Edges) || (offsets[edge] == 0) != visible {
					t.Fatalf("%s: unexpected wire progress %v", stage, offsets)
				}
				if (light > 0) != visible {
					t.Errorf("%s: edge %d dash offset %.2f, streak alpha %.3f, want visible=%v", stage, edge, offsets[edge], light, visible)
				}
				return position
			}
			for _, stage := range []string{"entry", "redraw"} {
				if stage == "redraw" {
					app.Press("id:launcher-flow-redraw")
					app.Advance(time.Second)
				}
				app.Advance(600 * time.Millisecond) // 1600ms since opening or redraw
				check(stage, 18, false)
				app.Advance(800 * time.Millisecond)
				check(stage, 18, false)
				app.Advance(450 * time.Millisecond)
				before := check(stage, 18, true)
				app.Advance(100 * time.Millisecond)
				if check(stage, 18, true) == before {
					t.Fatalf("%s: streak never moved", stage)
				}
			}
			publish := func(q Project) {
				next := s
				next.Projects = []Project{q}
				state.Set(&next)
				app.Advance(100 * time.Millisecond)
			}
			missing := p
			missing.Recent, missing.RecentAt = p.Recent[1:], p.RecentAt[1:]
			publish(missing)
			if app.Exists("id:launcher-streak-18") {
				t.Fatal("missing predecessor retained an active wire")
			}
			publish(p)
			check("recovered predecessor", 18, false)
			app.Advance(600 * time.Millisecond)
			check("recovered predecessor", 18, true)
			next := p
			next.Current, next.Recent, next.RecentAt = "9.19", p.Steps[17:19], []int64{21, 22}
			publish(next)
			check("live", 17, false)
			app.Hover("id:launcher-flow-step-9.20")
			check("hover over completed edge", 18, true)
			app.HoverOut()
			check("live after hover", 17, false)
			app.Advance(600 * time.Millisecond)
			check("live", 17, true)
			next.Paused = true
			publish(next)
			if app.Exists("id:launcher-streak-17") {
				t.Fatal("paused project kept a streak")
			}
		})
	}
}
