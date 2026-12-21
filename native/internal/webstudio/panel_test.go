//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
)

func TestProjectRegistryAndWriteScope(t *testing.T) {
	home := t.TempDir()
	project := filepath.Join(home, "work")
	child := filepath.Join(project, "Other")
	recent := mergeRegistry([]string{project, child}, panel.Reply{Remove: []string{child}, Add: []string{project, home}})
	if !slices.Equal(recent, []string{project, home}) {
		t.Fatal(recent)
	}
	req := panel.Request{Roots: recent}
	for target, want := range map[string]string{child: project, project: project, project + "2": home, "": "fallback"} {
		u, err := panel.Parse("POST", "/specrune/project/register?dir="+url.QueryEscape(target))
		if err != nil {
			t.Fatal(err)
		}
		if got := panelWriterRoot(u, req, "fallback"); got != want {
			t.Fatal(target, got, want)
		}
	}
	if roots := trustedDirs([]string{project, ".", child}); len(roots) != 0 {
		t.Fatal(roots)
	}
	w := &Window{launching: true}
	var conflict error
	if _, ok := w.reserveWrite(func(_ any, err error) { conflict = err }); ok || conflict == nil || !w.launching {
		t.Fatal("concurrent write permitted")
	}
}

func TestSharedSkillsReservationAndCancel(t *testing.T) {
	testInstallReservationAndCancel(t, "/specrune/skills?host=codex&scope=global&verb=install", "当前用户")
}

func TestGlobalCodexReservationAndCancel(t *testing.T) {
	testInstallReservationAndCancel(t, "/specrune/host?host=codex&verb=install&skills=global", "hooks.json")
}

func testInstallReservationAndCancel(t *testing.T, route, want string) {
	t.Helper()
	c := clientHarness(t)
	w := c.window
	w.panel = panel.New("", "", w.data)
	w.panel.Close() // ErrClosed identifies requests which reached the panel.
	call := func(suffix string, result *error) {
		t.Helper()
		path := route + suffix
		u, err := panel.Parse("POST", path)
		if err != nil {
			t.Fatal(err)
		}
		w.dispatchPanel(panel.Request{Method: "POST", Path: path}, u, func(_ any, err error) { *result = err })
	}
	var request, duplicate, preview error
	call("", &request)
	c.WaitUntil(time.Second, func() bool { return len(c.Alerts()) > 0 || request != nil })
	if len(c.Alerts()) != 1 || !w.launching || !strings.Contains(c.Alerts()[0].Message, want) {
		t.Fatal("missing native confirmation", c.Alerts())
	}
	call("", &duplicate)
	if duplicate == nil || len(c.Alerts()) != 1 || !w.launching {
		t.Fatal("duplicate write accepted")
	}
	call("&dry=1", &preview)
	c.WaitUntil(time.Second, func() bool { return preview != nil })
	if !errors.Is(preview, panel.ErrClosed) || !w.launching {
		t.Fatal("preview took the write reservation", preview)
	}
	c.Answer(0)
	c.WaitUntil(time.Second, func() bool { return request != nil })
	if request == nil || !strings.Contains(request.Error(), "取消") || w.launching {
		t.Fatal("cancellation did not release the reservation", request)
	}
}

func TestSharedSkillsWriterLocks(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "APPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, home)
	}
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &Window{data: t.TempDir(), ws: &workspace{}}
	w.panel = panel.New("", "", w.data)
	w.panel.Close()
	standalone := "/specrune/skills?host=codex&verb=install&scope=global"
	host := "/specrune/host?host=codex&dir=" + url.QueryEscape(project)
	check := func(path string, blocked bool) {
		t.Helper()
		u, err := panel.Parse("POST", path)
		if err != nil {
			t.Fatal(err)
		}
		req := panel.Request{Method: "POST", Path: path, Roots: []string{project}}
		_, err = w.sendPanel(t.Context(), w.ws, req, u, true)
		if blocked && (err == nil || !strings.Contains(err.Error(), "其他操作")) || !blocked && !errors.Is(err, panel.ErrClosed) {
			t.Fatalf("%s: expected blocked=%v, got %v", path, blocked, err)
		}
	}
	hold := func(key string) *os.File {
		t.Helper()
		lock, err := lockWorkspace(key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { lock.Close() })
		return lock
	}
	global := hold("specrune-global")
	check(standalone, true)
	check("/specrune/host?host=codex&verb=install&skills=global", true)
	check("/specrune/host?host=codex&verb=uninstall&skills=none", true)
	check(host+"&verb=install&pscope=1&skills=global", true)
	check(host+"&verb=install", true)
	check(host+"&verb=uninstall&pscope=1&skills=none", false)
	check(host+"&verb=uninstall", false)
	global.Close()
	hold(project)
	check(host+"&verb=install&pscope=1&skills=global", true)
	check(host+"&verb=install", true)
	check(host+"&verb=uninstall&pscope=1&skills=none", true)
	check(host+"&verb=uninstall", true)
	check(standalone, false) // Failed project lock must release the global lock.
}

func TestProjectLifecycleInstalledSpecRune(t *testing.T) {
	if os.Getenv("WL_REAL_SPECRUNE") != "1" {
		t.Skip("requires a local SpecRune CLI")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../.studio/panel/host.mjs")
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "DSH_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, home)
	}
	data := filepath.Join(home, "studio")
	w := &Window{data: data, ws: &workspace{}}
	w.panel = panel.New(node, script, data)
	defer w.Close()
	parent := filepath.Join(home, "projects")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	var roots []string
	call := func(method, route string, q url.Values) map[string]any {
		t.Helper()
		req := panel.Request{Method: method, Path: "/specrune/project/" + route + "?" + q.Encode(), Roots: slices.Clone(roots), Grants: []string{parent}}
		u, err := panel.Parse(method, req.Path)
		if err != nil {
			t.Fatal(err)
		}
		r, err := w.sendPanel(t.Context(), w.ws, req, u, method == "POST")
		if err != nil {
			t.Fatal(route, err)
		}
		roots = mergeRegistry(roots, r)
		var out map[string]any
		if err := json.Unmarshal(r.Result, &out); err != nil || out["error"] != nil || out["ok"] == false {
			t.Fatal(route, err, string(r.Result))
		}
		return out
	}
	name := "示例 Sprint"
	create := call("POST", "create", url.Values{"parent": {parent}, "name": {name}})
	root := filepath.Join(parent, name)
	if create["dir"] != root || !slices.Equal(roots, []string{root}) {
		t.Fatal(create, roots)
	}
	q := url.Values{"dir": {root}}
	if info := call("GET", "inspect", q); info["isGit"] != true || info["hasSpecrune"] != false {
		t.Fatal(info)
	}
	initialized := call("POST", "init", url.Values{"dir": {root}, "developer": {"example"}})
	if info := call("GET", "inspect", q); info["hasSpecrune"] != true {
		t.Fatal(info, initialized)
	}
	call("POST", "register", q)
	if !slices.Equal(roots, []string{root}) {
		t.Fatal("registered twice", roots)
	}
	call("POST", "remove", q)
	if len(roots) != 0 {
		t.Fatal(roots)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune", "workflow.md")); err != nil {
		t.Fatal(err)
	}
}
