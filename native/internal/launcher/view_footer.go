//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (p Project) managed() bool {
	return !p.Temporary && p.Managed && p.Root != "" && p.JobID != ""
}

func managementLabel(p Project) string {
	parts := []string{statusLabel(p)}
	if p.Round > 0 {
		parts = append(parts, fmt.Sprintf("第 %d 轮", p.Round))
	}
	if p.Phase != "" {
		parts = append(parts, p.Phase)
	}
	return strings.Join(parts, " · ")
}

// Keep controls mounted through progress ticks. A task or job replacement
// invalidates an in-flight press even if it has the same project name.
type footerTarget struct {
	root, ref, generation, job, waiting, status  string
	temporary, preview, paused, manage, sessions bool
}

// A continuation always goes through the main window's session picker.
// A conversation observed on the desktop is not permission to send a turn.
func (p Project) SessionShortcut() bool {
	c := client.Lookup(p.Host)
	return p.Host == "multiple" || c.ID != "" && !c.Workflow
}

func (h hud) footerTarget() footerTarget {
	s := h.State()
	p := s.Current()
	target := footerTarget{root: p.Root, ref: p.Ref, generation: p.Generation, status: p.Status,
		temporary: p.Temporary, preview: canPreview(p)}
	if h.page == "settings" || p.Temporary || p.Root == "" {
		return target
	}
	if p.managed() {
		target.job, target.paused, target.waiting = p.JobID, p.Paused, s.Waiting
	} else if !p.Managed && p.Status == "active" && p.Ref != "" && p.Generation != "" {
		target.sessions = p.SessionShortcut()
		target.manage = !target.sessions
	}
	return target
}

func (h hud) footer() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		target := core.NewMemo(cx, h.footerTarget)
		return core.Dynamic(func(*core.Scope) core.Node {
			return h.footerButtons(target.Get())
		})
	})
}

func (h hud) footerButtons(target footerTarget) core.Node {
	bar := core.Box("flex-row h-[50px] items-center px-[6px]")
	bar.Style = core.Style{Borders: core.Edges{Top: 1}, BorderColor: h.edge}
	add := func(id, title string, icon symbol, tone core.Color, command, arg string, disabled bool) {
		if len(bar.Children) != 0 {
			bar.Children = append(bar.Children, core.View{Class: "w-[1px] h-[16px]", Style: core.Style{Background: h.edge}})
		}
		b := h.button(id, title, func() {
			if !disabled && target == h.footerTarget() {
				h.Act(command, arg)
			}
		}, glyph(icon, 15, tone), hudLabel(title, 12, ui.Medium, tone))
		b.Style = b.Style.Merge(ui.FillRest)
		b.Style.Height, b.Style.CornerRadius = core.Pt(44), 14
		b.Style.Disabled = &core.Style{Opacity: core.Alpha(.55), Cursor: core.CursorDefault}
		b.Disabled = func() bool { return disabled }
		bar.Children = append(bar.Children, b)
	}
	if target.job != "" {
		// Approval and input must be resolved in the main window.
		if target.waiting != "" && !target.paused {
			add("details", target.waiting, lucide.Bell, h.tint, "waiting", "", false)
			return bar
		}
		add("details", "运行详情", lucide.ListChecks, h.ink, "waiting", "", false)
		if target.paused {
			add("resume", "继续", lucide.Play, h.tint, "resume", target.job, false)
		} else {
			add("pause", "暂停", lucide.Pause, h.ink, "pause", target.job, false)
		}
		add("return", "交还控制", lucide.Undo2, h.ink, "return", target.job, false)
		return bar
	}
	add("projects", "项目管理", lucide.Folders, h.muted, "projects", "", false)
	if target.manage {
		add("manage", "托管会话", lucide.Handshake, h.ink, "manage", target.root, false)
	} else if target.sessions {
		add("sessions", "客户端会话", lucide.MessagesSquare, h.ink, "sessions", target.root, false)
	}
	if target.temporary && h.skin == SkinDesktop {
		// The right-hand panel already previews the temporary workflow.
		bar.Children = append(bar.Children, core.Box("flex-1 items-center", hudLabel("临时项目 · 只读", 12, ui.Medium, h.muted)))
		return bar
	}
	if target.temporary || h.skin == SkinRing && target.preview && h.page != "graph" {
		if h.page == "graph" {
			add("open", "返回项目列表", lucide.Layers, h.tint, "list", "", false)
		} else {
			add("open", "预览工作流", lucide.Workflow, h.tint, "graph", "", !target.preview)
		}
		return bar
	}
	title := "查看工作流图"
	if h.skin == SkinRing && h.page == "graph" {
		title = "完整工作流"
	}
	if target.status == "uninitialized" {
		title = "接入项目"
	} else if target.ref == "" {
		title = "打开项目"
	}
	add("open", title, lucide.Workflow, h.tint, "open", target.root, target.root == "" || target.status == "offline" || target.status == "loading")
	return bar
}
