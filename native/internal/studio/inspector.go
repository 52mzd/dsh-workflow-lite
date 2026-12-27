package studio

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/canvas"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type preset struct {
	key, kind, title, summary, prompt string
	icon                              symbol
	color                             uint32
}

var presets = []preset{
	{"step", workflow.Step, "执行步骤", "用提示词定义任务", "", lucide.Bot, 0x3977eb},
	{"input", workflow.Input, "用户输入", "运行前填写文本", "", lucide.TextCursorInput, 0x9058dc},
	{"note", workflow.Note, "便笺", "在画布上记录说明", "", lucide.StickyNote, 0xd38919},
	{"scan", workflow.Step, "调研", "梳理背景与相关文件", "只读检查相关文件，列出已有行为、约束、待确认项和证据位置。", lucide.ScanSearch, 0x3678cc},
	{"plan", workflow.Step, "制定计划", "拆分任务与验收条件", "依据已有信息列出具体的实施顺序、相关文件和每一步的验收条件。", lucide.ListTree, 0x008c8d},
	{"review", workflow.Step, "审查", "核对边界和回归风险", "检查变更和相关测试，按影响程度说明确定的问题，标注文件位置和复现条件。", lucide.ShieldCheck, 0xcf692b},
	{"report", workflow.Step, "汇总", "整理上游结论", "汇总上游分析，给出简洁的结论、关键证据和下一步建议。明确尚未验证的部分。", lucide.FileText, 0x258e67},
}

func (a *app) insertPreset(key string) {
	x, y := a.current.viewport.InsertionPoint()
	a.add(key, x, y)
}

func (a *app) add(key string, x, y float64) {
	if a.lib.doc() == nil {
		a.newDocument()
		return
	}
	for _, p := range presets {
		if p.key != key {
			continue
		}
		var id string
		a.edit("", func(d *workflow.Document) {
			id = d.Add(p.kind, p.title, x, y)
			n := d.Node(id)
			n.Prompt = p.prompt
			if p.kind == workflow.Input {
				n.Name = "需要关注什么？"
			}
		})
		a.selectNode(id)
		return
	}
}

func (a *app) appendStep(from string, p preset) {
	current := a.lib.doc()
	if current == nil || current.Node(from) == nil {
		return
	}
	draft := current.Clone()
	x, y := canvas.SuccessorPosition(*draft.Node(from), draft.Nodes)
	id := draft.Add(workflow.Step, p.title, x, y)
	draft.Node(id).Prompt = p.prompt
	if err := draft.Connect(from, id); err != nil {
		a.problem(err)
		return
	}
	// The button creates one undoable change, including the new wire.
	a.edit("", func(d *workflow.Document) { *d = draft })
	a.current.viewport.Reveal(x, y)
	a.selectNode(id)
}

func (a *app) nextStepMenu(id string) core.Node {
	var items []core.Node
	for _, p := range presets {
		if p.kind == workflow.Step {
			items = append(items, ui.MenuItem{Text: p.title, Icon: p.icon, TestID: "next-" + p.key, OnSelect: func() { a.appendStep(id, p) }})
		}
	}
	return ui.Menu{Label: "添加下一步", TestID: "add-next",
		Trigger: ui.Button{Text: "添加下一步", Icon: lucide.Plus, Variant: ui.ButtonOutline}, Children: items}
}

func (a *app) panelTitle() core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		if a.selected.Get() == "" {
			return core.Box("flex-1 px-1", a.heading("节点库"))
		}
		return core.Box("flex-row items-center gap-2", a.action("to-library", "返回节点库", lucide.ArrowLeft, func() { a.selected.Set("") }), a.heading("检查器"))
	})
}

func (a *app) panel() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		a.identity.Get()
		id := a.selected.Get()
		if d := a.lib.doc(); d != nil && id != "" && d.Node(id) != nil {
			return a.inspector(id, d.Node(id).Kind)
		}
		return a.palette(cx)
	})
}

func (a *app) palette(cx *core.Scope) core.Node {
	search := core.NewSignal(cx, "")
	filter := ui.Input{Value: search.Get, OnChange: search.Set, Placeholder: "搜索节点", Label: "搜索节点", TestID: "filter-nodes", Style: core.Style{Height: core.Pt(32), CornerRadius: 10}}
	list := core.Dynamic(func(*core.Scope) core.Node {
		q := strings.TrimSpace(search.Get())
		var rows []core.Node
		last := ""
		for _, p := range presets {
			if !strings.Contains(p.title+p.summary, q) {
				continue
			}
			group := "基础"
			if p.key != p.kind {
				group = "常用任务"
			}
			if group != last {
				rows = append(rows, core.Box("pt-4 px-2 pb-1", ui.Text(group, 12, ui.Semibold, a.colors.Muted)))
				last = group
			}
			tint := core.RGB(p.color)
			badge := core.Box("w-8 h-8 items-center justify-center rounded-[10px]", ui.Icon(p.icon, 18, ui.Fixed(tint)))
			badge.Style.Background = ui.Alpha(tint, 0.13)
			row := core.Box("p-2 flex-row items-center gap-3 rounded-xl hover:bg-zinc-400/10 active:bg-zinc-400/20", badge,
				core.Box("flex-1 gap-[3px]", oneLine(ui.Text(p.title, 14, ui.Medium, a.colors.Text)), oneLine(a.caption(p.summary))),
				ui.Icon(lucide.Plus, 14, a.colors.Faint))
			row.Role, row.Label, row.TestID = core.RoleButton, "添加"+p.title, "preset-"+p.key
			row.DragValue = canvas.Preset(p.key)
			row.OnPress = func(core.PressEvent) { a.insertPreset(p.key) }
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			rows = append(rows, core.Box("p-4", a.caption("没有匹配的节点")))
		}
		return core.Box("px-2 gap-1", rows...)
	})
	hint := "点击添加，或拖到画布上。"
	if a.compact.Get() {
		hint = "点按添加到画布。"
	}
	return core.Box("flex-1", core.Box("px-4 pt-1", filter), core.Scroll{Style: ui.FillRest, Children: []core.Node{list}}, core.Box("p-4", a.caption(hint)))
}

