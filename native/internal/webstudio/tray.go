//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	_ "embed"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// Feather and check layers from assets/AppIcon.icon, fitted to the status
// bar without the app icon's safe area. AppKit tints the transparent mask.
//
//go:generate go run tray_icons.go
//go:embed tray-template.png
var trayTemplate []byte

//go:embed tray.png
var trayIcon []byte

func (w *Window) bindTray(cx *core.Scope) {
	main := desktop.CurrentWindow(cx)
	if main == nil {
		return
	}
	opts := desktop.TrayOptions{Tooltip: appName, Menu: w.trayMenu}
	switch cx.Env().OS() {
	case core.OSMacOS:
		opts.Icon, opts.Template = trayTemplate, true
	case core.OSWindows:
		opts.Icon = trayIcon
	}
	if opts.Icon != nil {
		w.tray = desktop.NewTray(cx, opts)
	}
	desktop.OnReopen(cx, main.Focus)
	var monitor *desktop.Window
	if w.monitor != nil {
		monitor = w.monitor.window
		monitor.OnClosing(cx, func(c *desktop.WindowClosing) { c.Cancel(); w.launcherAction("hide", "") })
	}
	main.OnClosing(cx, func(c *desktop.WindowClosing) {
		if c.Canceled() {
			return
		}
		// With no other entry let the normal last-window quit guard run.
		if w.closing == nil && monitor.Closed() && !w.hasSystemEntry() {
			return
		}
		c.Cancel()
		if w.closing == nil {
			main.Hide()
		}
	})
	// Visibility is tracked, including loss of the notification area while
	// both windows are hidden. A temporary fallback never changes preferences.
	cx.Effect(func() {
		if main.Closed() || main.Visible() || monitor.Visible() || w.hasSystemEntry() {
			return
		}
		if monitor.Closed() {
			main.Show()
			return
		}
		w.monitor.setPage("compact")
		monitor.Show()
	})
}

func (w *Window) hasSystemEntry() bool {
	// A hidden macOS menu bar also reports an occluded icon. The Dock still
	// delivers OnReopen, so entering full screen must not reveal a window.
	return w.tray.Visible() || w.tray != nil && w.cx.Env().OS() == core.OSMacOS
}

func (w *Window) trayMenu() []desktop.MenuItem {
	l := w.monitor
	toggle := desktop.MenuItem{Label: "显示桌面监控", Disabled: l == nil || l.window.Closed() || w.closing != nil}
	if l != nil && l.window.Visible() && !desktop.Minimized(l.cx) {
		toggle.Label = "隐藏桌面监控"
		toggle.OnSelect = func() { w.launcherAction("hide", "") }
	} else {
		toggle.OnSelect = func() {
			if l == nil || l.window.Closed() || w.closing != nil {
				return
			}
			l.restore(w.cx)
		}
	}
	return []desktop.MenuItem{
		{Label: "显示主窗口", OnSelect: desktop.CurrentWindow(w.cx).Focus},
		toggle,
		{Separator: true},
		{Label: "退出 " + appName, Disabled: w.closing != nil, OnSelect: func() { desktop.RequestQuit(w.cx) }},
	}
}
