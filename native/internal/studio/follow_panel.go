package studio

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func sessionLabel(b follow.Binding) string {
	name := strings.TrimPrefix(b.Session, "session-")
	if len(name) > 18 {
		name = name[:8] + "…" + name[len(name)-6:]
	}
	return clientName(b.Host) + " · " + name
}

func (a *app) followTools(compact bool) []core.Node {
	s := &a.live
	source := core.Dynamic(func(*core.Scope) core.Node {
		data := s.snapshot.Get()
		label := "自动跟随"
		selection := follow.Selection{}
		if data != nil {
			selection = data.Selection
		}
		if selection.Session != "" {
			label = "跟随会话"
		} else if selection.Task != "" {
			label = "锁定任务"
		}
		items := []core.Node{
			ui.MenuItem{Text: "自动跟随", Icon: lucide.Radio, TestID: "follow-auto", Checked: func() bool { return selection.Task == "" && selection.Session == "" }, OnSelect: func() { a.track("", "") }},
		}
		if data != nil && data.Current != nil {
			items = append(items, ui.MenuItem{Text: "锁定此任务", Icon: lucide.Pin, TestID: "pin-task", Checked: func() bool { return selection.Task != "" }, OnSelect: func() { a.track(data.Current.Key, "") }})
		}
		if data != nil && len(data.Sessions) > 0 {
			items = append(items, ui.MenuSeparator{})
			for _, b := range data.Sessions {
				title := sessionLabel(b)
				if t := data.Find(b.Task); t != nil {
					title += "  " + t.Title
				} else if b.Ref == "" {
					title += "  未绑定"
				} else {
					title += "  任务已失效"
				}
				items = append(items, ui.MenuItem{Text: title, TestID: "bind-" + b.Key, Checked: func() bool { return selection.Session == b.Key }, OnSelect: func() { a.track("", b.Key) }})
			}
		}
		trigger := ui.Button{Text: label, Icon: lucide.Radio, Variant: ui.ButtonGhost}
		if compact {
			trigger.Text = ""
		}
		return ui.Menu{Trigger: trigger, Label: "跟随来源", TestID: "follow-source", MaxHeight: 340, Children: items}
	})
	mode := ui.Button{Icon: lucide.Layers, Variant: ui.ButtonGhost, TestID: "follow-mode", Label: "切换跟随视图与完整流程",
		TextFunc: func() string {
			if d := s.snapshot.Get(); d != nil && d.Selection.Full {
				return "跟随视图"
			}
			return "完整流程"
		},
		OnPress: func() { s.request.Selection.Full = !s.request.Selection.Full; s.enqueue(true) }}
	if compact {
		mode.TextFunc = nil
	}
	locate := a.action("follow-locate", "定位当前步骤", lucide.LocateFixed, func() {
		if d := s.snapshot.Get(); d != nil && d.Cursor != "" {
			s.selected.Set("")
			s.viewport.FocusNode(d.Cursor)
		}
	})
	locate.Disabled = func() bool { d := s.snapshot.Get(); return d == nil || d.Cursor == "" }
	out := []core.Node{source, mode, locate}
	if compact {
		return append(out, a.action("task-info", "任务详情", lucide.PanelRight, a.showTaskPanel))
	}
	return append(out, a.action("follow-refresh", "刷新任务", lucide.RefreshCw, func() { s.enqueue(true) }))
}

func (a *app) followHeading() core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		if a.live.selected.Get() == "" {
			return a.heading("任务详情")
		}
		return core.Box("flex-row items-center gap-2", a.action("task-overview", "返回任务详情", lucide.ArrowLeft, func() { a.live.selected.Set("") }), a.heading("节点详情"))
	})
}

func (a *app) followInspector() core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		s := &a.live
		data := s.snapshot.Get()
		if data == nil || data.Doc == nil {
			return core.Box("p-4 gap-3", a.heading("实时跟随"), a.caption("可跟随已绑定的 DSH 或 Codex 会话，也可以从项目任务列表选择一个任务。"),
				a.caption("这里只读取任务进度，不会启动或更改会话。"))
		}
		var rows []core.Node
		if n := data.Doc.Node(s.selected.Get()); n != nil {
			rows = a.stepInfo(data, n)
		} else {
			rows = a.taskInfo(data)
		}
		return core.Scroll{Style: ui.FillRest, Children: []core.Node{core.Box("p-4 gap-4", rows...)}}
	})
}

