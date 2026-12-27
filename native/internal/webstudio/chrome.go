//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/desktopui"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Only presentation metadata crosses back from React. Sidebar clicks send
// intents to the editor, which can veto navigation while a save is pending.
// Workspace changes always go through the trusted project registry.
type chromeState struct {
	Tools                                               []toolbarItem
	Root, Page, Title, Subtitle, Host                   string
	Ring, Eclipse                                       bool
	Busy, Running, Back, Definition, Full, Auto, Linked bool
	Active, Selected, Waiting                           string
	Recent, Templates                                   []string
}

func (w *Window) send(action, value string) {
	if w.closing != nil {
		return
	}
	data, _ := json.Marshal(map[string]string{"event": "studio-action", "action": action, "value": value})
	w.view.PostMessage(string(data))
}

func (w *Window) action(name string) func() {
	return w.workspaceAction(func() { w.send(name, "") })
}

// Keep the platform WebView mounted across page, sidebar and toolbar changes.
func (w *Window) shell(cx *core.Scope, view core.WebView) core.Node {
	ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto, System: ui.SystemAuto})
	w.chrome = core.NewSignalFunc(cx, chromeState{Root: w.ws.path, Host: w.engine, Title: "工作台", Page: "home"}, func(a, b chromeState) bool { return reflect.DeepEqual(a, b) })
	storage := cx.Storage()
	collapsed, _ := storage.GetItem("studio.collapsed")
	open := core.NewSignal(cx, collapsed != "true")
	ring := core.NewMemo(cx, func() bool { return w.chrome.Get().Ring })
	setOpen := func(next bool) {
		if ring.Get() || w.chrome.Get().Eclipse {
			return
		}
		open.Set(next)
		_ = storage.SetItem("studio.collapsed", strconv.FormatBool(!next))
	}
	width := core.NewSignal(cx, core.Points(222))
	sidebarWidth := func() core.Points { return min(width.Get(), max(198, cx.Env().Window().Width-680)) }
	dialog, showSearch := w.searchDialog(cx)
	showSearch = w.workspaceAction(showSearch)
	w.showSearch = showSearch
	w.menus(cx, showSearch, w.workspaceAction(func() { setOpen(!open.Get()) }))
	colors := ui.ColorsOf(cx)
	title := ui.Textf(func() string { return w.chrome.Get().Title }, 15, ui.Semibold, colors.Text)
	title.MaxLines = 1
	title.Style.FlexShrink = core.Shrink(1)
	subtitle := ui.Textf(func() string { return w.chrome.Get().Subtitle }, 13, ui.Regular, colors.Muted)
	subtitle.MaxLines = 1
	subtitle.Style.FlexShrink = core.Shrink(2)
	breadcrumb := core.Show{When: func() bool {
		s := w.chrome.Get()
		return s.Subtitle != "" && s.Page != "home"
	}, Then: func(*core.Scope) core.Node {
		return core.Box("flex-row items-center gap-2 min-w-0 shrink", ui.Icon(lucide.ChevronRight, 13, colors.Muted), subtitle)
	}}
	heading := core.Box("flex-1 min-w-0 flex-row items-center gap-2 pl-1", title, breadcrumb)
	search := core.Box("px-[12px] pb-3 pt-1", ui.SidebarButton{Variant: ui.SidebarButtonField, Icon: lucide.Search, Text: "快速打开", Shortcut: "mod+k", OnPress: showSearch, TestID: "search"})
	shell := ui.SidebarShell{
		ChromeStyle: func() core.Style { return chromeStyle(cx) },
		Variant:     ui.SidebarShellInset, TestID: "workspace-shell", Open: open.Get, OnOpenChange: setOpen, ToggleLabel: "显示或隐藏侧栏",
		DefaultWidth: 222, MinWidth: 198, MaxWidth: 320, ResizeLabel: "调整侧栏宽度", Width: sidebarWidth, OnWidthChange: width.Set,
		SidebarActions: []core.Node{titleBarDrag(cx), ui.IconButton{Label: "打开工作区", Icon: lucide.FolderOpen, Shortcut: "mod+o", OnPress: w.action("choose")}},
		Sidebar:        []core.Node{sidebarItems(cx, w.projectButton(cx), search, w.navigation(cx))},
		SidebarFooter: []core.Node{core.Box("flex-1",
			ui.SidebarButton{Text: "桌面监控", Icon: lucide.Monitor, TestID: "show-launcher", Selected: w.launcherExpanded, OnPress: w.showLauncher},
			ui.SidebarButton{Text: "设置", Icon: lucide.Settings, Shortcut: "mod+,", Selected: func() bool { return w.chrome.Get().Page == "settings" }, OnPress: w.action("settings")},
		)},
		Header: []core.Node{heading}, Actions: []core.Node{titleBarDrag(cx), w.toolbar(cx)},
	}
	if backdrop := shellBackdrop(cx); backdrop != nil {
		shell.Backdrop = []core.Node{backdrop}
	}
	root := core.Box("w-full h-full", studioShell(cx, shell, view, ring.Get), dialog, w.eclipse(ring.Get))
	// A native modal blocks clicks, but screen readers can still traverse
	// its siblings unless we hide them from the accessibility tree.
	w.splashOpen = core.NewSignal(cx, false)
	root.AccessibilityElementsHidden = w.splashOpen.Get
	if cx.Env().OS() == core.OSWindows {
		// Give DirectWrite the same Han fallback as the studio on non-Chinese desktops.
		root.Style.FontFamily = desktopui.WindowsFamily
	}
	return root
}

