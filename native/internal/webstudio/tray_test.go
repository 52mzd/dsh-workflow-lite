//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"encoding/json"
	"image/png"
	"slices"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func trayHarness(t *testing.T, os core.OS, withMonitor bool) (*nsgotest.App, *Window) {
	t.Helper()
	env := desktopMonitorEnvironment()
	env.OS = os
	w := &Window{ws: &workspace{}}
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		app.SetMainView(func(cx *core.Scope) core.Node {
			if withMonitor {
				w.prepareLauncher(cx)
			}
			return core.Func(func(editor *core.Scope) core.Node {
				w.cx = editor
				editor.ProvideAccess(web.LocalAccess{})
				desktop.OnQuitRequest(editor, w.onQuit)
				cx.Run(func() { w.bindTray(cx) })
				return core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}}
			})
		})
	}, nsgotest.Environment(env), nsgotest.Storage(map[string]string{
		launcherKey: `{"desktop":true,"hidden":true,"registeredOnly":true}`,
	}))
	return app, w
}

func chooseTray(app *nsgotest.App, label string) {
	app.ClickTrayIndex(0, core.MouseButtonRight)
	app.ChoosePopup(label)
}

func traySaveResult(app *nsgotest.App, w *Window, id string, saved bool) {
	data, _ := json.Marshal(map[string]any{"id": id, "saved": saved})
	app.Post(func() { w.acknowledge(data, func(any, error) {}) })
	app.Settle()
}

func TestTrayWindowsAndMac(t *testing.T) {
	for _, tc := range []struct {
		name          string
		os            core.OS
		width, height int
	}{
		{"Windows", core.OSWindows, 32, 32},
		{"macOS", core.OSMacOS, 40, 36},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, w := trayHarness(t, tc.os, true)
			l := w.monitor
			trays := app.Trays()
			if len(trays) != 1 || trays[0].Tooltip != "SpecRune" || trays[0].Template != (tc.os == core.OSMacOS) {
				t.Fatal("missing status item or incorrect platform appearance")
			}
			icon, err := png.Decode(bytes.NewReader(trays[0].Icon))
			if err != nil || icon.Bounds().Dx() != tc.width || icon.Bounds().Dy() != tc.height {
				t.Fatal("invalid tray PNG", err)
			}
			if app.CloseWindow() || l.main.Visible() || l.window.Visible() || app.Quits != 0 || w.closing != nil {
				t.Fatal("closing the editor changed a hidden monitor or started to quit")
			}
			app.ClickTrayIndex(0, core.MouseButtonLeft)
			app.ChoosePopup("显示桌面监控")
			if l.main.Visible() || !l.window.Visible() || l.prefs.Hidden || !l.prefs.Desktop {
				t.Fatal("showing the monitor changed its level or revealed the editor")
			}
			l.setPage("list")
			chooseTray(app, "显示主窗口")
			if !l.main.Visible() || !l.window.Visible() || l.state.GetUntracked().Page != "list" {
				t.Fatal("restoring the editor folded or hid the monitor")
			}
			if app.CloseWindow() || l.main.Visible() || !l.window.Visible() || l.state.GetUntracked().Page != "list" {
				t.Fatal("closing the editor changed the expanded monitor")
			}
			chooseTray(app, "隐藏桌面监控")
			saved, _ := w.cx.Storage().GetItem(launcherKey)
			prefs := parseLauncherPrefs(saved)
			if l.main.Visible() || l.window.Visible() || !prefs.Hidden || !prefs.Desktop || !prefs.RegisteredOnly {
				t.Fatalf("hiding the monitor changed other preferences or revealed the editor: %s", saved)
			}
			app.Launch(nsgotest.Launch{})
			if !l.main.Visible() || l.window.Visible() {
				t.Fatal("reopening did not recover just the editor")
			}
			env := desktopMonitorEnvironment()
			env.OS, env.Minimized = tc.os, true
			app.SetEnvironment(env)
			before := len(app.Window)
			chooseTray(app, "显示主窗口")
			if !slices.Contains(app.Window[before:], nsgotest.WindowRequest{Action: nsgotest.WindowOrderFront}) {
				t.Fatal("minimized editor did not receive a focus request")
			}
		})
	}
}

func TestTrayLoss(t *testing.T) {
	app, w := trayHarness(t, core.OSWindows, true)
	l := w.monitor
	app.CloseWindow()
	app.SetTrayVisible("index:0", false)
	if !l.window.Visible() || l.main.Visible() || !l.prefs.Hidden || l.state.GetUntracked().Page != "compact" {
		t.Fatal("lost notification area did not temporarily recover the monitor")
	}
	if app.Surface("id:launcher").Close() || !l.main.Visible() || l.window.Visible() {
		t.Fatal("last visible window failed to restore the editor")
	}
	app.CloseWindow()
	if !l.window.Visible() || l.main.Visible() {
		t.Fatal("unavailable tray left the application unreachable")
	}
	app.SetTrayVisible("index:0", true)
	chooseTray(app, "隐藏桌面监控")
	if l.main.Visible() || l.window.Visible() {
		t.Fatal("tray recovery failed to restore background mode")
	}
	app.Post(l.window.Close)
	app.Settle()
	app.ClickTrayIndex(0, core.MouseButtonLeft)
	if len(app.PopupMenu) != 4 || !app.PopupMenu[1].Disabled {
		t.Fatal("closed monitor offered a usable command")
	}
	app.ClosePopup()
	app.SetTrayVisible("index:0", false)
	if !l.main.Visible() {
		t.Fatal("lost both tray and monitor without restoring the editor")
	}
}

