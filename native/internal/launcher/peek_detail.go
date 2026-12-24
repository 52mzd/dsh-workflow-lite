//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type peekSelection struct {
	source visitSource
	tied   bool
}

type peekMatch struct {
	peekSelection
	project       Project
	visit         orbitVisit
	layout        peekColumns
	title, client string
}

// Resolve against the current trail, even when new evidence shifts the row.
func (o observatory) matchPeek(size core.Size, f orbitFrame) peekMatch {
	src := o.peekVisit.Get()
	if src.root == "" || src.root != o.peekChoice.Get() {
		return peekMatch{}
	}
	s := o.State()
	if s.Page != preview || s.displaySkin() != SkinDesktop || s.RegisteredOnly && src.temporary {
		return peekMatch{}
	}
	i := slices.IndexFunc(s.Projects, func(p Project) bool { return p.Root == src.root })
	if i < 0 {
		return peekMatch{}
	}
	p := s.Projects[i]
	visits := activityVisits([]Project{p})
	slices.SortStableFunc(visits, func(a, b orbitVisit) int { return a.position - b.position })
	var found peekMatch
	for k, v := range visits {
		if sourceOf(p, v) != src {
			continue
		}
		if found.source == src {
			found.tied = true
			break
		}
		found = peekMatch{
			peekSelection: peekSelection{source: src}, project: p, visit: v,
			layout: placePeek(size, f, len(s.Projects), len(visits), k),
			title:  visitTitle(p, v.position), client: visitClient(p, v.position),
		}
	}
	return found
}

// The menu and its layout can change faster than a cold session read. Let
// the exact visit own that read, independently of the project and trail rows.
func (o observatory) peekDetail(cx *core.Scope, size core.Size, f orbitFrame, offset *core.Signal[core.Points]) core.Node {
	current := core.NewMemoFunc(cx, func() peekMatch { return o.matchPeek(size, f) }, func(a, b peekMatch) bool {
		return a.peekSelection == b.peekSelection && a.layout == b.layout && a.visit == b.visit &&
			a.project.Task == b.project.Task && a.title == b.title && a.client == b.client
	})
	selected := core.NewMemo(cx, func() peekSelection { return current.Get().peekSelection })
	task := core.NewMemo(cx, func() peekSelection {
		key := selected.Get()
		key.source.step, key.source.at = "", 0
		return key
	})
	return core.Dynamic(func(owner *core.Scope) core.Node {
		if task.Get().source.root == "" {
			return nil
		}
		// Only the incremental log reader belongs to the task. The running
		// Dynamic owns cancellation, timers and messages for a single visit.
		return core.Dynamic(func(cx *core.Scope) core.Node {
			key := selected.Get()
			d := current.GetUntracked()
			reveal := peekReveal(cx, d.layout.left)
			var read func() Dialogue
			if key.tied {
				read = func() Dialogue {
					return Dialogue{Issue: "同一时刻有多条执行记录，请从步骤中选择轮次。"}
				}
			} else if o.PreviewVisit != nil {
				read = o.PreviewVisit(owner, d.project, d.visit.position)
			}
			return core.Dynamic(func(cx *core.Scope) core.Node {
				d := current.Get()
				if d.peekSelection != key {
					return nil
				}
				return o.peekDialogue(cx, d, read, offset, reveal)
			})
		})
	})
}

