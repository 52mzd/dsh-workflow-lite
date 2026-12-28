//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func shellCommand(t *testing.T, app *nsgotest.App, w *Window, name, args string) {
	t.Helper()
	ok := false
	app.Post(func() {
		w.handle(web.Request{Cmd: name, Args: json.RawMessage(args)}, func(result any, err error) {
			ok = result == true && err == nil
		})
	})
	app.Settle()
	if !ok {
		t.Fatalf("native command %q failed", name)
	}
}

func TestRingShellSwitch(t *testing.T) {
	for _, os := range []core.OS{core.OSMacOS, core.OSWindows, core.OSLinux} {
		t.Run(string(os), func(t *testing.T) {
			env := dragEnvironment()
			env.OS, env.TitleBar.Top = os, 34
			w := &Window{ws: &workspace{}}
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				w.cx = cx
				return w.shell(cx, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
			}, nsgotest.Environment(env), nsgotest.Size(1100, 780))
			editor := app.Find("id:editor")
			nav := app.Find("id:workspace-navigation").ID
			for _, folded := range []bool{false, true} {
				if folded {
					app.Key("mod+alt+s")
				}
				original := editor.Bounds()
				if (original.Size.Width == 1100) != folded {
					t.Fatalf("wrong initial sidebar state: %+v", original)
				}
				shellCommand(t, app, w, "studio_chrome", `{"ring":true,"page":"home"}`)
				if app.Exists("id:sidebar-slot") || app.Exists("id:content-header") || app.Exists("label:显示或隐藏侧栏") {
					t.Fatal("classic window chrome still visible")
				}
				check := func(width, height, top core.Points) {
					t.Helper()
					desired := core.Bounds{Origin: core.Point{Y: top}, Size: core.Size{Width: width, Height: height - top}}
					if got := app.Find("id:editor"); got.ID != editor.ID || got.Bounds() != desired {
						t.Fatalf("WebView changed or was inset: id=%v bounds=%+v, want %v %+v", got.ID, got.Bounds(), editor.ID, desired)
					}
				}
				check(1100, 780, 34)
				shellCommand(t, app, w, "studio_chrome", `{"ring":true,"page":"projects","title":"项目管理"}`)
				app.Key("mod+alt+s")
				app.Resize(1400, 880)
				check(1400, 880, 34)
				app.Resize(1100, 780)
				before := len(app.Window)
				delta := core.Point{X: 41, Y: 17}
				app.DragAt("id:ring-shell", core.Point{X: 550, Y: 16}, delta)
				got := lastDragFrame(app, before)
				if os == core.OSMacOS {
					if !got.Move || got.X != env.WindowFrame.X+delta.X || got.Y != env.WindowFrame.Y+delta.Y {
						t.Fatalf("title did not drag the ring window: %+v", got)
					}
				} else if got.Move {
					t.Fatal("manual movement should be specific to macOS")
				}
				full := env
				full.FullScreen = true
				app.SetEnvironment(full)
				check(1100, 780, 0)
				app.SetEnvironment(env)
				shellCommand(t, app, w, "studio_chrome", `{"ring":false,"page":"home","title":"工作台"}`)
				if editor.ID != app.Find("id:editor").ID || editor.Bounds() != original {
					t.Fatalf("return lost editor, sidebar or geometry: got %+v, want %+v", editor.Bounds(), original)
				}
				if folded {
					app.Key("mod+alt+s")
				}
				if app.Find("id:workspace-navigation").ID != nav {
					t.Fatal("the classic navigation was rebuilt")
				}
				if os == core.OSMacOS {
					before := len(app.Window)
					app.DragAt("id:workspace-shell", core.Point{X: 550, Y: 16}, delta)
					if !lastDragFrame(app, before).Move {
						t.Fatal("classic title drag did not resume")
					}
				}
			}
		})
	}
}

func TestRingShellUsesNativeCommands(t *testing.T) {
	env := dragEnvironment()
	env.CanSetWindowLevel, env.WindowCapabilities.Level = true, true
	w := &Window{ws: &workspace{}}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		w.cx = cx
		w.prepareLauncher(cx)
		return w.shell(cx, core.WebView{TestID: "editor", Ref: &w.view, Style: core.Style{FlexGrow: 1}})
	}, nsgotest.Environment(env), nsgotest.Size(1100, 780))
	shellCommand(t, app, w, "studio_chrome", `{"ring":true,"page":"home"}`)
	shellCommand(t, app, w, "studio_search", "{}")
	if !app.Find("role:textbox").Focused {
		t.Fatal("quick-open did not take focus")
	}
	app.Type("role:textbox", "项目管理")
	app.Key("enter")
	app.Settle()
	if sent := app.Find("id:editor").WebCommands; len(sent) != 1 || !strings.Contains(sent[0].Value, `"action":"projects"`) {
		t.Fatalf("quick-open did not dispatch the shared project intent: %+v", sent)
	}
	for _, page := range []string{"list", "compact"} {
		shellCommand(t, app, w, "studio_monitor", "{}")
		if !app.Exists("id:ring-shell") || !w.monitor.window.Visible() || w.monitor.state.GetUntracked().Page != page {
			t.Fatalf("monitor did not toggle to %s within ring mode", page)
		}
	}
}
