package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// Exercise the narrowest supported desktop window without a real host.
func mountMonitor(t *testing.T, w *workbench) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		w.cx, w.colors, w.page = cx, ui.ColorsOf(cx), monitor
		w.busy = core.NewSignal(cx, false)
		w.runVersion = core.NewSignal(cx, 0)
		w.revision = core.NewSignal(cx, 0)
		return w.view()
	}, nsgotest.Size(940, 640), nsgotest.Environment(core.Environment{
		Idiom: core.IdiomDesktop, ReduceMotion: true,
	}))
}

func TestMonitorSelectionAndApproval(t *testing.T) {
	api, reply := recordedClient(t)
	w := &workbench{root: "/a", api: api, runs: []nativeRun{
		{ID: "a", Root: "/a", Name: "审查", Status: "waiting", Host: "codex", Text: "实时输出",
			Question: &runQuestion{ID: "key", Kind: "approval", Message: "允许本次修改吗？"}},
		{ID: "b", Root: "/a", Name: "整理", Status: "finished", Host: "dsh", Text: "历史输出"},
	}}
	app := mountMonitor(t, w)
	app.Find("text:实时输出")
	app.Press("id:run-b")
	app.Find("text:历史输出")
	app.Press("id:run-a")
	app.Find("text:允许本次修改吗？")
	app.Press("id:approve")
	req := reply("answer_request", "null", "")
	if req["allow"] != true || req["key"] != "key" || req["id"] != "a" {
		t.Fatal(req)
	}
	reply("live_runs", `[1,[]]`, "")
	reply("run_history", `[{"id":"a","plan":{"name":"审查","root":"/a","stages":[{"host":"codex"}]},"status":"finished","outputs":[{"text":"执行结果"}]}]`, "")
	app.Advance(50 * time.Millisecond)
	app.Find("text:执行结果")
	if len(app.Query("id:approve")) > 0 || len(app.Query("id:stop")) > 0 {
		t.Fatal("stale controls after completion")
	}
}

func TestMonitorInputRequiresCanvas(t *testing.T) {
	api, _ := recordedClient(t)
	opened := false
	w := &workbench{root: "/a", api: api, openPage: func(page string) { opened = page == "runs" }, runs: []nativeRun{
		{ID: "a", Root: "/a", Name: "读取文件", Status: "waiting", Host: "dsh", Question: &runQuestion{ID: "q", Kind: "input", Message: "请选择文件"}},
	}}
	app := mountMonitor(t, w)
	app.Find("text:请选择文件")
	if len(app.Query("id:approve")) > 0 || len(app.Query("id:reject")) > 0 {
		t.Fatal("input requires a structured reply")
	}
	app.Press("role:button 打开完整画布")
	if !opened {
		t.Fatal("canvas not opened")
	}
}

func TestMonitorStopConfirmation(t *testing.T) {
	api, reply := recordedClient(t)
	w := &workbench{root: "/a", api: api, runs: []nativeRun{
		{ID: "a", Root: "/a", Name: "整理", Host: "dsh", Status: "running", Text: "最初输出"},
	}}
	app := mountMonitor(t, w)
	original := app.Find("id:run-output")
	w.runs[0].Text = "新输出"
	w.refreshRuns()
	app.Advance(50 * time.Millisecond)
	app.Find("text:新输出")
	if app.Find("id:run-output") != original {
		t.Fatal("streaming output replaced the text view")
	}
	app.Press("id:stop")
	app.Answer(1)
	if len(api.host.pending) > 0 {
		t.Fatal("cancelled stop sent a request")
	}
	app.Press("id:stop")
	app.Answer(0)
	if req := reply("stop_run", "null", ""); req["id"] != "a" {
		t.Fatal(req)
	}
	reply("live_runs", `[3,[]]`, "")
	reply("run_history", `[{"id":"a","plan":{"name":"整理","root":"/a","stages":[{"host":"dsh"}]},"status":"stopped"}]`, "")
	app.Advance(50 * time.Millisecond)
	if len(app.Query("text:已停止")) == 0 {
		t.Fatal("missing stopped status")
	}
}
