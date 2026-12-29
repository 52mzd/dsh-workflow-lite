//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/desktopui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Placement uses the same vertical layout to keep a hovering moon over
// a visible button when the expanded window has to move to fit.
const (
	floatingInset     = 11
	floatingGap       = 16
	floatingBarHeight = 64
	railTop           = 5
	railGap           = 18
	railButton        = 50
	railFold          = 40
)

// Size gives the native window a tight frame even when the launcher is
// folded. The margin includes the drag handle and the panel's shadow.
func Size(page string) (width, height core.Points) {
	if page == "compact" {
		return 368, 80
	}
	return 460, 500
}

type hud struct {
	View
	skin                          Skin
	page                          string
	menu                          menuMotion
	glass, dark, contrast         bool
	windows, basicEffects         bool
	names                         *core.Memo[map[string]string]
	ink, muted, edge, sheet, wash core.Color
	tint, live, danger, selection core.Color
}

// WindowContent owns placement for the lifetime of the native window.
func (v View) WindowContent(cx *core.Scope) core.Node {
	return v.content(cx, true)
}

// Content embeds the view without controlling the host window.
func (v View) Content(cx *core.Scope) core.Node {
	return v.content(cx, false)
}

func (v View) content(cx *core.Scope, standalone bool) core.Node {
	page := core.NewMemo(cx, func() string { return v.State().Page })
	skin := core.NewMemo(cx, func() Skin { return v.State().displaySkin() })
	menu := newMenuMotion(cx, page.Get, skin.Get)
	basicEffects := checkCompositing(cx)
	if standalone {
		v.placement = bindMonitorPlacement(cx, menu.shown.Get, skin.Get, func() bool { return v.State().Desktop })
	}
	names := core.NewMemoFunc(cx, func() map[string]string {
		return projectNames(v.State().Projects)
	}, maps.Equal[map[string]string, map[string]string])
	cx.OnKey("escape", func() {
		if skin.Get() == SkinDesktop && page.Get() != "compact" {
			v.Act("compact", "")
			return
		}
		switch page.Get() {
		case "dialogue":
			v.Act("back", "")
		case "settings", "graph", "orbit":
			v.Act("list", "")
		case "list":
			v.Act("compact", "")
		}
	})
	// Pending updates to any project should not rebuild the window, move
	// focus or interrupt a drag. Only the page or system appearance can.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		render := v
		style := skin.Get()
		render.hover = &hoverMenu{}
		render.hover.init(cx, v, style)
		render.Act = render.hover.action(v.Act)
		return render.menuContent(menu, names, style, page.Get, basicEffects())
	})
}

func (v View) menuContent(menu menuMotion, names *core.Memo[map[string]string], skin Skin, page func() string, basicEffects bool) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		h := hud{View: v, skin: skin, menu: menu, names: names, basicEffects: basicEffects}
		h.appearance(cx)
		if skin == SkinDesktop {
			return h.observatory(cx)
		}
		return h.floating(page)
	})
}

func (h hud) floating(page func() string) core.Node {
	menu := h.menu
	return core.Dynamic(func(cx *core.Scope) core.Node {
		h := h
		if h.skin == SkinOriginal && !menu.floating.Get() {
			cx.Cleanup(h.hover.leaveMoon)
			return h.moon(cx, "list")
		}
		h.page = menu.shown.Get()
		nodes := []core.Node{h.bar()}
		if h.page != "compact" {
			panel := h.panel()
			if h.skin == SkinRing {
				stage := menu.stage("panel", panel, .06, 12, -8, .977)
				stage.Class = "flex-1 min-w-0"
				panel = stage
			}
			nodes = append(nodes, core.View{Class: "flex-1 min-h-0 flex-row gap-[19px]",
				StyleFunc: func() core.Style {
					if page() == "compact" {
						return core.Style{PointerEvents: core.PointerEventsNone}
					}
					return core.Style{}
				},
				Children: []core.Node{panel, h.rail()},
			})
		}
		style := h.textStyle()
		style.Padding, style.Gap = core.All(floatingInset), floatingGap
		body := core.View{Style: style, Class: "w-full h-full", TestID: "launcher", Children: nodes}
		if h.skin == SkinOriginal {
			return h.floatingTransition(cx, body)
		}
		return body
	})
}

