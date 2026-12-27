package canvas

import (
	"cmp"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/ui/flow"
)

// The stored document carries a node kind, not a palette ID. Recognize
// the built-in titles while custom names retain their generic kind icon.
func (b *surface) badge(n workflow.Node) core.Node {
	icon, light, dark := lucide.Bot, uint32(0x3977eb), uint32(0x7dacf9)
	switch n.Kind {
	case workflow.Input:
		icon, light, dark = lucide.TextCursorInput, 0x9058dc, 0xbe9aff
	case workflow.Note:
		icon, light, dark = lucide.StickyNote, 0xb47811, 0xf2bf5a
	default:
		switch n.Name {
		case "调研", "梳理变更":
			icon, light, dark = lucide.ScanSearch, 0x3678cc, 0x86b4ff
		case "制定计划":
			icon, light, dark = lucide.ListTree, 0x008c8d, 0x5fcfd3
		case "审查", "检查行为":
			icon, light, dark = lucide.ShieldCheck, 0xcf692b, 0xffaa68
		case "核对测试":
			icon, light, dark = lucide.ListChecks, 0x9058dc, 0xbe9aff
		case "汇总", "汇总报告":
			icon, light, dark = lucide.FileText, 0x258e67, 0x65dbac
		}
	}
	tint := func() core.Color {
		if b.cx.Dark() {
			return core.RGB(dark)
		}
		return core.RGB(light)
	}
	badge := core.Box("w-8 h-8 rounded-[10px] items-center justify-center", ui.Icon(icon, 17, tint))
	badge.StyleFunc = ui.Filled(func() core.Color { return ui.Alpha(tint(), .13) })
	return badge
}

func (b *surface) card(cx *core.Scope, get func() workflow.Node) core.Node {
	c := b.colors
	var status *core.Memo[string]
	if b.ReadOnly {
		// Only cards whose status changed need a new face on a refresh.
		id := get().ID
		status = core.NewMemo(cx, func() string { return b.status(id) })
	}
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		n := get()
		if b.ReadOnly {
			return b.followCard(cx, n, status.Get())
		}
		fallback := "填写执行指令"
		switch n.Kind {
		case workflow.Input:
			fallback = "运行前填写"
		case workflow.Note:
			fallback = "添加便笺"
		}
		name := ui.Text(cmp.Or(strings.TrimSpace(n.Name), "未命名"), 15, ui.Semibold, c.Text)
		name.MaxLines = 1
		name.Style.LineHeight = 20
		desc := ui.Text(cmp.Or(strings.TrimSpace(n.Description), strings.TrimSpace(n.Prompt), fallback), 13, ui.Regular, c.Muted)
		desc.Style.LineHeight = 16
		desc.MaxLines = 2
		// The card has 54 points inside its padding. Trade a preview line
		// for larger system text without moving the connectors.
		if cx.Env().FontScale() > 1 {
			desc.MaxLines = 1
		}
		name.MaxFontSizeMultiplier, desc.MaxFontSizeMultiplier = 1.4, 1.4
		card := flow.Card{Width: NodeWidth, Leading: core.Box("h-[54px] justify-center", b.badge(n)), Body: core.Box("h-[54px] justify-center gap-[2px]", name, desc)}
		if n.Pause {
			card.Trailing = ui.Icon(lucide.Pause, 14, c.Warn)
		}
		return card
	})
	ring := core.Box("absolute inset-0 rounded-[14px]")
	ring.StyleFunc = func() core.Style {
		id := get().ID
		switch {
		case b.Selected() == id || b.drag.Get().id == id || b.pending.Get().id == id:
			return core.Style{BorderWidth: 2, BorderColor: c.Accent()}
		case b.ReadOnly && status.Get() == "current":
			return core.Style{BorderWidth: 1.5, BorderColor: c.Accent(), Background: c.Accent().Faded(.045)}
		case b.hover.Get().id == id:
			return core.Style{BorderWidth: 1, BorderColor: c.Accent().Faded(.7)}
		}
		return core.Style{}
	}
	children := []core.Node{content, ring}
	if !b.ReadOnly {
		children = append(children, b.handle(get, -1), b.handle(get, 1))
	}
	// Pointer hit-testing is centralized so ports remain usable at any
	// zoom. Keep each card operable by keyboard and assistive technology.
	return core.View{PointerEvents: core.PointerEventsNone, TestID: "node-" + get().ID, Children: children,
		Role: core.RoleButton, Focusable: func() bool { return true },
		LabelFunc: func() string {
			name := cmp.Or(get().Name, "未命名")
			if b.ReadOnly {
				return name + "，" + b.progress(status.Get()).label
			}
			return name
		},
		Selected: func() bool { return b.Selected() == get().ID },
		OnPress:  func(core.PressEvent) { b.OnSelect(get().ID) },
		OnFocus: func() {
			n := get()
			b.place(b.camera.Get().reveal(point{n.X, n.Y}))
		},
		StyleFunc: func() core.Style {
			v := b.camera.Get()
			center := v.screen(b.origin(get()).add(half))
			return core.Style{Position: core.Absolute, Width: core.Pt(NodeWidth), Height: core.Pt(NodeHeight),
				Left: core.Pt(core.Points(center.x - half.x)), Top: core.Pt(core.Points(center.y - half.y)),
				Transform: core.Transform{Scale: float32(v.scale)}}
		}}
}

