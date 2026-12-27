//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWindowsSilentWebViewStartup(t *testing.T) {
	app, w, _ := windowsShell(t)
	const notice = "id:webview-help"
	editor := app.Find("id:editor").ID
	if app.Exists(notice) {
		t.Fatal("setup notice flashed during normal startup")
	}
	app.Advance(15 * time.Second)
	if !app.Exists(notice) {
		t.Fatal("a silent composition failure left the workspace blank")
	}
	state := w.chrome.GetUntracked()
	state.Ring = true
	w.chrome.Set(state)
	app.Settle()
	if !app.Exists(notice) || app.Find("id:editor").ID != editor {
		t.Fatal("changing shells reset the pending browser")
	}
	app.Report(nsgotest.Event{Kind: nsgotest.EventLoadStart, ID: editor, Navigation: &core.WebNavigation{URL: "workflow://app/index.html"}})
	app.Advance(15 * time.Second)
	if app.Exists(notice) || app.Find("id:editor").ID != editor {
		t.Fatal("a slow browser should recover in place")
	}
}

// Exercise NSGo's headless layout at the app minimum. The native DWM and
// DirectWrite output still needs to be checked on a Windows desktop.
func windowsShell(t testing.TB) (*nsgotest.App, *Window, core.Environment) {
	t.Helper()
	env := core.Environment{
		OS: core.OSWindows, Idiom: core.IdiomDesktop, HardwareKeyboard: true, ReduceMotion: true,
		WindowMaterial: core.WindowMaterialAcrylic, PixelRatio: 1.5, TitleBar: core.Edges{Right: 112, Top: 48},
	}
	w := &Window{ws: &workspace{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		cx.SetLocale("zh-Hans")
		return w.shell(cx, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
	}, nsgotest.Environment(env), nsgotest.Size(850, 570))
	w.chrome.Set(chromeState{Page: "studio", Title: "工作流", Subtitle: "巡检", Host: "codex", Waiting: "等待审批",
		Tools: []toolbarItem{{"runs", "等待审批", "primary"}, {"tasks", "关联任务", ""}, {"host", "执行客户端", ""}, {"new", "新建工作流", "primary"}}})
	app.Settle()
	return app, w, env
}

func chromeContrast(ink, background core.Color) float64 {
	linear := func(v float64) float64 {
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	luminance := func(c core.Color) float64 {
		r, g, b, _ := c.Components()
		return .2126*linear(r) + .7152*linear(g) + .0722*linear(b)
	}
	a, b := luminance(ink.Over(background)), luminance(background)
	return (max(a, b) + .05) / (min(a, b) + .05)
}

func TestWindowsSidebarContrast(t *testing.T) {
	app, _, env := windowsShell(t)
	editor := app.Find("id:editor")
	search := app.Find("id:search")
	label := app.Find("id:search >> 快速打开")
	if !strings.Contains(label.TextStyle.Font.Family, "Microsoft YaHei UI") {
		t.Fatal("native CJK fallback missing")
	}
	check := func(opaque bool) {
		t.Helper()
		shell := app.Find("id:workspace-shell").Style
		_, _, _, alpha := shell.Background.Components()
		if alpha == 0 || (alpha == 1) != opaque || shell.Glass != 0 || search.Style.Glass != 0 || app.Exists("id:backdrop") {
			t.Fatalf("unexpected material, alpha %v, opaque %v", alpha, opaque)
		}
		for _, desktop := range []core.Color{core.RGB(0xffffff), core.RGB(0)} {
			background := search.Style.Background.Over(shell.Background.Over(desktop))
			if contrast := chromeContrast(label.TextStyle.Color, background); contrast < 4.5 {
				t.Fatalf("dark %t, caption contrast %.2f over %08x", env.Dark, contrast, desktop)
			}
		}
	}
	for _, dark := range []bool{false, true} {
		env.Dark, env.IncreaseContrast, env.WindowMaterial = dark, false, core.WindowMaterialAcrylic
		app.SetEnvironment(env)
		check(false)
		rest := search.Style.Background
		app.Hover("id:search")
		check(false)
		hover := search.Style.Background
		finger := app.Touch("id:search", core.Point{X: 12, Y: 12})
		check(false)
		if hover == rest || hover == search.Style.Background {
			t.Fatal("hover and pressed states must be distinct")
		}
		finger.Cancel()
		app.HoverOut()
		env.WindowMaterial = core.WindowMaterialNone
		app.SetEnvironment(env)
		check(true)
		env.IncreaseContrast, env.WindowMaterial = true, core.WindowMaterialAcrylic
		app.SetEnvironment(env)
		check(true)
		row := app.Find("role:button 工作流")
		if !row.Props.Selected || row.Style.Outline.Width == 0 {
			t.Fatal("no visible high-contrast selection")
		}
		app.Focus("id:workspace-navigation")
		app.Hover("role:button 工作流")
		if row.Style.Outline.Width != 2 {
			t.Fatal("hover hid keyboard focus")
		}
		app.HoverOut()
	}
	if app.Find("id:editor").ID != editor.ID || len(editor.WebCommands) != 0 {
		t.Fatal("appearance changes disturbed the editor")
	}
}

func TestWindowsTitleBarAtMinimumSize(t *testing.T) {
	app, w, env := windowsShell(t)
	env.FontScale = 1.25
	for i, scale := range []float32{1, 1.25, 1.5, 2} {
		env.PixelRatio = scale
		app.SetEnvironment(env)
		for _, header := range []string{"id:sidebar-header", "id:content-header"} {
			if app.Find(header).Props.WindowDrag != core.WindowDragOn {
				t.Fatalf("%s did not defer dragging to the window manager", header)
			}
		}
		button := app.Find("label:新建工作流").Bounds()
		if button.Origin.X+button.Size.Width > 850-env.TitleBar.Right {
			t.Fatalf("toolbar overlaps caption buttons at %g: %+v", scale, button)
		}
		app.PressAt("id:workspace-shell", core.Point{
			X: button.Origin.X + button.Size.Width/2, Y: button.Origin.Y + button.Size.Height/2,
		})
		editor := app.Find("id:editor")
		if len(editor.WebCommands) != i+1 || !strings.Contains(editor.WebCommands[i].Value, `"action":"new"`) {
			t.Fatalf("title bar intercepted an action at %g", scale)
		}
	}
	shellCommand(t, app, w, "studio_chrome", `{"ring":true,"page":"home"}`)
	for _, dark := range []bool{false, true} {
		env.Dark, env.IncreaseContrast = dark, true
		app.SetEnvironment(env)
		header := app.Find("id:ring-title")
		bg := header.Style.Background
		if bg == 0 || bg.Dark() != dark || header.Props.WindowDrag != core.WindowDragOn || header.Bounds().Size.Height < env.TitleBar.Top {
			t.Fatalf("ring caption strip does not fit the window, dark=%t", dark)
		}
		if chromeContrast(header.Children[0].TextStyle.Color, bg) < 7 {
			t.Fatal("insufficient ring title contrast")
		}
	}
}

func TestWindowsToolbarTracksCommandsAndEnabledState(t *testing.T) {
	app, w, _ := windowsShell(t)
	s := w.chrome.GetUntracked()
	update := func() {
		w.chrome.Set(s)
		app.Settle()
	}
	tasks, host := app.Find("label:关联任务"), app.Find("label:执行客户端 Codex")
	for _, state := range []struct{ busy, running bool }{{true, false}, {false, true}, {false, false}} {
		s.Title, s.Busy, s.Running = "编辑中的工作流", state.busy, state.running
		update()
		if app.Find("label:关联任务").ID != tasks.ID || app.Find("label:执行客户端 Codex").ID != host.ID {
			t.Fatal("unchanged commands were remounted")
		}
		if tasks.Props.Disabled != s.Busy || host.Props.Disabled != (s.Busy || s.Running) {
			t.Fatal("toolbar retained stale permissions")
		}
		if app.Exists("id:workspace-navigation >> 等待审批") != s.Running {
			t.Fatal("sidebar retained stale run status")
		}
	}
	app.Press("label:关联任务")
	if sent := app.Find("id:editor").WebCommands; len(sent) != 1 || !strings.Contains(sent[0].Value, `"action":"tasks"`) {
		t.Fatalf("restored button sent %+v", sent)
	}
	s.Host, s.Waiting = "dsh", ""
	s.Tools = []toolbarItem{{"host", "执行客户端", ""}, {"unlink", "取消关联", "tinted"}}
	update()
	if !app.Exists("label:执行客户端 DSH") || !app.Exists("label:取消关联") || app.Exists("label:关联任务") {
		t.Fatal("changed host or actions were ignored")
	}
	s.Page, s.Tools = "home", nil
	update()
	if !app.Exists("label:执行客户端 DSH") {
		t.Fatal("missing startup picker")
	}
	s.Tools = []toolbarItem{}
	update()
	if app.Exists("label:执行客户端 DSH") {
		t.Fatal("explicit empty toolbar restored the startup picker")
	}
}

func BenchmarkWindowsChrome(b *testing.B) {
	for _, change := range []string{"Title", "Busy", "Ring"} {
		b.Run(change, func(b *testing.B) {
			app, w, _ := windowsShell(b)
			rest := w.chrome.GetUntracked()
			next := rest
			switch change {
			case "Title":
				next.Title = "草稿"
			case "Busy":
				next.Busy = true
			case "Ring":
				next.Ring = true
			}
			b.ReportAllocs()
			for b.Loop() {
				w.chrome.Set(next)
				app.Settle()
				w.chrome.Set(rest)
				app.Settle()
			}
		})
	}
}
