//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (h hud) panel() core.Node {
	panelPage := h.page
	title := "监控项目"
	body := h.list
	switch panelPage {
	case "graph":
		title, body = "工作流预览", h.preview
	case "orbit":
		title, body = "步骤星环", h.stellarScene
	case "dialogue":
		title, body = "步骤对话", h.dialoguePanel
	case "settings":
		title, body = "启动器设置", h.settings
	}
	info := hudLabel("", 12, ui.Medium, h.muted)
	info.ContentFunc = func() string {
		s := h.State()
		if panelPage == "dialogue" || panelPage == "orbit" {
			p := s.Current()
			if s.Dialogue.Host != "" {
				p.Host = s.Dialogue.Host
			}
			return activityLabel(p, statusLabel(p), "")
		}
		if p := s.Current(); panelPage != "settings" && p.managed() {
			return managementLabel(p)
		}
		switch panelPage {
		case "graph":
			if h.skin == SkinRing {
				return previewCaption(s.Current())
			}
			return h.names.Get()[s.Current().Root]
		case "settings":
			switch {
			case !s.CanDesktop:
				return desktopUnavailable
			case !s.CanLevel:
				return "系统管理窗口层级"
			case s.Desktop:
				return "仅在桌面显示"
			default:
				return "悬浮置顶"
			}
		default:
			return fmt.Sprintf("%d 个活跃项目", len(s.Projects))
		}
	}
	heading := hudLabel(title, 16, ui.Semibold, h.ink)
	header := core.Box("h-[48px] pl-[18px] pr-[18px] gap-[10px] flex-row items-center")
	if panelPage == "dialogue" || panelPage == "orbit" {
		back := h.button("back", "返回", h.command("back"), glyph(lucide.ArrowLeft, 16, h.tint))
		back.Class = "w-[32px] h-[32px]"
		back.Style.CornerRadius = 16
		header.Children = append(header.Children, back)
		if panelPage == "dialogue" {
			heading.Content = ""
			heading.ContentFunc = h.dialogueTitle
		}
	}
	header.Children = append(header.Children, heading, core.Box("flex-1 min-w-0 items-end", info))
	if panelPage == "settings" {
		// Leave 44 points for every action, including the skin switcher.
		header.Style.Height = core.Pt(38)
	}
	surface := h.surface(22)
	panel := core.View{Class: "flex-1 min-w-0 overflow-hidden", Style: surface, OnFileDrop: h.Drop, Children: []core.Node{
		h.legibility(surface.CornerRadius, .37, .48), header, body(), h.footer(),
	}}
	h.hover.bind(&panel)
	return panel
}

func (h hud) list() core.Node {
	return core.Show{
		When: func() bool { return len(h.State().Projects) > 0 },
		Then: func(*core.Scope) core.Node {
			return core.Scroll{Style: ui.FillRest, TestID: "launcher-projects-scroll", AnchorContent: true, Children: []core.Node{
				core.Each(func() []Project { return h.State().Projects }, func(p Project) string { return p.Root }, h.row),
			}}
		},
		Else: func(*core.Scope) core.Node { return h.empty(Project{}) },
	}
}

