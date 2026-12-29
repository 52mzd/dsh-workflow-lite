//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func pressLauncher(app *nsgotest.App) {
	b := app.Find("id:show-launcher").Bounds()
	app.PressAt("id:workspace-shell", core.Point{X: b.Origin.X + b.Size.Width/2, Y: b.Origin.Y + b.Size.Height/2})
}

func TestLauncherSkinReadsLegacyAndMalformedPreferences(t *testing.T) {
	for _, tc := range []struct {
		field string
		want  launcher.Skin
	}{
		{"", launcher.SkinOriginal},
		{`,"skin":"arc-ring"`, launcher.SkinOriginal},
		{`,"skin":"other"`, launcher.SkinOriginal},
		{`,"skin":42`, launcher.SkinOriginal},
		{`,"skin":"arc"`, launcher.SkinOriginal},
		{`,"skin":"arc-desktop"`, launcher.SkinDesktop},
	} {
		raw := `{"roots":["project"],"selected":"project","desktop":true,"hidden":true,"registeredOnly":true,"manualExpand":true,"previewPinned":"true"` + tc.field + `}`
		prefs := parseLauncherPrefs(raw)
		if prefs.PreviewPinned || prefs.LivePreview || prefs.Skin != tc.want || prefs.Selected != "project" || !slices.Equal(prefs.Roots, []string{"project"}) ||
			!prefs.RegisteredOnly || !prefs.Hidden || !prefs.Desktop {
			t.Fatalf("lost launcher preferences reading %s: %+v", raw, prefs)
		}
	}
}

func desktopMonitorEnvironment() core.Environment {
	env := dragEnvironment()
	env.WindowCapabilities = desktop.WindowCapabilities{Place: true, Transparent: true}
	env.Displays = []core.DisplayInfo{{ID: "main", Main: true, Frame: core.Bounds{Size: core.Size{Width: 1440, Height: 900}}}}
	return env
}

func TestLauncherSkinSelectionAndWindowCapabilities(t *testing.T) {
	env := desktopMonitorEnvironment()
	w := Window{ws: &workspace{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		w.prepareLauncher(cx)
		w.monitor.window.Show()
		return core.View{}
	}, nsgotest.Environment(env), nsgotest.Storage(map[string]string{
		launcherKey:   `{"skin":"arc-desktop","desktop":true,"registeredOnly":true}`,
		legacySkinKey: "astral",
	}))
	l := w.monitor
	widget := app.Surface("id:launcher")
	if cfg := widget.Config(); !cfg.Transparent || cfg.PointerEvents != desktop.WindowPointerPainted {
		t.Fatalf("launcher blocks the desktop: %+v", cfg)
	}
	if s := l.state.GetUntracked(); s.Page != "compact" || s.Skin != launcher.SkinDesktop || !s.CanDesktop {
		t.Fatalf("monitor did not start folded with the saved skin: %+v", s)
	}
	selectSkin := func(next launcher.Skin, accepted bool) {
		t.Helper()
		before := l.prefs.Skin
		if l.state.GetUntracked().Page == "compact" {
			widget.Press("id:launcher-toggle")
		}
		// Headless windows record resize requests without applying them.
		if before == launcher.SkinDesktop && l.state.GetUntracked().CanDesktop {
			widget.Resize(1440, 900)
		} else {
			widget.Resize(launcher.Size("list"))
		}
		widget.Press("id:launcher-settings")
		if widget.Exists("id:launcher-live-preview") != (before == launcher.SkinDesktop && l.state.GetUntracked().CanDesktop) {
			t.Fatalf("wrong preview control for skin %q", before)
		}
		if accepted {
			id := string(next)
			if next == launcher.SkinOriginal {
				id = "original"
			}
			widget.Press("id:launcher-skin-" + id)
		} else {
			// Bypass the disabled button to verify the action boundary too.
			app.Post(func() { w.launcherAction("skin", string(next)) })
			app.Settle()
		}
		s := l.state.GetUntracked()
		wantSkin, wantPage := next, "list"
		if !accepted {
			wantSkin, wantPage = before, "settings"
		} else if next == launcher.SkinDesktop {
			wantPage = "compact"
		}
		raw, _ := w.cx.Storage().GetItem(launcherKey)
		saved := parseLauncherPrefs(raw)
		if s.Page != wantPage || s.Skin != wantSkin || saved.Skin != wantSkin || !saved.Desktop || !saved.RegisteredOnly {
			t.Fatalf("select %q: state=%+v saved=%s", next, s, raw)
		}
		if skin, _ := w.cx.Storage().GetItem(legacySkinKey); skin != "astral" {
			t.Fatalf("launcher changed the legacy studio preference to %q", skin)
		}
		if len(l.changes) != 0 || len(w.grants) != 0 {
			t.Fatal("skin change modified project grants or subscriptions")
		}
	}
	selectSkin("arc-ring", false)
	selectSkin(launcher.SkinOriginal, true)
	selectSkin("arc", false)
	selectSkin("astral", false)
	selectSkin(launcher.SkinDesktop, true)
	selectSkin(launcher.SkinOriginal, true)
	for _, disable := range []func(*core.Environment){
		func(e *core.Environment) { e.CanPlaceWindows = false },
		func(e *core.Environment) { e.WindowTransparent = false },
	} {
		app.SetWindowEnvironment(widget.Config().Title, disable)
		if l.state.GetUntracked().CanDesktop {
			t.Fatal("desktop mode still available without placement or transparency")
		}
		selectSkin(launcher.SkinDesktop, false)
		selectSkin("arc-ring", false)
		selectSkin(launcher.SkinOriginal, true)
		app.SetEnvironment(env)
		if !l.state.GetUntracked().CanDesktop {
			t.Fatal("desktop mode still unavailable after restoring capabilities")
		}
	}
}