func supportsSidebarGlass(cx *core.Scope) bool {
	env := cx.Env()
	return env.OS() == core.OSMacOS && env.OSVersion().AtLeast(26, 0) && !env.IncreaseContrast()
}

// A desktop can be much lighter or darker than an opaque page. Strengthen
// the sidebar's small captions without changing the system accent or editor.
func sidebarItems(cx *core.Scope, items ...core.Node) core.Node {
	parent := core.NewMemo(cx, cx.Theme)
	return core.Func(func(side *core.Scope) core.Node {
		side.SetTheme(nil) // Subscribe descendants before the first effect runs.
		side.Effect(func() {
			strength := float32(.58)
			if side.Env().OS() == core.OSWindows {
				strength = .8
				if side.Env().IncreaseContrast() {
					strength = 1
				}
			} else if !supportsSidebarGlass(side) {
				side.SetTheme(nil)
				return
			}
			theme := *parent.Get()
			for _, palette := range []*core.Palette{&theme.Light, &theme.Dark} {
				palette.TextMuted = ui.Mix(palette.TextMuted, palette.Text, strength)
			}
			side.SetTheme(&theme)
		})
		return core.Group(sidebarChildren(side, items))
	})
}

func chromeStyle(cx *core.Scope) core.Style {
	if cx.Env().IncreaseContrast() {
		return core.Style{Background: ui.ColorsOf(cx).Inset()}
	}
	if cx.Env().OS() == core.OSWindows && desktop.ShowsMaterial(cx) {
		// DWM composites the material behind this surface. NSGo's glass shader
		// can only sample the app's own pixels and outputs opaque RGB.
		opacity := float32(.78)
		if cx.Dark() {
			opacity = .86
		}
		return core.Style{Background: ui.ColorsOf(cx).Background().Faded(opacity)}
	}
	return core.Style{Background: ui.Chrome(cx)}
}

// The inset card owns its rounded edge and animated margins. A single glass
// surface behind the shell stays continuous around the card as it moves.
func shellBackdrop(cx *core.Scope) core.Node {
	if cx.Env().OS() != core.OSMacOS {
		return nil
	}
	glass := func() bool { return supportsSidebarGlass(cx) }
	cx.Effect(func() {
		// The selection material leaves the desktop visible through the
		// glass. Making the NSWindow itself transparent removes its controls.
		material := core.WindowMaterialSidebar
		if glass() {
			material = core.WindowMaterialSelection
		}
		desktop.SetWindowMaterial(cx, material)
	})
	colors := ui.ColorsOf(cx)
	return core.Show{When: glass, Then: func(*core.Scope) core.Node {
		const radius = 18
		return core.View{Class: "w-full h-full", TestID: "sidebar-glass", Style: core.Style{
			GlassEffect: core.GlassRegular, CornerRadius: radius,
		}, Children: []core.Node{
			// Protect secondary labels on high-luminance desktops without
			// painting over the rim of the glass.
			core.View{Class: "absolute inset-[1px]", StyleFunc: func() core.Style {
				opacity := float32(.30)
				if cx.Dark() {
					opacity = .42
				}
				return core.Style{CornerRadius: radius - 1, Background: colors.Background().Faded(opacity)}
			}},
		}}
	}}
}