func (a *app) inspector(id, kind string) core.Node {
	current := func() *workflow.Node {
		if d := a.doc(); d != nil {
			if n := d.Node(id); n != nil {
				return n
			}
		}
		return &workflow.Node{}
	}
	field := func(key, title, placeholder string, access func(*workflow.Node) *string, multiline bool) core.Node {
		style := core.Style{Height: core.Pt(34), CornerRadius: 9, FontSize: 14}
		if multiline {
			style.Height = core.Pt(164)
			style.Padding = core.All(10)
		}
		return core.Box("gap-2", ui.Text(title, 13, ui.Semibold, a.colors.Text),
			ui.Input{Label: title, Placeholder: placeholder, TestID: "node-" + key, Multiline: multiline, Style: style,
				Value: func() string { return *access(current()) },
				OnChange: func(text string) {
					if text == *access(current()) {
						return
					}
					a.edit(id+"/"+key, func(d *workflow.Document) {
						if n := d.Node(id); n != nil {
							*access(n) = text
						}
					})
				}})
	}
	name, content, placeholder := "名称", "提示词", "说明这一步的任务和预期结果…"
	if kind == workflow.Input {
		name, content, placeholder = "问题", "默认回答", "可留空，运行前填写…"
	}
	if kind == workflow.Note {
		content, placeholder = "内容", "仅用于说明，不参与执行…"
	}
	rows := []core.Node{field("name", name, "请输入"+name, func(n *workflow.Node) *string { return &n.Name }, false)}
	if kind != workflow.Note {
		rows = append(rows, field("description", "描述", "简短说明（可选）", func(n *workflow.Node) *string { return &n.Description }, false))
	}
	rows = append(rows, field("prompt", content, placeholder, func(n *workflow.Node) *string { return &n.Prompt }, true))
	if kind == workflow.Step {
		rows = append(rows, core.Box("flex-row items-center gap-2",
			core.Box("flex-1 gap-1", a.heading("完成后暂停"), a.caption("确认输出后再继续。")),
			ui.Switch{TestID: "pause", Label: "完成后暂停", Checked: func() bool { return current().Pause }, OnChange: func(on bool) { a.edit("", func(d *workflow.Document) { d.Node(id).Pause = on }) }}))
	}
	if kind != workflow.Note {
		rows = append(rows, a.connections(id))
	}
	remove := ui.Button{Text: "删除节点", Icon: lucide.Trash, TestID: "remove-node", Variant: ui.ButtonDanger, OnPress: a.deleteNode}
	return core.Box("flex-1", core.Scroll{Style: ui.FillRest, Children: []core.Node{core.Box("p-4 gap-5", rows...)}}, core.Box("flex-row p-3 justify-end", remove))
}

// The inspector is also a keyboard- and touch-accessible alternative to ports.
func (a *app) connections(id string) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		d := a.doc()
		if d == nil || d.Node(id) == nil {
			return nil
		}
		rows := []core.Node{a.heading("连线")}
		upstream := d.Ancestors(id)
		var choices []core.Node
		links := map[string]workflow.Edge{}
		for _, e := range d.Edges {
			if e.From == id {
				links[e.To] = e
			} else if e.To == id {
				links[e.From] = e
			}
		}
		count := map[string]int{}
		for _, n := range d.Nodes {
			count[n.Name]++
		}
		for i, n := range d.Nodes {
			if n.ID == id || n.Kind == workflow.Note {
				continue
			}
			title := cmp.Or(n.Name, "未命名")
			if count[n.Name] > 1 {
				title = fmt.Sprintf("%s · 第 %d 个节点", title, i+1)
			}
			if e, linked := links[n.ID]; linked {
				label := "后续"
				if e.To == id {
					label = "前置"
				}
				rows = append(rows, core.Box("flex-row gap-2 items-center", a.caption(label), core.Box("flex-1", oneLine(ui.Text(title, 13, ui.Medium, a.colors.Text))),
					a.action("remove-edge-"+n.ID, "断开连线", lucide.Unlink, func() { a.disconnect(e.From, e.To) })))
			} else if n.Kind == workflow.Step && !upstream[n.ID] {
				choices = append(choices, ui.MenuItem{Text: title, TestID: "link-" + n.ID, OnSelect: func() { a.connect(id, n.ID) }})
			}
		}
		actions := []core.Node{a.nextStepMenu(id)}
		if len(choices) > 0 {
			actions = append(actions, ui.Menu{Label: "连接到", TestID: "connect", Trigger: ui.Button{Text: "连接到…", Icon: lucide.Link2, Variant: ui.ButtonGhost}, Children: choices, MaxHeight: 320})
		}
		rows = append(rows, core.Box("flex-row flex-wrap gap-2", actions...))
		return core.Box("gap-2", rows...)
	})
}
