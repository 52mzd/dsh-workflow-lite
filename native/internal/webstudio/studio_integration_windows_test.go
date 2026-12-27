//go:build windows && integration

package webstudio

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const studioComplete = "Classic, full ring, project panel, workflow editor and return passed."

// In a portable build always check the adjacent wl-node.exe and resources.
// A go test invocation from source uses the same layout as the WKWebView tests.
func TestWebView2Studio(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(filepath.Dir(exe), "resources")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		dir, err = filepath.Abs("../../.studio")
		if err != nil {
			t.Fatal(err)
		}
	}
	runWebView2Check(t, exe, "--check-studio", dir, studioComplete)
}

func TestStudioRecentProject(t *testing.T) {
	home := t.TempDir()
	volume := filepath.VolumeName(home)
	home = strings.ToLower(volume) + home[len(volume):]
	recent, err := seedStudioProject(home)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	if err := json.Unmarshal(recent, &paths); err != nil || len(paths) != 1 {
		t.Fatalf("invalid recent projects: %s", recent)
	}
	ws, err := openWorkspace(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if ws.path != paths[0] {
		t.Fatalf("studio cannot restore %q as %q", paths[0], ws.path)
	}
}

func seedStudioProject(home string) ([]byte, error) {
	project := filepath.Join(home, "Project")
	if err := os.Mkdir(project, 0700); err != nil {
		return nil, err
	}
	if err := seedStudioTask(project); err != nil {
		return nil, err
	}
	// Window.mount restores only the exact path returned by openWorkspace.
	project, err := filepath.EvalSymlinks(project)
	if err != nil {
		return nil, err
	}
	return json.Marshal([]string{project})
}

func checkStudio(dir string) error {
	// Never write project history to the caller's profile, even if someone
	// invokes the private test-binary entry point directly.
	home := os.Getenv("WL_STUDIO_TEST_HOME")
	if !filepath.IsAbs(home) || os.Getenv("APPDATA") != home || os.Getenv("USERPROFILE") != home {
		return errors.New("missing isolated studio profile")
	}
	if err := prepareWebViews(core.OSWindows); err != nil {
		return err
	}
	node := filepath.Join(filepath.Dir(dir), "wl-node.exe")
	if filepath.Base(dir) == ".studio" {
		var err error
		node, err = exec.LookPath("node")
		if err != nil {
			return err
		}
	}
	p := paths{
		node: node, script: filepath.Join(dir, "runtime", "workflow.mjs"),
		ui: filepath.Join(dir, "ui"), data: filepath.Join(home, "data"),
	}
	for _, file := range []string{p.node, p.script, filepath.Join(p.ui, "index.html")} {
		if _, err := os.Stat(file); err != nil {
			return err
		}
	}
	recent, err := seedStudioProject(home)
	if err != nil {
		return err
	}
	w := &Window{}
	defer w.Close()
	check, timeout := exerciseStudio, 40*time.Second
	measure := studioMemoryCheck()
	var sampleError error
	var samples int
	if measure {
		check, timeout = repeatStudio, studioMemoryTimeout
	}
	phase := "WebView2 startup"
	result := errors.New("studio closed before completing the checks")
	nsgo.Run(func(app *core.Scope) {
		finish := func(err error) {
			result = err
			app.Quit()
		}
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			cx.SetTitle("WebView2 · Studio check")
			cx.SetLocale("zh-Hans")
			if err := cx.Storage().SetItem(recentKey, string(recent)); err != nil {
				finish(err)
				return core.View{}
			}
			v, err := w.mount(cx, p)
			if err != nil {
				finish(err)
				return core.View{}
			}
			v.OnError = func(err error) { finish(fmt.Errorf("%s: %w", phase, err)) }
			v.InjectedJavaScriptBeforeContent = watchPageErrors
			v.InjectedJavaScript = webViewScript(check)
			handle := v.OnMessage
			v.OnMessage = func(data string) {
				if name, ok := strings.CutPrefix(data, "studio-phase:"); ok {
					phase = name
					fmt.Println("checking", phase)
					if measure && strings.HasPrefix(name, "sample ") {
						samples++
						if err := sampleStudioMemory(); err != nil {
							fmt.Println(err)
							sampleError = err
						}
					}
				} else if reply, ok := strings.CutPrefix(data, "wk-test:"); ok {
					if reply != "verified" {
						finish(fmt.Errorf("%s: %s", phase, reply))
						return
					}
					fmt.Println(studioComplete)
					if measure && samples != studioMemoryRounds+2 {
						finish(fmt.Errorf("incomplete memory run: %d samples", samples))
						return
					}
					finish(sampleError)
				} else {
					handle(data)
				}
			}
			cx.AfterFunc(timeout, func() {
				finish(fmt.Errorf("timeout during %s", phase))
			})
			return w.shell(cx, v)
		})
	}, nsgo.WindowTitleBar(core.TitleBarHidden, ui.HeaderHeight), nsgo.WindowMaterial(core.WindowMaterialAcrylic),
		nsgo.WindowSize(1320, 840), nsgo.InstanceKey(fmt.Sprintf("studio-check-%d", os.Getpid())))
	return result
}