// Keep the project control outside the scrolling navigation. Its name can
// change without replacing the native WebView or the keyboard selection.
func (w *Window) projectButton(cx *core.Scope) core.Node {
	palette := ui.ColorsOf(cx)
	mark := launcher.Emblem(36)
	name := ui.Textf(func() string {
		if path := w.chrome.Get().Root; path != "" {
			return filepath.Base(path)
		}
		return "选择项目"
	}, 12, ui.Regular, palette.Muted)
	name.MaxLines = 1
	body := core.Box("flex-row items-center gap-2 min-w-0 flex-1", mark,
		core.Box("flex-1 min-w-0 gap-[2px]", ui.Text(appName, 14, ui.Semibold, palette.Text), name),
		ui.Icon(lucide.ChevronsUpDown, 14, palette.Muted))
	return core.Box("px-[10px] pb-[10px]", base.Button{
		Label: "切换项目", TestID: "project-switcher", Children: []core.Node{body},
		OnPress: func(core.PressEvent) { w.send("projects", "") },
		Style:   core.Style{Direction: core.Row, Padding: core.Symmetric(6, 5), CornerRadius: 12},
		StyleFunc: func() core.Style {
			return core.Style{FocusVisible: ui.FocusRing(cx, -2)}
		},
	})
}

// Keep the workbench ink and ribbon colors local to the primary destinations.
// The system palette still owns high contrast, focus rings and status labels.
func navigationIconTint(cx *core.Scope, active bool) core.Color {
	ink, ribbon := core.RGB(0x262945), core.RGB(0x3655ac)
	if cx.Env().IncreaseContrast() {
		colors := ui.ColorsOf(cx)
		ink, ribbon = colors.Text(), colors.AccentFill()
	} else if cx.Dark() {
		ink, ribbon = core.RGB(0xfff1db), core.RGB(0x9fb7ff)
	}
	if active {
		return ribbon
	}
	return ink
}

func (w *Window) navigation(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	// The sidebar stays mounted in ring mode. Rebuild its keyed rows only
	// when their contents change. Selection and run status are live below.
	rows := core.NewMemoFunc(cx, w.chrome.Get, func(a, b chromeState) bool {
		return a.Root == b.Root && a.Active == b.Active && a.Auto == b.Auto &&
			(a.Page == "projects") == (b.Page == "projects") &&
			slices.Equal(a.Templates, b.Templates) && slices.Equal(a.Recent, b.Recent)
	})
	page := core.NewMemo(cx, func() string { return w.chrome.Get().Page })
	return ui.Sidebar{
		TestID: "workspace-navigation",
		Selected: func() string {
			s := w.chrome.Get()
			if s.Page == "projects" {
				return "library"
			}
			if s.Page == "studio" && s.Selected != "" {
				return s.Selected
			}
			return s.Page
		},
		OnSelect: func(key string) { action, value, _ := strings.Cut(key, ":"); w.send(action, value) },
		SectionsFunc: func() []ui.SidebarSection {
			s := rows.Get()
			nav := func(id, title string, icon func() *core.SVG) ui.SidebarItem {
				return ui.SidebarItem{ID: id, Text: title, Icon: icon, IconTint: func() core.Color {
					active := page.Get()
					return navigationIconTint(cx, active == id || (id == "library" && active == "projects"))
				}}
			}
			runs := nav("runs", "运行记录", lucide.Clock3)
			runs.Trailing = core.Show{When: func() bool { return w.chrome.Get().Running }, Then: func(*core.Scope) core.Node {
				return ui.Textf(func() string {
					if label := w.chrome.Get().Waiting; label != "" {
						return label
					}
					return "执行中"
				}, 11, ui.Medium, colors.Warn)
			}}
			sections := []ui.SidebarSection{
				{Items: []ui.SidebarItem{
					nav("home", "工作台", lucide.LayoutGrid),
					nav("library", "项目管理", lucide.FolderBookmark),
					nav("studio", "工作流", lucide.Workflow),
					nav("tasks", "SpecRune 任务", lucide.BookCheck),
					nav("relay", "多端接力", lucide.ArrowRightLeft),
				}},
				{Title: "活动", Items: []ui.SidebarItem{
					runs, nav("sessions", "客户端会话", lucide.MessagesSquare),
				}},
			}
			if s.Active != "" {
				sections = append(sections, ui.SidebarSection{Title: "当前任务", Items: []ui.SidebarItem{{ID: "auto", Text: s.Active, Subtitle: map[bool]string{true: "自动跟随中", false: "自动跟随"}[s.Auto], Icon: lucide.Radio}}})
			}
			if len(s.Templates) > 0 {
				flows := ui.SidebarSection{Title: "最近工作流", Collapsible: true}
				for _, name := range s.Templates[:min(5, len(s.Templates))] {
					flows.Items = append(flows.Items, ui.SidebarItem{ID: "template:" + name, Text: name, Icon: lucide.Waypoints, IconTint: colors.Muted})
				}
				sections = append(sections, flows)
			}
			recent := ui.SidebarSection{Title: "最近项目", Collapsible: true}
			for _, path := range s.Recent[:min(5, len(s.Recent))] {
				if path != s.Root {
					recent.Items = append(recent.Items, ui.SidebarItem{ID: "project:" + path, Text: filepath.Base(path), Icon: lucide.Folder, IconTint: colors.Muted})
				}
			}
			if s.Page != "projects" && len(recent.Items) > 0 {
				sections = append(sections, recent)
			}
			return sections
		},
	}
}

