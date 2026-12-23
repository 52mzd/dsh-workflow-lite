// Package studio owns the window and editor session. The document, execution
// engine and canvas have independent APIs and no dependency on this package.
package studio

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const appName = "SpecRune"

type symbol = func() *core.SVG

func libraryMessage(message string) core.Node {
	return core.Box("flex-1 p-10 justify-center items-center", core.Text{Content: message})
}

func editorRoot(cx *core.Scope) core.Node {
	cx.SetLocale("zh-Hans")
	cx.SetTitle(appName)
	ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto, System: ui.SystemAuto})
	store := cx.Storage()
	l, err := loadLibrary(store)
	if err != nil {
		return libraryMessage(err.Error())
	}
	a := newApp(cx, store, l)
	a.initRuns()
	a.menus()
	desktop.OnQuitRequest(cx, a.quitting)
	return a.window()
}

func oneLine(t core.Text) core.Text       { t.MaxLines = 1; t.Style.FlexShrink = core.Shrink(1); return t }
func (a *app) caption(s string) core.Text { return ui.Text(s, 12, ui.Regular, a.colors.Muted) }
func (a *app) heading(s string) core.Text { return ui.Text(s, 14, ui.Semibold, a.colors.Text) }
func (a *app) action(id, label string, icon symbol, do func()) ui.IconButton {
	return ui.IconButton{TestID: id, Label: label, Icon: icon, Size: 32, IconSize: 17, OnPress: do}
}

func (a *app) window() core.Node {
	return core.Box("w-full h-full", core.Dynamic(func(cx *core.Scope) core.Node {
		// Keep anchored menus in the same coordinate space as the canvas.
		// Dialogs and the toast host below still belong to the whole window.
		cx.Confine()
		editing := a.page.Get() == "editor"
		following := a.page.Get() == "follow"
		compact := a.compact.Get()
		title := []core.Node{a.title()}
		var body core.Node
		var actions []core.Node
		if editing {
			body = core.Dynamic(func(*core.Scope) core.Node { return a.board() })
			actions = a.tools(compact)
		} else if following {
			body = a.followBoard()
			actions = a.followTools(compact)
		} else {
			body = a.runPage(cx)
			if a.lib.doc() != nil {
				actions = []core.Node{ui.Button{Text: "返回画布", Icon: lucide.ArrowLeft, Variant: ui.ButtonGhost, OnPress: func() { a.page.Set("editor") }}}
			}
		}
		if compact {
			leading := []core.Node{a.action("browse", "资料库", lucide.PanelLeft, func() { a.modal.Set("sidebar") })}
			return ui.PlainShell{Leading: append(leading, title...), Actions: actions, Content: []core.Node{body}}
		}
		shell := ui.SidebarShell{
			Variant: ui.SidebarShellInset, TestID: "studio", Open: a.sidebar.Get, OnOpenChange: a.sidebar.Set,
			MinWidth: 196, DefaultWidth: 238, MaxWidth: 360, ToggleLabel: "显示或隐藏资料库", ResizeLabel: "调整资料库宽度",
			SidebarActions: []core.Node{a.action("new", "新建工作流", lucide.SquarePen, a.newDocument)},
			Sidebar:        []core.Node{a.sources(cx)}, SidebarFooter: []core.Node{a.footer()},
			Header: title, Actions: actions, Content: []core.Node{body},
		}
		if following {
			shell.RightOpen, shell.OnRightOpenChange = a.live.right.Get, a.live.right.Set
			shell.RightDefaultWidth, shell.RightMinWidth, shell.RightMaxWidth = 310, 250, 520
			shell.RightToggleLabel, shell.RightResizeLabel = "显示或隐藏任务详情", "调整任务详情宽度"
			shell.RightHeader = []core.Node{a.followHeading()}
			shell.Right = []core.Node{a.followInspector()}
		} else if editing {
			shell.RightOpen = a.right.Get
			shell.OnRightOpenChange = a.right.Set
			shell.RightDefaultWidth, shell.RightMinWidth, shell.RightMaxWidth = 288, 248, 418
			shell.RightToggleLabel, shell.RightResizeLabel = "显示或隐藏检查器", "调整检查器宽度"
			shell.RightHeader = []core.Node{a.panelTitle()}
			shell.Right = []core.Node{a.panel()}
		}
		return shell
	}), core.Dynamic(a.dialog), ui.Toasts{Toaster: a.toasts, CloseLabel: "关闭"})
}

func (a *app) title() core.Node {
	if a.page.Get() == "follow" {
		return a.followTitle()
	}
	if a.page.Get() == "runs" {
		return a.heading("运行记录")
	}
	label := ui.Textf(func() string {
		if d := a.doc(); d != nil {
			return d.Name
		}
		return "工作流"
	}, 15, ui.Semibold, a.colors.Text)
	hint := ui.Textf(func() string {
		d := a.doc()
		if d == nil {
			return "本机资料库"
		}
		if a.failed.Get() {
			return "未保存 · 请重试或导出"
		}
		if a.dirty.Get() {
			return "正在保存…"
		}
		return fmt.Sprintf("%d 个节点 · %d 条连线", len(d.Nodes), len(d.Edges))
	}, 11, ui.Regular, a.colors.Muted)
	return core.Box("flex-1 gap-[1px] justify-center", oneLine(label), oneLine(hint))
}

