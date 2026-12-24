//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// One neutral edge for both idle and highlighted text. A tight shadow
// separates thin strokes from a bright desktop, while a wider falloff
// keeps the space between lines transparent.
func (o observatory) lettering(text string, size core.Points, weight core.FontWeight, tone core.Color) core.Text {
	label := hudLabel(text, size, weight, tone)
	if o.onPanel {
		if o.contrast {
			label.Style.Color = o.ink
		}
		return label
	}
	if o.contrast {
		label.Style.Color, label.Style.Background = o.ink, o.sheet
		return label
	}
	if tone == o.muted {
		label.Style.Color = core.RGB(0xe1ebf4)
	}
	if size <= 13 && weight == ui.Regular {
		label.Style.FontWeight = ui.Medium
	}
	label.Style.TextShadowColor = core.RGB(0x000000)
	label.Style.TextShadowOffset = core.Point{Y: 1}
	label.Style.TextShadowRadius = 1.15
	label.Style.Filters = []core.Filter{
		core.DropShadow(core.Point{}, 1, core.RGB(0x000000)),
		core.DropShadow(core.Point{}, 2.75, core.RGBA(0x000000, .98)),
	}
	return label
}

func (o observatory) beacon(tone core.Color) core.View {
	return core.View{Class: "w-[7px] h-[7px] rounded-full", Style: core.Style{
		Background: tone, Shadows: []core.BoxShadow{{Blur: 8, Spread: 1, Color: tone.Faded(.72)}},
	}}
}

// The replay breadcrumb belongs to the left folio, including when the
// current conversation has not bound a task yet.
func (o observatory) masthead(mode string, w core.Points) core.Node {
	if mode == replay {
		title := o.lettering("SPECRUNE RING", 12, ui.Semibold, o.ink)
		title.Style.LetterSpacingEm = .13
		note := o.lettering("", 12, ui.Medium, o.muted)
		note.ContentFunc = func() string {
			s := o.State()
			if s.Notice != "" {
				return s.Notice
			}
			if p := s.Current(); canPreview(p) && s.Page != "directory" {
				return activityLabel(p, statusLabel(p), "")
			}
			return ""
		}
		return core.Box("h-[40px] flex-row items-center pl-[10px] gap-[10px]", glyph(lucide.Orbit, 17, o.ink), title, note)
	}
	meta := o.lettering("", 13, ui.Medium, o.muted)
	meta.ContentFunc = func() string {
		s := o.State()
		if s.Notice != "" {
			return s.Notice
		}
		return fmt.Sprintf("正在观测  %02d  个项目", len(s.Projects))
	}
	fs := min(33, w*.0205)
	brand := o.lettering("SPECRUNE", fs, 300, o.ink)
	brand.Style.LetterSpacingEm = .16
	name := brand
	name.Content = "RING"
	zh := o.lettering("符文星环", fs*.64, ui.Medium, o.muted)
	zh.Style.LetterSpacingEm = .19
	column := core.Box("flex-1", brand, core.Box("flex-row items-center gap-[8px]", name, zh),
		core.Box("flex-row items-center pt-[4px] gap-[9px]", o.beacon(o.live), meta, glyph(lucide.ChevronDown, 13, o.muted)))
	b := o.button("directory", "所有项目", o.command("directory"), column)
	b.Class = "flex-1 px-[9px] rounded-[14px]"
	return b
}
