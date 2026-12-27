//go:build darwin && !ios && integration

package webstudio

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/desktop"
)

func TestWKWebViewLauncher(t *testing.T) {
	home := launchWKTest(t, "launcher")
	if _, err := os.Stat(filepath.Join(home, "Project", ".specrune")); !os.IsNotExist(err) {
		t.Fatal("monitoring a directory initialized it", err)
	}
}

// Let AppKit hide the editor, then demand the real WebView's save receipt
// through the same command that a status menu selection invokes.
func exerciseTrayQuit(w *Window, fail func(error)) {
	if w.tray == nil {
		fail(fmt.Errorf("status item missing after editor mount"))
		return
	}
	w.launcherAction("hide", "")
	desktop.CloseWindow(w.cx)
	w.cx.AfterFunc(250*time.Millisecond, func() {
		l := w.monitor
		if l.main.Closed() || l.main.Visible() || l.window.Visible() {
			fail(fmt.Errorf("close did not preserve the hidden monitor and editor"))
			return
		}
		for _, item := range w.trayMenu() {
			if item.Label == "退出 SpecRune" && !item.Disabled {
				item.OnSelect()
				return
			}
		}
		fail(fmt.Errorf("missing quit item"))
	})
}

// Exercise a real native close, continue watching behind a hidden WebView,
// then enter the other project via the exact same action as the HUD.
func exerciseLauncherWindow(w *Window, home string, fail func(error)) {
	l, cx := w.monitor, w.cx
	// Recreate both routes that make the monitor disappear. Let the native
	// window process the layer and visibility changes between actions.
	var restore func(int)
	restore = func(n int) {
		if n == 3 {
			exerciseLauncherMonitoring(w, home, fail)
			return
		}
		if n != 1 {
			w.launcherAction("level", "")
		}
		if n != 0 {
			w.launcherAction("hide", "")
		}
		cx.AfterFunc(140*time.Millisecond, func() {
			if l.window.Visible() != (n == 0) || l.state.GetUntracked().Desktop != (n != 1) {
				fail(fmt.Errorf("monitor did not enter test state %d", n))
				return
			}
			w.showLauncher()
			cx.AfterFunc(140*time.Millisecond, func() {
				s := l.state.GetUntracked()
				raw, ok := cx.Storage().GetItem(launcherKey)
				var saved launcherPrefs
				if !l.window.Visible() || s.Desktop || s.Page != "list" || !ok ||
					json.Unmarshal([]byte(raw), &saved) != nil || saved.Hidden || saved.Desktop {
					fail(fmt.Errorf("restore %d: visible=%t desktop=%t page=%q prefs=%s", n, l.window.Visible(), s.Desktop, s.Page, raw))
					return
				}
				restore(n + 1)
			})
		})
	}
	restore(0)
}

func exerciseLauncherMonitoring(w *Window, home string, fail func(error)) {
	l, cx := w.monitor, w.cx
	idle, other := filepath.Join(home, "Project"), filepath.Join(home, "Other")
	if err := appendStep(filepath.Join(home, codexLog), launcherCodexTurn("task_started", "launcher-1")); err != nil {
		fail(err)
		return
	}
	folder := (&url.URL{Scheme: "file", Path: other}).String()
	w.dropMonitorFolders([]string{folder, folder})
	desktop.CloseWindow(cx)
	step := 0
	deadline := time.Now().Add(9 * time.Second)
	var check func()
	check = func() {
		s := l.state.GetUntracked()
		if time.Now().After(deadline) {
			fail(fmt.Errorf("launcher at %d, main=%t widget=%t, state=%+v", step, l.main.Visible(), l.window.Visible(), s))
			return
		}
		if !l.main.Visible() && l.window.Visible() && len(s.Projects) == 1 && s.Current().Root == other {
			switch {
			case step == 0 && s.Current().Current == "2.1":
				if !slices.Equal(l.prefs.Roots, []string{idle, other}) || s.Current().Temporary {
					fail(fmt.Errorf("active filter changed registered projects: %+v", l.prefs))
					return
				}
				w.launcherAction("select", other)
				if l.prefs.Selected != other || w.ws.path != idle {
					fail(fmt.Errorf("widget selection was not independent of the workspace"))
					return
				}
				w.launcherAction("graph", "")
				if err := appendStep(filepath.Join(home, codexLog), codexStep(other, "2.2", 2)); err != nil {
					fail(err)
					return
				}
				step++
			case step == 1 && s.Page == "graph" && s.Current().Current == "2.2":
				w.launcherAction("remove", idle)
				if l.state.GetUntracked().Current().Root != other || w.ws.path != idle || !slices.Equal(l.prefs.Roots, []string{other}) {
					fail(fmt.Errorf("widget changed project before request"))
					return
				}
				w.launcherAction("open", other)
				return
			}
		}
		cx.AfterFunc(100*time.Millisecond, check)
	}
	cx.AfterFunc(150*time.Millisecond, check)
}

const exerciseLauncher = `
 const native=action=>nsgo.postMessage("wk-test:"+action)
 const browsing=()=>document.querySelector('[data-view="progress"]:not([hidden]) [data-testid="wl-root"][data-mode="template"]')
 const review=()=>document.querySelector('.react-flow__node[data-id="2.2"] [data-testid="wl-step"]')?.dataset.run==="running"
 await wait(()=>document.querySelector('[aria-label="工作台"]') && document.querySelector('[data-testid="wl-root"]'))
 native("monitor-projects")
 await wait(()=>browsing() && review())
 native("home")
 await wait(()=>document.querySelector('[aria-label="工作台"]'))
 native("monitor-same")
 await wait(()=>browsing() && review())
 await new Promise(resolve=>setTimeout(resolve,2750))
 if(!browsing() || !review())throw Error('启动器打开后离开了工作流图')
`