func TestTrayAutohideUsesDock(t *testing.T) {
	app, w := trayHarness(t, core.OSMacOS, true)
	app.SetTrayVisible("index:0", false)
	app.CloseWindow()
	if w.monitor.main.Visible() || w.monitor.window.Visible() {
		t.Fatal("auto-hidden menu bar revealed a window")
	}
	app.Launch(nsgotest.Launch{})
	if !w.monitor.main.Visible() {
		t.Fatal("Dock failed to recover the editor")
	}
}

func TestTrayQuitGuard(t *testing.T) {
	app, w := trayHarness(t, core.OSWindows, true)
	app.CloseWindow()
	w.launching = true
	chooseTray(app, "退出 SpecRune")
	if w.closing != nil || app.Quits != 0 || !w.monitor.main.Visible() {
		t.Fatal("quit while writing")
	}
	w.launching = false
	app.CloseWindow()
	chooseTray(app, "退出 SpecRune")
	attempt := w.closing
	if attempt == nil || app.Quits != 0 || !w.monitor.main.Visible() {
		t.Fatal("did not bring up the editor and wait for save")
	}
	app.RequestQuit(false)
	if app.CloseWindow() || !w.monitor.main.Visible() || w.closing != attempt {
		t.Fatal("reentrant close destroyed or hid the saving editor")
	}
	app.Advance(time.Second)
	commands := app.Find("id:editor").WebCommands
	if len(commands) != 2 || commands[0].Value != commands[1].Value || !bytes.Contains([]byte(commands[0].Value), []byte(attempt.id)) {
		t.Fatalf("quit did not retry the same request: %+v", commands)
	}
	traySaveResult(app, w, "wrong", true)
	if w.closing != attempt {
		t.Fatal("accepted a stale save")
	}
	traySaveResult(app, w, attempt.id, false)
	if app.Quits != 0 || w.closing != nil || !w.monitor.main.Visible() {
		t.Fatal("failed save did not return to the editor")
	}
}

func TestTraySaveTimeout(t *testing.T) {
	app, w := trayHarness(t, core.OSMacOS, true)
	app.CloseWindow()
	chooseTray(app, "退出 SpecRune")
	id := w.closing.id
	// Each retry schedules the next timer on the UI thread.
	for range 20 {
		app.Advance(time.Second)
	}
	if len(app.Alerts()) != 1 || app.Alerts()[0].Title != "尚未确认保存" {
		t.Fatal("missing save timeout confirmation")
	}
	app.Answer(0)
	traySaveResult(app, w, id, true)
	if w.closing != nil || !w.monitor.main.Visible() || app.Quits != 0 {
		t.Fatal("late save overrode the user's decision to keep the editor")
	}
}

func TestTrayStopConfirmation(t *testing.T) {
	app, w := trayHarness(t, core.OSWindows, true)
	// Run only the isolated fixture. A paused job must outlive cancellation
	// of the quit dialog, and Window.Close must stop it on confirmed exit.
	waiting := make(chan struct{}, 1)
	job, err := runner.Start(runner.Request{
		Workspace: t.TempDir(), HistoryDir: t.TempDir(), Engine: "codex",
		Executable: fixtureClient(t, t.TempDir(), "codex"),
		Steps:      []runner.Step{{ID: "1", Name: "确认", Prompt: "test", Pause: true}},
	}, func(run runner.Run) {
		if run.Status == "waiting" {
			waiting <- struct{}{}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	w.job = job
	t.Cleanup(w.Close)
	select {
	case <-waiting:
	case <-job.Done():
		t.Fatal("fixture failed before reaching the pause")
	case <-time.After(8 * time.Second):
		t.Fatal("fixture did not pause")
	}
	for choice := range 2 {
		app.CloseWindow()
		chooseTray(app, "退出 SpecRune")
		id := w.closing.id
		traySaveResult(app, w, id, true)
		traySaveResult(app, w, id, true)
		if len(app.Alerts()) != 1 || app.Quits != 0 || !w.closing.claimed {
			t.Fatal("stop confirmation missing or duplicated")
		}
		app.Answer(choice)
		if w.closing != nil || app.Quits != choice || !w.monitor.main.Visible() {
			t.Fatalf("incorrect stop decision %d", choice)
		}
		select {
		case <-job.Done():
			t.Fatal("job was stopped before application shutdown")
		default:
		}
	}
	app.Post(w.monitor.main.Close)
	app.Settle()
	w.Close()
	w.job = nil
	select {
	case <-job.Done():
	default:
		t.Fatal("shutdown returned with a live job")
	}
	if len(app.Trays()) != 0 {
		t.Fatal("native scope retained the tray after closing")
	}
}

func TestTrayWithoutMonitor(t *testing.T) {
	app, w := trayHarness(t, core.OSWindows, false)
	main := desktop.CurrentWindow(w.cx)
	if app.CloseWindow() || main.Visible() || w.closing != nil {
		t.Fatal("tray failed to keep the editor mounted")
	}
	app.SetTrayVisible("index:0", false)
	if !main.Visible() || app.CloseWindow() || w.closing == nil {
		t.Fatal("missing entry bypassed the normal quit guard")
	}
	app.RequestQuit(true)
	if app.Quits != 1 {
		t.Fatal("forced quit blocked")
	}
}
