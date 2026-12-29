//go:build nsgotest && !integration && darwin && !ios

package webstudio

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// AppKit can send a new enter event when the window shrinks under a
// stationary pointer. Use the system clock so the native resize and hover
// timers run together. Run with NSGO_TEST_TARGET=macos and -tags=nsgotest.
func TestOriginalMoonNativeHover(t *testing.T) {
	if nsgotest.Target() != "macos" {
		t.Skip("requires the macOS NSGo test host")
	}
	w := &Window{ws: &workspace{}}
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		app.SetMainView(func(cx *core.Scope) core.Node {
			w.cx = cx
			w.prepareLauncher(cx)
			w.monitor.window.Show()
			return core.View{}
		})
	}, nsgotest.Measure())
	widget := app.Surface("id:launcher")
	check := func(folded bool) {
		t.Helper()
		// Wait past the transition and both the open and close delays.
		app.Advance(time.Second)
		if widget.Exists("id:launcher-lunar-dial") != folded || widget.Exists("id:launcher-chevron") == folded {
			t.Fatalf("expected folded=%t, got %v", folded, widget.Texts())
		}
	}
	widget.Hover("id:launcher-toggle")
	check(false)
	widget.Key("escape")
	check(true)
	// Refresh the test pointer's target after each native view replacement.
	// HoverOut sends exits only to views previously visited by Hover.
	widget.Hover("id:launcher-toggle")
	widget.HoverOut()
	widget.Hover("id:launcher-toggle")
	check(false)
	const pin = "id:launcher-pin"
	widget.Hover(pin)
	widget.Press(pin)
	widget.HoverOut()
	check(false)
	widget.Hover(pin)
	widget.Press(pin)
	check(false)
	widget.HoverOut()
	check(true)
}
