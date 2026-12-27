package main

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type libraryItem struct {
	id, label, description, prompt string
	icon                           glyph
	light, dark                    uint32
}

// Match the white/slate themes in src/client/model/themes.ts. Keep the
// prompts available without mounting the WebView or reading the source tree.
var libraryBasics = []libraryItem{
	{"blank", "空白步骤", "从零写提示词", "", lucide.Plus, 0x5c6475, 0xa3aab8},
	{"resource", "资源", "文件、文件夹、网址或 Skill", "", lucide.Layers, 0x52627a, 0xa7b4c8},
	{"input", "用户输入", "执行前提问，填空或选择", "", lucide.MessageCircleQuestionMark, 0x3d4452, 0xdfe3ea},
	{"memory", "记忆", "新建一条，或选已有的", "", lucide.Brain, 0x0f7f8a, 0x55d2dd},
	{"trigger", "触发", "设置自动执行条件", "", lucide.Zap, 0xa86400, 0xf0b955},
}

var libraryPresets = []libraryItem{
	{"scan", "侦察", "读代码，摸清现状", "先把现状摸清楚：读相关代码/文档，把事实与假设分开列出来。\n不要修改任何文件。", lucide.ZoomOut, 0x2f6fde, 0x74aaff},
	{"implement", "实现", "按计划动手改", "按上游的计划实现。\n改完自己跑一遍验证命令并把结果贴出来。", lucide.CodeXml, 0x16875a, 0x56d08e},
	{"review", "审查", "独立检查，给出通过与否", "独立审查上游的产出：不要信任作者的自我评价，直接看代码与运行结果。\n最后一行必须写 `VERDICT: pass` 或 `VERDICT: fail`。", lucide.ShieldCheck, 0xa86400, 0xf0b955},
	{"fix", "修复", "按审查结论逐条修", "按上游的审查结论逐条修复。\n不要顺手做审查里没提的重构。", lucide.Wrench, 0xc84a2b, 0xff8e70},
	{"report", "汇总", "写给人看的结论", "汇总本次的全部产出，给出人读的结论。\n产出：一段结论 + 关键证据；说清哪些已验、哪些未验、哪些是环境所限。", lucide.FileText, 0x0f7f8a, 0x55d2dd},
}

func (w *workbench) stepLibrary(g *graph) core.Node {
	c := w.colors
	head := core.Box("h-[42px] pl-[14px] pr-2 flex-row items-center gap-2",
		w.text("步骤库", 14), ui.Text("点击添加", 11, ui.Regular, c.Muted), gap(),
		ui.Button{Icon: lucide.ChevronLeft, Label: "收起步骤库", Variant: ui.ButtonGhost,
			Size: ui.SizeSmall, TestID: "collapse-library", OnPress: w.toggleLibrary})
	body := core.Scroll{Style: ui.FillRest, Children: []core.Node{
		core.Box("px-[6px]", w.libraryGroup(g, "基础", libraryBasics), w.libraryGroup(g, "常用步骤", libraryPresets)),
	}}
	foot := core.Box("h-8 pl-[14px] flex-row items-center gap-1",
		ui.Icon(lucide.ArrowUpRight, 13, c.Muted), ui.Text("在完整画布中编辑", 11, ui.Regular, c.Muted))
	return core.Box("w-[212px] h-full max-h-[636px] rounded-[12px] shadow-md border border-zinc-200 dark:border-zinc-700 bg-white dark:bg-zinc-900", head, body, foot)
}

func (w *workbench) libraryGroup(g *graph, name string, items []libraryItem) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		open := core.NewSignal(cx, true)
		c := w.colors
		chevron := func() *core.SVG {
			if open.Get() {
				return lucide.ChevronDown()
			}
			return lucide.ChevronRight()
		}
		head := core.Box("h-7 px-[6px] rounded-md flex-row items-center gap-1 hover:bg-zinc-400/10",
			ui.IconOf(chevron, 13, c.Muted), ui.Text(name, 12, ui.Semibold, c.Muted),
			core.Box("h-4 min-w-4 rounded-full items-center justify-center bg-zinc-400/15", ui.Text(strconv.Itoa(len(items)), 10, ui.Medium, c.Muted)))
		head.Role, head.Label = core.RoleButton, name
		head.Expanded = open.Get
		head.OnPress = func(core.PressEvent) { open.Set(!open.Get()) }
		return core.Box("", head, core.Show{When: open.Get, Then: func(*core.Scope) core.Node {
			rows := make([]core.Node, 0, len(items))
			for _, item := range items {
				rows = append(rows, w.libraryRow(g, item))
			}
			return core.Box("", rows...)
		}})
	})
}

func (w *workbench) libraryRow(g *graph, item libraryItem) core.Node {
	c := w.colors
	ink := func() core.Color {
		if w.cx.Dark() {
			return core.RGB(item.dark)
		}
		return core.RGB(item.light)
	}
	mark := core.Box("h-7 w-7 rounded-lg items-center justify-center", ui.Icon(item.icon, 16, ink))
	mark.StyleFunc = ui.Filled(func() core.Color { return ui.Alpha(ink(), 0.12) })
	row := core.Box("h-[49px] px-2 flex-row items-center gap-2 rounded-[10px] hover:bg-zinc-400/10 active:bg-zinc-400/20",
		mark, core.Box("flex-1 gap-[2px]", single(ui.Text(item.label, 13, ui.Medium, c.Text)),
			single(ui.Text(item.description, 11, ui.Regular, c.Muted))))
	row.Role, row.Label, row.TestID = core.RoleButton, item.label, "library-"+item.id
	row.Disabled = w.busy.Get
	blank := item.id == "blank"
	if blank {
		row.TestID = "append"
	}
	if !g.CanAppend || (!blank && item.prompt == "") {
		row.Children = append(row.Children, ui.Icon(lucide.ArrowUpRight, 13, c.Muted))
		row.Label += "，在完整画布中编辑"
		row.OnPress = func(core.PressEvent) { w.save(w.canvas) }
		return row
	}
	row.OnPress = func(core.PressEvent) {
		label := item.label
		if blank {
			label = fmt.Sprintf("步骤 %d", len(g.Steps)+1)
		}
		w.modify(func() error { return g.Append(label, item.prompt) }, len(g.Steps))
	}
	return row
}