func TestRetiredMonitorActionsCannotChangePreferences(t *testing.T) {
	c := clientHarness(t)
	w := c.window
	l := &monitorWindow{cx: w.cx, prefs: launcherPrefs{Skin: launcher.SkinDesktop}}
	l.state = core.NewSignalFunc(w.cx, launcher.State{Skin: l.prefs.Skin, CanDesktop: true, Page: "list"},
		func(a, b launcher.State) bool { return false })
	w.monitor = l
	l.save(w.cx)
	before, _ := w.cx.Storage().GetItem(launcherKey)
	for _, available := range []bool{true, false} {
		s := l.state.GetUntracked()
		s.CanDesktop = available
		l.state.Set(s)
		w.launcherAction("hover", "")
		w.launcherAction("orbit", "")
		w.launcherAction("skin", "arc")
		w.launcherAction("skin", "arc-ring")
		raw, _ := w.cx.Storage().GetItem(launcherKey)
		if s = l.state.GetUntracked(); s.Skin != launcher.SkinDesktop || s.Page != "list" || raw != before {
			t.Fatalf("retired controls changed the monitor: %+v, %s", s, raw)
		}
	}
}

func TestLauncherSidebarToggle(t *testing.T) {
	env := dragEnvironment()
	env.CanSetWindowLevel, env.WindowCapabilities.Level = true, true
	w := Window{ws: &workspace{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.prepareLauncher(cx)
		return core.Func(func(editor *core.Scope) core.Node {
			w.cx = editor
			editor.ProvideAccess(web.LocalAccess{})
			w.monitor.window.Show()
			return w.shell(editor, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
		})
	}, nsgotest.Environment(env), nsgotest.Size(1100, 780))
	l, widget := w.monitor, app.Surface("id:launcher")
	if l.state.GetUntracked().LivePreview {
		t.Fatal("first launch enabled dialogue prefetch")
	}
	selected := func(want bool) {
		t.Helper()
		if app.Find("id:show-launcher").Props.Selected != want {
			t.Fatalf("expected sidebar selection %t, visible=%t state=%+v", want, l.window.Visible(), l.state.GetUntracked())
		}
	}
	press := func(page string) []nsgotest.WindowRequest {
		t.Helper()
		before := len(widget.Window())
		pressLauncher(app)
		requests := widget.Window()[before:]
		focused := slices.Contains(requests, nsgotest.WindowRequest{Action: nsgotest.WindowOrderFront})
		s := l.state.GetUntracked()
		if !l.window.Visible() || s.Page != page || s.Desktop || focused != (page == "list") {
			t.Fatalf("wanted %s, visible=%t state=%+v requests=%+v", page, l.window.Visible(), s, requests)
		}
		return requests
	}
	selected(false)
	press("list")
	selected(true)
	app.SetWindowEnvironment(widget.Config().Title, func(env *core.Environment) { env.Lifecycle = core.LifecycleInactive })
	press("compact")
	selected(false)
	press("list")
	// Headless windows record frame requests without applying them.
	widget.Resize(launcher.Size("list"))
	widget.Press("id:launcher-toggle")
	selected(false)
	widget.Press("id:launcher-toggle")
	selected(true)

	widget.Press("id:launcher-graph")
	selected(true)
	press("compact")
	press("list")
	widget.Press("id:launcher-settings")
	widget.Press("id:launcher-switch-level")
	selected(false)
	requests := press("list")
	floating := slices.Index(requests, nsgotest.WindowRequest{Action: nsgotest.WindowSetLevel, Level: desktop.WindowLevelFloating})
	front := slices.Index(requests, nsgotest.WindowRequest{Action: nsgotest.WindowOrderFront})
	if floating < 0 || floating >= front {
		t.Fatalf("must leave the desktop level before focusing: %+v", requests)
	}
	selected(true)
	beforeHide := len(widget.Window())
	widget.Press("id:launcher-hide")
	selected(false)
	if !slices.Contains(widget.Window()[beforeHide:], nsgotest.WindowRequest{Action: nsgotest.WindowSetPointerEvents, PointerEvents: desktop.WindowPointerNone}) {
		t.Fatal("hidden launcher still polls the desktop pointer")
	}
	if !slices.Contains(press("list"), nsgotest.WindowRequest{Action: nsgotest.WindowSetPointerEvents, PointerEvents: desktop.WindowPointerPainted}) {
		t.Fatal("restoring the launcher did not restore painted hit testing")
	}
	selected(true)
	raw, _ := w.cx.Storage().GetItem(launcherKey)
	var saved launcherPrefs
	if json.Unmarshal([]byte(raw), &saved) != nil || saved.Hidden || saved.Desktop {
		t.Fatalf("monitor still hidden after restore: %s", raw)
	}

	for _, change := range []func(*core.Environment){
		func(env *core.Environment) { env.Lifecycle = core.LifecycleBackground },
		func(env *core.Environment) { env.Minimized = true },
	} {
		app.SetWindowEnvironment(widget.Config().Title, change)
		selected(false)
		press("list")
		app.SetEnvironment(env)
		selected(true)
	}
	app.Post(l.window.Close)
	app.Settle()
	selected(false)
	checkLauncherUnavailable(t, app)
}

func TestLauncherSidebarUnavailable(t *testing.T) {
	checkLauncherUnavailable(t, dragShell(t, dragEnvironment()))
}

func checkLauncherUnavailable(t *testing.T, app *nsgotest.App) {
	t.Helper()
	var title string
	app.OnAlert = func(alert core.AlertConfig) int {
		title = alert.Title
		return 0
	}
	pressLauncher(app)
	if !strings.Contains(title, "桌面监控") {
		t.Fatalf("missing monitor alert: %q", title)
	}
}

func monitorFolderURI(path string) string {
	return (&url.URL{Scheme: "file", Path: "/" + strings.TrimLeft(filepath.ToSlash(path), "/")}).String()
}

func TestMonitorFolderURI(t *testing.T) {
	for path, want := range map[string]string{
		"C:/work #1": "file:///C:/work%20%231",
		"/work #1":   "file:///work%20%231",
	} {
		if got := monitorFolderURI(path); got != want {
			t.Errorf("monitorFolderURI(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestMonitorAcceptsLocalDirectoryURIs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "项目 #1")
	local := monitorFolderURI(path)
	if droppedPath(local) != path || droppedPath(path) != path {
		t.Fatal(local, droppedPath(local))
	}
	for _, input := range []string{"./relative", "file:relative", "https://example.org/path", "file://remote/dir", "file:///a#frag", "file:///a?dir", "file://a@localhost/path"} {
		if droppedPath(input) != "" {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestLauncherIsolatesSelectionAndRequests(t *testing.T) {
	screen := clientHarness(t)
	w := screen.window
	l := &monitorWindow{cx: w.cx, changes: make(chan launcherRegistry, 1), state: core.NewSignalFunc(w.cx, launcher.State{CanLevel: true}, func(a, b launcher.State) bool { return false })}
	w.monitor = l
	one, two := t.TempDir(), t.TempDir()
	w.ws.path = one
	l.include(w, []string{one, two, one}, true)
	w.launcherAction("select", two)
	w.launcherAction("level", "")
	w.run = &output{State: "waiting", Generation: "1", Steps: []runner.Result{{Host: "codex"}}, Question: &runner.Question{Kind: "approval", Message: "secret-approval-message", ID: "request-id-not-for-display"}}
	rows := []launcher.Project{{Root: two, Generation: "2", Host: "dsh", Status: "active"}, {Root: one, Generation: "1", Status: "running"}}
	l.publish(rows, one, w.run)
	state := l.state.GetUntracked()
	if len(state.Projects) != 2 {
		t.Fatal(state)
	}
	if state.Waiting != "待审批" || state.Current().Root != two || state.Current().Status != "active" || state.Projects[0].Status != "waiting" || rows[1].Status != "running" {
		t.Fatal(state)
	}
	data, _ := json.Marshal(state)
	if strings.Contains(string(data), "secret-approval-message") || strings.Contains(string(data), "request-id-not-for-display") {
		t.Fatal("leaked request")
	}
	raw, _ := w.cx.Storage().GetItem(launcherKey)
	var saved launcherPrefs
	if json.Unmarshal([]byte(raw), &saved) != nil || !saved.Desktop || saved.Selected != two || len(saved.Roots) != 2 {
		t.Fatal(raw)
	}
	w.launcherAction("remove", two)
	w.launcherAction("select", two)
	l.publish(rows, one, nil)
	if got := l.state.GetUntracked(); len(got.Projects) != 1 || got.Current().Root != one || got.Waiting != "" {
		t.Fatal(got)
	}
}
