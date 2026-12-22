//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const desktopUnavailable = "当前系统或屏幕尺寸不支持全桌面"

func (h hud) skinPicker() core.Node {
	bar := core.Box("flex-row h-[44px] items-center mx-[10px]")
	bar.Style.Background = h.sheet.Faded(.26)
	bar.Style.CornerRadius = 14
	for _, choice := range []struct {
		skin      Skin
		id, title string
	}{
		{SkinOriginal, "original", "原版"},
		{SkinArc, "arc", "弧光 · 浮窗"},
		{SkinDesktop, "arc-desktop", "弧光 · 全桌面"},
		{SkinRing, "arc-ring", "弧光 · 星环"},
	} {
		selected := choice.skin == h.skin
		ink := h.muted
		if selected {
			ink = h.tint
		}
		label := hudLabel(choice.title, 12, ui.Semibold, ink)
		label.AdjustsFontSizeToFit, label.MinimumFontScale = true, .85
		b := h.button("skin-"+choice.id, choice.title, func() { h.Act("skin", string(choice.skin)) })
		b.Class = "flex-1 min-w-0 h-full"
		b.Style.Gap, b.Style.CornerRadius = 4, 14
		b.Selected = func() bool { return selected }
		if selected {
			b.Style.Background = h.selection
			b.Style.BorderWidth, b.Style.BorderColor = 1, h.tint.Faded(.42)
			if choice.skin == SkinOriginal {
				b.Children = append(b.Children, glyph(lucide.Check, 13, ink))
			}
		}
		if choice.skin == SkinDesktop {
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

// The border encloses both press targets. Keeping the row mounted lets
// selection and the scroll anchor survive a change to the live timeline.
func (h hud) arcRow(ref *core.Ref, pick core.View, trail core.Node) core.Node {
	selected := pick.Selected
	pick.Style.Padding = core.Edges{Left: 12, Right: 12}
	pick.Style.CornerRadius = 16
	pick.StyleFunc = func() core.Style {
		if selected() {
			return core.Style{Height: core.Pt(98)}
		}
		return core.Style{Height: core.Pt(64)}
	}
	row := core.View{Ref: ref, Class: "mx-[9px] my-[1px]", Children: []core.Node{pick, trail}}
	row.StyleFunc = func() core.Style {
		if !selected() {
			return core.Style{Borders: core.Edges{Bottom: 1}, BorderColor: h.edge}
		}
		return core.Style{Background: h.selection, CornerRadius: 18, BorderWidth: 1, BorderColor: h.tint.Faded(.36)}
	}
	return row
}

func (h hud) arcProject(p Project, selected bool, kind, status symbol) core.Node {
	name, task := h.names.Get()[p.Root], hudLabel(detail(p), 12, ui.Medium, h.muted)
	if !selected {
		icon := core.Box("items-center justify-center w-[32px] h-[32px]", glyph(kind, 17, h.muted))
		icon.Style.Background, icon.Style.CornerRadius = h.tint.Faded(.1), 10
		ink := h.muted
		state := statusLabel(p)
		if p.Status == "waiting" || p.Status == "offline" {
			ink = h.dot(p)
		} else if canPreview(p) && liveStep(p, focusStep(p)) && !p.managed() {
			state = stageLabel(p, true)
		}
		return core.Box("flex-1 min-w-0 flex-row items-center gap-[10px]", icon,
			core.Box("flex-1 min-w-0 gap-[4px]", hudLabel(name, 13, ui.Semibold, h.ink), task),
			core.Box("max-w-[138px]", hudLabel(activityLabel(p, state, ""), 11, ui.Medium, ink)))
	}
	meta := activityLabel(p, statusLabel(p), stageLabel(p, true))
	return core.Box("flex-1 min-w-0 flex-row items-center gap-[13px]", h.arcMeter(p, 80),
		core.Box("flex-1 min-w-0 gap-[7px]", hudLabel(name, 16, ui.Semibold, h.ink), task,
			core.Box("flex-row items-center gap-[6px]", glyph(status, 13, h.dot(p)), hudLabel(meta, 12, ui.Semibold, h.tint))))
}
