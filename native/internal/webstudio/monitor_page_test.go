//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMonitorWebViewSelection(t *testing.T) {
	for _, tc := range []struct {
		name                string
		host                core.OS
		web, prepared, want bool
	}{
		{"Windows", core.OSWindows, true, true, true},
		{"WindowsOpaque", core.OSWindows, true, false, false},
		{"WindowsNoRuntime", core.OSWindows, false, true, false},
		{"macOS", core.OSMacOS, true, true, true},
		{"Linux", core.OSLinux, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(webView2Background, "FFFFFFFF")
			if tc.prepared {
				if err := prepareWebViews(tc.host); err != nil {
					t.Fatal(err)
				}
			}
			isWin := tc.host == core.OSWindows
			if got := os.Getenv(webView2Background) == "00000000"; got != (tc.prepared && isWin) {
				t.Fatalf("unexpected process background %q", os.Getenv(webView2Background))
			}
			env := dragEnvironment()
			env.OS, env.HasWebView = tc.host, tc.web
			env.HasIsolatedWebDataStore = tc.web
			env.WebViewCapabilities.IsolatedDataStore = tc.web
			env.WebViewCapabilities.HandleSchemes = tc.web
			env.WebViewCapabilities.RestrictSubresources = tc.web
			env.WebViewCapabilities.FilterNavigation = tc.web
			env.WindowCapabilities = desktop.WindowCapabilities{Place: true, Transparent: true}
			env.Displays = []core.DisplayInfo{{ID: "main", Main: true, Frame: core.Bounds{Size: core.Size{Width: 1440, Height: 900}}}}
			w := Window{ws: &workspace{}, monitorDir: t.TempDir()}
			main := func(cx *core.Scope) core.Node {
				w.cx = cx
				if s := editorStyle(cx); s.FlexGrow != 1 || (s.Background&0xff == 0xff) != isWin {
					t.Fatalf("unexpected editor background %x or layout %v", s.Background, s.FlexGrow)
				}
				if isWin && monitorPage(cx, w.monitorDir) != nil {
					t.Fatal("opaque main window accepted the desktop monitor")
				}
				w.prepareLauncher(cx)
				if w.monitor == nil {
					t.Fatal("monitor child window was not created")
				}
				w.monitor.window.Show()
				return core.View{}
			}
			app := nsgotest.StartApp(t, func(cx *core.Scope) { cx.SetMainView(main) }, nsgotest.Environment(env), nsgotest.Storage(map[string]string{
				launcherKey: `{"skin":"arc-desktop","desktop":true,"registeredOnly":true}`,
			}))
			widget := app.Surface("id:launcher")
			if cfg := widget.Config(); !cfg.Transparent || cfg.PointerEvents != desktop.WindowPointerPainted {
				t.Fatal("monitor must pass clicks in empty space to the desktop")
			}
			widget.Press("id:launcher-toggle")
			widget.Resize(1440, 900)
			const surface = "id:launcher-orbit-surface"
			if got := widget.Exists(surface); got != tc.want {
				t.Fatalf("WebGL surface present = %v, want %v", got, tc.want)
			}
			if tc.want {
				widget.PostMessage(surface, `{"type":"ready"}`)
				page := widget.Find(surface)
				if len(page.WebCommands) != 1 || !strings.Contains(page.WebCommands[0].Value, `"type":"scene"`) {
					t.Fatalf("no initial scene: %+v", page.WebCommands)
				}
				// The moon only yields to the preview after a rendered frame.
				var outline [48][2]float64
				for i := range outline {
					s, c := math.Sincos(2 * math.Pi * float64(i) / float64(len(outline)))
					outline[i] = [2]float64{.5 + .47*c, .5 + .47*s}
				}
				frame, _ := json.Marshal(map[string]any{"type": "projection", "rev": 1, "outline": outline})
				widget.PostMessage(surface, string(frame))
				app.Advance(500 * time.Millisecond)
				widget.Hover("id:launcher-pin")
				widget.Press("id:launcher-pin")
				widget.HoverOut()
				app.Advance(time.Second)
				if widget.Find("id:launcher-pin").Props.Label != "取消固定" || widget.Find(surface).ID != page.ID {
					t.Fatal("pinning failed to keep the rendered preview open")
				}
				for _, action := range []struct{ button, subject string }{{"anchor", "projects"}, {"list", "replay"}} {
					widget.Press("id:launcher-" + action.button)
					mode := action.subject
					current := widget.Find(surface)
					if current.ID != page.ID || len(current.WebCommands) == 0 ||
						!strings.Contains(current.WebCommands[len(current.WebCommands)-1].Value, `"mode":"`+mode+`"`) {
						t.Fatalf("mode %s did not update the same renderer: %+v", mode, current.WebCommands)
					}
				}
				widget.Press("id:launcher-stellar-camera")
				widget.Press("id:launcher-stellar-reset")
				commands := widget.Find(surface).WebCommands
				if len(commands) < 2 || !strings.Contains(commands[len(commands)-2].Value, `"camera"`) ||
					!strings.Contains(commands[len(commands)-1].Value, `"reset"`) {
					t.Fatalf("camera controls did not reach the renderer: %+v", commands)
				}
				widget.PostMessage(surface, `{"type":"error"}`)
			}
			if widget.Exists(surface) || !widget.Exists("id:launcher-stellar-stars") {
				t.Fatal("no native fallback")
			}
		})
	}
}
