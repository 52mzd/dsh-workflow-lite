package main

import (
	"path/filepath"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (w *workbench) sidebarButton() core.Node {
	label := "隐藏侧栏"
	if w.sidebarHidden {
		label = "显示侧栏"
	}
	return ui.Button{Icon: lucide.PanelLeft, Label: label, Variant: ui.ButtonGhost, OnPress: w.toggleSidebar, Disabled: w.busy.Get}
}

func (w *workbench) workspaceMenu(brand bool) core.Node {
	folder := "选择工作区"
	if w.root != "" {
		folder = filepath.Base(w.root)
	}
	choices := []core.Node{ui.MenuItem{Text: "打开工作区", Icon: lucide.FolderOpen, OnSelect: w.pick, Disabled: w.busy.Get}}
	for _, path := range w.prefs.Recent {
		choices = append(choices, ui.MenuItem{Text: path, Icon: lucide.Folder, Checked: func() bool { return path == w.root }, OnSelect: func() { w.openWorkspace(path) }, Disabled: w.busy.Get})
	}
	c := w.colors
	face := core.Box("flex-row gap-1 items-center rounded-lg px-2 h-8 hover:bg-slate-400/10",
		ui.Icon(lucide.Folder, 15, c.Muted), single(w.hint(folder)), ui.Icon(lucide.ChevronDown, 13, c.Muted))
	width := core.Pt(156)
	if brand {
		logo := core.Image{Class: "w-10 h-10", Source: core.ImageSource{Data: w.logo}}
		face = core.Box("p-1 flex-row gap-2 rounded-lg items-center hover:bg-slate-400/10", logo,
			core.Box("flex-1 gap-1", w.text(appName, 14), single(w.hint(folder))), ui.Icon(lucide.ChevronsUpDown, 15, c.Muted))
		width = core.Pt(200)
	}
	return ui.Menu{Label: "工作区", Trigger: ui.Button{Style: core.Style{Width: width}, Variant: ui.ButtonGhost}, Face: face, Children: choices, MaxHeight: 380}
}

func (w *workbench) nav(label string, icon glyph, color core.Color, active bool, click func()) core.Node {
	weight := ui.Regular
	class := "flex-row items-center px-3 gap-3 h-9 rounded-[10px] "
	if active {
		class += "bg-white/75 dark:bg-white/10 shadow-sm"
		weight = ui.Semibold
	} else {
		class += "hover:bg-slate-500/10 active:bg-slate-500/20"
	}
	row := core.Box(class, ui.Icon(icon, 18, ui.Fixed(color)), single(ui.Text(label, 14, weight, w.colors.Text)))
	row.Role, row.Label, row.Disabled = core.RoleButton, label, w.busy.Get
	row.OnPress = func(core.PressEvent) {
		if !w.busy.Get() {
			click()
		}
	}
	return row
}

func (w *workbench) sidebar() core.Node {
	open := func(page string) func() { return func() { w.save(func() { w.openPage(page) }) } }
	workflow := func() {
		if w.current != nil {
			w.navigate(edit)
		} else if w.page != create {
			w.navigate(create)
		}
	}
	blue := core.RGB(0x177fff)
	side := core.Box("w-[226px] px-3 pb-3 gap-3",
		core.Box("h-11 flex-row items-center justify-end", w.sidebarButton()),
		w.workspaceMenu(true),
		core.Box("gap-[3px] pt-2",
			w.nav("工作流", lucide.Waypoints, blue, w.page == edit || w.page == create, workflow),
			w.nav("SpecRune 任务", lucide.Layers, core.RGB(0x9661ef), false, open("tasks")),
			w.nav("运行记录", lucide.Clock3, core.RGB(0xef9316), w.page == monitor, func() { w.navigate(monitor) }),
			w.nav("客户端", lucide.MonitorDot, core.RGB(0x0eaaa3), false, open("clients")),
			w.nav("多端接力", lucide.ArrowRightLeft, blue, false, open("flow")),
			w.nav("项目管理", lucide.FolderGit2, blue, false, open("panel"))),
		gap(), rule(),
		core.Box("gap-1",
			w.nav("完整画布", lucide.PanelsTopLeft, w.colors.Muted(), false, func() { w.save(w.canvas) }),
			w.nav("设置", lucide.Settings2, w.colors.Muted(), w.page == settings, func() { w.navigate(settings) })))
	side.StyleFunc = func() core.Style {
		a, b, c := core.RGB(0xe4edf9), core.RGB(0xedf1f7), core.RGB(0xeae8f3)
		if w.cx.Dark() {
			a, b, c = core.RGB(0x212c3e), core.RGB(0x242731), core.RGB(0x292534)
		}
		return core.Style{Gradients: []core.Gradient{core.LinearGradient(155, a, b, c)}}
	}
	return side
}
