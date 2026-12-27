//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestReplayReaderAndStepFocus(t *testing.T) {
	p := reviewProject()
	p.Generation, p.Name, p.Task, p.Host = "gen", "Project", "Task", "codex"
	p.RecentAt = []int64{1000, 2000, 3000, 4000}
	var state *core.Signal[*State]
	var actions []string
	var opened, closed int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}})
		return View{
			State: func() State { return *state.Get() },
			Documents: func(cx *core.Scope, p Project) func() []TaskDocument {
				opened++
				cx.Cleanup(func() { closed++ })
				return func() []TaskDocument {
					state.Get()
					return []TaskDocument{
						{Label: "PRD", Text: "# Private brief\n\n![preview](https://example.invalid/image)\n\n" + strings.Repeat("Detailed explanation.\n\n", 30)},
						{Label: "设计", Text: "Private design"},
					}
				}
			},
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p>orbit</p>", "")} },
			Act: func(cmd, target string) {
				actions = append(actions, cmd+" "+target)
				s := *state.GetUntracked()
				if cmd == "visit" {
					s.Page = "dialogue"
					s.Dialogue = Dialogue{StepID: p.Current, At: 2000, Host: p.Host, Round: 1, Total: 2, Messages: []DialogueMessage{{Role: "user", Text: "Private question"}}}
				} else if cmd == "list" {
					s.Page, s.Dialogue = "list", Dialogue{}
				}
				state.Set(&s)
			},
		}.Content(cx)
	}, nsgotest.Size(1120, 640), nsgotest.ManualFrames())
	const web, reader, leader, step = "id:launcher-orbit-surface", "id:launcher-doc-scroll", "id:launcher-projected-step", "id:launcher-flow-title-2.2"
	app.PostMessage(web, `{"type":"ready"}`)
	circle := func(n int, r float64) []orbitCoord {
		path := make([]orbitCoord, n)
		for i := range path {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(n))
			path[i] = orbitCoord{.5 + r*c, .5 + r*s}
		}
		return path
	}
	raw, _ := json.Marshal(orbitReply{Type: "projection", Rev: 1, Points: circle(len(p.Steps), .4), Outline: circle(48, .45)})
	app.PostMessage(web, string(raw))
	wire := app.Find(leader)
	if wire.Props.PointerEvents != core.PointerEventsNone || len(wire.Ops) == 0 || app.Find("id:launcher-flow-links").Props.PointerEvents != core.PointerEventsNone {
		t.Fatal("missing or interactive flow annotations")
	}
	if scroll := app.Find(reader); scroll.Content.Height <= scroll.Frame.Size.Height || scroll.Frame.Size.Height < 120 {
		t.Fatalf("document clipped: %v of %v", scroll.Frame, scroll.Content)
	}
	app.ScrollTo(reader, core.Point{Y: 32})
	s := *state.Get()
	s.Notice = "updated"
	state.Set(&s)
	app.Settle()
	if app.Find(reader).Offset.Y != 32 {
		t.Fatal("a status refresh reset the reader")
	}
	app.Press("id:launcher-file-1")
	if !app.Exists("text:Private design") || app.Exists("id:launcher-visit-1") {
		t.Fatal("file selection failed or document space lost to the execution log")
	}
	app.Press("id:launcher-history")
	before := app.Find(step).TextStyle.Color
	original := wire.Ops
	for _, test := range []struct {
		id   string
		rank int
	}{{"flow-step-2.2", -1}, {"visit-1", 1}, {"visit-3", 0}} {
		app.Hover("id:launcher-" + test.id)
		if app.Find(step).TextStyle.Color == before {
			t.Fatalf("%s did not light the related step", test.id)
		}
		commands := app.Find(web).WebCommands
		var focus orbitHighlight
		if json.Unmarshal([]byte(commands[len(commands)-1].Value), &focus) != nil || focus.Type != "focus" || focus.Index != 1 || focus.Rank != test.rank {
			t.Fatalf("%s sent wrong target: %+v", test.id, focus)
		}
		app.HoverOut()
		if app.Find(step).TextStyle.Color != before {
			t.Fatal("hover persisted")
		}
	}
	app.PostMessage(web, `{"type":"hover","rev":1,"index":1}`)
	if app.Find(step).TextStyle.Color == before {
		t.Fatal("engraving did not light its workflow step")
	}
	app.PostMessage(web, `{"type":"hover","rev":1,"index":-1}`)
	if len(actions) != 0 || app.Find(step).TextStyle.Color != before || !reflect.DeepEqual(original, app.Find(leader).Ops) {
		t.Fatal("hover moved replay or refraction")
	}
	app.Hover("id:launcher-visit-1")
	app.Press("id:launcher-visit-1")
	app.HoverOut()
	if app.Find(step).TextStyle.Color != before {
		t.Fatal("removed visit kept another control lit")
	}
	if !app.Exists("text:Private question") || len(actions) != 1 || actions[0] != "visit 1" || !app.Exists(step) {
		t.Fatal("wrong round or workflow hidden")
	}
	app.Press("id:launcher-documents")
	if !app.Exists("text:Private design") || app.Exists("text:Private question") || opened != 1 || closed != 0 {
		t.Fatalf("reader lost its task: %d, %d", opened, closed)
	}
	for _, c := range app.Find(web).WebCommands {
		if strings.Contains(c.Value, "Private") {
			t.Fatal("private text reached the renderer")
		}
	}
	p.Status = "offline"
	s.Projects = []Project{p}
	state.Set(&s)
	app.Settle()
	if closed != 1 || app.Exists(reader) || app.Exists("text:Private design") || app.Exists(leader) {
		t.Fatal("retained document subscription or leader after disconnect")
	}
}

