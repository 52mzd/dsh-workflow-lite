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
			return core.Box("flex-1 min-h-0", rounds, thread, h.visitNavigation(d))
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

// Match a visit from the end of the observed suffix. An older visit may
// already have left the short trail; never substitute a different step.
func (h hud) visitNavigation(d Dialogue) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		project := h.State().Current()
		recent := project.Recent
		if d.Round <= 0 || d.Total < d.Round || len(recent) < 2 {
			return nil
		}
		skip := d.Total - d.Round
		i := len(recent) - 1
		for ; i >= 0; i-- {
			if recent[i].ID == d.StepID {
				if d.At > 0 && len(project.RecentAt) == len(recent) {
					if project.RecentAt[i] == d.At {
						break
					}
					continue
				}
				if skip == 0 {
					break
				}
				skip--
			}
		}
		if i < 0 {
			return nil
		}
		link := func(delta int, title string, icon symbol) core.Node {
			j := i + delta
			btn := h.button("adjacent-"+strconv.Itoa(delta), title, func() { h.Act("visit", strconv.Itoa(j)) }, glyph(icon, 13, h.tint), hudLabel(title, 12, ui.Medium, h.tint))
			btn.Disabled = func() bool { return j < 0 || j >= len(recent) }
			btn.Style.Disabled = &core.Style{Opacity: core.Alpha(.35), Cursor: core.CursorDefault}
			btn.Class = "w-[86px] h-[34px]"
			btn.Style.CornerRadius = 12
			return btn
		}
		return core.Box("h-[42px] px-[12px] flex-row items-center justify-between",
			link(-1, "上一步", lucide.ArrowLeft), hudLabel(fmt.Sprintf("%d / %d", i+1, len(recent)), 11, ui.Semibold, h.muted), link(1, "下一步", lucide.ArrowRight))
	})
}
