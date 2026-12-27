package main

import (
	"cmp"
	"path/filepath"
	"reflect"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (w *workbench) monitorPage() core.Node {
	if w.root == "" {
		return w.pane("运行记录", nil, core.Box("flex-1 items-center justify-center gap-4",
			ui.Icon(lucide.FolderOpen, 36, w.colors.Accent), w.text("选择工作区以查看运行记录", 18),
			ui.Button{Text: "打开工作区", OnPress: w.pick, Disabled: w.busy.Get}))
	}
	actions := []core.Node{
		single(w.hint(filepath.Base(w.root))),
		ui.Button{Icon: lucide.RefreshCw, Text: "刷新", Variant: ui.ButtonGhost, Disabled: w.busy.Get, OnPress: func() { w.fetchRuns(true) }},
	}
	return w.pane("运行记录", actions, core.Show{
		When: func() bool { return w.selectedRun().ID != "" },
		Then: w.runBrowser,
		Else: func(*core.Scope) core.Node {
			return core.Box("flex-1 items-center justify-center gap-3", ui.Icon(lucide.Clock3, 36, w.colors.Muted),
				w.text("还没有运行记录", 18), w.hint("在工作流中点击「执行」，即可在这里查看进度和输出。"))
		},
	})
}

func (w *workbench) selectedRun() nativeRun {
	w.runVersion.Get()
	var selected nativeRun
	for _, r := range w.runs {
		if r.Root == w.root && (selected.ID == "" || r.ID == w.runID) {
			selected = r
		}
	}
	return selected
}

func (w *workbench) runBrowser(cx *core.Scope) core.Node {
	// While a client streams, update just its two text bindings. Rebuilding
	// the detail scroll on every poll loses both selection and scroll position.
	current := core.NewMemoFunc(cx, w.selectedRun, func(a, b nativeRun) bool {
		if (a.Activity == "") != (b.Activity == "") {
			return false
		}
		a.Text, b.Text, a.Activity, b.Activity = "", "", "", ""
		return reflect.DeepEqual(a, b)
	})
	list := core.Dynamic(func(*core.Scope) core.Node {
		selected := w.selectedRun()
		var rows []core.Node
		for _, r := range w.runs {
			if r.Root == w.root {
				rows = append(rows, w.runRow(r, r.ID == selected.ID))
			}
		}
		return core.Box("gap-1", rows...)
	})
	return core.Box("flex-1 flex-row",
		core.Box("w-[230px] p-2 bg-slate-50 dark:bg-zinc-950", core.Scroll{Style: ui.FillRest, Children: []core.Node{list}}),
		core.Box("w-px bg-zinc-200 dark:bg-zinc-700"), core.Dynamic(func(*core.Scope) core.Node { return w.runDetail(current.Get()) }))
}

func (w *workbench) runStatus(r nativeRun) core.Node {
	c := w.colors
	icon, ink := lucide.CircleStop, c.Muted
	switch {
	case r.Status == "waiting" || r.Status == "finished" && r.InstanceStatus == "waiting":
		icon, ink = lucide.CirclePause, c.Warn
	case r.Status == "running":
		icon, ink = lucide.LoaderCircle, c.Accent
	case r.Status == "failed" || r.InstanceStatus == "failed":
		icon, ink = lucide.CircleX, c.Danger
	case r.Status == "finished" && r.InstanceStatus != "cancelled":
		icon, ink = lucide.CircleCheck, c.Up
	}
	return core.Box("flex-row items-center gap-1", ui.Icon(icon, 14, ink), ui.Text(r.statusLabel(), 12, ui.Medium, ink))
}

func (w *workbench) runRow(r nativeRun, selected bool) core.Node {
	class := "px-3 py-3 gap-2 rounded-lg "
	if selected {
		class += "bg-blue-500/15"
	} else {
		class += "hover:bg-zinc-400/10"
	}
	stamp := time.UnixMilli(r.Started).Format("01-02 15:04")
	row := core.Box(class, single(w.text(r.Name, 14)),
		core.Box("flex-row items-center", w.runStatus(r), gap(), w.hint(stamp)))
	row.Label = r.Name + " " + r.statusLabel() + " " + stamp
	row.TestID = "run-" + r.ID
	row.Role = core.RoleButton
	row.Disabled = w.busy.Get
	row.OnPress = func(core.PressEvent) {
		if !w.busy.Get() {
			w.runID = r.ID
			w.refreshRuns()
		}
	}
	return row
}

func (w *workbench) runDetail(r nativeRun) core.Node {
	c := w.colors
	stamp := time.UnixMilli(r.Started).Format("2006-01-02 15:04:05")
	header := []core.Node{core.Box("flex-1 gap-2", single(w.text(r.Name, 18)),
		core.Box("flex-row items-center gap-3", w.runStatus(r), single(w.hint(engineName(r.Host)+" · "+stamp))))}
	if r.active() {
		header = append(header, ui.Button{Icon: lucide.CircleStop, Text: "停止", TestID: "stop", Variant: ui.ButtonDanger, Disabled: w.busy.Get, OnPress: func() {
			w.confirm("停止「"+r.Name+"」？", "将中断当前执行，已写入工作区的文件会保留。", "停止", func() {
				w.busy.Set(true)
				w.api.stop(r.ID, w.afterRunAction)
			})
		}})
	}
	var body []core.Node
	if q := r.Question; r.active() && q != nil {
		buttons := []core.Node{ui.Button{Text: "打开完整画布", Variant: ui.ButtonTinted, Disabled: w.busy.Get, OnPress: func() { w.openPage("runs") }}}
		if q.Kind == "approval" || q.Kind == "handoff" {
			answer := func(allow bool) func() {
				return func() {
					w.busy.Set(true)
					w.api.answer(r.ID, q.ID, allow, w.afterRunAction)
				}
			}
			buttons = []core.Node{ui.Button{Text: "拒绝", Variant: ui.ButtonOutline, Disabled: w.busy.Get, OnPress: answer(false), TestID: "reject"},
				ui.Button{Text: "允许本次", Disabled: w.busy.Get, OnPress: answer(true), TestID: "approve"}}
		}
		body = append(body, core.Box("gap-3 p-4 rounded-lg bg-amber-500/10",
			core.Box("flex-row items-center gap-2", ui.Icon(lucide.ShieldCheck, 16, c.Warn), w.text(r.statusLabel(), 14)),
			ui.Text(q.Message, 14, ui.Regular, c.Text), core.Box("flex-row gap-2", buttons...)))
	}
	if r.Error != "" {
		body = append(body, ui.Text(r.Error, 14, ui.Regular, c.Danger))
	}
	if r.Warning != "" {
		body = append(body, ui.Text(r.Warning, 14, ui.Regular, c.Warn))
	}
	if r.Activity != "" {
		body = append(body, ui.Textf(func() string { return w.selectedRun().Activity }, 13, ui.Regular, c.Muted))
	}
	empty := "本次运行没有文字输出。"
	if r.active() {
		empty = "正在等待客户端输出…"
	}
	out := ui.Textf(func() string { return cmp.Or(w.selectedRun().Text, empty) }, 14, ui.Regular, c.Text)
	out.Selectable = core.SelectableOn
	out.TestID = "run-output"
	body = append(body, core.Box("flex-row items-center gap-2", ui.Icon(lucide.SquareTerminal, 16, c.Muted), w.text("客户端输出", 14)), out)
	return core.Box("flex-1", core.Box("p-5 flex-row items-center gap-2", header...), rule(),
		core.Scroll{Style: ui.FillRest, Children: []core.Node{core.Box("p-5 gap-4", body...)}})
}

func (w *workbench) afterRunAction(err error) {
	w.complete(err)
	if !w.cx.Disposed() && w.page == monitor {
		w.fetchRuns(true)
	}
}