func TestReplayFlowHidesLeadWhenScrolledPastCurrent(t *testing.T) {
	p := reviewProject()
	p.Generation = "session"
	for i := len(p.Steps); i < previewLimit; i++ {
		p.Steps = append(p.Steps, Step{ID: strconv.Itoa(i), Title: "Next"})
	}
	s := State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{State: func() State { return s },
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p></p>", "")} },
		}.Content(cx)
	}, nsgotest.Size(1120, 640), nsgotest.ManualFrames())
	const web, scroll, lead = "id:launcher-orbit-surface", "id:launcher-flow-scroll", "id:launcher-projected-step"
	app.PostMessage(web, `{"type":"ready"}`)
	r := orbitReply{Type: "projection", Rev: 1, Points: make([]orbitCoord, len(p.Steps)), Outline: make([]orbitCoord, 48)}
	for i := range r.Outline {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(r.Outline)))
		r.Outline[i] = orbitCoord{.5 - .44*cos, .5 + .44*sin}
	}
	for i := range r.Points {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(r.Points)))
		r.Points[i] = orbitCoord{.5 - .4*cos, .5 + .4*sin}
	}
	raw, _ := json.Marshal(r)
	app.PostMessage(web, string(raw))
	if len(app.Find(lead).Ops) == 0 {
		t.Fatal("no lead to the visible current step")
	}
	app.ScrollTo(scroll, core.Point{Y: 400})
	row := app.FindMounted("id:launcher-flow-step-2.2").WindowFrame()
	if len(app.Find(lead).Ops) > 0 || row.Origin.Y+row.Size.Height > app.Find(scroll).WindowFrame().Origin.Y {
		t.Fatal("offscreen row retained its lead")
	}
	app.ScrollTo(scroll, core.Point{})
	if len(app.Find(lead).Ops) == 0 || !app.Exists("id:launcher-flow-step-2.2") {
		t.Fatal("visible row lost its lead")
	}
}

func TestRefractionSkirtsSlantedDisc(t *testing.T) {
	f := orbitFrame{500, 400, 600}
	for _, flip := range []float64{1, -1} {
		outline := make([]orbitCoord, 48)
		for i := range outline {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(len(outline)))
			outline[i] = orbitCoord{.5 + .17*c + .29*s, .5 + .4*s*flip}
		}
		for i := 0; i < 13; i++ {
			dock := core.Point{X: 860, Y: 145}
			band, wire := refractedPath(outline, float64(i)/13, f, dock)
			if len(band) == 0 || len(wire) == 0 || wire[len(wire)-1] != (point{860, 145}) {
				t.Fatalf("lost anchor at slot %d", i)
			}
			for j, a := range wire[1:] {
				b := wire[j]
				for k := range 11 {
					x := float64(a.x+(b.x-a.x)*float32(k)/10-float32(f.x)) / float64(f.d)
					y := float64(a.y+(b.y-a.y)*float32(k)/10-float32(f.y)) / float64(f.d) / .4 * flip
					if math.Hypot((x-.29*y)/.17, y) < .99 {
						t.Fatalf("wire crossed the ring at slot %d: %v -> %v", i, b, a)
					}
				}
			}
		}
	}
	if _, wire := refractedPath(make([]orbitCoord, 48), 0, f, core.Point{X: 860, Y: 145}); len(wire) > 0 {
		t.Fatal("drew a misleading edge-on leader")
	}
}

func TestWideReplayFollowsLastVisitWithoutRunningStep(t *testing.T) {
	p := reviewProject()
	p.Generation, p.Current = "bound", ""
	p.RecentAt = []int64{1, 2, 3, 4}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{State: func() State { return State{Page: "list", Skin: SkinDesktop, CanDesktop: true, Projects: []Project{p}} },
			Orbit: func(*core.Scope) core.WebView { return core.WebView{Source: core.WebHTML("<p></p>", "")} },
			Act:   func(string, string) {},
		}.Content(cx)
	}, nsgotest.Size(3440, 1304), nsgotest.ManualFrames())
	app.PostMessage("id:launcher-orbit-surface", `{"type":"ready"}`)
	var projection orbitReply
	if err := json.Unmarshal([]byte(firstProjection(1)), &projection); err != nil {
		t.Fatal(err)
	}
	projection.Points = []orbitCoord{projection.Outline[0], projection.Outline[16], projection.Outline[32]}
	raw, _ := json.Marshal(projection)
	app.PostMessage("id:launcher-orbit-surface", string(raw))
	left := app.Find("id:launcher-flow-step-2.2").WindowFrame()
	right := app.Find("id:launcher-callout").WindowFrame()
	if left.Origin.X < 700 || right.Origin.X > 2400 || len(app.Find("id:launcher-projected-step").Ops) == 0 {
		t.Fatalf("disconnected panels: %v / %v", left, right)
	}
	if !app.Exists("id:launcher-streak-2") || app.Exists("id:launcher-streak-0") {
		t.Fatal("latest review must be reached through repair")
	}
	app.Hover("id:launcher-flow-step-2.1")
	if !app.Exists("id:launcher-streak-0") || app.Exists("id:launcher-streak-2") {
		t.Fatal("hover must only animate connected, observed paths")
	}
	app.HoverOut()
	if !app.Exists("id:launcher-streak-2") || app.Exists("id:launcher-streak-0") {
		t.Fatal("streak not restored")
	}
	if got := flowPosition(p, Dialogue{StepID: "2.2", At: 2}); got != (flowCursor{"2.1", "2.2"}) {
		t.Fatalf("first review used the wrong arrival: %+v", got)
	}
}
