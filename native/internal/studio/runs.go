package studio

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// All fields except the CLI job belong to the UI thread. Keep streamed text
// separate from page structure so a running client doesn't reset scrolling.
type runState struct {
	dir             string
	records         []*runner.Run
	job             *core.Signal[*runner.Job]
	selected        *core.Signal[string]
	version, stream *core.Signal[int]
	plan            *runPlan
}

func (a *app) initRuns() {
	s := &a.runs
	s.job = core.NewSignal[*runner.Job](a.cx, nil)
	s.selected = core.NewSignal(a.cx, "")
	s.version = core.NewSignal(a.cx, 0)
	s.stream = core.NewSignal(a.cx, 0)
	if !runner.Available() || a.cx.DataDir() == "" {
		return
	}
	s.dir = filepath.Join(a.cx.DataDir(), "runs")
	records, err := runner.History(s.dir)
	if err != nil {
		a.problem(err)
	}
	for i := range records {
		s.records = append(s.records, &records[i])
	}
	a.cx.Cleanup(func() {
		if j := s.job.GetUntracked(); j != nil {
			j.Cancel()
		}
	})
}

func (a *app) activeJob() *runner.Job {
	if a.runs.job == nil {
		return nil
	}
	return a.runs.job.Get()
}

type runPlan struct {
	request   runner.Request
	questions []workflow.Node
	names     map[string]string
	revision  int
}

func prepareRun(doc *workflow.Document) (*runPlan, error) {
	if doc == nil {
		return nil, errors.New("请先选择工作流。")
	}
	nodes, err := doc.Plan()
	if err != nil {
		return nil, err
	}
	p := &runPlan{names: make(map[string]string)}
	p.request.Name = doc.Name
	parents := make(map[string][]string)
	for _, e := range doc.Edges {
		parents[e.To] = append(parents[e.To], e.From)
	}
	for _, n := range nodes {
		n.Name = cmp.Or(strings.TrimSpace(n.Name), n.ID)
		p.names[n.ID] = n.Name
		switch n.Kind {
		case workflow.Input:
			p.questions = append(p.questions, n)
		case workflow.Step:
			p.request.Steps = append(p.request.Steps, runner.Step{ID: n.ID, Name: n.Name, Prompt: n.Prompt, Pause: n.Pause, DependsOn: parents[n.ID]})
		}
	}
	return p, nil
}

func (p *runPlan) dependencies(s runner.Step) string {
	var names []string
	for _, id := range s.DependsOn {
		names = append(names, p.names[id])
	}
	if len(names) == 0 {
		return ""
	}
	return "依赖 " + strings.Join(names, "、")
}

// Run-specific answers are part of this snapshot, never edits to the template.
func (p *runPlan) answers() string {
	var lines []string
	for _, q := range p.questions {
		lines = append(lines, q.Name+"："+q.Prompt)
	}
	return strings.Join(lines, "\n")
}

func (p *runPlan) preview() string {
	var b strings.Builder
	b.WriteString(p.request.Name)
	if answers := p.answers(); answers != "" {
		b.WriteString("\n\n工作流输入\n" + answers)
	}
	for i, s := range p.request.Steps {
		fmt.Fprintf(&b, "\n\n%d. %s", i+1, s.Name)
		if parents := p.dependencies(s); parents != "" {
			b.WriteString("\n" + parents)
		}
		b.WriteString("\n" + s.Prompt)
		if s.Pause {
			b.WriteString("\n完成这一步后暂停，等用户确认。")
		}
	}
	return b.String()
}

func (a *app) startRun() {
	if a.activeJob() != nil {
		if len(a.runs.records) > 0 {
			a.runs.selected.Set(a.runs.records[0].ID)
		}
		a.page.Set("runs")
		a.notify("请先完成或停止当前运行。")
		return
	}
	p, err := prepareRun(a.lib.doc())
	if err != nil {
		a.problem(err)
		return
	}
	if !a.flush() {
		return
	}
	p.revision = a.revision.GetUntracked()
	p.request.Workspace = a.lib.Folder
	p.request.Engine = a.lib.Engine
	p.request.HistoryDir = a.runs.dir
	a.runs.plan = p
	a.modal.Set("run")
}

