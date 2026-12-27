//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSidebarGlassTracksTheShellWithoutRemountingEditor(t *testing.T) {
	env := core.Environment{OS: core.OSMacOS, OSVersion: core.OSVersion{Major: 26}, Idiom: core.IdiomDesktop, ReduceMotion: true}
	w := Window{ws: &workspace{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		return w.shell(cx, core.WebView{TestID: "editor", Style: core.Style{FlexGrow: 1}})
	}, nsgotest.Environment(env), nsgotest.Size(1100, 780))
	editorID := app.Find("id:editor").ID
	check := func(left, inset core.Points, glass bool) {
		t.Helper()
		shell := app.Find("id:workspace-shell").Bounds()
		content := app.Find("id:content")
		want := core.Bounds{
			Origin: core.Point{X: left, Y: inset},
			Size:   core.Size{Width: shell.Size.Width - left - inset, Height: shell.Size.Height - 2*inset},
		}
		if got := content.Bounds(); got != want || content.Style.CornerRadius == 0 {
			t.Fatalf("content bounds %+v, want %+v with rounded corners", got, want)
		}
		header := app.Find("id:content-header").Bounds()
		want.Origin.Y += header.Size.Height
		want.Size.Height -= header.Size.Height
		editor := app.Find("id:editor")
		if editor.ID != editorID || editor.Bounds() != want {
			t.Fatalf("editor %v at %+v, want %v at %+v", editor.ID, editor.Bounds(), editorID, want)
		}
		if !glass {
			if app.Exists("id:sidebar-glass") {
				t.Fatal("unexpected glass backdrop")
			}
			return
		}
		backdrop := app.Find("id:backdrop")
		lens := app.Find("id:sidebar-glass")
		if len(backdrop.Children) != 1 || backdrop.Children[0] != lens {
			t.Fatal("glass must be the only backdrop layer")
		}
		if lens.Style.Glass != core.GlassRegular || lens.Style.Background != 0 {
			t.Fatalf("unexpected glass material %v or background %v", lens.Style.Glass, lens.Style.Background)
		}
		if lens.Bounds() != shell || backdrop.Bounds() != shell {
			t.Fatalf("glass %+v and backdrop %+v must cover the shell %+v", lens.Bounds(), backdrop.Bounds(), shell)
		}
	}
	check(232, 5, true)
	if _, _, _, alpha := app.Find("id:search >> 快速打开").TextStyle.Color.Components(); alpha < .75 {
		t.Fatalf("sidebar captions too faint on glass: alpha %g", alpha)
	}
	app.Drag("label:调整侧栏宽度", core.Point{X: 48})
	check(280, 5, true)
	app.Resize(850, 600)
	check(208, 5, true)
	app.Press("label:显示或隐藏侧栏")
	check(0, 0, true)
	app.Resize(1100, 780)
	check(0, 0, true)
	app.Press("label:显示或隐藏侧栏")
	check(280, 5, true)
	env.Dark = true
	app.SetEnvironment(env)
	check(280, 5, true)
	env.IncreaseContrast = true
	app.SetEnvironment(env)
	check(280, 5, false)
	env.IncreaseContrast = false
	app.SetEnvironment(env)
	check(280, 5, true)
}

func TestSidebarFallsBackToSystemChrome(t *testing.T) {
	for _, env := range []core.Environment{
		{OS: core.OSMacOS, OSVersion: core.OSVersion{Major: 15}},
		{OS: core.OSWindows},
		{OS: core.OSLinux},
	} {
		w := Window{ws: &workspace{}}
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			w.cx = cx
			return w.shell(cx, core.WebView{})
		}, nsgotest.Environment(env), nsgotest.Size(1100, 780))
		if app.Exists("id:sidebar-glass") || !app.Exists("id:show-launcher") || len(chromeStyle(w.cx).Gradients) != 0 {
			t.Fatalf("unexpected sidebar for %v", env.OS)
		}
	}
}