func (a *app) taskInfo(d *follow.Snapshot) []core.Node {
	t := d.Current
	sub := taskStatus(*t)
	if d.Selection.Full {
		sub += " · 完整流程"
	} else {
		sub += " · 跟随视图"
	}
	rows := []core.Node{core.Box("gap-2", ui.Text(t.Title, 16, ui.Semibold, a.colors.Text),
		core.Box("flex-row items-center gap-2", ui.Icon(lucide.Radio, 15, a.colors.Up), ui.Text(sub, 13, ui.Medium, a.colors.Up)),
		a.caption(t.ID))}
	if len(d.Sessions) > 0 {
		var hosts []core.Node
		for _, b := range d.Sessions {
			if b.Task != t.Key {
				continue
			}
			icon := lucide.Monitor
			if d.Selection.Session == b.Key {
				icon = lucide.CircleCheck
			}
			hosts = append(hosts, ui.Button{Text: sessionLabel(b), Icon: icon, Variant: ui.ButtonGhost, TestID: "watch-" + b.Key, OnPress: func() { a.track("", b.Key) }})
		}
		if len(hosts) > 0 {
			rows = append(rows, core.Box("gap-2", a.heading("关联会话"), core.Box("items-start gap-1", hosts...)))
		}
	}
	sources := strings.Join(d.Sources, "、")
	if sources == "" {
		sources = "任务状态与文档"
	}
	rows = append(rows, core.Box("gap-2", a.heading("进度来源"), a.caption(sources)))
	if d.Cursor == "" && !t.Archived && t.Phase != "finish" {
		rows = append(rows, a.caption("尚无明确的当前步骤。阶段提示不计为执行记录。"))
	}
	var steps, docs []core.Node
	for _, n := range d.Doc.Nodes {
		status := d.Status[n.ID]
		icon, tint := lucide.Circle, a.colors.Faint
		switch status {
		case "current":
			icon, tint = lucide.CircleDot, a.colors.Accent
		case "done":
			icon, tint = lucide.FileClock, a.colors.Up
		case "inferred":
			icon, tint = lucide.FileSearch, a.colors.Muted
		case "artifact":
			icon, tint = lucide.FileText, a.colors.Muted
		}
		row := core.Box("flex-row items-center gap-2 py-2 px-2 rounded-lg hover:bg-zinc-400/10", ui.Icon(icon, 16, tint),
			core.Box("flex-1", oneLine(ui.Text(n.Name, 13, ui.Medium, a.colors.Text))))
		if status == "current" {
			row.StyleFunc = ui.Filled(func() core.Color { return ui.Alpha(a.colors.Accent(), 0.11) })
		}
		row.Role, row.Label, row.TestID = core.RoleButton, n.Name, "show-"+n.ID
		row.OnPress = func(core.PressEvent) { a.live.selected.Set(n.ID); a.live.viewport.FocusNode(n.ID) }
		if status == "artifact" {
			docs = append(docs, row)
		} else {
			steps = append(steps, row)
		}
	}
	if len(docs) > 0 {
		rows = append(rows, core.Box("gap-1", a.heading("任务文档"), core.Box("", docs...)))
	}
	rows = append(rows, core.Box("gap-1", a.heading("步骤"), core.Box("", steps...)))
	return rows
}

func (a *app) stepInfo(d *follow.Snapshot, n *workflow.Node) []core.Node {
	rows := []core.Node{ui.Text(n.Name, 16, ui.Semibold, a.colors.Text)}
	if doc, ok := d.Files[n.ID]; ok {
		return append(rows, a.caption(fmt.Sprintf("%s · %.1f KiB", doc.Name, float64(doc.Size)/1024)),
			ui.Text(cmp.Or(doc.Text, "文件为空"), 14, ui.Regular, a.colors.Text))
	}
	state := map[string]string{"current": "当前步骤", "done": "已有记录", "inferred": "根据任务文档或工具信号推断", "pending": "暂无执行记录"}
	rows = append(rows, ui.Text(state[d.Status[n.ID]], 13, ui.Medium, a.colors.Accent))
	if at := d.Observed[n.ID]; at > 0 {
		rows = append(rows, a.caption(time.UnixMilli(at).Local().Format("2006-01-02 15:04:05")))
	}
	rows = append(rows, a.caption(n.Description))
	if n.Prompt != "" {
		rows = append(rows, ui.Text(n.Prompt, 13, ui.Regular, a.colors.Text))
	}
	var related []string
	for _, e := range d.Doc.Edges {
		if e.From != n.ID && e.To != n.ID {
			continue
		}
		id, label := e.To, "后续"
		if e.To == n.ID {
			id, label = e.From, "前置"
		}
		other := d.Doc.Node(id)
		if other == nil {
			continue
		}
		if _, ok := d.Files[id]; ok {
			if !slices.Contains(related, id) {
				related = append(related, id)
			}
			continue
		}
		switch d.Conditions[e] {
		case "pass":
			label += " · 通过"
		case "fail":
			label += " · 未通过"
		}
		rows = append(rows, core.Box("gap-1 items-start", a.caption(label),
			ui.Button{Text: other.Name, Icon: lucide.LocateFixed, Variant: ui.ButtonGhost, TestID: "jump-" + id, OnPress: func() {
				a.live.selected.Set(id)
				a.live.viewport.FocusNode(id)
			}}))
	}
	for _, id := range related {
		rows = append(rows, ui.Button{Text: d.Files[id].Name, Icon: lucide.FileText, Variant: ui.ButtonOutline, OnPress: func() { a.live.selected.Set(id); a.live.viewport.FocusNode(id) }})
	}
	return rows
}
