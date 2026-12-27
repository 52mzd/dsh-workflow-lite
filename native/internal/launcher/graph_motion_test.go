//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func reviewProject() Project {
	build := Step{"2.1", "实现", "done"}
	review := Step{"2.2", "审查", "running"}
	fix := Step{"2.3", "修复", "done"}
	return Project{
		Root: "/project", Ref: "task", Status: "active", Current: review.ID,
		Steps: []Step{build, review, fix}, Recent: []Step{build, review, fix, review},
		Edges: []Edge{{build.ID, review.ID, true}, {review.ID, fix.ID, true}, {fix.ID, review.ID, true}},
	}
}

func TestArrivalStopsWhenWindowIsHidden(t *testing.T) {
	var win *desktop.Window
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		cx.SetMainView(func(cx *core.Scope) core.Node {
			win = desktop.CurrentWindow(cx)
			return Graph(reviewProject(), 340, 254)
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.ManualFrames())
	app.Advance(130 * time.Millisecond)
	if !app.Exists("id:launcher-graph-arrival") {
		t.Fatal("no signal in visible window")
	}
	app.Post(win.Hide)
	app.Settle()
	if app.Exists("id:launcher-graph-arrival") || !app.Exists("id:launcher-graph-canvas") {
		t.Fatal("hiding the window should drop just the animated layer")
	}
}

func TestArrivalFollowsOnlyTheLatestConfirmedVisit(t *testing.T) {
	p := reviewProject()
	nodes, w, h := standardCards.layout(p, 340, 254)
	idx := map[string]int{"2.1": 0, "2.2": 1, "2.3": 2}
	check := func(want []point) {
		t.Helper()
		if path := arrivalPath(p, nodes, idx, w, h); !slices.Equal(path, want) {
			t.Fatalf("from %+v got %v, want %v", p.Recent, path, want)
		}
	}
	check(route(nodes[2], nodes[1], w, h, true))
	p.Edges[2].Taken = false
	check(nil)
	p.Recent = p.Recent[:3]
	check(nil)
	p.Recent = p.Recent[:2]
	check(route(nodes[0], nodes[1], w, h, false))
	delete(idx, "2.1")
	check(nil)
	p.Recent = p.Recent[1:]
	check(nil)
}

// The test clock samples the actual recorded canvas operations, including
// native animation bindings. No test-only clock or synthetic step timer.
func TestArrivalPlayback(t *testing.T) {
	for _, page := range []string{"graph", "list"} {
		t.Run(page, func(t *testing.T) {
			p := reviewProject()
			var state *core.Signal[*State]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				state = core.NewSignal(cx, &State{Page: page, Projects: []Project{p}})
				return View{State: func() State { return *state.Get() }, Act: func(string, string) {}}.Content(cx)
			}, nsgotest.Size(Size(page)), nsgotest.ManualFrames())
			id := "id:launcher-graph-arrival"
			if page == "list" {
				id = "id:launcher-trail-arrival"
			}
			stamp := app.Find(id).ID
			sample := func() (point, float32, float32) {
				var position point
				var path, ring float32
				for _, op := range app.Find(id).Ops {
					switch op.Kind {
					case core.DrawAlpha:
						ring = op.A
					case core.DrawArc:
						position = point{op.X, op.Y}
						path = ring
					}
				}
				return position, path, ring
			}
			app.Advance(175 * time.Millisecond)
			a, light, _ := sample()
			if light < .5 {
				t.Fatalf("missing light at %+v", a)
			}
			p.Updated++
			state.Set(&State{Page: page, Projects: []Project{p}, Notice: "changed"})
			app.SetEnvironment(core.Environment{Lifecycle: core.LifecycleInactive})
			app.Advance(190 * time.Millisecond)
			b, _, _ := sample()
			if stamp != app.Find(id).ID || (page == "graph" && b.x >= a.x) || (page == "list" && b.x <= a.x) {
				t.Fatalf("expected a single visit traveling from fix to review, got %v → %v", a, b)
			}
			app.Advance(200 * time.Millisecond)
			if _, travel, halo := sample(); travel != 0 || halo < .5 {
				t.Fatalf("missing node arrival, travel=%v halo=%v", travel, halo)
			}
			app.Advance(time.Second)
			app.SetEnvironment(core.Environment{Lifecycle: core.LifecycleActive})
			if app.Exists(id) {
				t.Fatal("focus change replayed the finished arrival")
			}
			for _, status := range []string{"offline", "waiting", "idle", "completed"} {
				p.Status = status
				state.Set(&State{Page: page, Projects: []Project{p}})
				app.Settle()
				if app.Exists(id) {
					t.Fatalf("playing in %v", status)
				}
			}
			p.Status = "running"
			state.Set(&State{Page: page, Projects: []Project{p}})
			app.Settle()
			if !app.Exists(id) {
				t.Fatal("did not resume")
			}
			for _, env := range []core.Environment{{ReduceMotion: true}, {Lifecycle: core.LifecycleBackground}, {Minimized: true}} {
				app.SetEnvironment(env)
				if app.Exists(id) {
					t.Fatalf("playing when motion is suppressed: %+v", env)
				}
			}
		})
	}
}
