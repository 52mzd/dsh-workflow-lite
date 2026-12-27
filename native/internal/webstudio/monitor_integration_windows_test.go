//go:build windows && integration

package webstudio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"golang.org/x/sys/windows"
)

// Run the native event loop on the process's main thread. The helper has
// its own profile and never opens a real project or a session log.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && (os.Args[1] == "--check-orbit" || os.Args[1] == "--check-studio") {
		check := checkOrbit
		if os.Args[1] == "--check-studio" {
			check = checkStudio
		}
		if err := check(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestWebView2Orbit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(filepath.Dir(exe), "resources", "monitor")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		dir = filepath.Join("..", "..", ".studio", "monitor")
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		t.Fatal(err)
	}
	runWebView2Check(t, exe, "--check-orbit", dir, probeComplete)
}

func runWebView2Check(t *testing.T, exe, mode, dir, complete string) {
	t.Helper()
	home := t.TempDir()
	timeout := 50 * time.Second
	if mode == "--check-studio" && studioMemoryCheck() {
		timeout = studioMemoryTimeout + 10*time.Second
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, mode, dir)
	cmd.Env = append(os.Environ(), "APPDATA="+home, "LOCALAPPDATA="+home, "USERPROFILE="+home, "HOME="+home,
		"CODEX_HOME="+filepath.Join(home, ".codex"), "DSH_HOME="+filepath.Join(home, ".dsh"),
		"WL_STUDIO_TEST_HOME="+home, "WEBVIEW2_USER_DATA_FOLDER="+filepath.Join(home, "profile"))
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(complete)) {
		t.Fatal("WebView2 probe exited before completing the checks")
	}
}

const probeComplete = "Orbit projection, hit tests and transparency passed."

func checkOrbit(dir string) error {
	if err := prepareWebViews(core.OSWindows); err != nil {
		return err
	}
	result := fmt.Errorf("window closed before checks finished")
	nsgo.Run(func(app *core.Scope) {
		finish := func(err error) { result = err; app.Quit() }
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			// Alternating a different HWND behind the orbit detects both a
			// solid WebView and an opaque host window, even on a white desktop.
			back := core.NewSignal(cx, core.RGB(0xec22db))
			cx.SetTitle("WebView2 · Keep this window visible during the check")
			cx.AfterFunc(200*time.Millisecond, func() {
				f := desktop.Frame(cx)
				const side = 420
				f.X += (f.Width - side) / 2
				f.Y += (f.Height - side) / 2
				f.Width, f.Height = side, side
				win := desktop.OpenWindow(cx, desktop.WindowOptions{
					Title: "Orbit check", Width: side, Height: side, Frame: f,
					Transparent: true, NoShadow: true, SkipTaskbar: true,
					TitleBar: core.TitleBarHidden, PointerEvents: desktop.WindowPointerPainted,
				}, func(child *core.Scope) core.Node {
					return orbitProbe(child, dir, back, finish)
				})
				if win == nil {
					finish(fmt.Errorf("cannot open monitor window"))
				}
			})
			return core.View{Class: "w-full h-full", StyleFunc: func() core.Style {
				return core.Style{Background: back.Get()}
			}}
		})
	}, nsgo.WindowSize(600, 600), nsgo.InstanceKey(fmt.Sprintf("orbit-check-%d", os.Getpid())))
	return result
}

