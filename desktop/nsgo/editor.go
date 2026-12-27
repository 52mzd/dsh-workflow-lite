package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (w *workbench) studioHeader(g *graph) core.Node {
	row := []core.Node{}
	if w.sidebarHidden {
		row = append(row, w.sidebarButton())
	}
	row = append(row, w.text("工作流", 15), w.workspaceMenu(false), gap(), w.hint("执行客户端"))

	host := w.engine.Get
	fixed := ""
	if g != nil {
		settings, _ := g.document["settings"].(map[string]any)
		if settings["model"] != nil {
			fixed, _ = g.launchHost("codex")
			if fixed != "" {
				host = func() string { return fixed }
			}
		}
	}
	segment := core.Box("flex-row p-[3px] bg-zinc-500/10 dark:bg-zinc-950 rounded-[10px]")
	for _, key := range []string{"dsh", "codex"} {
		item := core.Box("h-7 px-2 justify-center items-center rounded-lg", ui.Text(engineName(key), 13, ui.Medium, w.colors.Text))
		item.Label, item.Role = engineName(key), core.RoleButton
		item.TestID = "client-" + key
		item.ClassFunc = func() string {
			if host() == key {
				return "bg-white dark:bg-zinc-700 shadow-sm"
			}
			return "hover:bg-zinc-400/10"
		}
		item.Disabled = func() bool { return w.busy.Get() || fixed != "" }
		item.OnPress = func(core.PressEvent) {
			if fixed == "" && !w.busy.Get() {
				w.engine.Set(key)
			}
		}
		segment.Children = append(segment.Children, item)
	}
	row = append(row, segment)
	return core.Box("h-[57px] flex-row items-center gap-3 px-5 bg-[#fafbfc] dark:bg-zinc-900", row...)
}

func (w *workbench) workflowsMenu() core.Node {
	name := w.current.Name
	choices := []core.Node{ui.MenuItem{Text: "新建工作流", Icon: lucide.Plus, TestID: "new-workflow", OnSelect: func() { w.navigate(create) }, Disabled: w.busy.Get}, ui.MenuSeparator{}}
	for _, e := range w.entries {
		choices = append(choices, ui.MenuItem{Text: e.Name, Icon: lucide.Workflow, Checked: func() bool { return e.Name == name }, Disabled: w.busy.Get,
			OnSelect: func() { w.save(func() { w.load(e.Name) }) }})
	}
	return ui.Menu{Label: "切换工作流", TestID: "workflow-menu", Children: choices, MaxHeight: 400,
		Trigger: ui.Button{Variant: ui.ButtonGhost, Style: core.Style{Width: core.Pt(116)}},
		Face: core.Box("h-7 px-1 flex-row items-center gap-1 rounded-lg hover:bg-zinc-400/10",
			single(w.text(name, 13)), ui.Icon(lucide.ChevronDown, 14, w.colors.Muted))}
}

func toolbar(nodes ...core.Node) core.Node {
	return core.Box("h-10 flex-row items-center gap-1 px-[6px] bg-white dark:bg-zinc-900 rounded-xl shadow-md", nodes...)
}

