package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func mountInspector(t *testing.T, g *graph) (*nsgotest.App, *workbench) {
	t.Helper()
	w := &workbench{current: g, inspector: true}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		w.cx, w.colors = cx, ui.ColorsOf(cx)
		w.busy, w.dirty = core.NewSignal(cx, false), core.NewSignal(cx, false)
		w.edits, w.revision = core.NewSignal(cx, 0), core.NewSignal(cx, 0)
		return core.Box("flex-1 items-center p-4", core.Dynamic(func(*core.Scope) core.Node {
			w.revision.Get()
			if !w.inspector {
				return nil
			}
			return w.inspectorPanel(g)
		}))
	}, nsgotest.Size(340, 512), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	return app, w
}

func TestInspectorStepData(t *testing.T) {
	g := decodeGraph(t, `{"nodes":[
		{"type":"wfNode","id":"last","data":{"label":"后一步"}},
		{"type":"wfNode","id":"first","data":{"icon":"review","output":"notes.md"}}
	],"edges":[{"id":"first->last","source":"first","target":"last"}]}`)
	app, w := mountInspector(t, g)
	editor := app.Find("step-prompt")
	app.Type("step-name", "检|查")
	app.Type("step-description", "找出问题")
	app.Type("step-prompt", "对比\n文档。")
	app.Find("text:6 字")
	app.Press("pause-after")
	app.Find("text:设定目标")
	if app.Find("step-prompt") != editor || editor.Frame.Size.Height < 80 {
		t.Fatalf("prompt remounted or too small: %v", editor.Frame)
	}
	if !w.dirty.Get() || g.Steps[0].Label != "检查" || g.Steps[0].Prompt != "对比\n文档。" {
		t.Fatal(g.Steps)
	}
	data := g.document["nodes"].([]any)[1].(map[string]any)["data"].(map[string]any)
	if data["pauseAfter"] != true || data["description"] != "找出问题" || data["icon"] != "review" || data["output"] != "notes.md" {
		t.Fatal(data)
	}
	app.Press("label:下移")
	if w.selected != 1 || g.Steps[1].ID != "first" || app.Find("step-description").Text != "找出问题" {
		t.Fatal(g.Steps)
	}
	app.Press("pause-after")
	app.Clear("step-description")
	if _, exists := data["pauseAfter"]; exists {
		t.Fatal("disabled pause must be omitted")
	}
	if _, exists := data["description"]; exists {
		t.Fatal("empty description must be omitted")
	}
	app.Press("label:删除步骤")
	app.Answer(1)
	if len(g.Steps) != 2 {
		t.Fatal("cancel deleted the step")
	}
	app.Press("inspector-close")
	if w.inspector {
		t.Fatal("inspector remained open")
	}
}

func TestInspectorComplexGraph(t *testing.T) {
	g := decodeGraph(t, `{"nodes":[
		{"type":"wfTrigger","id":"event","data":{}},
		{"type":"wfNode","id":"review","data":{"pauseAfter":true}}
	],"edges":[],"settings":{"setGoal":false}}`)
	app, w := mountInspector(t, g)
	app.Find("text:跳过或排队")
	if len(app.Query("label:删除步骤")) != 0 || len(app.Query("text:设定目标")) != 0 {
		t.Fatal("unexpected action or warning")
	}
	opened := false
	w.canvas = func() { opened = true }
	app.Press("role:button 完整画布")
	app.Advance(50 * time.Millisecond)
	if !opened {
		t.Fatal("full editor not requested")
	}
}

// Exercise both the on and off representations through the workflow service.
// The inspector must keep working after the service refreshes g.document.
func TestInspectorStorage(t *testing.T) {
	api, root, drain := workflowFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var g *graph
	api.createGraph(root, "详情验收", func(created *graph, err error) { check(err); g = created })
	drain()
	check(g.Append("步骤", "汇总"))
	app, w := mountInspector(t, g)
	w.root, w.api = root, api
	save := func() {
		t.Helper()
		w.save(nil)
		drain()
		app.Advance(50 * time.Millisecond)
		if w.dirty.Get() || w.busy.Get() {
			t.Fatal("save failed", app.Alerts())
		}
	}
	app.Type("step-description", "保留描述")
	app.Press("pause-after")
	save()
	if data := g.stepData(g.Steps[0]); data["pauseAfter"] != true || data["description"] != "保留描述" {
		t.Fatal(data)
	}
	app.Press("pause-after")
	app.Clear("step-description")
	save()
	if data := g.stepData(g.Steps[0]); data["pauseAfter"] != nil || data["description"] != nil {
		t.Fatal(data)
	}
}
