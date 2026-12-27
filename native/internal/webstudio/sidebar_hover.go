//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// SidebarShell supplies the toggle itself. Find just that icon in its static
// views, leaving the content toolbar, drag handles and WebView alone.
func sidebarShell(shell ui.SidebarShell) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		s := shell
		s.SidebarActions = sidebarChildren(cx, s.SidebarActions)
		s.SidebarFooter = sidebarChildren(cx, s.SidebarFooter)
		var toggle func(core.Node) core.Node
		toggle = func(node core.Node) core.Node {
			switch n := node.(type) {
			case core.View:
				n.Children = slices.Clone(n.Children)
				for i, child := range n.Children {
					n.Children[i] = toggle(child)
				}
				return n
			case ui.IconButton:
				if n.Label == s.ToggleLabel {
					return sidebarControl(cx, n)
				}
			}
			return node
		}
		return toggle(s.Render(cx))
	})
}

func sidebarChildren(cx *core.Scope, nodes []core.Node) []core.Node {
	out := slices.Clone(nodes)
	for i, node := range nodes {
		out[i] = sidebarControl(cx, node)
	}
	return out
}

// NSGo's Sidebar owns selection, scrolling, key bindings and disclosure.
// WrapRegion decorates each keyed section and row in its original scope,
// including rows inserted after the editor sends a new list of projects.
func sidebarControl(cx *core.Scope, node core.Node) core.Node {
	switch n := node.(type) {
	case ui.Sidebar, ui.SidebarButton, ui.IconButton, base.Button:
		return sidebarControl(cx, n.Render(cx))
	case core.Scroll:
		n.Children = sidebarChildren(cx, n.Children)
		return n
	case base.Collapsible:
		n.Children = sidebarChildren(cx, n.Children)
		n.Content = sidebarControl(cx, n.Content)
		return n
	case core.View:
		if n.Role == core.RoleButton {
			n.StyleFunc = sidebarFeedback(cx, n.StyleFunc, n.Selected)
		} else {
			n.Children = sidebarChildren(cx, n.Children)
		}
		return n
	default:
		region, _ := core.WrapRegion(node, sidebarControl)
		return region
	}
}

// Only the control under the pointer needs a glass surface. Keep the
// built-in resting fill, selection and keyboard focus ring.
func sidebarFeedback(cx *core.Scope, original func() core.Style, selected func() bool) func() core.Style {
	colors := ui.ColorsOf(cx)
	return func() core.Style {
		var style core.Style
		if original != nil {
			style = original()
		}
		hover, press := float32(.11), float32(.19)
		on := selected != nil && selected()
		if on {
			hover, press = .17, .24
		}
		ink, glass := colors.Text(), supportsSidebarGlass(cx)
		feedback := func(prior *core.Style, alpha float32) *core.Style {
			var state core.Style
			if prior != nil {
				state = *prior
			}
			state.Background = ui.Alpha(ink, alpha)
			if glass {
				state.GlassEffect, state.GlassInteractive = core.GlassClear, true
			}
			return &state
		}
		style.Hover = feedback(style.Hover, hover)
		style.Active = feedback(style.Active, press)
		if glass {
			return style
		}
		// A rim distinguishes hover from a neighboring selected row. A
		// keyboard focus ring takes precedence over the hover outline.
		rim := ui.Alpha(ink, .16)
		if cx.Env().IncreaseContrast() {
			rim = ink
		}
		style.Hover.OutlineWidth, style.Hover.OutlineColor, style.Hover.OutlineOffset = 1, rim, -1
		if cx.Env().OS() == core.OSWindows && cx.Env().IncreaseContrast() {
			// Keep selection and focus visible even with a low-contrast accent.
			if on {
				style.OutlineWidth, style.OutlineColor, style.OutlineOffset = 1, ink, -1
			}
			style.FocusVisible = &core.Style{OutlineWidth: 2, OutlineColor: ink, OutlineOffset: -2}
		}
		return style
	}
}
