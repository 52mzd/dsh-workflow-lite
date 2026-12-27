//go:build nsgotest && !integration && (windows || (darwin && !ios))

package webstudio

import (
	"testing"
	"time"

	_ "github.com/nsgo-dev/nsgo" // link the native test host
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// Run with NSGO_TEST_TARGET=macos (or windows), -tags=nsgotest and
// -run '^TestTrayNative$'. The test host acts on its own status item only.
func TestTrayNative(t *testing.T) {
	if nsgotest.Target() == "" {
		t.Skip("requires the native NSGo test host")
	}
	os := core.OSMacOS
	if nsgotest.Target() == "windows" {
		os = core.OSWindows
	}
	app, w := trayHarness(t, os, true)
	type status struct{ main, monitor, minimized, saving bool }
	check := func(want status) {
		t.Helper()
		observed := make(chan status, 1)
		app.WaitUntil(5*time.Second, func() bool {
			app.Post(func() {
				observed <- status{w.monitor.main.Visible(), w.monitor.window.Visible(), desktop.Minimized(w.cx), w.closing != nil}
			})
			app.Settle()
			return <-observed == want
		})
	}
	if len(app.Trays()) != 1 {
		t.Fatal("missing native tray")
	}
	editor := app.Surface("id:editor")
	editor.Close()
	check(status{})
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	app.ChoosePopup("显示桌面监控")
	check(status{monitor: true})
	chooseTray(app, "隐藏桌面监控")
	check(status{})
	chooseTray(app, "显示主窗口")
	check(status{main: true})
	app.Post(func() { desktop.MinimizeWindow(w.cx) })
	check(status{main: true, minimized: true})
	chooseTray(app, "显示主窗口")
	check(status{main: true})
	editor.Close()
	chooseTray(app, "退出 SpecRune")
	check(status{main: true, saving: true})
}
