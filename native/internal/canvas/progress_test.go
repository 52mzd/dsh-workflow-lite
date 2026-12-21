package canvas

import (
	"strconv"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestReadOnlyGestures(t *testing.T) {
	d := workflow.Document{Nodes: []workflow.Node{
		{ID: "a", Name: "2.1 实现", Kind: workflow.Step},
		{ID: "b", Name: "2.2 审查", Kind: workflow.Step, Y: 132},
		{ID: "c", Name: "2.3 修复", Kind: workflow.Step, Y: 264},
		{ID: "doc", Name: "需求", Kind: workflow.Note, X: 440},
	}, Edges: []workflow.Edge{
		{From: "a", To: "b"}, {From: "b", To: "c"},
		{From: "c", To: "a"}, {From: "doc", To: "a"},
	}}
	var state State
	var sel *core.Signal[string]
	mutations := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		sel = core.NewSignal(cx, "")
		source := core.Box("w-[80px] h-20")
		source.TestID, source.DragValue = "library", Preset("report")
		status := map[string]string{"a": "done", "b": "current", "c": "pending", "doc": "artifact"}
		branch := map[string]string{"b": "fail", "c": "pass"}
		return core.Box("w-full h-full flex-row", source, View{
			State: &state, ReadOnly: true, Document: func() *workflow.Document { return &d },
			Selected: sel.Get, OnSelect: sel.Set,
			Status:       func(id string) string { return status[id] },
			EdgeKind:     func(from, _ string) string { return branch[from] },
			OnMove:       func(string, float64, float64) { mutations++ },
			OnConnect:    func(string, string) { mutations++ },
			OnDisconnect: func(string, string) { mutations++ },
			OnDrop:       func(string, float64, float64) { mutations++ },
		})
	}, nsgotest.Size(900, 540), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Settle()
	for _, label := range []string{"有记录", "当前", "待执行", "文档"} {
		if len(app.Query("text:"+label)) != 1 {
			t.Fatalf("missing %s badge", label)
		}
	}
	at := func(x, y float64) core.Point {
		p := state.view.screen(point{x, y})
		return core.Point{X: core.Points(p.x), Y: core.Points(p.y)}
	}
	app.PressAt("canvas", at(550, 40))
	if sel.Get() != "doc" {
		t.Fatalf("document selection %q", sel.Get())
	}
	app.PressAt("canvas", at(220, 40))
	app.PressAt("canvas", at(0, 172))
	if sel.Get() != "b" || len(app.Query("cancel-wire")) != 0 {
		t.Fatal("former ports must select the card")
	}
	app.PressAt("canvas", at(110, 106))
	if state.DisconnectSelected() || len(app.Query("disconnect")) != 0 {
		t.Fatal("wire deletion available")
	}
	before := state.view
	app.DragAt("canvas", at(110, 172), core.Point{X: 25, Y: 32})
	if state.view.center == before.center {
		t.Fatal("dragging a card should pan the camera")
	}
	app.DragAt("canvas", at(220, 40), core.Point{X: -220, Y: 132})
	app.DragTo("library", "canvas")
	if mutations != 0 {
		t.Fatalf("editing callbacks %d", mutations)
	}
	app.Press("zoom-in")
	if state.view.scale <= before.scale {
		t.Fatal("zoom disabled")
	}
}

func TestFollowOverviewWithoutCursor(t *testing.T) {
	var d workflow.Document
	for i := range 6 {
		d.Nodes = append(d.Nodes, workflow.Node{ID: strconv.Itoa(i), Name: "步骤" + strconv.Itoa(i),
			Kind: workflow.Step, X: 80, Y: float64(80 + i*132)})
	}
	d.Nodes = append(d.Nodes, workflow.Node{ID: "doc", Name: "需求", Kind: workflow.Note, X: 520, Y: 80})
	var state State
	var status *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		status = core.NewSignal(cx, "inferred")
		return View{State: &state, ReadOnly: true, Document: func() *workflow.Document { return &d },
			Status: func(id string) string {
				switch id {
				case "0":
					return status.Get()
				case "doc":
					return "artifact"
				default:
					return "pending"
				}
			}}
	}, nsgotest.Size(820, 720), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Settle()
	for _, n := range d.Nodes {
		if !state.view.visible(point{n.X, n.Y}) {
			t.Fatalf("missing %s in initial overview %+v", n.ID, state.view)
		}
	}
	checkStatus := func(label string) {
		t.Helper()
		if len(app.Query("text:"+label)) != 1 || len(app.Query("label:步骤0，"+label)) != 1 {
			t.Fatal("badge or accessibility label missing", label)
		}
	}
	checkStatus("推断")
	app.DragAt("canvas", core.Point{X: 410, Y: 320}, core.Point{X: 32, Y: 54})
	app.Press("zoom-in")
	manual := state.view
	app.Post(func() { status.Set("done") })
	app.Settle()
	checkStatus("有记录")
	if state.view != manual {
		t.Fatal("reading new evidence must not reset the overview", state.view)
	}
}

