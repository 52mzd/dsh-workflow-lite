//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func startPreviewMonitor(t *testing.T, os core.OS, raw string) (*nsgotest.App, *Window) {
	t.Helper()
	env := desktopMonitorEnvironment()
	env.OS = os
	env.CanSetWindowLevel, env.WindowCapabilities.Level = true, true
	storage := map[string]string{}
	if raw != "" {
		storage[launcherKey] = raw
	}
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("DSH_HOME", t.TempDir())
	w := &Window{ws: &workspace{}, host: &capture{}, data: t.TempDir()}
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		app.SetMainView(func(cx *core.Scope) core.Node {
			w.prepareLauncher(cx)
			return core.Func(func(editor *core.Scope) core.Node {
				w.cx = editor
				editor.ProvideAccess(web.LocalAccess{})
				w.startLauncher(paths{data: w.data})
				cx.Run(func() { w.bindTray(cx) })
				return w.shell(editor, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
			})
		})
	}, nsgotest.Environment(env), nsgotest.Storage(storage), nsgotest.Size(1100, 780))
	t.Cleanup(w.monitor.stop)
	return app, w
}

func TestOriginalMonitorMoonAndTray(t *testing.T) {
	// The retired skin and its manual-only setting cannot disable moon hover.
	app, w := startPreviewMonitor(t, core.OSMacOS, `{"skin":"arc-ring","manualExpand":true}`)
	widget := app.Surface("id:launcher")
	cfg := widget.Config()
	if cfg.Width != cfg.Height || cfg.Width != widget.Find("id:launcher-toggle").Frame.Size.Width ||
		!widget.Exists("id:launcher-lunar-dial") || widget.Exists("id:launcher-add") {
		t.Fatalf("expected a tight moon window on startup, got %v × %v", cfg.Width, cfg.Height)
	}
	widget.Hover("id:launcher-toggle")
	app.Advance(300 * time.Millisecond)
	// Headless windows record frame requests without applying them.
	widget.Resize(launcher.Size("list"))
	if s := w.monitor.state.GetUntracked(); s.Page != "list" || s.Skin != launcher.SkinOriginal || !widget.Exists("id:launcher-add") {
		t.Fatalf("moon did not open the original monitor: %+v", s)
	}
	chooseTray(app, "隐藏桌面监控")
	chooseTray(app, "显示桌面监控")
	app.Advance(time.Second)
	if !widget.Exists("id:launcher-lunar-dial") || widget.Exists("id:launcher-add") {
		t.Fatal("restoring the monitor reopened a stale preview")
	}
}

func TestOriginalPinLastsOnlyUntilFold(t *testing.T) {
	// An existing full-desktop pin must neither pin the original list
	// nor be overwritten by its temporary pin.
	const saved = `{"previewPinned":true,"manualExpand":true}`
	const pin = "id:launcher-pin"
	app, w := startPreviewMonitor(t, core.OSMacOS, saved)
	widget := app.Surface("id:launcher")
	preview := func() {
		t.Helper()
		widget.Hover("id:launcher-toggle")
		app.Advance(300 * time.Millisecond)
		widget.Resize(launcher.Size("list"))
		widget.Hover(pin)
		app.Advance(time.Second)
		if widget.Find(pin).Props.Label != "固定展开" {
			t.Fatal("a fresh hover inherited the previous pin")
		}
		widget.Press(pin)
		widget.HoverOut()
		app.Advance(time.Second)
		if w.monitor.state.GetUntracked().Page != "list" || widget.Find(pin).Props.Label != "取消固定" {
			t.Fatal("the pinned monitor did not stay open")
		}
	}
	preview()
	widget.Press("id:launcher-chevron")
	app.Advance(time.Second)
	widget.Resize(launcher.Size("compact"))
	preview()
	raw, _ := w.cx.Storage().GetItem(launcherKey)
	if raw != saved {
		t.Fatalf("temporary pin changed saved settings: %s", raw)
	}
	w.monitor.stop()
	app, w = startPreviewMonitor(t, core.OSMacOS, raw)
	widget = app.Surface("id:launcher")
	if w.monitor.state.GetUntracked().Page != "compact" || !widget.Exists("id:launcher-lunar-dial") {
		t.Fatal("restarting with the original monitor pinned did not restore the moon")
	}
	preview()
}