func (w *Window) clientPicker(cx *core.Scope, host string) core.Node {
	ref := &core.Ref{}
	label := "Codex"
	if host == "dsh" {
		label = "DSH"
	}
	return ui.Button{Ref: ref, Text: label, Label: "执行客户端 " + label, Icon: lucide.ChevronsUpDown, Variant: ui.ButtonSecondary,
		Style: core.Style{CornerRadius: 14}, Disabled: func() bool {
			s := w.chrome.Get()
			return s.Running || s.Busy
		}, OnPress: func() {
			b, ok := ref.Bounds()
			if !ok {
				return
			}
			desktop.PopupMenu(cx, []desktop.MenuItem{
				{Label: "Codex", Radio: true, Checked: host == "codex", OnSelect: func() { w.send("host", "codex") }},
				{Label: "DSH", Radio: true, Checked: host == "dsh", OnSelect: func() { w.send("host", "dsh") }},
				{Separator: true}, {Label: "客户端设置…", OnSelect: w.action("settings")},
			}, core.Point{X: b.Origin.X, Y: b.Origin.Y + b.Size.Height + 5}, nil)
		}}
}

func (w *Window) menus(cx *core.Scope, search, toggle func()) {
	type item = desktop.MenuItem
	desktop.SetApplicationMenu(cx, []item{
		{Label: appName, Items: []item{{Role: desktop.MenuAbout}, {Label: "设置…", Shortcut: "mod+,", OnSelect: w.action("settings")}, {Separator: true}, {Role: desktop.MenuHide}, {Role: desktop.MenuHideOthers}, {Role: desktop.MenuShowAll}, {Separator: true}, {Role: desktop.MenuQuit}}},
		{Label: "文件", Items: []item{{Label: "新建工作流…", Shortcut: "mod+n", OnSelect: w.action("new")}, {Label: "打开工作区…", Shortcut: "mod+o", OnSelect: w.action("choose")}, {Label: "宿主安装…", OnSelect: w.action("hosting")}, {Label: "工作流指南", OnSelect: w.action("guide")}, {Label: "项目列表", Shortcut: "mod+shift+o", OnSelect: w.action("projects")}, {Label: "添加项目…", Shortcut: "mod+shift+n", OnSelect: w.action("add-project")}, {Separator: true}, {Role: desktop.MenuClose}}},
		{Label: "编辑", Items: []item{{Role: desktop.MenuUndo}, {Role: desktop.MenuRedo}, {Separator: true}, {Role: desktop.MenuCut}, {Role: desktop.MenuCopy}, {Role: desktop.MenuPaste}, {Role: desktop.MenuSelectAll}}},
		{Label: "显示", Items: []item{{Label: "快速打开…", Shortcut: "mod+k", OnSelect: search}, {Separator: true}, {Label: "工作台", Shortcut: "mod+0", OnSelect: w.action("home")}, {Label: "工作流", Shortcut: "mod+1", OnSelect: w.action("studio")}, {Label: "SpecRune 任务", Shortcut: "mod+2", OnSelect: w.action("tasks")}, {Label: "运行记录", Shortcut: "mod+3", OnSelect: w.action("runs")}, {Label: "多端接力", Shortcut: "mod+4", OnSelect: w.action("relay")}, {Label: "客户端会话", Shortcut: "mod+5", OnSelect: w.action("sessions")}, {Label: "项目管理", Shortcut: "mod+6", OnSelect: w.action("projects")}, {Separator: true}, {Label: "显示或隐藏侧栏", Shortcut: "mod+alt+s", OnSelect: toggle}}},
		{Label: "窗口", Items: []item{{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}, {Role: desktop.MenuToggleFullScreen}}},
	})
}