func (a *app) confirmRun(p *runPlan) {
	if a.modal.Get() != "run" || p != a.runs.plan || a.activeJob() != nil {
		return
	}
	if p.revision != a.revision.GetUntracked() {
		a.problem(errors.New("工作流或工作区已更改，请重新预览后执行。"))
		a.modal.Set("")
		return
	}
	req := p.request
	if !a.flush() {
		return
	}
	for _, q := range p.questions {
		req.Inputs = append(req.Inputs, runner.Input{ID: q.ID, Name: q.Name, Value: q.Prompt})
	}
	job, err := runner.Start(req, func(snapshot runner.Run) {
		a.cx.Post(func() { a.receiveRun(snapshot) })
	})
	if err != nil {
		a.problem(err)
		return
	}
	a.runs.job.Set(job)
	a.runs.plan = nil
	a.modal.Set("")
	a.page.Set("runs")
}

func (a *app) runDialog(cx *core.Scope) core.Node {
	p := a.runs.plan
	if p == nil {
		return nil
	}
	c := a.colors
	closeDialog := func() { a.modal.Set(""); a.runs.plan = nil }
	title := "执行计划"
	footer := []core.Node{
		ui.Button{Text: "取消", TestID: "run-cancel", Variant: ui.ButtonGhost, OnPress: closeDialog},
		ui.Button{Text: "复制计划", TestID: "copy-plan", Icon: lucide.Copy, Variant: ui.ButtonOutline, OnPress: func() {
			a.cx.SetClipboard(p.preview())
			a.notify("已复制执行计划。")
		}},
	}
	var rows []core.Node
	var lastField *core.Ref
	if runner.Available() {
		title = "确认执行"
		engine := core.NewSignal(cx, p.request.Engine)
		engineError := core.NewSignal[error](cx, nil)
		selectClient := func(key string) {
			path, err := runner.Find(key)
			p.request.Engine, p.request.Executable = key, path
			engine.Set(key)
			engineError.Set(err)
		}
		selectClient(p.request.Engine)
		workspace := core.NewSignal(cx, p.request.Workspace)
		folderError := core.NewSignal(cx, runner.CheckWorkspace(p.request.Workspace))
		choose := func() {
			a.chooseFolder(func() {
				if cx.Disposed() || p != a.runs.plan {
					return
				}
				// Only accept the revision from the folder pick, never unrelated edits.
				if a.revision.GetUntracked() == p.revision+1 {
					p.revision++
				}
				p.request.Workspace = a.lib.Folder
				workspace.Set(a.lib.Folder)
				folderError.Set(runner.CheckWorkspace(a.lib.Folder))
				if lastField != nil {
					lastField.Focus()
				}
			})
		}
		rows = append(rows,
			core.Box("gap-2 rounded-lg bg-zinc-400/10 p-3",
				core.Box("flex-row items-center gap-2",
					core.Box("flex-1", ui.Textf(func() string { return cmp.Or(workspace.Get(), "尚未选择工作区") }, 13, ui.Medium, c.Text)),
					ui.Button{TextFunc: func() string {
						if workspace.Get() == "" {
							return "选择工作区"
						}
						return "更换工作区"
					}, Icon: lucide.FolderOpen, Variant: ui.ButtonOutline, TestID: "run-workspace", OnPress: choose}),
				core.Dynamic(func(*core.Scope) core.Node {
					if problem := folderError.Get(); problem != nil && workspace.Get() != "" {
						return ui.Text(problem.Error(), 12, ui.Regular, c.Danger)
					}
					return nil
				}),
				core.Box("flex-row items-center gap-2", a.caption("本次执行客户端"), ui.Spacer{}, clientSelector("run-engine", engine.Get, selectClient)),
				core.Dynamic(func(*core.Scope) core.Node {
					if err := engineError.Get(); err != nil {
						return ui.Text(err.Error(), 12, ui.Regular, c.Danger)
					}
					return nil
				})),
			ui.Text("客户端将以只读模式逐步运行。每步仅接收上游输入和结果，可能产生模型费用。输出保存在本机。", 13, ui.Regular, c.Muted))
		footer = append(footer, ui.Button{Text: "确认执行", TestID: "run-confirm", Icon: lucide.Play, Disabled: func() bool { return engineError.Get() != nil || folderError.Get() != nil }, OnPress: func() { a.confirmRun(p) }})
	} else {
		rows = append(rows, ui.Text("此设备可以预览和复制计划。请在桌面版运行本机客户端。", 13, ui.Regular, c.Muted))
	}
	for i := range p.questions {
		q := &p.questions[i]
		fields := []core.Node{ui.Text(q.Name, 14, ui.Semibold, c.Text)}
		if q.Description != "" {
			fields = append(fields, ui.Text(q.Description, 12, ui.Regular, c.Muted))
		}
		field := new(core.Ref)
		fields = append(fields, ui.Input{Ref: field, OnFocus: func() { lastField = field }, Label: q.Name, TestID: "answer-" + q.ID, DefaultValue: q.Prompt, Multiline: true, Style: core.Style{Height: core.Pt(60)}, Placeholder: "填写本次运行的内容", OnChange: func(value string) { q.Prompt = value }})
		rows = append(rows, core.Box("gap-1", fields...))
	}
	for i, s := range p.request.Steps {
		label := fmt.Sprintf("%d. %s", i+1, s.Name)
		if s.Pause {
			label += "  ·  完成后微停"
		}
		parts := []core.Node{ui.Text(label, 14, ui.Semibold, c.Text)}
		if parents := p.dependencies(s); parents != "" {
			parts = append(parts, ui.Text(parents, 12, ui.Regular, c.Muted))
		}
		parts = append(parts, ui.Text(s.Prompt, 13, ui.Regular, c.Muted))
		rows = append(rows, core.Box("gap-1", parts...))
	}
	body := core.Scroll{StyleFunc: func() core.Style { return core.Style{MaxHeight: core.Pt(max(90, cx.Env().Window().Height*0.5))} }, Children: []core.Node{core.Box("gap-4", rows...)}}
	return ui.Dialog{Title: title, Description: p.request.Name, TestID: "plan-dialog", Open: func() bool { return a.modal.Get() == "run" },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		}, Children: []core.Node{body}, Footer: footer}
}