// Only registered checkouts can show their parent folder. Use a numeric
// suffix for discovered projects and checkouts with identical parents.
func projectNames(projects []Project) map[string]string {
	count := make(map[string]int, len(projects))
	for _, p := range projects {
		if !p.Temporary {
			count[p.Name]++
		}
	}
	seen := make(map[string]int)
	names := make(map[string]string, len(projects))
	for _, p := range projects {
		name := p.Name
		if !p.Temporary && count[p.Name] > 1 {
			name = filepath.Base(filepath.Dir(p.Root)) + "/" + name
		}
		seen[name]++
		if i := seen[name]; i > 1 {
			name = fmt.Sprintf("%s · %d", name, i)
		}
		names[p.Root] = name
	}
	return names
}

func hudLabel(content string, size core.Points, weight core.FontWeight, color core.Color) core.Text {
	return core.Text{Content: content, Style: core.Style{FontSize: size, FontWeight: weight, Color: color, FlexShrink: core.Shrink(1)}, MaxLines: 1}
}

type symbol = func() *core.SVG

func glyph(icon symbol, size core.Points, color core.Color) core.Icon {
	return core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color}}
}

func (h hud) textStyle() core.Style {
	if h.windows {
		return core.Style{FontFamily: desktopui.WindowsFamily}
	}
	return core.Style{}
}

func (h *hud) appearance(cx *core.Scope) {
	env := cx.Env()
	h.contrast = env.IncreaseContrast()
	h.windows = env.OS() == core.OSWindows
	h.glass = !h.contrast && !h.basicEffects && (env.OS() == core.OSMacOS && env.OSVersion().AtLeast(26, 0) ||
		h.windows && env.OSVersion().AtLeast(10, 0))
	h.dark = h.skin.Stellar() && !h.contrast || cx.Dark()
	if h.skin == SkinDesktop && !h.contrast {
		// Only the surrounding panels follow system appearance. Reading
		// the system palette here would recreate the WebView and camera.
		h.arcAppearance()
		h.danger = darkGraph.danger
		return
	}
	colors := ui.ColorsOf(cx)
	h.ink, h.sheet = colors.Text(), colors.Background()
	h.edge, h.wash = colors.Line(), colors.Hover()
	h.selection = colors.Pressed().Faded(.72)
	h.live, h.danger = colors.Up(), colors.Danger()
	// Secondary labels are drawn over arbitrary desktops. Keep the system
	// hue and strengthen contrast compared with an opaque document.
	if h.glass {
		if h.dark {
			h.ink = ui.Mix(h.ink, core.RGB(0xffffff), .72)
		} else {
			h.ink = ui.Mix(h.ink, core.RGB(0), .5)
		}
	}
	h.muted = ui.Mix(colors.Muted(), h.ink, .68)
	if h.contrast {
		h.muted, h.edge = h.ink, h.ink.Faded(.5)
	}
	h.tint = glassAccent(env.AccentColor(), h.dark)
	if h.skin.Stellar() && !h.contrast {
		h.arcAppearance()
	}
}

// The main window skin can override Palette.Accent. The independent monitor
// follows the OS setting instead, including its default blue on Multicolor.
func glassAccent(accent core.Color, dark bool) core.Color {
	if dark {
		if accent == 0 {
			accent = core.RGB(0x0a84ff)
		}
		return ui.Mix(accent, core.RGB(0xffffff), .54)
	}
	if accent == 0 {
		accent = core.RGB(0x007aff)
	}
	return ui.Mix(accent, core.RGB(0x000000), .43)
}

func (h hud) regularGlass(s *core.Style) {
	s.GlassEffect = core.GlassRegular
	if h.windows {
		// Direct2D samples the window's own target, including this fill.
		// Provide a neutral base even when the pixels behind it are clear.
		// The same fill keeps the panel readable if the shader is unavailable.
		s.Background = h.sheet.Faded(.91)
	}
}

