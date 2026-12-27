package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Drive the NSGo controls at the minimum supported window size. Go through
// the real workflow service, including its save/merge/reload cycle.
func TestEditingInWorkbench(t *testing.T) {
	api, _, drain := workflowFixture(t)
	var w *workbench
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w = newWorkbench(cx, api, func() { t.Error("unexpected canvas") })
		return w.view()
	}, nsgotest.Size(940, 640), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	settle := func() {
		t.Helper()
		drain()
		app.Advance(50 * time.Millisecond)
		if w.busy.Get() {
			t.Fatal("workbench is still busy")
		}
	}
	settle()
	app.Clear("graph-name")
	app.Type("graph-name", "中文流程")
	app.Press("create")
	settle()
	if w.current == nil || w.current.Name != "中文流程" || len(w.current.Steps) != 3 || w.dirty.Get() {
		t.Fatal("template not saved", w.current)
	}
	app.Press("client-dsh")
	if w.engine.Get() != "dsh" {
		t.Fatal("client selection")
	}
	app.Press("client-codex")
	app.Press("append")
	app.Clear("step-name")
	app.Type("step-name", "补充检查")
	app.Type("step-prompt", "检查文档。\n列出结果。")
	if !w.dirty.Get() || len(app.Query("text:补充检查")) != 2 {
		t.Fatal("typing did not update the preview")
	}
	app.Press("step-step-1")
	if app.Find("step-name").Text != reviewSteps[0].Label {
		t.Fatal("step selection lost")
	}
	app.Press("save")
	settle()
	w.reload()
	settle()
	app.Press("step-step-4")
	if app.Find("step-name").Text != "补充检查" || app.Find("step-prompt").Text != "检查文档。\n列出结果。" || w.dirty.Get() {
		t.Fatal("step edits did not survive reload")
	}

	// Confirm execution and answer the fixture's request through the same
	// buttons as a user. Only the private offline client is on this host.
	app.Press("launch")
	app.Answer(0)
	settle()
	if w.page != monitor || w.runID == "" {
		t.Fatal("did not enter monitor")
	}
	answered := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if app.Exists("id:approve") && !answered {
			app.Press("approve")
			answered = true
			settle()
		}
		if answered && len(w.runs) > 0 && w.runs[0].Status == "finished" && app.Find("run-output").Text == "hello" {
			return
		}
		time.Sleep(30 * time.Millisecond)
		app.Advance(time.Second)
		settle()
	}
	t.Fatalf("no completed job after approval: %v", w.runs)
}
