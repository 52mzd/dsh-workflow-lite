//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Keep navigation and project actions available in the replay column
// while a conversation has no workflow to draw.
func (o observatory) unboundProject(p Project, title core.View) core.View {
	status := o.lettering(activityLabel(p, statusLabel(p), ""), 12, ui.Medium, o.muted)
	status.TestID = "launcher-status"
	if p.Temporary {
		status.Content += "  ·  临时项目 · 只读"
	}
	summary := hint(p)
	if p.Status == "chat" && p.SpecRune != "" {
		summary = detail(p) + "\n" + summary
	}
	body := o.lettering(summary, 14, ui.Medium, o.muted)
	if p.Root == "" {
		body.Content = "在客户端开始对话后自动显示"
	}
	body.TestID, body.MaxLines = "launcher-hint", 2
	body.Style.LineHeight = 21
	column := core.Box("gap-[14px]", title, status, body)
	column.PointerEvents = core.PointerEventsBoxNone
	if p.Root != "" && !p.Temporary {
		column.Children = append(column.Children, o.projectTools())
	}
	return column
}
