//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"cmp"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The index follows only the latest observed visit. An earlier round of the
// same step must never stand in for a missing or ambiguous observation.
func (o observatory) directoryReply(cx *core.Scope, p Project) func() (string, string) {
	i := len(p.Recent) - 1
	if !o.canPreviewVisit() || i < 0 || len(p.RecentAt) != len(p.Recent) {
		return nil
	}
	id, at := p.Recent[i].ID, p.RecentAt[i]
	if id == "" || at <= 0 || !inspectable(p, id) || (p.Current != "" && p.Current != id) {
		return nil
	}
	for j, earlier := range p.Recent[:i] {
		if earlier.ID == id && p.RecentAt[j] == at {
			return nil
		}
	}
	read := o.PreviewVisit(cx, p, i)
	if read == nil {
		return nil
	}
	return func() (string, string) {
		d := read()
		if d.Loading || d.Issue != "" || d.StepID != id || d.At != at {
			return "", ""
		}
		for i := len(d.Messages) - 1; i >= 0; i-- {
			if m := d.Messages[i]; m.Role == "assistant" && strings.TrimSpace(m.Text) != "" {
				return d.Host, strings.TrimSpace(m.Text)
			}
		}
		return "", ""
	}
}

func (o observatory) directoryNow(cx *core.Scope, p Project, w, h core.Points, dock *core.Signal[core.Points], trail *core.Signal[string]) core.Node {
	header := o.lettering("NOW　/　正在进行", 11, ui.Medium, o.muted)
	header.TestID = "launcher-directory-now"
	header.Style.LetterSpacingEm = .1
	header.Style.Margin.Bottom = 20
	header.Style.LineHeight = 18
	column := core.Box("")
	column.PointerEvents = core.PointerEventsBoxNone
	column.OnLayout = func(b core.Bounds) { dock.Set(b.Origin.Y + header.Style.LineHeight/2) }
	centered := func() core.View {
		v := core.Box("flex-1 justify-center", o.folio(column, "now"))
		v.PointerEvents = core.PointerEventsBoxNone
		return v
	}
	if p.Root == "" {
		header.Content = "STATUS　/　监控状态"
		column.Children = []core.Node{header, o.lettering("等待会话开始", 14, ui.Medium, o.muted)}
		return centered()
	}
	name := o.orbitText(p, p.Root, "", min(22, max(18, w*.077)), ui.Semibold, o.ink)
	name.ContentFunc = func() string { return o.names.Get()[p.Root] }
	name.MaxLines = 2
	name.Style.Margin.Bottom = 10
	column.Children = []core.Node{header, name}
	if p.Temporary {
		tag := o.lettering("临时项目 · 只读", 12, ui.Medium, o.muted)
		tag.Style.Margin.Bottom = 6
		column.Children = append(column.Children, tag)
	}
	unbound := p.Temporary && (p.Ref == "" || p.Generation == "" || p.Status == "offline")
	flow := canPreview(p) && !unbound
	stage, status, fallback, client := "", statusLabel(p), detail(p), p.Host
	if flow {
		stage, fallback = stageLabel(p, true), p.Task
		if i := len(p.Recent) - 1; i >= 0 && p.Current != "" && p.Recent[i].ID == p.Current {
			if meta := visitMeta(p, i); meta.Host != "" {
				client = meta.Host
			}
			stage = p.Current + " " + visitTitle(p, i)
		}
		if stage != "" && !p.managed() && (p.Status == "active" || p.Status == "running") {
			status = ""
		}
	} else if unbound && p.Status != "chat" && p.Status != "uninitialized" {
		fallback = hint(p)
	}
	read := o.directoryReply(cx, p)
	column.Children = append(column.Children, core.Dynamic(func(*core.Scope) core.Node {
		host, text := client, fallback
		if read != nil {
			source, reply := read()
			host, text = cmp.Or(source, host), cmp.Or(reply, text)
		}
		byline := o.lettering(activityLabel(Project{Host: host}, status, stage), 13, ui.Medium, o.muted)
		byline.MaxLines, byline.Style.LineHeight = 2, 20
		summary := core.Box("gap-[15px]", byline)
		summary.PointerEvents = core.PointerEventsNone
		if text != "" {
			body := o.lettering(text, min(15, max(13, w*.054)), ui.Medium, o.ink)
			body.TestID = "launcher-directory-summary"
			body.MaxLines, body.Style.LineHeight = 4, body.Style.FontSize*1.8
			summary.Children = append(summary.Children, body)
		}
		return summary
	}))
	if flow {
		open := o.button("directory-open", "查看流程图", func() { o.enter(p.Root) },
			o.lettering("查看流程图", 14, ui.Semibold, o.tint), glyph(lucide.ArrowUpRight, 15, o.tint))
		open.Class = "h-[32px]"
		open.Style.Hover = nil
		o.bindOrbitFocus(&open, p.Root, -1)
		actions := core.Box("mt-[18px] flex-row items-center justify-between", open)
		// The index leads with the latest reply. A history shortcut keeps
		// earlier visits reachable without opening the full task reader.
		if o.canPreviewVisit() && len(p.Recent) > 0 {
			toggle := o.button("directory-trail", "执行轨迹", func() {
				if trail.GetUntracked() == p.Root {
					trail.Set("")
				} else {
					trail.Set(p.Root)
				}
			}, glyph(lucide.ClockArrowLeft, 15, o.muted))
			toggle.Class, toggle.Hint = "w-[32px] h-[32px] rounded-full", "执行轨迹"
			toggle.Selected = func() bool { return trail.Get() == p.Root }
			actions.Children = append(actions.Children, toggle)
		}
		column.Children = append(column.Children, actions, core.Dynamic(func(*core.Scope) core.Node {
			if o.canPreviewVisit() && trail.Get() != p.Root {
				return nil
			}
			return o.desktopTrail(p, min(4, int(h/150)))
		}))
	}
	return centered()
}