func (a *app) receiveRun(next runner.Run) {
	s := &a.runs
	if len(s.records) == 0 || s.records[0].ID != next.ID {
		s.records = append([]*runner.Run{&next}, s.records...)
		s.selected.Set(next.ID)
		bump(s.version)
	} else {
		current := s.records[0]
		structure := current.Status != next.Status || current.Index != next.Index
		*current = next
		if structure {
			bump(s.version)
		} else {
			bump(s.stream)
		}
	}
	if !next.Active() {
		s.job.Set(nil)
	}
	if next.Status != "running" && a.page.Get() != "runs" {
		a.notify(next.Name + " · " + runLabel(next.Status))
	}
}

func runLabel(status string) string {
	switch status {
	case "pending":
		return "待执行"
	case "running":
		return "运行中"
	case "waiting":
		return "等待确认"
	case "finished":
		return "已完成"
	case "failed":
		return "执行失败"
	case "stopped":
		return "已停止"
	case "interrupted":
		return "已中断"
	}
	return status
}

func (a *app) runPage(cx *core.Scope) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		s, c := &a.runs, a.colors
		s.version.Get()
		if len(s.records) == 0 {
			info := "执行工作流后，可在这里查看每一步的输出。"
			if !runner.Available() {
				info = "本机客户端只支持桌面端。可在编辑器中预览或复制计划。"
			}
			return core.Box("flex-1 items-center justify-center gap-3 p-6",
				ui.Icon(lucide.Clock3, 32, c.Muted), ui.Text("暂无运行记录", 18, ui.Semibold, c.Text),
				ui.Text(info, 13, ui.Regular, c.Muted), ui.Button{Text: "返回工作流", OnPress: func() { a.page.Set("editor") }})
		}
		compact := a.compact.Get() || cx.Env().Window().Width < 924 && a.sidebar.Get()
		var selected *runner.Run
		if !compact {
			selected = s.records[0]
		}
		for _, r := range s.records {
			if r.ID == s.selected.Get() {
				selected = r
				break
			}
		}
		if compact && selected != nil {
			return a.runDetails(selected, true)
		}
		var entries []core.Node
		for _, r := range s.records {
			class := "rounded-lg gap-1 px-3 py-3 hover:bg-zinc-400/10"
			if r == selected {
				class = "rounded-lg gap-1 px-3 py-3 bg-blue-500/10"
			}
			name := ui.Text(r.Name, 14, ui.Semibold, c.Text)
			name.MaxLines = 1
			stamp := time.UnixMilli(r.Started).Format("01-02 15:04")
			item := core.Box(class, name, ui.Text(runLabel(r.Status)+"  ·  "+stamp, 12, ui.Regular, c.Muted))
			item.Role, item.Label, item.TestID = core.RoleButton, r.Name, "history-"+r.ID
			item.OnPress = func(core.PressEvent) { s.selected.Set(r.ID) }
			entries = append(entries, item)
		}
		list := core.Scroll{Style: ui.FillRest, Children: []core.Node{core.Box("p-3 gap-1", entries...)}}
		if compact {
			return list
		}
		return core.Box("flex-1 flex-row", core.Box("w-[230px]", list), core.Box("w-px bg-zinc-400/20"), a.runDetails(selected, false))
	})
}

