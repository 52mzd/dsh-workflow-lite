package canvas

import (
	"math"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWorkflowSurface(t *testing.T) {
	d := workflow.Document{Nodes: []workflow.Node{
		{ID: "a", Name: "查询", Kind: workflow.Input},
		{ID: "b", Name: "审查", Kind: workflow.Step, X: 320},
	}}
	var state State
	var sel *core.Signal[string]
	var dropped string
	var drop point
	moves := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		sel = core.NewSignal(cx, "")
		change := core.NewSignal(cx, 0)
		update := func() { change.Set(change.Get() + 1) }
		source := core.Box("w-[100px] h-20")
		source.Label = "汇总"
		source.TestID = "library"
		source.DragValue = Preset("report")
		return core.Box("w-full h-full flex-row", source, core.Dynamic(func(*core.Scope) core.Node {
			change.Get()
			return View{State: &state, Document: func() *workflow.Document { return &d }, Selected: sel.Get,
				OnSelect:     sel.Set,
				OnMove:       func(id string, x, y float64) { moves++; n := d.Node(id); n.X, n.Y = x, y; update() },
				OnConnect:    func(from, to string) { d.Edges = append(d.Edges, workflow.Edge{From: from, To: to}); update() },
				OnDisconnect: func(from, to string) { d.Disconnect(from, to); update() },
				OnDrop:       func(key string, x, y float64) { dropped = key; drop = point{x, y} },
			}
		}))
	}, nsgotest.Size(900, 520), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	app.Settle()
	at := func(x, y float64) core.Point {
		p := state.view.screen(point{x, y})
		return core.Point{X: core.Points(p.x), Y: core.Points(p.y)}
	}
	if state.view.scale != 1 || state.view.size != (point{800, 520}) {
		t.Fatal(state.view)
	}
	app.PressAt("canvas", at(110, 40))
	if sel.Get() != "a" {
		t.Fatal("expected selection", sel.Get())
	}
	app.DragAt("canvas", at(220, 40), core.Point{X: 100})
	if len(d.Edges) != 1 || d.Edges[0] != (workflow.Edge{From: "a", To: "b"}) {
		t.Fatal("drag connection", d.Edges, state.view)
	}
	app.PressAt("canvas", at(110, 40))
	app.PressAt("canvas", at(270, 40))
	if sel.Get() != "" {
		t.Fatal("wire and node are both selected")
	}
	app.Press("disconnect")
	if len(d.Edges) != 0 {
		t.Fatal("disconnect failed")
	}
	app.PressAt("canvas", at(320, 40))
	app.PressAt("canvas", at(220, 40))
	if len(d.Edges) != 1 || d.Edges[0] != (workflow.Edge{From: "a", To: "b"}) {
		t.Fatal("tap connection", d.Edges)
	}
	app.Press("zoom-in")
	if state.view.scale != 1.25 {
		t.Fatal("zoom", state.view)
	}
	app.DragAt("canvas", at(430, 40), core.Point{X: 25, Y: 100})
	if moves != 1 || d.Nodes[1].X != 340 || d.Nodes[1].Y != 80 || state.view.scale != 1.25 {
		t.Fatal("move", moves, d.Nodes[1], state.view)
	}
	v := state.view
	app.DragAt("canvas", core.Point{X: 55, Y: 40}, core.Point{X: 40, Y: 15})
	if v.center == state.view.center {
		t.Fatal("pan did not move camera")
	}
	app.DragTo("library", "canvas")
	if dropped != "report" || drop.distance(state.view.center.sub(half)) > 1 {
		t.Fatal("preset drop", drop, dropped, state.view)
	}
	app.Press("fit")
	if state.view.scale != 1 {
		t.Fatal("fit", state.view)
	}
	app.Pinch("canvas", 1, 1.5)
	if state.view.scale != 1.5 {
		t.Fatal("pinch", state.view)
	}
	app.Wheel("canvas", core.Point{Y: -40}, core.Modifiers{})
	if state.view.scale >= 1.5 {
		t.Fatal("wheel", state.view)
	}
}

func TestZoomAndWire(t *testing.T) {
	v := viewport{size: point{670, 350}, center: point{-1400, 680}, scale: .83}
	cursor := point{71, 95}
	for _, f := range []float64{.01, .75, 1.5, 80} {
		next := v.zoomAt(cursor, f)
		if next.world(cursor).distance(v.world(cursor)) > 1e-7 || math.IsNaN(next.scale) {
			t.Fatal(next)
		}
	}
	c := wire(point{120, 100}, point{-70, 100})
	if !c.hits(c.at(.2), 3) || c.hits(point{0, 100}, 4) {
		t.Fatal("wire hit test")
	}
}

