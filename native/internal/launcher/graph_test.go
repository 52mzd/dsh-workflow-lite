//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestScrollablePreviewKeepsActiveAndReturnPaths(t *testing.T) {
	for size := 1; size <= 20; size++ {
		p := Project{}
		for i := range size {
			p.Steps = append(p.Steps, Step{ID: strconv.Itoa(i)})
		}
		for _, current := range p.Steps {
			p.Current = current.ID
			height := standardCards.canvasHeight(size, 254)
			nodes, w, h := standardCards.layout(p, 340, height)
			found := false
			for i, n := range nodes {
				if n.ID == current.ID {
					found = true
				}
				if n.x < 0 || n.x+w > 340 || n.y < 0 || n.y+h > height {
					t.Fatalf("clipped card %+v", n)
				}
				for j, b := range nodes {
					path := route(n, b, w, h, j <= i)
					for _, point := range path {
						if point.x < 0 || point.x > 340 || point.y < 0 || point.y > height {
							t.Fatalf("clipped edge %v", path)
						}
					}
					if j > i {
						reverse := route(b, n, w, h, true)
						if path[0] == reverse[len(reverse)-1] {
							t.Fatalf("overlapping arrows between %v and %v", n, b)
						}
					}
				}
			}
			if !found || len(nodes) != min(size, previewLimit) {
				t.Fatal(current, nodes)
			}
		}
	}
}

func TestGraphLabel(t *testing.T) {
	fits := func(s string) bool { return utf8.RuneCountInString(s) <= 12 }
	for _, label := range []string{"2.2 Review — fresh check", "1.3 配置上下文与执行步骤说明", "2.3 修复"} {
		first, last := graphLabel(label, true, fits)
		if !fits(first) || !fits(last) || strings.Contains(first+last, "…") {
			t.Error(first, last)
		}
	}
	first, last := graphLabel("2.1 "+strings.Repeat("A", 400), false, fits)
	if !fits(first) || !strings.HasSuffix(first, "…") || last != "" {
		t.Fatal(first, last)
	}
}

func TestPreviewArtworkMatchesStepMeaning(t *testing.T) {
	if len(graphSteps) != 14 {
		t.Fatalf("expected the SpecRune presets, got %d", len(graphSteps))
	}
	for id, step := range graphSteps {
		got := designFor(Step{ID: id, Title: step.title})
		if got.title == "" || got.icon == nil || got.description == "" {
			t.Fatalf("missing preset for %s", id)
		}
	}
	custom := designFor(Step{ID: "2.2", Title: "检查数据库迁移"})
	if custom.title != "检查数据库迁移" || custom.icon != nil || custom.description != "" {
		t.Fatal("custom heading inherited the standard review description")
	}
	if lightGraph.panel == darkGraph.panel || lightGraph.wire == darkGraph.wire {
		t.Fatal("missing dark palette")
	}
}

func TestGraphUsesTheMonitorSurface(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Graph(reviewProject(), 340, 254)
	}, nsgotest.Size(340, 254))
	for _, id := range []string{"launcher-graph-scroll", "launcher-graph-canvas"} {
		s := app.Find("id:" + id).Style
		if s.Background != 0 || s.BorderWidth != 0 {
			t.Fatalf("%s added its own surface on top of the panel", id)
		}
	}
}

func TestGraphShowsTheCurrentWindowOfSteps(t *testing.T) {
	p := Project{Root: "/app", Name: "App", Status: "active", Current: "2.2"}
	for _, id := range []string{"1.0", "1.1", "1.2", "1.3", "1.4", "1.5", "2.1", "2.2", "2.3", "2.4", "3.1", "3.2", "3.3", "3.4"} {
		p.Steps = append(p.Steps, Step{ID: id, Title: graphSteps[id].title, Status: "pending"})
	}
	var state *core.Signal[*State]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, &State{Projects: []Project{p}, Page: "graph"})
		return View{State: func() State { return *state.Get() }, Act: func(string, string) {}}.Content(cx)
	}, nsgotest.Size(Size("graph")))
	const id = "id:launcher-graph-scroll"
	check := func(at int) {
		t.Helper()
		sc := app.Find(id)
		middle := core.Points(float32(at)*stepPitch + stepPitch/2 + 4)
		if middle-36 < sc.Offset.Y || middle+28 > sc.Offset.Y+sc.Frame.Size.Height {
			t.Fatalf("step %d centered at %.1f is clipped at offset %.1f in %.1f of %.1f", at, middle, sc.Offset.Y, sc.Frame.Size.Height, sc.Content.Height)
		}
	}
	check(7)
	app.ScrollTo(id, core.Point{})
	p.Updated++
	state.Set(&State{Page: "graph", Projects: []Project{p}, Notice: "已刷新"})
	app.Settle()
	check(0)
	p.Current = "3.4"
	state.Set(&State{Page: "graph", Projects: []Project{p}})
	app.Settle()
	check(13)
	p.Current = ""
	p.Recent = []Step{{ID: "1.4", Title: "激活任务", Status: "done"}}
	state.Set(&State{Page: "graph", Projects: []Project{p}})
	app.Settle()
	check(4)
	if !app.Exists("跟随中 · 最近 1.4 激活任务") || app.Exists("id:launcher-graph-arrival") {
		t.Fatalf("missing or live history %v", app.Texts())
	}
}