func (a *app) runDetails(r *runner.Run, compact bool) core.Node {
	c := a.colors
	var header, body []core.Node
	if compact {
		header = append(header, ui.Button{Icon: lucide.ChevronLeft, Label: "返回列表", TestID: "history-back", Variant: ui.ButtonGhost, OnPress: func() { a.runs.selected.Set("") }})
	}
	name := ui.Text(r.Name, 16, ui.Semibold, c.Text)
	name.MaxLines = 1
	header = append(header, core.Box("flex-1 gap-1", name, ui.Text(runLabel(r.Status)+"  ·  "+r.Engine, 12, ui.Regular, c.Muted)))
	if j := a.activeJob(); r.Active() && j != nil && r == a.runs.records[0] {
		header = append(header, ui.Button{Text: "停止", TestID: "stop-run", Variant: ui.ButtonDanger, OnPress: func() {
			a.cx.ShowAlert(core.AlertConfig{Title: "停止运行？", Message: "当前执行会中断，已完成步骤的输出会保留。", Cancelable: true, Actions: []core.AlertAction{{Label: "取消", Role: core.AlertCancel}, {Label: "停止", Role: core.AlertDestructive}}}, func(i int) {
				if i == 1 {
					j.Cancel()
				}
			})
		}})
		if r.Status == "waiting" {
			action := "确认并继续"
			if r.Index+1 == len(r.Steps) {
				action = "确认完成"
			}
			header = append(header, ui.Button{Text: action, TestID: "continue-run", OnPress: j.Continue})
		}
	}
	body = append(body, ui.Text(time.UnixMilli(r.Started).Format("2006-01-02 15:04:05")+"  ·  "+r.Workspace, 12, ui.Regular, c.Muted))
	if r.Error != "" {
		body = append(body, ui.Text(r.Error, 14, ui.Regular, c.Danger))
	}
	for i, s := range r.Steps {
		ink := c.Muted
		switch s.Status {
		case "failed":
			ink = c.Danger
		case "finished":
			ink = c.Up
		case "running", "waiting":
			ink = c.Accent
		}
		row := core.Box("flex-row items-center gap-2",
			core.Box("flex-1", ui.Text(fmt.Sprintf("%d. %s", i+1, s.Name), 14, ui.Semibold, c.Text)),
			ui.Text(runLabel(s.Status), 12, ui.Medium, ink))
		parts := []core.Node{row}
		if s.Status != "pending" {
			out := ui.Textf(func() string {
				a.runs.stream.Get()
				if r.Steps[i].Status == "running" && r.Steps[i].Output == "" {
					return "正在等待客户端输出…"
				}
				return r.Steps[i].Output
			}, 14, ui.Regular, c.Text)
			out.Selectable = core.SelectableOn
			out.TestID = "output-" + s.ID
			parts = append(parts, out)
		}
		body = append(body, core.Box("p-4 rounded-xl gap-3 bg-zinc-400/10", parts...))
	}
	if r.Output != "" {
		body = append(body, ui.Button{Text: "复制输出", Icon: lucide.Copy, Variant: ui.ButtonOutline, OnPress: func() { a.cx.SetClipboard(r.Output); a.notify("已复制输出。") }})
	}
	return core.Box("flex-1", core.Box("flex-row items-center gap-2 p-4", header...), core.Scroll{Style: ui.FillRest, Children: []core.Node{core.Box("px-4 pb-6 gap-4", body...)}})
}
