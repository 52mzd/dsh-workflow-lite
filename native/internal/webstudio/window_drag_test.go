//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func dragEnvironment() core.Environment {
	return core.Environment{
		OS: core.OSMacOS, OSVersion: core.OSVersion{Major: 27}, Idiom: core.IdiomDesktop, ReduceMotion: true,
		CanPlaceWindows: true, TitleBar: core.Edges{Left: 78, Top: 48},
		WindowFrame: desktop.WindowFrame{X: 150, Y: 80, Width: 1100, Height: 780, Move: true},
	}
}

func dragShell(t *testing.T, env core.Environment) *nsgotest.App {
	t.Helper()
	w := Window{ws: &workspace{}}
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		return w.shell(cx, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
	}, nsgotest.Environment(env), nsgotest.Size(1100, 780))
}

func lastDragFrame(app *nsgotest.App, from int) desktop.WindowFrame {
	for i := len(app.Window) - 1; i >= from; i-- {
		if app.Window[i].Action == nsgotest.WindowSetFrame {
			return app.Window[i].Frame
		}
	}
	return desktop.WindowFrame{}
}

func TestWindowDragTitleAndSidebar(t *testing.T) {
	env := dragEnvironment()
	app := dragShell(t, env)
	const shell = "id:workspace-shell"
	center := func(selector string) core.Point {
		b := app.Find(selector).Bounds()
		return core.Point{X: b.Origin.X + b.Size.Width/2, Y: b.Origin.Y + b.Size.Height/2}
	}
	move := func(at, delta core.Point) {
		t.Helper()
		before := len(app.Window)
		app.DragAt(shell, at, delta)
		got := lastDragFrame(app, before)
		if !got.Move || got.X != env.WindowFrame.X+delta.X || got.Y != env.WindowFrame.Y+delta.Y {
			t.Errorf("drag at %v by %v moved to %+v", at, delta, got)
		}
	}
	move(center("id:content-header >> 工作台"), core.Point{X: -25, Y: 18})
	move(core.Point{X: 600, Y: 19}, core.Point{X: 42, Y: 16})
	move(core.Point{X: 156, Y: 30}, core.Point{X: 15, Y: -12})

	// Hit the shell at the controls' positions so an overlapping drag layer would intercept the test.
	app.PressAt(shell, center("label:打开工作区"))
	if sent := app.Find("id:editor").WebCommands; len(sent) != 1 || !strings.Contains(sent[0].Value, `"action":"choose"`) {
		t.Fatalf("folder button sent %+v", sent)
	}
	app.PressAt(shell, center("label:执行客户端 Codex"))
	if len(app.PopupMenu) == 0 {
		t.Fatal("client picker did not open")
	}
	app.ClosePopup()
	app.PressAt(shell, center("label:显示或隐藏侧栏"))
	if app.Find("id:content").Bounds() != app.Find(shell).Bounds() {
		t.Fatal("sidebar did not collapse")
	}
	move(center("id:content-header >> 工作台"), core.Point{X: 16, Y: 14})
}

func TestWindowDragTracksScreenCoordinates(t *testing.T) {
	env := dragEnvironment()
	app := dragShell(t, env)
	f := app.Touch("id:workspace-shell", core.Point{X: 530, Y: 23})
	f.Move(core.Point{X: 555, Y: 32})
	// The OS reports the moved window. Further pointer events are local to its new origin.
	env.WindowFrame.X += 25
	env.WindowFrame.Y += 9
	app.SetEnvironment(env)
	before := len(app.Window)
	f.Move(core.Point{X: 548, Y: 19})
	f.LiftAt(core.Point{X: 548, Y: 19})
	if got := lastDragFrame(app, before); !got.Move || got.X != env.WindowFrame.X+18 || got.Y != env.WindowFrame.Y-4 {
		t.Fatalf("drag lost its grab point after moving the window: %+v", got)
	}
}

func TestWindowDragLeavesOtherInteractionsAlone(t *testing.T) {
	mac := dragEnvironment()
	full, windows, linux, unplaced := mac, mac, mac, mac
	full.FullScreen = true
	windows.OS, linux.OS = core.OSWindows, core.OSLinux
	unplaced.CanPlaceWindows = false
	drag := core.Point{X: 42, Y: 16}
	for _, tc := range []struct {
		name  string
		env   core.Environment
		delta core.Point
	}{
		{"jitter", mac, core.Point{X: 2, Y: 2}},
		{"fullscreen", full, drag},
		{"windows", windows, drag},
		{"linux", linux, drag},
		{"unplaced", unplaced, drag},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := dragShell(t, tc.env)
			before := len(app.Window)
			app.DragAt("id:workspace-shell", core.Point{X: 500, Y: 25}, tc.delta)
			if got := lastDragFrame(app, before); got.Move {
				t.Fatalf("unexpected manual window move: %+v", got)
			}
		})
	}
}
