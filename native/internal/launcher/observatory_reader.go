//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The task owns the document subscription and file selection. A visit owns
// its messages, and only an open history tab subscribes to excerpts.
func (o observatory) replayReader(cx *core.Scope, size core.Size, x, y, w, h core.Points) core.Node {
	project := core.NewMemoFunc(cx, func() Project { return o.State().Current() }, func(a, b Project) bool {
		return a.Root == b.Root && a.Ref == b.Ref && a.Generation == b.Generation &&
			a.Temporary == b.Temporary && (a.Status == "offline") == (b.Status == "offline") && canPreview(a) == canPreview(b)
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		p := project.Get()
		if !canPreview(p) || p.Temporary && p.Generation == "" {
			return nil
		}
		var docs func() []TaskDocument
		if o.Documents != nil && p.Ref != "" && p.Generation != "" && p.Status != "offline" {
			docs = core.NewMemoFunc(cx, o.Documents(cx, p), slices.Equal[[]TaskDocument]).Get
		}
		tab := core.NewSignal(cx, "docs")
		file := core.NewSignal(cx, "")
		expand := core.NewSignal(cx, "")
		active := core.NewMemo(cx, func() string {
			if o.menu.shown.Get() == "dialogue" {
				return "dialogue"
			}
			return tab.Get()
		})
		folio := core.Dynamic(func(cx *core.Scope) core.Node {
			key := active.Get()
			var history func() []VisitExcerpt
			if key == "history" && o.VisitHistory != nil && o.livePreview.Get() && p.Generation != "" && p.Ref != "" && p.Status != "offline" {
				history = o.VisitHistory(cx, p)
			}
			return workflowView(func() Project { return o.State().Current() }, func(p Project) core.Node {
				tabs := o.readerTabs(p, key, tab, w)
				var body core.Node
				switch key {
				case "history":
					body = o.replayLog(p, w, history)
				case "dialogue":
					body = o.replayConversation(p, w)
				default:
					body = o.replayDocuments(p, docs, file, expand, w)
				}
				return core.Box("flex-1 min-h-0 gap-[10px]", tabs, body)
			})
		})
		entry := intro(cx, 210*time.Millisecond)
		side := place(folio, x, y, w, h)
		if o.onPanel {
			// Size short documents and histories to their intrinsic height.
			// The existing scrollport takes over at the available height.
			side.Style.Height, side.Style.MaxHeight = core.Length{}, core.Pt(h)
		}
		side = o.folio(side, "reader")
		side.StyleFunc = func() core.Style {
			t := entry()
			return core.Style{Opacity: core.Alpha(float32(t)), Transform: core.Transform{TranslateX: core.Points(9 * (1 - t))}}
		}
		return instrumentLayer(side, core.Dynamic(func(cx *core.Scope) core.Node {
			key := expand.Get()
			if key == "" || docs == nil || active.Get() != "docs" {
				return nil
			}
			for _, d := range docs() {
				if d.Label == key {
					return o.readingWindow(cx, size, p, d, func() { expand.Set("") })
				}
			}
			return nil
		}))
	})
}

func (o observatory) readerTabs(p Project, active string, tab *core.Signal[string], width core.Points) core.View {
	step := focusStep(p)
	tabs := core.Box("h-[28px] flex-row items-center")
	tabs.Style.Gap = min(32, max(10, (width-180)/3))
	if o.onPanel {
		tabs.Style.Gap = 3
	}
	for _, t := range []struct {
		id, key, label string
		icon           symbol
	}{
		{"documents", "docs", "文档", lucide.Files},
		{"conversation", "dialogue", "对话", lucide.MessagesSquare},
		{"history", "history", "记录", lucide.ClockArrowLeft},
	} {
		color, icon, weight := o.muted, o.muted, ui.Medium
		if active == t.key {
			color, icon, weight = o.ink, o.projectInk(p), ui.Semibold
		}
		b := o.button(t.id, t.label, func() {
			if active == t.key {
				return
			}
			if t.key == "dialogue" {
				o.Act("step", step.ID)
				return
			}
			tab.Set(t.key)
			if active == "dialogue" {
				o.Act("list", "")
			}
		}, glyph(t.icon, 14, icon), o.lettering(t.label, 13, weight, color))
		b.Class = "h-[28px]"
		b.Style.Hover = nil
		b.Selected = func() bool { return active == t.key }
		if o.onPanel {
			b.Class = "h-[28px] px-[7px] rounded-full"
			b.Style.Gap = 5
			b.Style.Selected = &core.Style{Background: o.ink.Faded(.11)}
			b.Style.Hover = &core.Style{Background: o.wash}
		}
		if t.key == "dialogue" {
			b.Disabled = func() bool { return active != "dialogue" && !inspectable(p, step.ID) }
			b.Style.Disabled = &core.Style{Opacity: core.Alpha(.48), Cursor: core.CursorDefault}
		}
		tabs.Children = append(tabs.Children, b)
	}
	if active == "dialogue" {
		back := o.desktopIcon("back", "返回", lucide.ArrowLeft, "back")
		back.Class = "w-[26px] h-[26px] rounded-full"
		tabs.Children = append(tabs.Children, core.Box("flex-1 items-end", back))
	}
	return tabs
}

func (o observatory) readerTitle(label string, w core.Points) core.Text {
	t := o.lettering(label, min(23, max(17, w*.078)), ui.Semibold, o.ink)
	t.Style.LetterSpacing = .3
	t.Style.LineHeight = 27
	t.AdjustsFontSizeToFit, t.MinimumFontScale = true, .8
	return t
}
