//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const desktopUnavailable = "当前系统或屏幕尺寸不支持全桌面"

func (s Skin) title() string {
	if s == SkinDesktop {
		return "Specrune Ring"
	}
	return "specrune"
}

func (h hud) skinPicker() core.Node {
	bar := core.Box("flex-row h-[44px] items-center mx-[10px]")
	bar.Style.Background = h.sheet.Faded(.26)
	bar.Style.CornerRadius = 14
	for _, skin := range []Skin{SkinOriginal, SkinDesktop} {
		id := string(skin)
		if skin == SkinOriginal {
			id = "original"
		}
		title := skin.title()
		selected := skin == h.skin
		ink := h.muted
		if selected {
			ink = h.tint
		}
		label := hudLabel(title, 12, ui.Semibold, ink)
		label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .85
		b := h.button("skin-"+id, title, func() { h.Act("skin", string(skin)) })
		b.Class = "flex-1 min-w-0 h-full"
		b.Style.Gap, b.Style.CornerRadius = 4, 14
		b.Selected = func() bool { return selected }
		if selected {
			b.Style.Background = h.selection
			b.Style.BorderWidth, b.Style.BorderColor = 1, h.tint.Faded(.42)
			b.Children = append(b.Children, glyph(lucide.Check, 13, ink))
		}
		if skin == SkinDesktop {
			b.Disabled = func() bool { return !h.State().CanDesktop }
			b.Style.Disabled = &core.Style{Opacity: core.Alpha(.55), Cursor: core.CursorDefault}
			b.HintFunc = func() string {
				if !h.State().CanDesktop {
					return desktopUnavailable
				}
				return "在当前显示器上展开工作流"
			}
		}
		b.Children = append(b.Children, label)
		bar.Children = append(bar.Children, b)
	}
	return bar
}
