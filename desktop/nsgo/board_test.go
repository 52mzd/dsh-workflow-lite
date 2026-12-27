package main

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func startBoard(t *testing.T, g *graph) (*workbench, *nsgotest.App) {
	t.Helper()
	var w *workbench
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w = &workbench{cx: cx, current: g, colors: ui.ColorsOf(cx), edits: core.NewSignal(cx, 0), revision: core.NewSignal(cx, 0),
			busy: core.NewSignal(cx, false), dirty: core.NewSignal(cx, false)}
		return core.Dynamic(func(cx *core.Scope) core.Node {
			w.revision.Get()
			return w.board(cx, g)
		})
	}, nsgotest.Size(740, 620), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	return w, app
}

func TestBoardEditing(t *testing.T) {
	g := decodeGraph(t, `{"nodes":[],"edges":[]}`)
	for _, step := range reviewSteps {
		if err := g.Append(step.Label, step.Prompt); err != nil {
			t.Fatal(err)
		}
	}
	w, app := startBoard(t, g)
	first, mid, last := app.Find("step-step-1").Frame, app.Find("step-step-2").Frame, app.Find("step-step-3").Frame
	if !app.Exists("text:100%") || first.Origin.X < 24 || first.Origin.X >= mid.Origin.X || last.Origin.X+last.Size.Width > 716 || mid.Origin.Y+mid.Size.Height/2 != 310 {
		t.Fatalf("cards not centered %+v %+v %+v", first, mid, last)
	}
	app.SetEnvironment(core.Environment{Idiom: core.IdiomDesktop, Dark: true, ReduceMotion: true})
	if app.Find("step-step-1").Style.Background != core.RGB(0x282d36) {
		t.Fatal("card did not follow dark mode")
	}
	app.Press("step-step-2")
	if !w.inspector || w.selected != 1 {
		t.Fatal("step not selected")
	}
	app.Press("board-paper")
	if w.inspector {
		t.Fatal("blank press should close details")
	}
	app.Press("zoom-out")
	if !app.Exists("text:80%") {
		t.Fatal("zoom control")
	}
	app.Press("zoom-in")
	app.Pan("board-paper", core.Point{}, core.Point{X: 16, Y: 32})
	if app.Find("step-step-2").Frame.Origin.X != mid.Origin.X+16 || w.dirty.Get() {
		t.Fatal("panning should only move the camera")
	}
	app.Press("zoom-fit")
	app.Pinch("board", 1, 1.25)
	if !app.Exists("text:125%") {
		t.Fatal("pinch")
	}
	app.Press("zoom-fit")
	app.Pan("step-step-2", core.Point{}, core.Point{X: 38, Y: 76})
	raw := g.document["nodes"].([]any)[1].(map[string]any)["position"].(map[string]any)
	if !w.dirty.Get() || math.Abs(raw["x"].(float64)-490) > 0.01 || math.Abs(raw["y"].(float64)-220) > 0.01 || g.EdgeCount != 2 {
		t.Fatalf("drag must update only document position %+v", raw)
	}
	app.Press("zoom-in")
	app.Pan("board-paper", core.Point{}, core.Point{X: 180})
	app.Resize(330, 620)
	if !app.Exists("text:41%") || !app.Exists("step-step-1") || !app.Exists("step-step-3") {
		t.Fatal("opening the inspector should refit a zoomed and panned canvas")
	}
}

func TestBoardMixedGraph(t *testing.T) {
	g := decodeGraph(t, `{
		"nodes":[
			{"type":"wfInput","id":"questions","position":{"x":0,"y":120},"data":{"label":"输入要求"}},
			{"type":"wfNode","id":"draft","position":{"x":320,"y":120},"data":{"label":"撰写","description":"写大纲"}},
			{"type":"wfResource","id":"file","position":{"x":640,"y":120},"data":{"label":"保存结果"}},
			{"type":"wfTrigger","id":"daily","position":{"x":0,"y":300},"data":{"label":"定时"}}
		],
		"edges":[{"source":"draft","target":"file"},{"source":"questions","target":"draft"},{"source":"daily","target":"draft"}]
	}`)
	w, app := startBoard(t, g)
	opened := false
	w.canvas = func() { opened = true }
	if !app.Exists("text:输入要求") || !app.Exists("text:保存结果") || !app.Exists("text:定时") || !app.Exists("text:写大纲") {
		t.Fatal("mixed graph lost cards or description")
	}
	app.Press("step-file")
	if !opened || w.dirty.Get() {
		t.Fatal("resource should open the full editor")
	}
	app.Press("step-draft")
	if !w.inspector || w.selected != 0 {
		t.Fatal("selection must use the step index")
	}
}

func TestBoardCameraKeepsCursorAnchor(t *testing.T) {
	v := boardCamera{size: core.Size{Width: 800, Height: 640}, center: boardPoint{120, -40}, zoom: 0.65}
	p := boardPoint{45, 20}
	at := v.project(p)
	now := v.zoomAt(1.25, core.Point{X: core.Points(at.x), Y: core.Points(at.y)}).project(p)
	if math.Hypot(float64(now.x-at.x), float64(now.y-at.y)) > 0.01 {
		t.Fatal(at, now)
	}
}

func TestBoardDragPersists(t *testing.T) {
	api, root, drain := workflowFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var g *graph
	got := func(fresh *graph, err error) { check(err); g = fresh }
	api.createGraph(root, "拖动画布", got)
	drain()
	check(g.Append("收集", "收集资料"))
	check(g.Append("整理", "整理结论"))
	api.saveGraph(root, g, check)
	drain()
	_, app := startBoard(t, g)
	app.Press("zoom-out")
	app.Pan("step-step-1", core.Point{}, core.Point{X: 30.4, Y: 60.8})
	api.saveGraph(root, g, check)
	drain()
	api.loadGraph(root, g.Name, got)
	drain()
	pos := g.document["nodes"].([]any)[0].(map[string]any)["position"].(map[string]any)
	if math.Abs(pos["x"].(float64)-170) > 0.01 || math.Abs(pos["y"].(float64)-220) > 0.01 || g.EdgeCount != 1 || !g.CanReorder {
		t.Fatalf("drag at 80%% zoom did not preserve document coordinates %+v", g.document)
	}
}