func (h hud) row(cx *core.Scope, item func() Project, index func() int) core.Node {
	selected := core.NewMemo(cx, func() bool { return h.State().Selected == index() })
	pick := h.button("", "", func() {
		if h.skin == SkinRing && selected.Get() && canPreview(item()) {
			h.Act("orbit", "")
			return
		}
		h.Act("select", item().Root)
	}, core.Dynamic(func(*core.Scope) core.Node {
		p := item()
		kind, status := lucide.Box, lucide.Clock3
		if p.Ref != "" {
			kind = lucide.Workflow
		}
		switch p.Status {
		case "chat", "uninitialized":
			kind, status = lucide.MessagesSquare, lucide.Activity
		case "running", "active":
			status = lucide.Activity
		case "completed":
			status = lucide.Check
		case "waiting":
			status = lucide.Bell
		case "offline":
			kind, status = lucide.Unplug, lucide.CircleAlert
		}
		if p.managed() && p.Paused {
			status = lucide.CirclePause
		}
		if h.skin.Stellar() {
			return h.arcProject(p, selected.Get(), kind, status)
		}
		mark := h.muted
		if selected.Get() {
			mark = h.tint
		}
		emblem := core.Box("items-center justify-center w-[24px]", glyph(kind, 19, mark))
		badges := []core.Node{core.Box("flex-row items-center gap-[5px]", glyph(status, 13, h.dot(p)), hudLabel(statusLabel(p), 11, ui.Medium, h.muted))}
		if activity := activityLabel(p, "", stageLabel(p, false)); activity != "" {
			badges = append(badges, hudLabel(activity, 11, ui.Medium, h.muted))
		}
		return core.Box("flex-1 min-w-0 flex-row items-center gap-[9px]", emblem,
			core.Box("flex-1 min-w-0 gap-[3px]", hudLabel(h.names.Get()[p.Root], 14, ui.Semibold, h.ink), hudLabel(detail(p), 12, ui.Medium, h.muted)),
			core.Box("gap-[4px] items-end max-w-[138px]", badges...))
	}))
	pick.TestID = ""
	pick.TestIDFunc = func() string { return fmt.Sprintf("launcher-project-%d", index()) }
	pick.LabelFunc = func() string {
		p := item()
		if h.skin == SkinRing && selected.Get() && canPreview(p) {
			return h.names.Get()[p.Root] + "，查看步骤星环"
		}
		return h.names.Get()[p.Root] + "，" + activityLabel(p, statusLabel(p), stageLabel(p, true)) + "，" + detail(p)
	}
	pick.Selected = selected.Get
	row := &core.Ref{}
	track := core.Show{When: selected.Get, Then: func(*core.Scope) core.Node {
		// Reveal the row and its steps on selection, never on a progress
		// refresh while the user is browsing other monitored projects.
		row.Reveal(core.RevealOptions{Vertical: core.ScrollAlignNearest})
		if h.skin == SkinDesktop {
			// The desktop has a dedicated chronological execution list.
			return nil
		}
		return workflowView(item, h.trail)
	}}
	if h.skin.Stellar() {
		return h.arcRow(row, pick, track)
	}
	pick.Style = pick.Style.Merge(core.Style{Height: core.Pt(58), Padding: core.Edges{Left: 11, Right: 10}, Margin: core.Edges{Left: 8, Right: 8, Top: 2, Bottom: 2},
		CornerRadius: 13, BorderCurve: core.BorderCurveContinuous, Selected: &core.Style{Background: h.selection}})
	return core.View{Ref: row, Children: []core.Node{pick, track}}
}

func detail(p Project) string {
	switch {
	case p.Issue != "":
		return p.Issue
	case p.Status == "chat" && p.SpecRune != "":
		return "SpecRune · " + p.SpecRune
	case p.Status == "chat":
		return "未绑定 SpecRune 任务"
	case p.Temporary && p.Status == "uninitialized":
		return "未接入 SpecRune"
	case p.Task != "":
		return p.Task
	case p.Status == "uninitialized":
		return "请在项目管理中接入 SpecRune"
	case p.Status == "loading":
		return "正在读取项目…"
	default:
		return "暂无工作流"
	}
}

// A discovered project can only preview a bound task. Registered projects
// can also display progress from a local run without a session binding.
func canPreview(p Project) bool {
	return len(p.Steps) > 0 && p.Status != "chat" && p.Status != "uninitialized" && (!p.Temporary || p.Ref != "")
}