func (w *workbench) boardToolbar(g *graph, library bool) core.Node {
	c := w.colors
	toggle := ui.Button{Label: "步骤库", TestID: "toggle-library", Icon: lucide.PanelLeft, Variant: ui.ButtonGhost, OnPress: w.toggleLibrary}
	if library {
		toggle.Variant = ui.ButtonTinted
	} else {
		toggle.OnPress = func() {
			w.libraryHidden = false
			if w.compactBoard() {
				w.inspector = false
			}
			w.redraw()
		}
	}
	picker := toolbar(
		ui.Button{Label: "新建工作流", Icon: lucide.Plus, Variant: ui.ButtonGhost, OnPress: func() { w.navigate(create) }, Disabled: w.busy.Get},
		toggle, core.Box("h-4 w-px bg-zinc-200 dark:bg-zinc-700"), w.workflowsMenu(),
		core.Box("items-center flex-row gap-1 pr-1",
			core.View{Class: "w-[7px] h-[7px] rounded-full", StyleFunc: func() core.Style {
				if w.dirty.Get() {
					return core.Style{Background: c.Warn()}
				}
				return core.Style{Background: c.Up()}
			}},
			ui.Textf(func() string {
				if w.dirty.Get() {
					return "未保存"
				}
				return "已保存"
			}, 12, ui.Regular, c.Muted)))
	run := ui.Button{Text: "执行", Icon: lucide.Play, TestID: "launch", Variant: ui.ButtonTinted, OnPress: w.run,
		Disabled: func() bool { return w.busy.Get() || g.NodeCount == 0 }}
	if _, err := g.launchHost("codex"); err != nil {
		run.Text, run.OnPress = "在画布中执行", func() { w.save(w.canvas) }
	} else if w.root == "" {
		run.Text, run.Icon = "选择工作区", lucide.FolderOpen
	}
	edit := toolbar(ui.Icon(lucide.Pencil, 14, c.Accent), ui.Text("编辑", 13, ui.Medium, c.Accent),
		ui.Button{Label: "收起编辑面板", Variant: ui.ButtonGhost, Icon: lucide.Eye, TestID: "focus-canvas", OnPress: func() {
			if w.inspector || !w.libraryHidden {
				w.inspector = false
				w.libraryHidden = true
			} else {
				w.libraryHidden = false
			}
			w.redraw()
		}})
	actions := toolbar(ui.Button{Icon: lucide.RotateCcw, Label: "重新载入", Variant: ui.ButtonGhost, Disabled: w.busy.Get, OnPress: w.reload},
		ui.Button{Icon: lucide.Save, Text: "保存", Label: "保存", Variant: ui.ButtonGhost, TestID: "save", Disabled: func() bool { return w.busy.Get() || !w.dirty.Get() }, OnPress: func() { w.save(nil) }},
		core.Box("h-4 w-px bg-zinc-200 dark:bg-zinc-700"),
		ui.Button{Icon: lucide.PanelsTopLeft, Label: "完整画布", TestID: "open-canvas", Variant: ui.ButtonGhost, Disabled: w.busy.Get, OnPress: func() { w.save(w.canvas) }})
	return core.Box("flex-row gap-2 items-center", picker, edit, gap(), actions, toolbar(run))
}

func (w *workbench) compactBoard() bool {
	width := w.cx.Env().Window().Width
	if !w.sidebarHidden {
		width -= 227
	}
	return width < 942
}

// Preserve space for the cards on smaller displays. The library returns as
// soon as the inspector is dismissed, unless the user explicitly hid it.
func (w *workbench) editorPage(cx *core.Scope) core.Node {
	g := w.current
	inspect := w.inspector && len(g.Steps) > 0
	library := !w.libraryHidden && (!inspect || !w.compactBoard())
	nodes := []core.Node{}
	if library {
		nodes = append(nodes, w.stepLibrary(g))
	}
	nodes = append(nodes, w.board(cx, g))
	if inspect {
		nodes = append(nodes, w.inspectorPanel(g))
	}
	return core.Box("flex-1", w.studioHeader(g), rule(),
		core.Box("flex-1 p-3 gap-2 bg-[#f4f6fa] dark:bg-[#1b1e25]", w.grid(), w.boardToolbar(g, library),
			core.Box("flex-1 flex-row gap-2", nodes...)))
}

// Extend the dot pattern behind floating panels, including the empty state.
func (w *workbench) grid() core.Node {
	return core.Canvas{Class: "absolute inset-0", Draw: func(d *core.Drawing, size core.Size) {
		color := core.RGB(0xcfd6e2)
		if w.cx.Dark() {
			color = core.RGB(0x374051)
		}
		d.SetFillColor(color).BeginPath()
		for x := float32(8); x < float32(size.Width); x += 16 {
			for y := float32(8); y < float32(size.Height); y += 16 {
				d.Rect(x, y, 1, 1)
			}
		}
		d.Fill()
	}}
}