func (b *surface) handle(get func() workflow.Node, side int) core.Node {
	return core.Show{When: func() bool {
		n := get()
		return n.Kind != workflow.Note && (side > 0 || n.Kind != workflow.Input)
	}, Then: func(*core.Scope) core.Node {
		p := core.Box("absolute w-3 h-3 rounded-full")
		p.StyleFunc = func() core.Style {
			id := get().ID
			color := b.colors.Accent()
			if side < 0 && b.Selected() != id {
				color = b.colors.Muted()
			}
			fill := b.colors.Surface()
			if side > 0 || b.hover.Get() == (hit{id: id, port: side}) {
				fill = color
			}
			return core.Style{Left: core.Pt(core.Points((side+1)*NodeWidth/2 - 6)), Top: core.Pt(NodeHeight/2 - 6), BorderWidth: 2, BorderColor: color, Background: fill}
		}
		return p
	}}
}

func (b *surface) empty() core.Node {
	return core.Show{When: func() bool { return len(b.doc().Nodes) == 0 && b.ghost.Get() == nil }, Then: func(*core.Scope) core.Node {
		if b.ReadOnly {
			return core.Box("absolute inset-0 gap-2 items-center justify-center pb-8", ui.Icon(lucide.Workflow, 28, b.colors.Faint),
				ui.Text("暂无任务进度", 15, ui.Semibold, b.colors.Muted))
		}
		hint := ui.Textf(func() string {
			if b.cx.Env().Pointer() == core.PointerCoarse || b.cx.Env().Window().Width < 790 {
				return "轻点上方的「＋」，选择一个节点"
			}
			return "点击节点，或拖到画布上"
		}, 13, ui.Regular, b.colors.Muted)
		box := core.Box("absolute inset-0 gap-2 items-center justify-center pb-8",
			ui.Icon(lucide.Workflow, 28, b.colors.Faint), ui.Text("从节点库添加第一步", 15, ui.Semibold, b.colors.Text), hint)
		box.PointerEvents = core.PointerEventsNone
		return box
	}}
}
func (b *surface) toolbar() core.Node {
	zoom := func(factor float64) func() {
		return func() { v := b.camera.Get(); b.place(v.zoomAt(v.size.mul(.5), factor)) }
	}
	button := func(id, label string, icon func() *core.SVG, action func()) ui.Button {
		return ui.Button{TestID: id, Label: label, Icon: icon, OnPress: action, Variant: ui.ButtonGhost, Side: 28, IconSize: 15}
	}
	actions := core.Dynamic(func(cx *core.Scope) core.Node {
		if e := b.link.Get(); e.From != "" && slices.Contains(b.doc().Edges, e) {
			cx.OnKey("escape", func() { b.link.Set(workflow.Edge{}) })
			return ui.Button{Text: "删除连线", TestID: "disconnect", Icon: lucide.Unlink, Variant: ui.ButtonGhost, Tint: b.colors.Danger, OnPress: func() {
				b.State.DisconnectSelected()
			}}
		}
		if b.pending.Get().id != "" {
			cx.OnKey("escape", func() { b.pending.Set(hit{}) })
			return ui.Button{Text: "取消连线", TestID: "cancel-wire", Icon: lucide.X, Variant: ui.ButtonGhost, OnPress: func() { b.pending.Set(hit{}) }}
		}
		return nil
	})
	bar := core.Box("absolute left-3 bottom-3 p-1 flex-row gap-1 items-center rounded-full border",
		button("zoom-out", "缩小", lucide.Minus, zoom(.8)),
		core.Box("w-[44px] items-center", ui.Textf(func() string { return fmt.Sprintf("%.0f%%", 100*b.camera.Get().scale) }, 12, ui.Medium, b.colors.Text)),
		button("zoom-in", "放大", lucide.Plus, zoom(1.25)),
		core.Box("h-4 w-px bg-zinc-200 dark:bg-zinc-600"),
		button("fit", "适应画布", lucide.Scan, b.State.Fit), actions)
	bar.StyleFunc = func() core.Style {
		s := ui.FinOf(b.cx).Glass().Over(core.Style{BackdropMaterial: core.BackdropRegular})
		// On Web the glass compositor also copies descendant canvases at
		// the window origin. Use the theme's backdrop blur there so wires
		// and dots are painted only once, at the board origin.
		if runtime.GOOS != "js" {
			s.GlassEffect = core.GlassRegular
		}
		return s
	}
	return bar
}
