//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"
	"reflect"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (h hud) dialogueTitle() string {
	s := h.State()
	for _, step := range s.Current().Steps {
		if step.ID == s.Dialogue.StepID {
			return step.ID + " " + stepTitle(step)
		}
	}
	return "步骤对话"
}

func (h hud) dialoguePanel() core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		dialogue := core.NewMemoFunc(cx, func() Dialogue { return h.State().Dialogue },
			func(a, b Dialogue) bool { return reflect.DeepEqual(a, b) })
		return core.Dynamic(func(*core.Scope) core.Node {
			d := dialogue.Get()
			rounds := core.Box("flex-row items-center gap-[5px] h-[36px] px-[14px]")
			if d.Total > 0 && d.Round > 0 {
				rounds.Children = h.rounds(d)
			}
			var content []core.Node
			for _, m := range d.Messages {
				content = append(content, h.speechBubble(d.Host, m))
			}
			if len(content) == 0 || d.Issue != "" {
				text := d.Issue
				if d.Loading {
					text = "正在读取步骤对话…"
				} else if text == "" {
					text = "这个步骤还没有可显示的对话。"
				}
				note := hudLabel(text, 13, ui.Medium, h.muted)
				note.MaxLines = 0
				content = append(content, core.Box("py-[16px] px-[8px]", note))
			}
			thread := core.Scroll{TestID: "launcher-dialogue", Style: ui.FillRest, AnchorContent: true,
				Children: []core.Node{core.Box("gap-[12px] p-[14px]", content...)}}
			navigation := core.Dynamic(func(*core.Scope) core.Node {
				p := h.State().Current()
				if pos := dialoguePosition(p, d); pos >= 0 {
					return h.visitNavigation(p, pos)
				}
				return nil
			})
			return core.Box("flex-1 min-h-0", rounds, thread, navigation)
		})
	})
}

func (h hud) rounds(d Dialogue) []core.Node {
	var buttons []core.Node
	first := max(1, min(d.Round-1, d.Total-2))
	for n := first; n <= min(first+2, d.Total); n++ {
		ink, bg := h.muted, h.wash
		if n == d.Round {
			ink, bg = h.tint, h.selection
		}
		text := fmt.Sprintf("第 %d 轮", n)
		id := strconv.Itoa(n)
		btn := h.button("round-"+id, text, func() {
			if n != d.Round {
				h.Act("round", id)
			}
		}, hudLabel(text, 12, ui.Semibold, ink))
		btn.Selected = func() bool { return n == d.Round }
		btn.Class = "h-[30px] px-[10px]"
		btn.Style.Background, btn.Style.CornerRadius = bg, 15
		buttons = append(buttons, btn)
	}
	if d.Total > 3 {
		buttons = append(buttons, core.Box("flex-1 min-w-0 items-end", hudLabel(fmt.Sprintf("共 %d 轮", d.Total), 11, ui.Medium, h.muted)))
	}
	return buttons
}

func (h hud) speechBubble(host string, m DialogueMessage) core.Node {
	speaker := activityLabel(Project{Host: host}, "", "")
	if speaker == "" {
		speaker = "助手"
	}
	align, fill := "items-start", h.wash
	if m.Role == "user" {
		speaker, align, fill = "我", "items-end", h.selection
	}
	if m.At > 0 {
		speaker += "  ·  " + time.UnixMilli(m.At).Format("15:04:05")
	}
	text := hudLabel(m.Text, 13, ui.Medium, h.ink)
	text.MaxLines = 0
	box := core.Box("max-w-[304px] p-[11px]", text)
	box.Style.Background, box.Style.CornerRadius = fill, 14
	return core.Box(align+" gap-[5px]", hudLabel(speaker, 11, ui.Semibold, h.tint), box)
}

// A filtered trail may omit later rounds. Only a successful read from a
// legacy host with no timestamps can use offsets from the end of the trail.
func dialoguePosition(p Project, d Dialogue) int {
	if d.Loading || d.Round <= 0 || d.Round > d.Total || len(p.Recent) < 2 || !inspectable(p, d.StepID) {
		return -1
	}
	if len(p.RecentAt) > 0 || d.At != 0 {
		return selectedFlow(p, d).position
	}
	if d.Issue != "" {
		return -1
	}
	skip := d.Total - d.Round
	for i := len(p.Recent) - 1; i >= 0; i-- {
		if p.Recent[i].ID != d.StepID {
			continue
		}
		if skip == 0 {
			return i
		}
		skip--
	}
	return -1
}

func (h hud) adjacentButton(p Project, pos, delta int, title string, children ...core.Node) core.View {
	i := pos + delta
	v := orbitVisit{position: i}
	enabled := i >= 0 && i < len(p.Recent) && inspectable(p, p.Recent[i].ID)
	if enabled && len(p.RecentAt) > 0 {
		v.at = p.RecentAt[i]
		enabled = selectedFlow(p, Dialogue{StepID: p.Recent[i].ID, At: v.at}).position == i
	}
	b := h.button("adjacent-"+strconv.Itoa(delta), title, func() {
		if enabled {
			h.inspectVisit(p, v)
		}
	}, children...)
	b.Disabled = func() bool { return !enabled }
	b.Style.Disabled = &core.Style{Opacity: core.Alpha(.35), Cursor: core.CursorDefault}
	return b
}

func (h hud) visitNavigation(p Project, pos int) core.View {
	link := func(delta int, title string, icon symbol) core.Node {
		btn := h.adjacentButton(p, pos, delta, title, glyph(icon, 13, h.tint), hudLabel(title, 12, ui.Medium, h.tint))
		btn.Class = "w-[86px] h-[34px]"
		btn.Style.CornerRadius = 12
		return btn
	}
	return core.Box("h-[42px] px-[12px] flex-row items-center justify-between",
		link(-1, "上一步", lucide.ArrowLeft), hudLabel(fmt.Sprintf("%d / %d", pos+1, len(p.Recent)), 11, ui.Semibold, h.muted), link(1, "下一步", lucide.ArrowRight))
}