func (a *app) tools(small bool) []core.Node {
	var out []core.Node
	if !small {
		undo := a.action("undo", "撤销", lucide.Undo2, func() { a.restore(false) })
		redo := a.action("redo", "重做", lucide.Redo2, func() { a.restore(true) })
		undo.Disabled = func() bool { a.revision.Get(); return !a.current.history.CanUndo() }
		redo.Disabled = func() bool { a.revision.Get(); return !a.current.history.CanRedo() }
		group := core.Box("flex-row items-center rounded-full px-1 gap-1", undo, redo)
		group.StyleFunc = func() core.Style { return ui.FinOf(a.cx).Glass().Style().Merge(core.Style{CornerRadius: 18}) }
		out = append(out, group)
	}
	run := a.action("run", "运行工作流", lucide.Play, a.startRun)
	if !runner.Available() {
		run.Label, run.Icon = "预览计划", lucide.ListChecks
	}
	run.Variant = ui.IconButtonPrimary
	run.Disabled = func() bool { d := a.doc(); return d == nil || len(d.Nodes) == 0 }
	return append(out, a.addMenu(small), a.documentMenu(small), run)
}

func (a *app) addMenu(small bool) core.Node {
	if small {
		return a.action("add", "添加节点", lucide.Plus, func() {
			if a.lib.doc() == nil {
				a.newDocument()
				return
			}
			a.selected.Set("")
			a.showRight()
		})
	}
	var items []core.Node
	for _, p := range presets {
		if p.key == "scan" {
			items = append(items, ui.MenuSeparator{})
		}
		items = append(items, ui.MenuItem{Text: p.title, Icon: p.icon, TestID: "quick-" + p.key, OnSelect: func() {
			a.insertPreset(p.key)
		}})
	}
	return ui.Menu{Label: "添加节点", TestID: "add", Trigger: ui.Button{Icon: lucide.Plus, Variant: ui.ButtonGhost}, Children: items}
}

func (a *app) sources(cx *core.Scope) core.Node {
	query := core.NewSignal(cx, "")
	prompt := "搜索工作流"
	if a.page.Get() == "follow" {
		prompt = "搜索任务和工作流"
	}
	search := ui.Input{TestID: "search", Label: prompt, Placeholder: prompt, Value: query.Get, OnChange: query.Set,
		Style: core.Style{Height: core.Pt(32), CornerRadius: 11}}
	menu := ui.Sidebar{TestID: "library", Selected: func() string {
		if a.page.Get() == "follow" {
			if data := a.live.snapshot.Get(); data != nil && data.Current != nil {
				return "task/" + data.Current.Key
			}
			return "follow"
		}
		if a.page.Get() == "runs" {
			return "runs"
		}
		return a.identity.Get()
	}, OnSelect: func(id string) {
		if id == "follow" || strings.HasPrefix(id, "task/") {
			a.openFollow(id)
			return
		}
		if id == "runs" {
			a.modal.Set("")
			a.page.Set("runs")
			return
		}
		a.open(id)
	}, SectionsFunc: func() []ui.SidebarSection {
		a.catalog.Get()
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		nav := ui.SidebarSection{Items: []ui.SidebarItem{
			{ID: "follow", TestID: "follow", Text: "SpecRune 任务", Icon: lucide.Orbit, IconTint: a.colors.Accent},
			{ID: "runs", TestID: "history", Text: "运行记录", Icon: lucide.Clock3, IconTint: a.colors.Muted},
		}}
		flows := ui.SidebarSection{Title: "我的工作流", Collapsible: true}
		for _, d := range a.lib.Documents {
			if !strings.Contains(strings.ToLower(d.Name), q) {
				continue
			}
			flows.Items = append(flows.Items, ui.SidebarItem{ID: d.ID, Text: d.Name, Icon: lucide.Workflow, TestID: "workflow-" + d.ID})
		}
		if len(flows.Items) == 0 {
			if q == "" {
				flows.Note = a.caption("尚未创建工作流")
			} else {
				flows.Note = a.caption("暂无匹配的工作流")
			}
		}
		if !runner.Available() {
			return []ui.SidebarSection{flows}
		}
		if a.page.Get() == "follow" {
			sections := append([]ui.SidebarSection{nav}, a.taskSections(q)...)
			return append(sections, flows)
		}
		return []ui.SidebarSection{nav, flows}
	}}
	return core.Box("flex-1", core.Box("px-3 pb-2", search), menu,
		core.Box("p-2", ui.SidebarButton{Icon: lucide.FileDown, Text: "导入工作流", TestID: "import", OnPress: a.importDocument}))
}