func (h hud) surface(radius core.Points) core.Style {
	s := core.Style{
		CornerRadius: radius,
		Shadows:      []core.BoxShadow{{Offset: core.Point{Y: 4}, Blur: 11, Color: core.RGBA(0x131616, .15)}},
	}
	switch {
	case h.contrast:
		s.BorderWidth, s.BorderColor, s.Background = 1, h.edge, h.sheet
	case h.glass:
		h.regularGlass(&s)
	case h.basicEffects:
		s.BorderWidth, s.BorderColor, s.Background = 1, h.edge, h.sheet.Faded(.88)
		s.Shadows = nil
	default:
		s.BorderWidth, s.BorderColor, s.Background = 1, h.edge, h.sheet.Faded(.94)
		s.BackdropFilters, s.BackdropMaterial = []core.Filter{core.Blur(19)}, core.BackdropThin
	}
	return s
}

// Keep a single contrast layer inside the native rim. Clear buttons and the
// compact bar need more protection from a bright desktop than regular glass.
func (h hud) legibility(radius core.Points, light, dark float32) core.Node {
	if !h.glass {
		return nil
	}
	opacity := light
	if h.dark {
		opacity = dark
	}
	if h.skin.Stellar() {
		opacity = min(.86, opacity+.27)
	}
	return core.View{Class: "absolute inset-[1px]", Style: core.Style{
		CornerRadius: radius - 1, Background: h.sheet.Faded(opacity), PointerEvents: core.PointerEventsNone,
	}}
}

func (h hud) button(id, title string, press func(), children ...core.Node) core.View {
	return core.View{
		TestID: "launcher-" + id, Label: title, Role: core.RoleButton, Children: children,
		OnPress: func(core.PressEvent) { press() },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 7,
			Cursor: core.CursorPointer, Hover: &core.Style{Background: h.wash},
			Active:       &core.Style{Opacity: core.Alpha(.77)},
			FocusVisible: &core.Style{OutlineWidth: 2, OutlineColor: h.tint, OutlineOffset: -3},
		},
	}
}

func (h hud) command(name string) func() {
	return func() {
		// A second tap while folding reverses the animation on the same page.
		if (name == "compact" || name == "toggle-pin") && h.State().Page == "compact" {
			h.Act(h.page, "")
			return
		}
		h.Act(name, "")
	}
}

func (h hud) orb(id, title string, icon symbol, diameter core.Points, selected bool) core.Node {
	style := h.surface(diameter / 2)
	if h.glass {
		style.GlassEffect = core.GlassClear
		style.GlassInteractive = true
	}
	style.Overflow = core.Hidden
	style.Width, style.Height = core.Pt(diameter), core.Pt(diameter)
	tone := h.ink
	if selected || id == "add" {
		tone = h.tint
	}
	backing := h.legibility(diameter/2, .58, .68)
	if selected {
		backing = h.legibility(diameter/2, .82, .83)
	}
	b := h.button(id, title, h.command(id), backing, glyph(icon, diameter*.43, tone))
	if selected && h.skin.Stellar() {
		b.Children = append(b.Children, h.arcRim())
	}
	b.Style = b.Style.Merge(style)
	b.Style.Hover = &core.Style{Transform: core.Transform{Scale: 1.04}}
	b.Style.Active = &core.Style{Transform: core.Transform{Scale: .95}}
	b.Selected = func() bool { return selected }
	h.hover.bind(&b)
	return ui.Tooltip{Trigger: b, Text: title, Placement: core.PlaceLeft}
}