// Measure the text and button together. Only the scrollport's frame follows
// the row, so scrolling a long trail never remounts the reader or the button.
func (o observatory) peekDialogue(cx *core.Scope, match peekMatch, read func() Dialogue, offset *core.Signal[core.Points], reveal func() core.Style) core.View {
	p, v, layout := match.project, match.visit, match.layout
	tone := o.projectInk(p)
	title := strings.TrimSpace(match.source.step + " " + match.title)
	header := o.peekTitle(layout, title, tone, core.Box("flex-1"), o.peekMeta(visitTime(p, v.position), 11))
	content := core.Box("shrink-0", header)
	if task := strings.TrimSpace(p.Task); task != "" {
		name := o.lettering(task, 15, ui.Semibold, o.ink)
		name.TestID, name.MaxLines = "launcher-peek-task", 2
		name.Style.LineHeightMultiple, name.Style.LetterSpacing = 1.5, .3
		name.Style.Margin = core.Edges{Top: 8, Bottom: 12}
		content.Children = append(content.Children, name)
	}
	messages := core.Dynamic(func(cx *core.Scope) core.Node {
		var d Dialogue
		if read != nil {
			d = read()
		}
		if len(d.Messages) > 0 && (d.StepID != match.source.step || d.At != v.at) {
			d = Dialogue{Issue: "该轮执行记录已变化，请重新选择。"}
		}
		if d.Loading && len(d.Messages) == 0 {
			// A warm read normally finishes inside the reveal animation. Reserve
			// one line, but don't flash a loading announcement for that case.
			note := core.NewSignal(cx, "")
			cx.AfterFunc(140*time.Millisecond, func() { note.Set("正在读取步骤对话…") })
			pending := o.lettering("", 12, ui.Regular, o.muted)
			pending.TestID, pending.ContentFunc = "launcher-peek-pending", note.Get
			pending.Style.MinHeight, pending.Style.Margin.Bottom = core.Pt(20), 11
			return pending
		}
		return o.peekMessages(d, match.client, tone)
	})
	open := o.button("peek-open", "查看对话", func() { o.openVisit(p, v) },
		o.lettering("查看对话", 12, ui.Regular, tone), o.peekGlyph(lucide.ArrowUpRight, 14, tone))
	open.Class, open.Style.Hover = "self-start h-[26px]", nil
	content.Children = append(content.Children, messages, open)
	height := core.NewSignal(cx, layout.head())
	content.OnLayout = func(b core.Bounds) { height.Set(b.Size.Height) }
	scroll := core.Scroll{Style: ui.FillRest, Children: []core.Node{content}, TestID: "launcher-peek-dialogue"}
	column := core.Box("flex-1 min-h-0", scroll)
	column.TestID, column.StyleFunc = "launcher-peek-detail", reveal
	o.hover.bind(&column)
	pane := o.peekPanel("detail", column, layout, layout.detail)
	pane.StyleFunc = func() core.Style {
		box := layout.dialogue(height.Get(), offset.Get())
		return core.Style{Top: core.Pt(box.Origin.Y), Height: core.Pt(box.Size.Height)}
	}
	return pane
}

// Show the latest exchange. Multiple progress messages can follow one
// question, and a new question may not have received an answer yet.
func (o observatory) peekMessages(d Dialogue, client string, tone core.Color) core.Node {
	var question, answer string
	for i := len(d.Messages) - 1; i >= 0; i-- {
		msg := d.Messages[i]
		text := strings.TrimSpace(msg.Text)
		if text == "" {
			continue
		}
		if msg.Role == "user" {
			question = text
			break
		}
		if answer == "" {
			answer = text
		}
	}
	if question == "" && answer == "" {
		note := cmp.Or(d.Issue, "本轮没有可显示的对话。")
		text := o.lettering(note, 12, ui.Regular, o.muted)
		text.MaxLines, text.Style.LineHeightMultiple, text.Style.Margin.Bottom = 3, 1.65, 11
		return text
	}
	group := func(role, text string) core.View {
		label := o.lettering(role, 11, ui.Regular, tone)
		label.Style.LetterSpacing, label.Style.LineHeightMultiple = .5, 1.5
		line := o.lettering(text, 12, ui.Regular, o.ink)
		line.MaxLines, line.Style.LineHeightMultiple = 3, 1.65
		return core.Box("gap-[3px] mb-[11px]", label, line)
	}
	var thread core.Group
	if question != "" {
		thread = append(thread, group("用户", question))
	}
	if answer != "" {
		host := cmp.Or(activityLabel(Project{Host: d.Host}, "", ""), client, "助手")
		thread = append(thread, group(host, answer))
	}
	return thread
}