func orbitProbe(cx *core.Scope, dir string, back *core.Signal[core.Color], finish func(error)) core.Node {
	makePage := monitorPage(cx, dir)
	if makePage == nil {
		finish(fmt.Errorf("transparent WebView2 is unavailable"))
		return core.View{}
	}
	modes := []string{"peek", "projects", "replay"}
	var ref core.Ref
	rev, picked, colors := 0, 0, 0
	next := func() {
		rev++
		ref.PostMessage(fmt.Sprintf(`{"type":"scene","mode":%q,"rev":%d,"rows":[{"title":"2.1","detail":"Codex","live":true},{"title":"2.2","detail":"DSH","current":true}]}`, modes[rev-1], rev))
	}
	cx.AfterFunc(25*time.Second, func() {
		finish(fmt.Errorf("timeout: scene %d, picks %d, backgrounds %d/2", rev, picked, colors))
	})
	var sample func()
	sample = func() {
		if colorVisible(cx, colors == 1) {
			colors++
			if colors == 2 {
				fmt.Println(probeComplete)
				finish(nil)
				return
			}
			back.Set(core.RGB(0x18dc39))
		}
		cx.AfterFunc(150*time.Millisecond, sample)
	}
	page := core.Dynamic(func(scope *core.Scope) core.Node {
		v := makePage(scope)
		v.Class, v.Ref, v.OnError = "absolute inset-0", &ref, finish
		var pending bool
		v.OnMessage = func(data string) {
			var m struct {
				Type                       string
				Rev                        int
				Index                      *int
				Outline, Points, HitPoints [][2]float64
			}
			if json.Unmarshal([]byte(data), &m) != nil {
				return
			}
			switch m.Type {
			case "error":
				finish(fmt.Errorf("WebGL reported a rendering error"))
			case "ready":
				if rev == 0 {
					next()
				}
			case "projection":
				if rev == 0 || m.Rev != rev || picked == rev || pending {
					return
				}
				if len(m.Outline) != 48 || len(m.Points) != 2 || len(m.HitPoints) != 13 {
					finish(fmt.Errorf("incorrect projection for %s", modes[rev-1]))
					return
				}
				pending = true
				x, y := m.Points[0][0], m.Points[0][1]
				ref.PostMessage(fmt.Sprintf(`{"type":"click","rev":%d,"x":%f,"y":%f}`, rev, x, y))
			case "pick":
				if !pending || m.Rev != rev {
					return
				}
				pending = false
				if m.Index == nil || *m.Index != 0 {
					return // Try again after the animated camera settles.
				}
				picked++
				fmt.Println(modes[rev-1], "projection and hit test OK")
				if picked == len(modes) {
					cx.AfterFunc(150*time.Millisecond, sample)
				} else {
					next()
				}
			}
		}
		return v
	})
	return core.View{Class: "absolute inset-0", PointerEvents: core.PointerEventsNone, Children: []core.Node{page}}
}

var (
	probeUser32    = windows.NewLazySystemDLL("user32.dll")
	probeGetRect   = probeUser32.NewProc("GetWindowRect")
	probeGetDC     = probeUser32.NewProc("GetDC")
	probeReleaseDC = probeUser32.NewProc("ReleaseDC")
	probeGetPixel  = windows.NewLazySystemDLL("gdi32.dll").NewProc("GetPixel")
)

// Read just five screen pixels inside our test window. No screenshots
// or user content are stored. COLORREF stores red in the low byte.
func colorVisible(cx *core.Scope, green bool) bool {
	h, ok := desktop.NativeWindow(cx)
	if !ok {
		return false
	}
	var r windows.Rect
	if ok, _, _ := probeGetRect.Call(h.Handle, uintptr(unsafe.Pointer(&r))); ok == 0 || r.Right-r.Left <= 40 || r.Bottom-r.Top <= 40 {
		return false
	}
	dc, _, _ := probeGetDC.Call(0)
	if dc == 0 {
		return false
	}
	defer probeReleaseDC.Call(0, dc)
	valid := true
	match := func(x, y int32) bool {
		c, _, _ := probeGetPixel.Call(dc, uintptr(x), uintptr(y))
		if uint32(c) == 0xffffffff {
			valid = false
		}
		red, g, blue := byte(c), byte(c>>8), byte(c>>16)
		if green {
			return g > 158 && red < 100 && blue < 110
		}
		return red > 164 && blue > 148 && g < 100
	}
	return match(r.Left+20, r.Top+20) && match(r.Right-20, r.Top+20) &&
		match(r.Left+20, r.Bottom-20) && match(r.Right-20, r.Bottom-20) &&
		!match((r.Left+r.Right)/2, (r.Top+r.Bottom)/2) && valid
}
