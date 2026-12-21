package canvas

import (
	"cmp"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/ui/flow"
)

func (b *surface) status(id string) string {
	if b.Status != nil {
		return b.Status(id)
	}
	return ""
}

type progressBadge struct {
	label string
	icon  func() *core.SVG
	tint  func() core.Color
}

func (b *surface) progress(status string) progressBadge {
	switch status {
	case "current":
		return progressBadge{"当前", lucide.CircleDot, b.colors.Accent}
	case "done":
		return progressBadge{"有记录", lucide.FileClock, b.colors.Up}
	case "inferred":
		return progressBadge{"推断", lucide.FileSearch, b.colors.Muted}
	case "pending":
		return progressBadge{"待执行", lucide.CircleDashed, b.colors.Muted}
	case "artifact":
		return progressBadge{"文档", lucide.FileText, b.colors.Info}
	default:
		return progressBadge{"任务", lucide.Workflow, b.colors.Muted}
	}
}

func (b *surface) followCard(cx *core.Scope, n workflow.Node, status string) flow.Card {
	style := b.progress(status)
	label := ui.Text(style.label, 11, ui.Medium, style.tint)
	label.MaxLines, label.MaxFontSizeMultiplier = 1, 1.25
	badge := core.Box("flex-row items-center rounded-full gap-1 px-[6px] py-[2px]",
		ui.Icon(style.icon, 13, style.tint), label)
	badge.StyleFunc = ui.Filled(func() core.Color { return style.tint().Faded(.11) })

	name := ui.Text(cmp.Or(strings.TrimSpace(n.Name), "未命名"), 15, ui.Semibold, b.colors.Text)
	name.MaxLines, name.MaxFontSizeMultiplier = 1, 1.35
	name.Style.FlexShrink = core.Shrink(1)
	desc := ui.Text(n.Description, 13, ui.Regular, b.colors.Muted)
	desc.MaxLines, desc.MaxFontSizeMultiplier = 2, 1.35
	desc.Style.LineHeight = 16
	if cx.Env().FontScale() > 1 {
		desc.MaxLines = 1
	}
	title := core.Box("flex-row items-center gap-1", core.Box("flex-1", name), badge)
	return flow.Card{Width: NodeWidth, Body: core.Box("h-[54px] justify-center gap-[2px]", title, desc)}
}