func TestInsertWithoutOverlap(t *testing.T) {
	v := viewport{size: point{375, 580}, center: half, scale: 1}
	var nodes []workflow.Node
	for k := 0; k < 10; k++ {
		p := v.freePosition(nodes)
		if k < 3 && !v.visible(p) {
			t.Fatal("invisible insertion despite room", p)
		}
		for _, other := range nodes {
			if math.Abs(p.x-other.X) < NodeWidth && math.Abs(p.y-other.Y) < NodeHeight {
				t.Fatal("overlap", p)
			}
		}
		nodes = append(nodes, workflow.Node{X: p.x, Y: p.y})
	}
}

func TestDocumentSignalsAndCompactResize(t *testing.T) {
	var state State
	var rev *core.Signal[int]
	d := workflow.Document{Nodes: []workflow.Node{
		{ID: "first", Name: "读入", Kind: workflow.Step},
		{ID: "last", Name: "写出", Kind: workflow.Step, X: 500},
	}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rev = core.NewSignal(cx, 0)
		return View{State: &state, Document: func() *workflow.Document { rev.Get(); return &d }, Selected: func() string { return "last" }}
	}, nsgotest.Size(950, 540), nsgotest.Environment(core.Environment{ReduceMotion: true}))
	app.Settle()
	app.Post(func() { d.Nodes[1].Name = "归档"; rev.Set(1) })
	app.Settle()
	if len(app.Query("text:归档")) != 1 {
		t.Fatal("in-place document edits must refresh card content")
	}
	app.Resize(375, 540)
	app.Settle()
	if state.view.scale != 1 || !state.view.visible(point{500, 0}) {
		t.Fatal("selection disappeared on resize", state.view)
	}
}

func TestPhoneStartsAtReadingSizeAndCanFit(t *testing.T) {
	d := workflow.Document{Nodes: []workflow.Node{
		{ID: "start", Kind: workflow.Step, Name: "梳理变更", Description: "定位本次变更涉及的相关文件和具体任务", Y: 130},
		{ID: "branch", Kind: workflow.Step, Name: "检查行为", X: 306, Y: 25},
		{ID: "other", Kind: workflow.Step, Name: "核对测试", X: 306, Y: 235},
		{ID: "end", Kind: workflow.Step, Name: "汇总报告", X: 612, Y: 130},
	}}
	var state State
	var selected *core.Signal[string]
	phone := core.Environment{Idiom: core.IdiomPhone, Pointer: core.PointerCoarse, ReduceMotion: true}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		selected = core.NewSignal(cx, "")
		return View{State: &state, Document: func() *workflow.Document { return &d }, Selected: selected.Get, OnSelect: selected.Set}
	}, nsgotest.Size(375, 630), nsgotest.Environment(phone))
	app.Settle()
	if state.view.scale != 1 || !state.view.visible(point{0, 130}) {
		t.Fatal("first card must be visible at reading size", state.view)
	}
	checkText := func() {
		t.Helper()
		card := app.Find("node-start").Bounds()
		title := app.Find("text:" + d.Nodes[0].Name).Bounds()
		desc := app.Find("text:" + d.Nodes[0].Description).Bounds()
		if title.Origin.Y < card.Origin.Y || title.Origin.Y+title.Size.Height > desc.Origin.Y || desc.Origin.Y+desc.Size.Height > card.Origin.Y+card.Size.Height {
			t.Fatal("card text overlaps or spills outside its body", card, title, desc)
		}
	}
	checkText()
	phone.FontScale = 1.5
	app.SetEnvironment(phone)
	app.Settle()
	checkText()
	app.Press("fit")
	before := state.view
	if before.scale >= .5 || !before.visible(point{612, 130}) {
		t.Fatal("fit must still show the last card", before)
	}
	p := before.screen(point{722, 170})
	app.PressAt("canvas", core.Point{X: core.Points(p.x), Y: core.Points(p.y)})
	if selected.Get() != "end" || state.view != before {
		t.Fatal("selection must keep the chosen zoom", selected.Get(), state.view)
	}
}

func TestTouchEmptyState(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View{Document: func() *workflow.Document { return &workflow.Document{} }}
	}, nsgotest.Size(375, 640), nsgotest.Environment(core.Environment{Idiom: core.IdiomPhone, Pointer: core.PointerCoarse}))
	app.Settle()
	if len(app.Query("text:轻点上方的「＋」，选择一个节点")) != 1 {
		t.Fatal("missing add button hint")
	}
}
