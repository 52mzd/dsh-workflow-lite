//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// Hold the platform view above both shells. Changing its place preserves
// the WebView's page, message channel, focus model and uncommitted edits.
// Keep the sidebar's scroll and disclosure state alive while it is away.
func studioShell(cx *core.Scope, classic ui.SidebarShell, view core.WebView, ring func() bool) core.Node {
	editor := core.NewHolder(cx, func(cx *core.Scope) core.Node { return studioEditor(cx, view) })
	sidebar := core.NewHolder(cx, func(*core.Scope) core.Node { return core.Group(classic.Sidebar) })
	return core.Show{
		When: ring,
		Then: func(cx *core.Scope) core.Node {
			return ringShell(cx, editor.Place())
		},
		Else: func(*core.Scope) core.Node {
			s := classic
			s.Sidebar = []core.Node{sidebar.Place()}
			s.Content = []core.Node{editor.Place()}
			return sidebarShell(s)
		},
	}
}

func ringShell(cx *core.Scope, editor core.Node) core.Node {
	const height core.Points = 34
	if desktop.IsAvailable(cx) {
		desktop.SetTitleBar(cx, desktop.TitleBarHidden, height)
	}
	title := core.Text{Content: "SPECRUNE  /  RING", MaxLines: 1, Style: core.Style{
		FontSize: 10, FontWeight: ui.Medium, LetterSpacing: 2,
	}}
	header := core.View{
		TestID: "ring-title", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		StyleFunc: func() core.Style {
			if desktop.FullScreen(cx) {
				return core.Style{Display: core.DisplayNone}
			}
			h := height
			if cx.Env().OS() != core.OSMacOS {
				// The minimize/maximize buttons can require a taller strip.
				h = max(h, desktop.TitleBar(cx).Top)
			}
			safe := core.Insets(cx).Top
			style := core.Style{Height: core.Pt(h + safe), Padding: core.Edges{Top: safe}, Color: core.RGB(0x8396a8),
				FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
			// Windows draws the caption buttons in the system appearance,
			// independent of the dark scene below this strip.
			if cx.Env().OS() == core.OSWindows && cx.Env().IncreaseContrast() {
				colors := ui.ColorsOf(cx)
				style.Background, style.Color = colors.Background(), colors.Text()
			}
			return style
		},
		Children: []core.Node{title, titleBarDrag(cx)},
	}
	return core.View{TestID: "ring-shell", Style: ui.FillRest.Merge(core.Style{Background: core.RGB(0x03050a)}),
		Children: []core.Node{header, editor}}
}
