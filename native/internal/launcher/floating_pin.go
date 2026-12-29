//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	floatingPinSize = 24
	floatingPinGap  = 4
)

func (h hud) floatingPin(right core.Points) core.Node {
	m := h.hover
	pinned := func() bool { return !m.originalPeek.Get() }
	toggle := func() {
		if h.State().Page == "compact" {
			return
		}
		m.cancel()
		m.originalPeek.Set(!m.originalPeek.GetUntracked())
		// A keyboard or accessibility press can unpin outside the bar.
		if !m.overSurface {
			m.leave()
		}
	}
	icon := glyph(lucide.Pin, 14, h.muted)
	icon.StyleFunc = func() core.Style {
		if pinned() {
			return core.Style{Color: h.tint}
		}
		return core.Style{Transform: core.Transform{Rotate: 35}}
	}
	b := h.button("pin", "", toggle, icon)
	b.Style.Width, b.Style.Height = core.Pt(floatingPinSize), core.Pt(floatingPinSize)
	b.Style.CornerRadius = floatingPinSize / 2
	b.Style.Pressed = &core.Style{Background: h.tint.Faded(.16)}
	b.Style.Active = &core.Style{Transform: core.Transform{Scale: .9}}
	b.Pressed = pinned
	b.LabelFunc = func() string {
		if pinned() {
			return "取消固定"
		}
		return "固定展开"
	}
	b.HintFunc = func() string {
		if pinned() {
			return "已固定，取消后移出浮窗会自动收起"
		}
		return "固定本次展开，移出浮窗后保持打开"
	}
	return ui.Tooltip{Trigger: b, TextFunc: b.HintFunc, Placement: core.PlaceBottom,
		Style: core.Style{Position: core.Absolute, Right: core.Pt(right)}}
}