// The strip is a time-ordered window over observed visits. Steps in the
// complete workflow can be skipped or revisited, so never substitute those.
func (h hud) trail(p Project) core.Node {
	if !canPreview(p) {
		return nil
	}
	steps := p.Recent[max(0, len(p.Recent)-4):]
	var cells []core.Node
	if len(steps) == 0 {
		cells = append(cells, hudLabel(hint(p), 12, ui.Medium, h.muted))
	}
	for i, step := range steps {
		ink, icon := h.muted, lucide.Check
		if i == len(steps)-1 && step.ID == p.Current && (step.Status == "" || step.Status == "running") {
			switch {
			case p.Paused:
				ink, icon = h.tint, lucide.Pause
			case p.Status == "waiting":
				ink, icon = h.tint, lucide.Bell
			case liveStep(p, step):
				ink, icon = h.tint, lucide.Activity
			}
		}
		line := core.Style{Height: core.Pt(1), Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(9), Background: h.muted.Faded(.32)}
		if i == 0 {
			line.Left = core.Pct(50)
		}
		if i == len(steps)-1 {
			line.Right = core.Pct(50)
		}
		connector := core.View{Style: line}
		if i > 0 {
			arrow := glyph(lucide.ChevronRight, 12, h.muted.Faded(.72))
			arrow.Style.Position, arrow.Style.Left, arrow.Style.Top = core.Absolute, core.Pct(50), core.Pt(-5.5)
			arrow.Style.Margin.Left = -21
			if i == len(steps)-1 {
				arrow.Style.Left = core.Pct(100)
			}
			connector.Children = []core.Node{arrow}
		}
		mark := core.View{Class: "items-center justify-center w-[18px] h-[18px] rounded-full", Style: core.Style{Background: ink}, Children: []core.Node{glyph(icon, 12, h.sheet)}}
		children := []core.Node{connector, mark}
		if h.skin.Stellar() {
			children = append(children, hudLabel(step.ID+" "+stepTitle(step), 11, ui.Semibold, ink))
		} else {
			title := hudLabel(stepTitle(step), 11, ui.Medium, ink)
			title.Style.Margin = core.Edges{Left: 4, Right: 4}
			children = append(children, hudLabel(step.ID, 11, ui.Semibold, ink), title)
		}
		if i == len(steps)-1 && liveStep(p, step) {
			// The overlay reaches the previous cell's center. Unlike a
			// structural edge this segment represents two observed visits.
			style := core.Style{Top: core.Pt(-6), Left: core.Pct(-50), Width: core.Pct(150), Height: core.Pt(30)}
			children = append(children, arrivalOverlay("launcher-trail-arrival", style, func(size core.Size) arrival {
				end := float32(size.Width) * 2 / 3
				var path []point
				if i > 0 && end > 18 {
					path = []point{{9, 15}, {end - 9, 15}}
				}
				return arrival{path, end - 9, 6, 18, 18, 9, ink}
			}))
		}
		cell := core.Box("flex-1 min-w-0 items-center gap-[4px]", children...)
		if h.skin == SkinRing && p.Ref != "" && p.Generation != "" && p.Status != "offline" {
			n := fmt.Sprint(len(p.Recent) - len(steps) + i)
			visit := h.button("visit-"+n, "查看"+step.ID+" "+stepTitle(step)+"对话", func() { h.Act("visit", n) }, cell)
			visit.Class = "flex-1 min-w-0 h-[48px]"
			visit.Style.CornerRadius = 10
			cells = append(cells, visit)
		} else {
			cells = append(cells, cell)
		}
	}
	if h.skin == SkinRing && len(steps) > 0 && p.Ref != "" && p.Generation != "" && p.Status != "offline" {
		return core.Box("flex-row h-[62px] px-[9px] items-center", cells...)
	}
	b := h.button("trail", "预览工作流与最近步骤", h.command("graph"), cells...)
	b.Style.Gap = 0
	if h.skin.Stellar() {
		b.Style.Height, b.Style.CornerRadius = core.Pt(62), 14
		b.Style.Padding = core.Edges{Left: 9, Right: 9}
		return b
	}
	b.Style = b.Style.Merge(core.Style{Height: core.Pt(82), Padding: core.Edges{Left: 14, Right: 14},
		Borders: core.Edges{Bottom: 1}, BorderColor: h.edge})
	return b
}

func hint(p Project) string {
	switch {
	case p.Status == "offline":
		return "重新连接后会自动刷新"
	case p.Status == "chat" && p.SpecRune != "":
		return "尚未绑定任务，启动后自动显示工作流"
	case p.Status == "chat":
		return "当前对话绑定任务后自动显示工作流"
	case p.Temporary && p.Status == "uninitialized":
		return "当前仅显示对话状态"
	case p.Status == "uninitialized":
		return "接入后，在项目中启动 SpecRune 任务"
	case p.Ref == "":
		return "在当前对话中启动 SpecRune 任务"
	default:
		return "等待会话执行步骤"
	}
}

func (h hud) empty(p Project) core.Node {
	if p.Root == "" {
		sub := hudLabel("", 12, ui.Medium, h.muted)
		sub.ContentFunc = func() string {
			if h.State().RegisteredOnly {
				return "仅显示已添加项目中正在进行的对话"
			}
			return "支持 Codex、DSH、OpenCode 和 Pi"
		}
		return core.Box("flex-1 items-center justify-center gap-[10px]", glyph(lucide.Radar, 32, h.tint),
			hudLabel("暂无活跃项目", 14, ui.Semibold, h.ink), sub)
	}
	icon := lucide.FolderPlus
	switch {
	case p.Status == "offline":
		icon = lucide.Unplug
	case p.Status == "chat" || p.Temporary:
		icon = lucide.MessagesSquare
	}
	return core.Box("flex-1 items-center justify-center gap-[10px]", glyph(icon, 32, h.tint),
		hudLabel(detail(p), 14, ui.Semibold, h.ink), hudLabel(hint(p), 12, ui.Medium, h.muted))
}

func previewCaption(p Project) string {
	label := p.Task
	if len(p.Steps) > previewLimit {
		label = fmt.Sprintf("局部预览 · 共 %d 步 · %s", len(p.Steps), p.Task)
	}
	if p.Status == "offline" {
		label = "最后已知进度 · " + label
	}
	return label
}

