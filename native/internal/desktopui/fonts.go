//go:build windows || (darwin && !ios) || (linux && !android)

// Package desktopui holds native presentation shared by both desktop windows.
package desktopui

import (
	"runtime"

	"github.com/nsgo-dev/nsgo/core"
)

// Prefer a face with Han coverage. Some DirectWrite implementations can
// select a Latin face but cannot fall back to a different family per glyph.
const WindowsFamily = "Microsoft YaHei UI, Microsoft YaHei, Noto Sans CJK SC, Noto Sans SC, Heiti SC, Arial Unicode MS, Segoe UI"

// Canvas text does not inherit the font of the surrounding native view.
// Keep the family identical when measuring a label and when painting it.
func Font(size core.Points, weight core.FontWeight) core.Font {
	font := core.Font{Size: size, Weight: weight}
	if runtime.GOOS == "windows" {
		font.Family = WindowsFamily
	}
	return font
}