func (a *app) footer() core.Node {
	c := a.colors
	settings := a.action("settings", "设置", lucide.Settings2, func() { a.modal.Set("settings") })
	if !runner.Available() {
		return core.Box("flex-row flex-1 items-center px-2", a.caption("本机资料库"), ui.Spacer{}, settings)
	}
	workspace := core.Box("flex-1 h-10 rounded-xl hover:bg-zinc-400/10 px-2 gap-2 flex-row items-center",
		ui.Icon(lucide.FolderOpen, 18, c.Muted), core.Box("flex-1", oneLine(ui.Textf(func() string {
			a.revision.Get()
			if a.lib.Folder == "" {
				return "选择工作区"
			}
			return filepath.Base(a.lib.Folder)
		}, 13, ui.Medium, c.Text))))
	workspace.Role, workspace.Label, workspace.TestID = core.RoleButton, "选择工作区", "workspace"
	workspace.OnPress = func(core.PressEvent) { a.chooseFolder(nil) }
	return core.Box("flex-row flex-1 items-center", workspace, settings)
}

func (a *app) documentMenu(small bool) core.Node {
	absent := func() bool { return a.identity.Get() == "" }
	items := []core.Node{
		ui.MenuItem{Text: "新建工作流", Icon: lucide.FilePlus, OnSelect: a.newDocument},
		ui.MenuItem{Text: "重新命名", Icon: lucide.Pencil, OnSelect: func() { a.modal.Set("rename") }, Disabled: absent},
		ui.MenuItem{Text: "制作副本", Icon: lucide.Copy, OnSelect: a.duplicate, Disabled: absent},
		ui.MenuSeparator{},
		ui.MenuItem{Text: "导入工作流", Icon: lucide.FileDown, OnSelect: a.importDocument},
		ui.MenuItem{Text: "导出为 JSON", Icon: lucide.FileOutput, OnSelect: func() { a.export(false) }, Disabled: absent},
		ui.MenuItem{Text: "导出为原版工作流", Icon: lucide.ArrowUpRight, OnSelect: func() { a.export(true) }, Disabled: absent},
		ui.MenuSeparator{},
		ui.MenuItem{Text: "删除工作流", Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: a.removeDocument, Disabled: absent},
	}
	if small {
		items = append([]core.Node{
			ui.MenuItem{Text: "撤销", Icon: lucide.Undo2, OnSelect: func() { a.restore(false) }},
			ui.MenuItem{Text: "重做", Icon: lucide.Redo2, OnSelect: func() { a.restore(true) }}, ui.MenuSeparator{},
		}, items...)
	}
	return ui.Menu{Label: "工作流操作", TestID: "document-menu", Trigger: ui.Button{Icon: lucide.Ellipsis, Variant: ui.ButtonGhost}, Children: items}
}

func (a *app) emptyLibrary() core.Node {
	return core.Box("flex-1 items-center justify-center gap-4", ui.Icon(lucide.Workflow, 38, a.colors.Muted),
		a.heading("还没有工作流"),
		ui.Button{Text: "新建工作流", Icon: lucide.Plus, OnPress: a.newDocument}, ui.Button{Text: "导入工作流", Variant: ui.ButtonGhost, OnPress: a.importDocument})
}

func (a *app) menus() {
	if !desktop.IsAvailable(a.cx) {
		return
	}
	type item = desktop.MenuItem
	a.cx.SetApplicationMenu([]item{
		{Label: appName, Items: []item{{Role: desktop.MenuAbout}, {Label: "设置…", Shortcut: "mod+,", OnSelect: func() { a.modal.Set("settings") }}, {Separator: true}, {Role: desktop.MenuHide}, {Role: desktop.MenuHideOthers}, {Role: desktop.MenuShowAll}, {Separator: true}, {Role: desktop.MenuQuit}}},
		{Label: "文件", Items: []item{{Label: "新建工作流…", Shortcut: "mod+n", OnSelect: a.newDocument}, {Label: "导入工作流…", Shortcut: "mod+o", OnSelect: a.importDocument}, {Label: "保存", Shortcut: "mod+s", OnSelect: func() {
			if a.flush() {
				a.notify("已保存到本机")
			}
		}}, {Label: "导出为 JSON…", Shortcut: "mod+shift+s", OnSelect: func() {
			if a.page.Get() == "editor" {
				a.export(false)
			}
		}}, {Role: desktop.MenuClose}}},
		{Label: "编辑", Items: []item{{Role: desktop.MenuUndo, OnSelect: func() { a.restore(false) }}, {Role: desktop.MenuRedo, OnSelect: func() { a.restore(true) }}, {Separator: true}, {Role: desktop.MenuCut}, {Role: desktop.MenuCopy}, {Role: desktop.MenuPaste}, {Role: desktop.MenuSelectAll}, {Role: desktop.MenuDelete, Shortcut: "backspace", When: core.MenuNotEditing, OnSelect: func() {
			if a.modal.Get() == "" {
				a.deleteNode()
			}
		}}}},
		{Label: "窗口", Items: []item{{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}, {Role: desktop.MenuToggleFullScreen}, {Label: "适应全图", Shortcut: "mod+0", When: core.MenuNotEditing, OnSelect: func() {
			if a.page.Get() == "follow" {
				a.live.viewport.Fit()
			} else {
				a.current.viewport.Fit()
			}
		}}}},
	})
}