func (h hud) preview() core.Node {
	return workflowView(func() Project { return h.State().Current() }, func(p Project) core.Node {
		if !canPreview(p) {
			return h.empty(p)
		}
		if h.skin == SkinRing {
			return core.Box("flex-1 min-h-0 items-center justify-center", h.graph(p, 340, core.Points(ringCards.pitch*4+8)))
		}
		return core.Box("flex-1 min-h-0 px-[12px] gap-[6px] items-center justify-center", hudLabel(previewCaption(p), 12, ui.Semibold, h.muted), h.graph(p, 340, 254))
	})
}

func (h hud) settings() core.Node {
	action := func(id, title string, detail func() string, icon symbol, press func()) core.View {
		sub := hudLabel("", 11, ui.Medium, h.muted)
		sub.ContentFunc = detail
		b := h.button(id, title, press, glyph(icon, 18, h.tint),
			core.Box("flex-1 min-w-0 gap-[3px]", hudLabel(title, 13, ui.Semibold, h.ink), sub), glyph(lucide.ChevronRight, 14, h.muted))
		b.AccessibilityDescriptionFunc = detail
		if h.skin.Stellar() {
			b.Class = "h-[48px] shrink-0"
		} else {
			b.Style = b.Style.Merge(ui.FillRest)
		}
		b.Style.Padding = core.Edges{Left: 18, Right: 14}
		b.Style.Gap = 14
		b.Style.Disabled = &core.Style{Opacity: core.Alpha(.55), Cursor: core.CursorDefault}
		b.Style.Borders, b.Style.BorderColor = core.Edges{Bottom: 1}, h.edge
		return b
	}
	level := action("switch-level", "窗口层级", func() string {
		s := h.State()
		if !s.CanLevel {
			return "当前系统不支持切换窗口层级"
		}
		if s.Desktop {
			return "切换到悬浮置顶"
		}
		return "切换到仅在桌面显示"
	}, lucide.Pin, h.command("level"))
	level.Disabled = func() bool { return !h.State().CanLevel }
	scope := action("scope", "监控范围", func() string {
		if h.State().RegisteredOnly {
			return "仅已添加项目 · 点击切换"
		}
		return "全部活跃项目 · 点击切换"
	}, lucide.ListFilter, h.command("scope"))
	scope.HintFunc = func() string {
		if h.State().RegisteredOnly {
			return "切换为全部活跃项目"
		}
		return "切换为仅已添加项目"
	}
	remove := action("remove", "移出监控", func() string {
		p := h.State().Current()
		if p.Root == "" {
			return "尚未选择项目"
		}
		if p.Temporary {
			return "临时项目在对话结束后自动隐藏"
		}
		return "保留项目文件 · " + h.names.Get()[p.Root]
	}, lucide.FolderMinus, func() { h.Act("remove", h.State().Current().Root) })
	remove.Disabled = func() bool {
		p := h.State().Current()
		return p.Root == "" || p.Temporary
	}
	actions := []core.Node{level, scope}
	if h.skin == SkinDesktop {
		previews := action("live-preview", "实时对话预览", func() string {
			if h.State().LivePreview {
				return "已开启 · 后台预读，悬停查看摘要"
			}
			return "已关闭 · 点击步骤查看对话"
		}, lucide.MessagesSquare, h.command("live-preview"))
		previews.Selected = func() bool { return h.State().LivePreview }
		actions = append(actions, previews)
	}
	if h.skin == SkinRing {
		actions = append(actions, action("hover", "悬停展开", func() string {
			if h.State().ManualExpand {
				return "已关闭 · 点击启用"
			}
			return "移入预览，轻点顶栏固定"
		}, lucide.MousePointer2, h.command("hover")))
	}
	actions = append(actions,
		action("main", "打开工作台", func() string { return "恢复主窗口" }, lucide.Monitor, h.command("home")),
		remove,
		action("hide-panel", "隐藏桌面监控", func() string { return "从主窗口侧栏「桌面监控」找回" }, lucide.EyeOff, h.command("hide")),
		action("quit", "退出应用", func() string { return "同时关闭工作台和桌面监控" }, lucide.Power, h.command("quit")))
	if h.skin.Stellar() {
		return core.Box("flex-1 min-h-0", h.skinPicker(), core.Scroll{TestID: "launcher-settings-scroll", Style: ui.FillRest, Children: actions})
	}
	return core.Box("flex-1", append([]core.Node{h.skinPicker()}, actions...)...)
}
