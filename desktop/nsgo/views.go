package main

import (
	"cmp"
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type glyph = func() *core.SVG

func single(t core.Text) core.Text {
	t.MaxLines = 1
	t.Style.FlexShrink = core.Shrink(1)
	return t
}

func gap() core.Node  { return core.Box("flex-1") }
func rule() core.Node { return core.Box("h-px bg-zinc-200 dark:bg-zinc-700") }

func (w *workbench) text(s string, size core.Points) core.Text {
	return ui.Text(s, size, ui.Semibold, w.colors.Text)
}
func (w *workbench) hint(s string) core.Text {
	return ui.Text(s, 13, ui.Regular, w.colors.Muted)
}
func (w *workbench) pane(title string, actions []core.Node, body core.Node) core.Node {
	row := []core.Node{}
	if w.sidebarHidden {
		row = append(row, w.sidebarButton())
	}
	row = append(row, core.Box("flex-1", single(w.text(title, 16))))
	row = append(row, actions...)
	return core.Box("flex-1 bg-white dark:bg-zinc-900", core.Box("h-16 px-6 flex-row items-center gap-3", row...), rule(), body)
}

func (w *workbench) view() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		w.revision.Get()
		var body core.Node
		switch w.page {
		case loading:
			body = core.Box("flex-1 items-center justify-center", w.hint("正在加载工作流…"))
		case create:
			body = w.newPage(cx)
		case edit:
			body = w.editorPage(cx)
		case monitor:
			body = w.monitorPage()
		case settings:
			body = w.settingsPage()
		}
		if w.sidebarHidden {
			return core.Box("w-full h-full", body)
		}
		return core.Box("w-full h-full flex-row", w.sidebar(), core.Box("w-px bg-zinc-300 dark:bg-zinc-700"), body)
	})
}

var reviewSteps = []graphStep{
	{Label: "梳理改动", Prompt: "查看工作区当前的变更，说明影响范围、关键文件和需要重点检查的行为。只读分析，不修改文件。"},
	{Label: "审查代码", Prompt: "逐项检查改动是否引入行为回归、边界条件错误或测试缺口。给出文件位置、影响和复现条件，不修改文件。"},
	{Label: "汇总结论", Prompt: "按严重程度整理已确认的问题和建议，列出仍需验证的部分。没有发现问题时说明已检查的范围。"},
}

func (w *workbench) newPage(cx *core.Scope) core.Node {
	c := w.colors
	sample := core.NewSignal(cx, true)
	name := core.NewSignal(cx, "代码审查")
	submit := func() { w.createGraph(name.Get(), sample.Get()) }
	option := func(isSample bool, icon glyph, label, desc string) core.Node {
		item := core.Box("flex-1 flex-row gap-3 p-4 rounded-xl items-center",
			ui.Icon(icon, 22, c.Accent), core.Box("flex-1 gap-1", w.text(label, 15), w.hint(desc)))
		item.StyleFunc = func() core.Style {
			s := core.Style{BorderWidth: 1, BorderColor: c.Border(), Hover: &core.Style{Background: c.Hover()}}
			if sample.Get() == isSample {
				s.BorderColor = c.Accent()
				s.Background = ui.Alpha(c.Accent(), 0.07)
			}
			return s
		}
		item.Label = label
		item.Role = core.RoleButton
		item.OnPress = func(core.PressEvent) {
			sample.Set(isSample)
			if name.Get() == "代码审查" || name.Get() == "新工作流" {
				if isSample {
					name.Set("代码审查")
				} else {
					name.Set("新工作流")
				}
			}
		}
		return item
	}
	preview := core.Show{When: sample.Get, Then: func(*core.Scope) core.Node {
		var items []core.Node
		icons := []glyph{lucide.ScanSearch, lucide.CodeXml, lucide.ClipboardCheck}
		for i, step := range reviewSteps {
			if i > 0 {
				items = append(items, ui.Icon(lucide.ArrowRight, 16, c.Faint))
			}
			items = append(items, core.Box("flex-row items-center gap-2", ui.Icon(icons[i], 17, c.Accent), w.text(step.Label, 13)))
		}
		return core.Box("h-16 flex-row justify-center items-center rounded-lg gap-4 bg-slate-50 dark:bg-zinc-800", items...)
	}, Else: func(*core.Scope) core.Node {
		return core.Box("h-16 items-center justify-center rounded-lg bg-slate-50 dark:bg-zinc-800", w.hint("创建后可逐步添加执行指令。"))
	}}
	content := core.Box("w-full max-w-[594px] rounded-2xl bg-white dark:bg-zinc-900 shadow-lg gap-5 p-7",
		core.Box("gap-2", w.text("新建工作流", 22), w.hint("选择起点，写好每一步交给客户端的指令。")),
		core.Box("flex-row gap-3", option(true, lucide.ListChecks, "代码审查", "三个只读步骤"), option(false, lucide.FilePlus, "空白工作流", "从第一个步骤开始")),
		preview,
		core.Box("gap-2", w.text("工作流名称", 13), ui.Input{
			Label: "工作流名称", TestID: "graph-name", Value: name.Get, OnChange: name.Set, Disabled: w.busy.Get, Placeholder: "输入名称", Style: core.Style{Height: core.Pt(38), FontSize: 15}, OnSubmit: func(string) { submit() },
		}),
		core.Box("flex-row items-center gap-3", w.hint("工作流保存在本机，执行前需选择工作区。"), gap(),
			ui.Button{Text: "创建工作流", Icon: lucide.Plus, Size: ui.SizeLarge, OnPress: submit, TestID: "create", Disabled: func() bool { return w.busy.Get() || name.Get() == "" }}))
	return core.Box("flex-1", w.studioHeader(nil), rule(), core.Box("flex-1 justify-center items-center px-6 bg-[#f4f6fa] dark:bg-[#1b1e25]", w.grid(), content))
}

func (w *workbench) settingsPage() core.Node {
	c := w.colors
	rows := []core.Node{w.text("执行客户端", 18), w.hint("使用本机已登录的客户端。未自动找到时，可手动选择可信的可执行文件。")}
	for _, tool := range []string{"codex", "dsh", "specrune", "node"} {
		action := func(reset bool) func() { return func() { w.chooseTool(tool, reset) } }
		rows = append(rows, rule(), core.Box("flex-row gap-4 items-center py-2", ui.Icon(lucide.SquareTerminal, 20, c.Accent),
			core.Box("flex-1 gap-1", w.text(engineName(tool), 15), single(w.hint(cmp.Or(w.prefs.Tools[tool], "未找到")))),
			ui.Button{Text: "恢复默认", Variant: ui.ButtonGhost, OnPress: action(true), Disabled: w.busy.Get},
			ui.Button{Text: "选择程序", Variant: ui.ButtonOutline, OnPress: action(false), Disabled: w.busy.Get}))
	}
	rows = append(rows, rule(), w.text("工作区", 16), w.hint(cmp.Or(w.root, "尚未选择工作区")), core.Box("flex-row", ui.Button{Text: "打开工作区", Icon: lucide.FolderOpen, Variant: ui.ButtonTinted, OnPress: w.pick, Disabled: w.busy.Get}), w.hint(fmt.Sprintf("%s  %s", appName, core.App().Version)))
	return w.pane("本地客户端", nil, core.Scroll{Style: ui.FillRest, Children: []core.Node{core.Box("p-8 gap-4", rows...)}})
}
