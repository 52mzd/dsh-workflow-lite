//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Desktop captions sit directly over other apps. Keep contrast close to
// the glyphs, with a soft falloff into the transparent area around them.
func (o observatory) lettering(text string, size core.Points, weight core.FontWeight, tone core.Color) core.Text {
	label := hudLabel(text, size, weight, tone)
	if o.contrast {
		label.Style.Color, label.Style.Background = o.ink, o.sheet
		return label
	}
	label.Style.TextShadowOffset = core.Point{Y: 1}
	label.Style.TextShadowRadius = 1.5
	label.Style.Filters = []core.Filter{core.DropShadow(core.Point{}, max(3, size*.11), o.sheet), core.DropShadow(core.Point{}, 1.4, o.sheet)}
	label.Style.TextShadowColor = o.sheet
	return label
}

func (o observatory) beacon(tone core.Color) core.View {
	return core.View{Class: "w-[7px] h-[7px] rounded-full", Style: core.Style{
		Background: tone, Shadows: []core.BoxShadow{{Blur: 8, Spread: 1, Color: tone.Faded(.72)}},
	}}
}

// The whole masthead is the project picker. The replay view keeps the
// breadcrumb compact so there is room for the larger task heading below.
func (o observatory) masthead(mode string, w core.Points) core.Node {
	meta := o.lettering("", 13, ui.Medium, o.muted)
	meta.ContentFunc = func() string {
		s := o.State()
		if s.Notice != "" {
			return s.Notice
		}
		if mode == replay && s.Current().Root != "" {
			return o.names.Get()[s.Current().Root]
		}
		return fmt.Sprintf("正在观测  %02d  个项目", len(s.Projects))
	}
	if mode == replay {
		return core.Dynamic(func(*core.Scope) core.Node {
			if o.menu.shown.Get() == "directory" {
				title := o.lettering("SPECRUNE RING", 12, ui.Semibold, o.ink)
				title.Style.LetterSpacingEm = .13
				return core.Box("h-[40px] flex-row items-center pl-[10px] gap-[10px]", glyph(lucide.Orbit, 17, o.ink), title)
			}
			b := o.button("directory", "所有项目", o.command("directory"), glyph(lucide.ArrowLeft, 16, o.ink), o.lettering("所有项目", 14, ui.Semibold, o.ink), o.lettering(" / ", 13, ui.Medium, o.muted), meta)
			b.Class = "h-[40px] px-[10px] rounded-[12px]"
			b.Style.JustifyContent = core.JustifyStart
			return core.Box("flex-row min-w-0", b)
		})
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