func (h hud) bar() core.Node {
	compact := h.page == "compact"
	verb, arrow, cmd := "收起", lucide.ChevronUp, "compact"
	height, plus, waitingWidth := core.Points(floatingBarHeight), core.Points(railButton), core.Points(82)
	if compact {
		verb, arrow, cmd = "展开", lucide.ChevronDown, "list"
		height, plus, waitingWidth = 54, 44, 29
	}
	if h.skin == SkinRing && !compact {
		cmd = "toggle-pin"
	}
	const chevronWidth = 36
	var pin core.Node
	var pinWidth core.Points
	if h.skin == SkinOriginal && !compact {
		pinWidth = floatingPinSize + 2*floatingPinGap
		pin = h.floatingPin(chevronWidth + floatingPinGap)
	}
	rowHeight := core.Pt(max(height, 58))
	plate := h.surface(22)
	if h.skin.Stellar() {
		plate.CornerRadius = height / 2
	}
	plate.Position, plate.Left, plate.Right, plate.Height = core.Absolute, core.Pt(0), core.Pt(0), core.Pt(height)
	bar := h.button("toggle", "", h.command(cmd), core.Dynamic(func(cx *core.Scope) core.Node {
		s := h.State()
		p := s.Current()
		name, meta := h.summary(s)
		size := core.Points(16)
		if compact {
			size = 14
		}
		title := hudLabel(name, size, ui.Semibold, h.ink)
		title.TestID = "launcher-name"
		sub := hudLabel(meta, 12, ui.Medium, h.muted)
		sub.TestID = "launcher-status"
		sub.AdjustsFontSizeToFit, sub.MinimumFontScale = true, .85
		dot := core.View{Class: "w-[7px] h-[7px] rounded-full", Style: core.Style{Background: h.dot(p)}}
		content := core.Box("flex-1 min-w-0 gap-[3px]", title, core.Box("flex-row items-center gap-[7px]", dot, sub))
		content.Style.Margin.Right = pinWidth
		if s.Waiting != "" {
			content.Style.Margin.Right += waitingWidth
		}
		return content
	}))
	bar.Style = bar.Style.Merge(ui.FillRest)
	bar.Style.Height = rowHeight
	bar.OnFileDrop = h.Drop
	bar.Style.Hover = nil
	bar.Style.Padding = core.Edges{Left: 6, Top: 5, Bottom: 5}
	bar.LabelFunc = func() string {
		title, summary := h.summary(h.State())
		return verb + "项目监控，" + title + "，" + summary
	}
	needs := core.Show{When: func() bool { return h.State().Waiting != "" }, Then: func(*core.Scope) core.Node {
		b := h.button("waiting", "", h.command("waiting"), glyph(lucide.Bell, 15, h.tint))
		b.Style = b.Style.Merge(core.Style{Position: core.Absolute, Right: core.Pt(chevronWidth + pinWidth),
			Width: core.Pt(waitingWidth), Height: core.Pt(29), Background: h.sheet.Faded(.42), CornerRadius: 15})
		if !compact {
			label := hudLabel("", 11, ui.Semibold, h.tint)
			label.ContentFunc = func() string { return h.State().Waiting }
			b.Children = append(b.Children, label)
			b.Style.Gap = 4
		}
		b.LabelFunc = func() string { return "查看" + h.State().Waiting }
		return b
	}}
	// Keep the full row draggable, but paint hover only around the arrow.
	chevron := core.Box("w-[24px] h-[24px] rounded-full items-center justify-center", glyph(arrow, 15, h.muted))
	chevron.Style.GroupStyle = &core.GroupStyle{Hover: &core.Style{Background: h.wash}}
	toggle := h.button("chevron", verb+"项目监控", h.command(cmd), chevron)
	toggle.NoFocus, toggle.Style.Hover = true, nil
	toggle.Style = toggle.Style.Merge(core.Style{Group: "chevron", Width: core.Pt(chevronWidth), Height: rowHeight, Padding: core.Edges{Right: 11}})
	var mark core.Node = runeMarkHandle()
	if h.skin.Stellar() {
		mark = core.Box("w-[56px] items-center justify-center pl-[6px]", h.stellarMark(46))
	}
	if h.placement.canDrag() {
		// Pan activation consumes the press. Keep pin, pending requests
		// and add outside all three pan targets.
		feather := h.button("drag", verb+"项目监控，拖动以移动", h.command(cmd), mark)
		feather.NoFocus, feather.Style.Hover = true, nil
		feather.Style.Width, feather.Style.Height = core.Pt(56), rowHeight
		h.placement.bindDrag(&feather)
		h.placement.bindDrag(&bar)
		h.placement.bindDrag(&toggle)
		h.placement.cx.Cleanup(h.placement.release)
		mark = feather
	} else if h.Drag != nil {
		// Wayland leaves movement to its compositor. Keep the feather as
		// the native handle and the title and chevron as press targets.
		mark = h.Drag(mark)
	}
	body := core.Box("flex-1 min-w-0 h-full flex-row items-center",
		core.View{Style: plate, Children: []core.Node{h.legibility(plate.CornerRadius, .4, .56)}}, mark, bar, toggle, pin, needs)
	h.hover.bind(&body)
	return core.View{Class: "flex-row items-center gap-[16px]", Style: core.Style{Height: rowHeight}, Children: []core.Node{
		body, h.orb("add", "添加项目", lucide.Plus, plus, false),
	}}
}

