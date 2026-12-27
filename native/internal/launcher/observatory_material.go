//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	panelMaterialKey = "studio.launcher.observatory.material"
	folioPadding     = 16
)

func panelsEnabled(cx *core.Scope) bool {
	value, _ := cx.Storage().GetItem(panelMaterialKey)
	return value != "clear"
}

// Preserve project identity on the dial. Bright project hues only need
// a deeper foreground when used as text on light glass.
func (o observatory) projectInk(p Project) core.Color {
	ink := o.orbitFocus.projectInk(p)
	if o.onPanel && !o.dark {
		return ui.Mix(ink, o.ink, .56)
	}
	return ink
}

// Only the menu and the two folios read this preference. Changing the
// material must not replace the orbit, its camera or the monitor window.
func (o observatory) panelInk(cx *core.Scope) observatory {
	if !panelsEnabled(cx) {
		return o
	}
	return o.materialInk(cx)
}

// The small toolbars and settings already have a permanent surface.
// Keep them on the same material without observing the panel switch.
func (o observatory) materialInk(cx *core.Scope) observatory {
	o.onPanel = true
	if o.contrast {
		return o
	}
	mac := cx.Env().OS() == core.OSMacOS
	o.nativeBlur = mac && !o.glass
	// Native regular glass follows the window appearance, unlike the
	// always-dark dial. Use neutral ink and leave the material untinted.
	o.dark = (!mac && !o.windows) || cx.Dark()
	if o.dark {
		o.sheet, o.ink = core.RGB(0x1c1c1e), core.RGB(0xffffff)
		o.muted, o.tint = core.RGB(0xe4e4ea), core.RGB(0xadd6ff)
	} else {
		o.sheet, o.ink = core.RGB(0xf7f7f9), core.RGB(0x111114)
		o.muted, o.tint = core.RGB(0x39393e), core.RGB(0x004c9e)
	}
	o.edge, o.wash = o.ink.Faded(.14), o.ink.Faded(.08)
	o.selection = o.ink.Faded(.12)
	return o
}

func (o observatory) materialStyle(radius core.Points) core.Style {
	style := core.Style{CornerRadius: radius}
	switch {
	case o.contrast:
		style.BorderWidth, style.BorderColor, style.Background = 1, o.edge, o.sheet
	case o.glass:
		o.regularGlass(&style)
	case o.basicEffects:
		style.BorderWidth, style.BorderColor, style.Background = 1, o.edge, o.sheet.Faded(.8)
	case o.nativeBlur:
		// A non-default material asks AppKit to sample behind our
		// transparent window. A radius by itself only sees the window.
		style.BackdropFilters = []core.Filter{core.Blur(18)}
		style.BackdropMaterial = core.BackdropRegular
	default:
		style.Background = o.sheet.Faded(.82)
	}
	return style
}

// One decoration per content column. Negative insets leave row metrics,
// scrollports, hover ownership and the gaps between panels unchanged.
func (o observatory) panel(v core.View, id string, dx, dy, radius core.Points) core.View {
	if !o.onPanel {
		return v
	}
	style := o.materialStyle(radius)
	if o.windows && o.glass {
		// The Windows glass pass writes opaque pixels. Blend only this
		// decoration, never a text label or the transparent desktop root.
		style.Opacity = core.Alpha(.87)
	}
	style.Position = core.Absolute
	style.Left, style.Right = core.Pt(-dx), core.Pt(-dx)
	style.Top, style.Bottom = core.Pt(-dy), core.Pt(-dy)
	back := core.View{TestID: "launcher-material-" + id, Style: style, PointerEvents: core.PointerEventsNone}
	v.Children = append([]core.Node{back}, v.Children...)
	return v
}

func (o observatory) folio(v core.View, id string) core.View {
	return o.panel(v, id, folioPadding, 12, 20)
}

func (o observatory) peekPanel(id string, v core.View, l peekColumns, box core.Bounds) core.View {
	// In compact work areas adjacent levels can be stacked 12pt apart.
	dy := core.Points(7)
	if l.stacked() || l.trail.Origin.X == l.detail.Origin.X {
		dy = 4
	}
	return insidePeek(o.panel(v, id, 10, dy, 15), box)
}

func (o observatory) panelPicker(cx *core.Scope) core.Node {
	store := cx.Storage()
	row := core.Box("h-[30px] flex-row items-center rounded-full p-[3px]")
	row.Style.Background = o.wash
	enabled := panelsEnabled(cx)
	name := "半透明"
	switch {
	case o.contrast:
		name = "高对比度"
	case o.windows && o.glass:
		name = "玻璃"
	case o.glass:
		name = "液态玻璃"
	case cx.Env().OS() == core.OSMacOS:
		name = "毛玻璃"
	}
	for _, option := range []struct{ value, label string }{{"glass", name}, {"clear", "透明"}} {
		selected := enabled == (option.value == "glass")
		color := o.muted
		if selected {
			color = o.ink
		}
		b := o.button("material-"+option.value, "菜单与流程图 · "+option.label, func() {
			_ = store.SetItem(panelMaterialKey, option.value)
		}, hudLabel(option.label, 12, ui.Medium, color))
		b.Class = "h-[24px] px-[11px] rounded-full"
		b.Hint = "菜单与流程图 · " + option.label
		b.Selected = func() bool { return selected }
		b.Style.Selected = &core.Style{Background: o.ink.Faded(.17)}
		row.Children = append(row.Children, b)
	}
	return core.Box("flex-row items-center gap-[8px]", hudLabel("菜单与流程图", 12, ui.Medium, o.muted), row)
}