func TestLongOverviewStartsAtTop(t *testing.T) {
	nodes := []workflow.Node{{X: 520, Y: 80}, {X: 80, Y: 80}, {X: 80, Y: 2100}}
	for _, width := range []float64{375, 820} {
		v := viewport{size: point{width, 660}}.overview(nodes)
		top := point{80, 80}
		if v.scale < .8 || !v.visible(top) || v.screen(top).y > 44 {
			t.Fatal("a long projection should open at the top at reading size", v)
		}
	}
}

func TestFollowUpdatesPreserveManualViewport(t *testing.T) {
	var d workflow.Document
	for i := range 14 {
		d.Nodes = append(d.Nodes, workflow.Node{ID: strconv.Itoa(i), Name: "执行", Kind: workflow.Step, Y: float64(i * 132)})
	}
	var state State
	var current *core.Signal[string]
	state.FocusNode("13")
	last := point{0, d.Nodes[13].Y}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		current = core.NewSignal(cx, "13")
		return View{State: &state, ReadOnly: true, Document: func() *workflow.Document { return &d },
			Status: func(id string) string {
				if id == current.Get() {
					return "current"
				}
				return "pending"
			}}
	}, nsgotest.Size(375, 630), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomPhone, Pointer: core.PointerCoarse, ReduceMotion: true,
	}))
	app.Settle()
	if state.view.scale != 1 || !state.view.visible(last) {
		t.Fatal("initial location", state.view)
	}
	app.DragAt("canvas", core.Point{X: 185, Y: 315}, core.Point{X: 40, Y: 50})
	app.Press("zoom-in")
	manual := state.view
	pending := len(app.Query("text:待执行"))
	if len(app.Query("text:当前")) != 1 {
		t.Fatal("expected a visible cursor")
	}
	app.Post(func() { current.Set("") })
	app.Settle()
	if len(app.Query("text:当前")) != 0 || len(app.Query("text:待执行")) != pending+1 || state.view != manual {
		t.Fatal("progress refresh changed manual viewport or left a stale badge", state.view)
	}
	app.Post(func() { state.FocusNode("missing") })
	app.Settle()
	if state.view != manual {
		t.Fatal("unknown cursor moved the viewport")
	}
	app.Press("fit")
	if state.view.scale >= .5 || !state.view.visible(point{}) || !state.view.visible(last) {
		t.Fatal("fit should show the whole graph", state.view)
	}
	app.Post(func() {
		current.Set("0")
		state.FocusNode("0")
	})
	app.Settle()
	if state.view.scale != 1 || !state.view.visible(point{}) || len(app.Query("text:当前")) != 1 {
		t.Fatal("locating the new cursor should restore reading size", state.view)
	}
}

func TestFollowRoutes(t *testing.T) {
	step, next, last, doc := point{80, 80}, point{80, 212}, point{80, 344}, point{520, 80}
	adjacent := followRoute(step, next)
	if adjacent.a != (point{190, 160}) || adjacent.d != (point{190, 212}) {
		t.Fatal("expected a vertical link", adjacent)
	}
	if followRoute(step, last).at(.5).x >= next.x || followRoute(last, step).at(.5).x <= next.x+NodeWidth {
		t.Fatal("skip and retry should pass on opposite sides of the middle card")
	}
	read, write := followRoute(doc, step), followRoute(step, doc)
	if read.a.x != doc.x || read.d.x != step.x+NodeWidth || read.at(.5) == write.at(.5) {
		t.Fatal("document read and write routes overlap", read, write)
	}
}

func TestFollowCardKeepsStatusVisible(t *testing.T) {
	n := workflow.Node{ID: "2.2", Name: "2.2 检查实现是否符合设计文档与验收要求",
		Description: "按计划审查工作流，记录本轮执行的测试和核对结果。", Kind: workflow.Step}
	d := workflow.Document{Nodes: []workflow.Node{n}}
	env := core.Environment{Idiom: core.IdiomPhone, Pointer: core.PointerCoarse, ReduceMotion: true}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{ReadOnly: true, Document: func() *workflow.Document { return &d },
			Status: func(string) string { return "done" }}
	}, nsgotest.Size(375, 540), nsgotest.Environment(env))
	for _, scale := range []float32{1, 1.5} {
		env.FontScale = scale
		app.SetEnvironment(env)
		app.Settle()
		card := app.Find("node-" + n.ID).Bounds()
		title := app.Find("text:" + n.Name).Bounds()
		desc := app.Find("text:" + n.Description).Bounds()
		badge := app.Find("text:有记录").Bounds()
		if title.Origin.X+title.Size.Width > badge.Origin.X || badge.Origin.X+badge.Size.Width > card.Origin.X+card.Size.Width ||
			title.Origin.Y+title.Size.Height > desc.Origin.Y || desc.Origin.Y+desc.Size.Height > card.Origin.Y+card.Size.Height {
			t.Fatal("title, status and description must fit at larger text sizes", card, title, badge, desc)
		}
	}
}
