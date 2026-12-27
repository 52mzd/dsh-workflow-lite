//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// studio/commands.ts owns eligibility, order and labels for both window modes.
// Only the native presentation belongs here. Unknown icons fall back to text.
type toolbarItem struct{ Action, Label, Tone string }

// The native window is ready before the first studio_chrome message.
// A subsequent explicit empty tool list must stay empty.
func (s chromeState) startupPicker() bool { return s.Tools == nil && s.Page == "home" }

var toolIcons = map[string]func() *core.SVG{
	"edit": lucide.ArrowLeft, "progress": lucide.Radio, "definition": lucide.ListChecks,
	"unlink": lucide.Unlink, "tasks": lucide.Link2, "hosting": lucide.PackagePlus,
	"guide": lucide.BookOpen, "choose": lucide.FolderOpen, "add-project": lucide.Plus,
}

func (w *Window) toolbar(cx *core.Scope) core.Node {
	// A title edit or a change of enabled state must not recreate buttons
	// under the pointer. Only replace them when the presented tools change.
	tools := core.NewMemoFunc(cx, w.chrome.Get, func(a, b chromeState) bool {
		return a.Host == b.Host && (a.Waiting == "") == (b.Waiting == "") &&
			a.startupPicker() == b.startupPicker() && slices.Equal(a.Tools, b.Tools)
	})
	return core.Dynamic(func(cx *core.Scope) core.Node { return w.toolbarItems(cx, tools.Get()) })
}

func (w *Window) toolbarItems(cx *core.Scope, s chromeState) core.Node {
	if s.startupPicker() {
		return w.clientPicker(cx, s.Host)
	}
	items := make([]core.Node, 0, len(s.Tools))
	for _, tool := range s.Tools {
		switch tool.Action {
		case "host":
			items = append(items, w.clientPicker(cx, s.Host))
		case "new":
			items = append(items, ui.IconButton{Label: tool.Label, Shortcut: "mod+n", Variant: ui.IconButtonPrimary, Icon: lucide.Plus, OnPress: w.action(tool.Action)})
		default:
			variant := ui.ButtonGhost
			switch tool.Tone {
			case "primary":
				variant = ui.ButtonPrimary
			case "tinted":
				variant = ui.ButtonTinted
			case "secondary":
				variant = ui.ButtonSecondary
			}
			icon := toolIcons[tool.Action]
			if tool.Action == "runs" {
				icon = lucide.Activity
				if s.Waiting != "" {
					icon = lucide.ShieldQuestionMark
				}
			}
			items = append(items, ui.Button{Text: tool.Label, Variant: variant, Icon: icon, OnPress: w.action(tool.Action), Disabled: func() bool { return w.chrome.Get().Busy }, Style: core.Style{CornerRadius: 14}})
		}
	}
	return core.Box("flex-row gap-2 items-center", items...)
}