func (h hud) rail() core.Node {
	items := []core.Node{
		h.orb("list", "监控项目", lucide.Layers, railButton, h.page == "list"),
		h.orb("graph", "工作流预览", lucide.Workflow, railButton, h.page == "graph"),
		h.orb("home", "打开工作台", lucide.Monitor, railButton, false),
		h.orb("hide", "隐藏桌面监控", lucide.EyeOff, railButton, false),
		h.orb("settings", "启动器设置", lucide.Settings2, railButton, h.page == "settings"),
		h.orb("compact", "收起", lucide.ChevronsUp, railFold, false),
	}
	if h.skin == SkinRing {
		items[2] = h.orb("orbit", "步骤星环", lucide.Orbit, railButton, h.page == "orbit")
		for i, item := range items {
			items[i] = h.menu.stage(fmt.Sprintf("orb-%d", i), item, float64(i)*.075, 4, -19, .79)
		}
	}
	rail := core.Box("items-center", items...)
	rail.Style.Width, rail.Style.Padding.Top, rail.Style.Gap = core.Pt(railButton), railTop, railGap
	return rail
}

func (h hud) summary(s State) (string, string) {
	p := s.Current()
	name := "星环"
	if h.skin == SkinDesktop {
		name = "符文星环 · 全桌面"
	} else if h.skin == SkinRing {
		name = "弧光 · 星环"
	}
	if s.Notice != "" {
		return name, s.Notice
	}
	if p.Root == "" {
		if h.skin.Stellar() {
			return name, "暂无活跃项目"
		}
		return name + " · 工作流", "暂无活跃项目"
	}
	if p.managed() && h.page == "compact" {
		return h.names.Get()[p.Root], activityLabel(p, managementLabel(p), "")
	}
	return h.names.Get()[p.Root], activityLabel(p, statusLabel(p), stageLabel(p, true))
}

// The last visit is useful for navigation after the host clears its live
// cursor. It must not light a node or replay an incoming connection.
func focusStep(p Project) Step {
	if p.Current == "" {
		if len(p.Recent) > 0 {
			return p.Recent[len(p.Recent)-1]
		}
		return Step{}
	}
	for _, step := range p.Steps {
		if step.ID == p.Current {
			return step
		}
	}
	return Step{ID: p.Current}
}

func stageLabel(p Project, long bool) string {
	step := focusStep(p)
	if step.ID == "" {
		return ""
	}
	stage := step.ID
	if long {
		stage = strings.TrimSpace(stage + " " + stepTitle(step))
	}
	if p.Current == "" {
		return "最近 " + stage
	}
	return stage
}

func activityLabel(p Project, status, stage string) string {
	var parts []string
	switch host := strings.ToLower(p.Host); host {
	case "both":
		parts = append(parts, "Codex + DSH")
	case "multiple":
		parts = append(parts, "多个客户端")
	default:
		if name := clientName(host); name != "" {
			parts = append(parts, name)
		}
	}
	if status != "" {
		parts = append(parts, status)
	}
	if stage != "" {
		parts = append(parts, stage)
	}
	return strings.Join(parts, " · ")
}

func statusLabel(p Project) string {
	if p.managed() {
		if p.Paused {
			return "已暂停"
		}
		if p.Status != "waiting" {
			return "托管中"
		}
	}
	switch p.Status {
	case "chat", "uninitialized":
		return "对话中"
	case "running":
		return "运行中"
	case "waiting":
		return "待处理"
	case "completed":
		return "已完成"
	case "active":
		return "跟随中"
	case "offline":
		return "已断联"
	case "loading":
		return "读取中"
	default:
		return "空闲"
	}
}
func (h hud) dot(p Project) core.Color {
	if p.Paused {
		return h.tint
	}
	switch p.Status {
	case "running", "active", "chat", "uninitialized":
		return h.live
	case "waiting":
		return h.tint
	case "offline":
		return h.danger
	default:
		return h.muted
	}
}
func stepTitle(s Step) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s.Title), s.ID))
}
