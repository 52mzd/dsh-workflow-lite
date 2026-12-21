//go:build windows || (linux && !android)

package webstudio

// These hosts use the window manager's own drag and double-click behavior.
func titleBarDoubleClickAction() string { return "" }
