//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Keep the current step as an explicit button. Pressing it can return to the
// latest visit even when the same step is already open on an earlier round.
func (o observatory) callout(p Project, id, title string, w core.Points) core.View {
	t := o.readerTitle(title, w)
	t.TestID = "launcher-conversation-title"
	b := o.button("callout", title, func() { o.Act("step", id) }, t)
	b.Class = "flex-1 min-w-0 h-[30px]"
	b.Style.JustifyContent = core.JustifyStart
	b.Style.Hover = nil
	b.Hint = "查看此步骤的最新对话"
	b.Disabled = func() bool { return !inspectable(p, id) }
	o.bindOrbitFocus(&b, id, -1)
	return b
}

func (o observatory) replayConversation(p Project, width core.Points) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		chat := core.NewMemoFunc(cx, func() Dialogue { return o.State().Dialogue }, func(a, b Dialogue) bool { return reflect.DeepEqual(a, b) })
		return core.Dynamic(func(*core.Scope) core.Node {
			d := chat.Get()
			i := slices.IndexFunc(p.Steps, func(s Step) bool { return s.ID == d.StepID })
			if i < 0 || !inspectable(p, d.StepID) {
				return o.lettering("暂无步骤对话", 13, ui.Medium, o.muted)
			}
			name := stepTitle(p.Steps[i])
			if d.StepID == "2.2" && name == "审查" && d.Total > 1 && d.Round > 0 && d.Round <= d.Total {
				name = reviewLabel(d.Round)
				if d.Round > 2 {
					name += "审查"
				}
			}
			title := strings.TrimSpace(d.StepID + " " + name)
			head := core.Box("flex-row items-center h-[30px] gap-[6px]", o.callout(p, d.StepID, title, width), o.conversationStamp(p, d))
			column := core.Box("flex-1 min-h-0 gap-[8px]", head)
			if d.Total > 1 {
				column.Children = append(column.Children, o.replayRounds(d, width))
			}
			if pos := dialoguePosition(p, d); pos >= 0 {
				column.Children = append(column.Children, o.replayJump(p, pos))
			}
			thread := core.Box("gap-[23px] pt-[8px] pr-[4px] pb-[16px]")
			for i, m := range d.Messages {
				speaker := cmp.Or(clientName(d.Host), "助手")
				if m.Role == "user" {
					speaker = "用户"
				}
				at := ""
				if m.At > 0 {
					at = time.UnixMilli(m.At).Format("15:04:05")
				}
				label := o.lettering(speaker, 12, ui.Semibold, o.ink)
				stamp := o.lettering(at, 11, ui.Regular, o.muted)
				label.TestID = "launcher-speaker-" + strconv.Itoa(i)
				stamp.TestID = "launcher-time-" + strconv.Itoa(i)
				line := core.Box("flex-row items-center justify-between h-[18px]", label, stamp)
				body := o.lettering(m.Text, 13, ui.Regular, o.ink)
				body.MaxLines, body.Selectable, body.Style.LineHeight = 0, core.SelectableOn, 23
				thread.Children = append(thread.Children, core.Box("gap-[6px]", line, body))
			}
			if len(d.Messages) == 0 || d.Issue != "" {
				text := cmp.Or(d.Issue, "这个步骤还没有可显示的对话。")
				if d.Loading {
					text = "正在读取步骤对话…"
				}
				note := o.lettering(text, 13, ui.Medium, o.muted)
				note.TestID = "launcher-dialogue-note"
				note.MaxLines = 0
				thread.Children = append(thread.Children, note)
			}
			column.Children = append(column.Children, core.Scroll{TestID: "launcher-dialogue", Style: ui.FillRest, AnchorContent: true, Children: []core.Node{thread}})
			return column
		})
	})
}

// The visit time describes the open conversation. Only the host's confirmed
// round numbers are navigation targets, never positions in a clipped trail.
func (o observatory) conversationStamp(p Project, d Dialogue) core.Text {
	text := clientName(d.Host)
	hint := ""
	if d.At > 0 {
		layout := "15:04:05"
		for i, at := range p.RecentAt {
			if i < len(p.Recent) && p.Recent[i].ID == d.StepID && at != d.At && at > 0 && at/1000 == d.At/1000 {
				layout = "15:04:05.000"
				break
			}
		}
		when := time.UnixMilli(d.At)
		if text != "" {
			text += " · "
		}
		text += when.Format(layout)
		hint = when.Format("2006-01-02 15:04:05.000")
	}
	t := o.lettering(text, 11, ui.Medium, o.muted)
	t.TestID, t.Hint = "launcher-conversation-at", hint
	t.Style.FontFeatures = map[string]int{"tnum": 1}
	return t
}

func (o observatory) replayRounds(d Dialogue, width core.Points) core.View {
	track := core.Box("flex-1 flex-row items-center gap-[2px] p-[3px] rounded-[10px]")
	track.Style.Background = o.ink.Faded(.08)
	first := max(1, min(d.Round-1, d.Total-2))
	for n := first; n <= min(first+2, d.Total); n++ {
		text := fmt.Sprintf("第 %d 轮", n)
		ink := o.muted
		if n == d.Round {
			ink = o.tint
		}
		label := o.lettering(text, 12, ui.Medium, ink)
		label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .8
		id := strconv.Itoa(n)
		b := o.button("round-"+id, text, func() { o.Act("round", id) }, label)
		b.Class = "flex-1 min-w-0 h-[28px] rounded-[7px]"
		b.Selected = func() bool { return n == d.Round }
		b.Hint = fmt.Sprintf("%s，共 %d 轮", text, d.Total)
		if n == d.Round {
			b.Style.Background = o.tint.Faded(.18)
			b.Style.Hover, b.Style.Active, b.Style.Cursor = nil, nil, core.CursorDefault
			b.Disabled = func() bool { return true }
		}
		track.Children = append(track.Children, b)
	}
	row := core.Box("flex-row items-center gap-[8px]", track)
	row.TestID = "launcher-dialogue-rounds"
	if d.Total > 3 && width >= 260 {
		row.Children = append(row.Children, o.lettering(fmt.Sprintf("共 %d 轮", d.Total), 11, ui.Medium, o.muted))
	}
	return row
}

func (o observatory) replayJump(p Project, pos int) core.View {
	if len(p.RecentAt) == 0 {
		return o.visitNavigation(p, pos)
	}
	link := func(delta int, label string, icon symbol) core.Node {
		b := o.adjacentButton(p, pos, delta, label, glyph(icon, 13, o.muted), o.lettering(label, 12, ui.Regular, o.muted))
		if delta > 0 {
			slices.Reverse(b.Children)
		}
		b.Class = "h-[36px]"
		b.Style.Hover = nil
		return b
	}
	count := o.lettering(fmt.Sprintf("%02d  /  %02d", pos+1, len(p.Recent)), 11, ui.Medium, o.muted)
	row := core.Box("h-[38px] flex-row items-center justify-between", link(-1, "上一步", lucide.ChevronLeft), count, link(1, "下一步", lucide.ChevronRight))
	row.Style.Borders, row.Style.BorderColor = core.Edges{Bottom: 1}, o.edge
	return row
}