func TestDesktopPreviewStartsFolded(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"first use", ""},
		{"upgrade", `{"skin":"arc-desktop","desktop":true}`},
		{"invalid", `{"skin":"arc-desktop","desktop":true,"previewPinned":"true"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, w := startPreviewMonitor(t, core.OSMacOS, tc.raw)
			l, widget := w.monitor, app.Surface("id:launcher")
			if tc.raw == "" {
				w.launcherAction("skin", string(launcher.SkinDesktop))
				app.Settle()
			}
			checkMoon := func() {
				t.Helper()
				s := l.state.GetUntracked()
				if !l.window.Visible() || s.Skin != launcher.SkinDesktop || s.Page != "compact" ||
					s.Desktop != (tc.raw != "") || !widget.Exists("id:launcher-lunar-dial") {
					t.Fatalf("expected the folded moon on the selected layer: %+v", s)
				}
			}
			checkMoon()
			widget.Press("id:launcher-toggle")
			widget.Resize(1440, 900)
			widget.Hover("id:launcher-pin")
			if widget.Find("id:launcher-pin").Props.Label != "固定预览" {
				t.Error("clicking the moon pinned the preview")
			}
			widget.HoverOut()
			app.Advance(time.Second)
			checkMoon()
			chooseTray(app, "隐藏桌面监控")
			pressLauncher(app)
			checkMoon()
		})
	}
}

func TestDesktopPreviewReopenCancelsHover(t *testing.T) {
	app, w := startPreviewMonitor(t, core.OSWindows, `{"skin":"arc-desktop"}`)
	widget := app.Surface("id:launcher")
	widget.Hover("id:launcher-toggle")
	chooseTray(app, "隐藏桌面监控")
	chooseTray(app, "显示桌面监控")
	app.Advance(time.Second)
	if w.monitor.state.GetUntracked().Page != "compact" {
		t.Fatal("old hover timer expanded the reopened moon")
	}
	widget.HoverOut()
	widget.Hover("id:launcher-toggle")
	app.Advance(time.Second)
	widget.Resize(1440, 900)
	if !widget.Exists("id:launcher-pin") {
		t.Fatal("fresh hover did not open preview")
	}
	// The moon has unmounted. Move straight to the desktop without crossing a panel.
	widget.HoverOut()
	app.Advance(time.Second)
	if w.monitor.state.GetUntracked().Page != "compact" {
		t.Fatal("leaving the outgoing moon did not fold the preview")
	}
}

func TestDesktopPreviewPinSurvivesFallback(t *testing.T) {
	app, w := startPreviewMonitor(t, core.OSMacOS, `{"skin":"arc-desktop","previewPinned":true}`)
	l, widget := w.monitor, app.Surface("id:launcher")
	check := func(page string, desktop bool) {
		t.Helper()
		app.Settle()
		s := l.state.GetUntracked()
		raw, _ := w.cx.Storage().GetItem(launcherKey)
		saved := parseLauncherPrefs(raw)
		if s.Page != page || s.DesktopActive() != desktop || !s.PreviewPinned || !saved.PreviewPinned || saved.Skin != s.Skin {
			t.Fatalf("expected %s with pin preserved: %+v, %s", page, s, raw)
		}
	}
	check("peek", true)
	app.SetWindowEnvironment(widget.Config().Title, func(env *core.Environment) { env.WindowTransparent = false })
	w.launcherAction("pin-preview", "")
	check("compact", false)
	if !widget.Exists("id:launcher-lunar-dial") || l.state.GetUntracked().Skin != launcher.SkinDesktop {
		t.Fatal("fallback did not retain the moon and the desktop preference")
	}
	app.SetEnvironment(desktopMonitorEnvironment())
	check("peek", true)
	w.launcherAction("skin", string(launcher.SkinOriginal))
	check("list", false)
	w.launcherAction("skin", string(launcher.SkinDesktop))
	check("peek", true)
	w.launcherAction("directory", "")
	w.launcherAction("pin-preview", "")
	check("directory", true)
	app.SetWindowEnvironment(widget.Config().Title, func(env *core.Environment) { env.CanPlaceWindows = false })
	check("list", false)
	app.SetEnvironment(desktopMonitorEnvironment())
	check("list", true)
}

func TestDesktopPreviewPinRoundTrip(t *testing.T) {
	for name, os := range map[string]core.OS{"macOS": core.OSMacOS, "Windows": core.OSWindows} {
		t.Run(name, func(t *testing.T) {
			const pin = "id:launcher-pin"
			const legacy = `{"skin":"arc-desktop","desktop":true,"hidden":true,"manualExpand":true,"livePreview":true,"registeredOnly":true,"selected":"project","roots":["project"]}`
			app, w := startPreviewMonitor(t, os, legacy)
			l, widget := w.monitor, app.Surface("id:launcher")
			check := func(page, label string) {
				t.Helper()
				s := l.state.GetUntracked()
				if !l.window.Visible() || s.Page != page || !s.Desktop || !s.LivePreview || !s.RegisteredOnly {
					t.Fatalf("expected %s with saved preferences: %+v", page, s)
				}
				if label != "" {
					// Headless windows report resize requests without applying them.
					widget.Resize(1440, 900)
					if got := widget.Find(pin).Props.Label; got != label {
						t.Fatalf("pin label = %q, want %q", got, label)
					}
				} else if !widget.Exists("id:launcher-lunar-dial") {
					t.Fatal("missing moon")
				}
			}
			saved := func(pinned, hidden bool) string {
				t.Helper()
				raw, _ := w.cx.Storage().GetItem(launcherKey)
				var p struct{ PreviewPinned bool }
				prefs := parseLauncherPrefs(raw)
				if json.Unmarshal([]byte(raw), &p) != nil || p.PreviewPinned != pinned || prefs.Hidden != hidden ||
					prefs.Skin != launcher.SkinDesktop || !prefs.Desktop || !prefs.LivePreview ||
					!prefs.RegisteredOnly || prefs.Selected != "project" || len(prefs.Roots) != 1 || prefs.Roots[0] != "project" {
					t.Fatalf("want pin=%v hidden=%v and other preferences intact, got %s", pinned, hidden, raw)
				}
				return raw
			}
			restart := func(raw string) {
				t.Helper()
				l.stop()
				app, w = startPreviewMonitor(t, os, raw)
				l, widget = w.monitor, app.Surface("id:launcher")
			}
			if l.window.Visible() {
				t.Fatal("ignored saved hidden state")
			}
			chooseTray(app, "显示桌面监控")
			check("compact", "")
			widget.Hover("id:launcher-toggle")
			app.Advance(time.Second)
			check("peek", "固定预览")
			widget.Hover(pin)
			widget.HoverOut()
			widget.Press(pin)
			app.Advance(time.Second)
			check("peek", "取消固定")
			saved(true, false)
			widget.Press("id:launcher-compact")
			check("compact", "")
			chooseTray(app, "隐藏桌面监控")
			chooseTray(app, "显示桌面监控")
			check("peek", "取消固定")
			widget.Close()
			restart(saved(true, true))
			if l.window.Visible() {
				t.Fatal("pinned preview overrode saved hidden state")
			}
			pressLauncher(app)
			check("peek", "取消固定")
			restart(saved(true, false))
			check("peek", "取消固定")
			widget.Hover(pin)
			widget.Press(pin)
			check("peek", "固定预览")
			saved(false, false)
			widget.HoverOut()
			app.Advance(time.Second)
			check("compact", "")
			chooseTray(app, "隐藏桌面监控")
			chooseTray(app, "显示桌面监控")
			check("compact", "")
			widget.Close()
			pressLauncher(app)
			check("compact", "")
			restart(saved(false, false))
			check("compact", "")
		})
	}
}
