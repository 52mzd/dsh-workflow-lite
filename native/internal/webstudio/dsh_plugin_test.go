//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

func pluginTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "COREPACK_HOME", "PNPM_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("DSH_HOME", "~/test dsh")
	return filepath.Join(home, "test dsh")
}

func TestDSHPluginProfileScope(t *testing.T) {
	root := pluginTestHome(t)
	if got, err := dshHome(); err != nil || got != root {
		t.Fatalf("DSH_HOME = %q, %v", got, err)
	}
	for _, name := range []string{"", ".", "../x", "a/b", `a\b`, "C:x", "--profile", "xa..b", "bad name",
		"a|b", "a;cmd", "a.", "node_modules", "CON", "lpt1.log", "com0", strings.Repeat("a", 129)} {
		if _, err := newDSHProfile(root, name, true); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, name := range []string{"web", "tui", "studio_1.2-test", "开发"} {
		p, err := newDSHProfile(root, name, false)
		if err != nil {
			t.Fatal(err)
		}
		if s, err := p.inspect(""); err != nil || s.Initialized || s.Available || s.LocalVersion != hostkit.Bridge.Version() {
			t.Fatal(s, err)
		}
	}
	p, err := newDSHProfile(root, "DESKTOP", true)
	if err != nil || !p.Desktop || p.Profile != "desktop" || filepath.Base(p.Directory) != "desktop" {
		t.Fatal(p, err)
	}
	for _, install := range []bool{true, false} {
		if _, err := p.apply(t.Context(), dshPluginChange{install: install}); !errors.Is(err, errDesktopUninitialized) {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inspection must not initialize a DSH home")
	}
}

func fixtureDSHChange(profile string, args []string) int {
	if bin := os.Getenv("TEST_EXPECT_MANAGER"); bin != "" {
		path := filepath.SplitList(os.Getenv("PATH"))
		if len(path) == 0 || path[0] != bin || os.Getenv("WORKFLOW_LITE_NODE") != filepath.Join(bin, "node") ||
			os.Getenv("WORKFLOW_LITE_PNPM") != filepath.Join(bin, "pnpm.mjs") ||
			os.Getenv("PNPM_CONFIG_MANAGE_PACKAGE_MANAGER_VERSIONS") != "false" ||
			os.Getenv("PNPM_CONFIG_UPDATE_NOTIFIER") != "false" || os.Getenv("PNPM_CONFIG_IGNORE_PNPMFILE") != "true" {
			return 51
		}
	}
	dir := filepath.Join(os.Getenv("DSH_HOME"), "profiles", profile)
	file := filepath.Join(dir, "package.json")
	modules := filepath.Join(dir, "node_modules")
	pkg := os.Getenv("TEST_EXPECT_PACKAGE")
	add := []string{"add", "--offline", "--ignore-scripts", "link:."}
	remove := []string{"remove", dshPlugin}
	deps := map[string]string{}
	if profile == "independent" {
		deps[dshPanel] = "0.1.0"
	}
	if err := os.MkdirAll(modules, 0700); err != nil {
		return 45
	}
	var bundles []string
	var prior struct{ Dependencies map[string]string }
	raw, _ := os.ReadFile(file)
	if profile == "interrupted" && json.Unmarshal(raw, &prior) == nil {
		for name, spec := range prior.Dependencies {
			if name != dshPlugin {
				deps[name] = spec
			}
		}
	}
	interrupted := profile == "interrupted" && len(raw) == 0
	if interrupted {
		// Simulate a concurrent unrelated edit during the first failed add.
		deps["external"] = "^2.0.1"
	}
	switch {
	case slices.Equal(args, add):
		if _, err := os.Stat(file); !os.IsNotExist(err) && profile != "independent" && profile != "interrupted" {
			return 46 // Repeated confirmation must not execute a second add.
		}
		if profile != "unselected" {
			bundles = []string{dshPlugin}
		}
		for _, name := range remove[1:] {
			target := pkg
			deps[name] = "link:" + filepath.ToSlash(target)
			path := filepath.Join(modules, name)
			if profile != "broken" && os.Symlink(target, path) != nil {
				// Windows junctions work without developer-mode symlink privileges.
				if runtime.GOOS != "windows" || exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"),
					"/d", "/c", "mklink", "/J", path, target).Run() != nil {
					return 47
				}
			}
		}
	case slices.Equal(args, remove):
		for _, name := range remove[1:] {
			if os.Remove(filepath.Join(modules, name)) != nil {
				return 48
			}
		}
	default:
		return 49
	}
	data, err := json.Marshal(map[string]any{
		"dependencies": deps, "dsh": map[string]any{"profile": map[string]any{"bundles": bundles}},
	})
	if err != nil || os.WriteFile(file, data, 0600) != nil {
		return 50
	}
	if interrupted {
		return 44
	}
	return 0
}

func TestDSHPluginManifest(t *testing.T) {
	root := pluginTestHome(t)
	p, err := newDSHProfile(root, "web", true)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.Directory, "package.json")
	for _, field := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		bindingFile(t, path, `{"`+field+`":{"specrune-dsh-host":"^0.3"}}`)
		if s, err := p.inspect(""); err != nil || !s.Initialized || !s.Declared || s.Selected || s.InstalledVersion != "" {
			t.Fatal(s, err)
		}
	}
	bindingFile(t, path, `{"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}`)
	if s, err := p.inspect(""); err != nil || !s.Selected || s.Declared {
		t.Fatal(s, err)
	}
	for _, bad := range []string{
		"{", "null", "[]", `{"dependencies":null}`, `{"devDependencies":[]}`, strings.Repeat(" ", 1<<20) + "{}",
		`{"dependencies":{"specrune-panel":null}}`,
		`{"dependencies":{"specrune-dsh-host":"1"},"devDependencies":{"specrune-dsh-host":"2"}}`,
	} {
		bindingFile(t, path, bad)
		if _, err := p.inspect(""); err == nil {
			t.Fatal("accepted malformed or oversized manifest")
		}
	}
	if runtime.GOOS != "windows" {
		for _, target := range []string{path, p.Directory, filepath.Dir(p.Directory), root} {
			if err := os.Rename(target, target+".moved"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target+".moved", target); err != nil {
				t.Fatal(err)
			}
			if _, err := p.inspect(""); err == nil || !strings.Contains(err.Error(), "链接") {
				t.Fatal(target, err)
			}
		}
	}
}

func TestDSHPluginInstalledVersions(t *testing.T) {
	p, err := newDSHProfile(pluginTestHome(t), "Desktop", true)
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(p.Directory, "package.json"),
		`{"dependencies":{"specrune-dsh-host":"^0.8.0","specrune-panel":"link:somewhere"}}`)
	host := filepath.Join(p.Directory, "node_modules", dshPlugin, "package.json")
	panel := filepath.Join(p.Directory, "node_modules", dshPanel, "package.json")
	bindingFile(t, host, `{"name":"specrune-dsh-host","version":"0.8.1-rc.2"}`)
	bindingFile(t, panel, `{"name":"specrune-panel","version":"0.1.4"}`)
	s, err := p.inspect("")
	if err != nil || s.LocalVersion != hostkit.Bridge.Version() || s.InstalledVersion != "0.8.1-rc.2" || s.PanelVersion != "0.1.4" || s.Selected {
		t.Fatal(s, err)
	}
	for _, raw := range []string{
		`{"name":"another-host","name":"specrune-dsh-host","version":"1.2.3"}`,
		`{"name":"another-host","version":"1.2.3"}`,
		`{"name":"specrune-dsh-host","version":"link:./other"}`,
		`{"name":"specrune-dsh-host","version":"1.2.3 token=private"}`,
		`{"version":"1.2.3"}`, "{", strings.Repeat(" ", 128<<10) + "{}",
	} {
		bindingFile(t, host, raw)
		s, err := p.inspect("")
		if err != nil || s.InstalledVersion != "" || !s.Declared || s.PanelVersion != "0.1.4" {
			t.Fatal("unverified package identity or version", s, err)
		}
	}
}

func TestDSHPluginProtectsExistingEntries(t *testing.T) {
	root := pluginTestHome(t)
	p, err := newDSHProfile(root, "web", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{dshPlugin, dshPanel} {
		entry := filepath.Join(p.Directory, "node_modules", name)
		if err := os.MkdirAll(entry, 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := p.inspect(""); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatal("would overwrite an undeclared package", name, err)
		}
		if err := os.Remove(entry); err != nil {
			t.Fatal(err)
		}
	}
	// DSH itself can update the profile while the desktop downloads the package.
	change := dshPluginChange{install: true, source: "online", prepare: func(context.Context, string, hostkit.DSHBundle) (string, error) {
		bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"dependencies":{"specrune-panel":"1.0.0"}}`)
		return t.TempDir(), nil
	}}
	if _, err := p.apply(t.Context(), change); err == nil || !strings.Contains(err.Error(), "已变化") {
		t.Fatal("used a stale panel selection", err)
	}
	// Even edits outside the two managed packages invalidate the snapshot.
	change.prepare = func(context.Context, string, hostkit.DSHBundle) (string, error) {
		bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"dependencies":{"specrune-panel":"1.0.0","third-party":"2.0.0"}}`)
		return t.TempDir(), nil
	}
	if _, err := p.apply(t.Context(), change); err == nil || !strings.Contains(err.Error(), "已变化") {
		t.Fatal("used a stale profile", err)
	}
}

func TestDSHPluginBridge(t *testing.T) {
	root := pluginTestHome(t)
	c := clientHarness(t)
	w := c.window
	t.Setenv("TEST_EXPECT_HOME", root)
	t.Setenv("TEST_EXPECT_CWD", w.data)
	pkg := seedDSHBridge(t, w.data)
	t.Setenv("TEST_EXPECT_PACKAGE", pkg)
	t.Setenv("NODE_OPTIONS", "--must-not-be-forwarded")
	t.Setenv("PNPM_CONFIG_OFFLINE", "false")
	for _, key := range []string{"WORKFLOW_LITE_NODE", "WORKFLOW_LITE_PNPM", "PNPM_CONFIG_MANAGE_PACKAGE_MANAGER_VERSIONS", "PNPM_CONFIG_UPDATE_NOTIFIER", "PNPM_CONFIG_IGNORE_PNPMFILE"} {
		t.Setenv(key, "untrusted")
	}
	bin := filepath.Join(t.TempDir(), "内置 工具")
	t.Setenv("TEST_EXPECT_MANAGER", bin)
	managerCalls := 0
	manager := func(context.Context) (string, []string, error) {
		managerCalls++
		return bin, []string{
			"WORKFLOW_LITE_NODE=" + filepath.Join(bin, "node"), "WORKFLOW_LITE_PNPM=" + filepath.Join(bin, "pnpm.mjs"),
			"PNPM_CONFIG_MANAGE_PACKAGE_MANAGER_VERSIONS=false", "PNPM_CONFIG_UPDATE_NOTIFIER=false", "PNPM_CONFIG_IGNORE_PNPMFILE=true",
		}, nil
	}
	t.Setenv("PATH", ".")
	cli := fixtureClient(t, t.TempDir(), "用户 配置 & (%TEMP%)! selected dsh")
	if err := w.cx.Storage().SetItem(clientPathKey("dsh"), cli); err != nil {
		t.Fatal(err)
	}
	var prepared []string
	var preparationError error
	prepare := func(_ context.Context, source string, _ hostkit.DSHBundle) (string, error) {
		prepared = append(prepared, source)
		return pkg, preparationError
	}
	call := func(name, args string, choice int) (dshPluginStatus, error) {
		t.Helper()
		var status dshPluginStatus
		var failure error
		answered := false
		if choice >= 0 || w.openingProject {
			var request struct {
				Profile string
				Install bool
			}
			if json.Unmarshal([]byte(args), &request) != nil {
				t.Fatal(args)
			}
			p, err := newDSHProfile(root, request.Profile, true)
			if err != nil {
				t.Fatal(err)
			}
			p.program = cli
			preview, err := p.inspect(w.data)
			if err != nil {
				t.Fatal(err)
			}
			fields := `,"revision":"` + preview.Revision + `"`
			if request.Install {
				fields += `,"version":"` + preview.LocalVersion + `"`
			}
			args = strings.TrimSuffix(args, "}") + fields + "}"
		}
		request := web.Request{Cmd: name, Args: []byte(args)}
		reply := func(v any, err error) {
			status, _ = v.(dshPluginStatus)
			failure, answered = err, true
		}
		if name == "dsh_plugin_status" {
			w.handle(request, reply)
		} else {
			w.dispatchDSHPlugin(request, reply, prepare, manager)
		}
		c.Settle()
		if choice >= 0 {
			alerts := c.Alerts()
			if !w.launching || len(alerts) == 0 || !strings.Contains(alerts[len(alerts)-1].Message, cli) {
				t.Fatal(alerts, failure)
			}
			if strings.Contains(strings.ToLower(args), "desktop") && !strings.Contains(alerts[len(alerts)-1].Message, "完全退出") {
				t.Fatal("missing desktop shutdown guidance")
			}
			if strings.Contains(args, `"install":true`) {
				source := "内置"
				if strings.Contains(args, `"source":"online"`) {
					source = "在线"
				}
				if !strings.Contains(alerts[len(alerts)-1].Message, source) {
					t.Fatal("confirmation did not identify the source", alerts)
				}
			}
			c.Answer(choice)
		}
		c.WaitUntil(3*time.Second, func() bool { return answered })
		if w.launching {
			t.Fatal("plugin operation did not release the window")
		}
		return status, failure
	}
	const apply = "dsh_plugin_apply"
	const noAlert, cancel, confirm = -1, 0, 1
	const add = `{"profile":"test-box","install":true}`
	for _, args := range []string{
		`{"profile":"web"}`, `{"profile":"web","install":null}`,
		`{"profile":"web","install":false,"path":"/other"}`, `{"profile":"web","install":true,"source":"file:///tmp/test"}`,
		`{"profile":"web","install":true,"source":""}`, `{"profile":"web","install":true,"source":null}`,
		`{"profile":"web","install":false,"source":"online"}`, `{"profile":"web","install":true}{}`,
	} {
		if _, err := call(apply, args, noAlert); err == nil {
			t.Error("unexpectedly accepted", args)
		}
	}
	w.openingProject = true
	if _, err := call(apply, add, noAlert); err == nil {
		t.Fatal("allowed plugin management while switching projects")
	}
	w.openingProject = false
	before, err := call("dsh_plugin_status", `{"profile":"test-box"}`, noAlert)
	if err != nil || before.Initialized || !before.Available {
		t.Fatal(before, err)
	}
	if _, err := call(apply, add, cancel); err == nil {
		t.Fatal("cancel ignored")
	}
	lock, err := lockWorkspace(before.Directory)
	if err != nil {
		t.Fatal(err)
	}
	_, err = call(apply, add, confirm)
	lock.Close()
	if err == nil {
		t.Fatal("ignored the shared DSH profile lock")
	}
	if len(prepared) != 0 || managerCalls != 0 {
		t.Fatal("fetched a plugin before confirmation or while locked", prepared)
	}
	for range 2 {
		added, err := call(apply, add, confirm)
		if err != nil || !added.Initialized || !added.Declared || !added.Selected || added.PanelDeclared || !added.BridgeOnly {
			t.Fatal(added, err)
		}
		data, _ := json.Marshal(added)
		if !strings.Contains(string(data), `"profile":"test-box"`) || strings.Contains(string(data), `"root"`) {
			t.Fatalf("unexpected bridge shape: %s", data)
		}
	}
	if s, err := call(apply, `{"profile":"test-box","install":false}`, confirm); err != nil || s.Declared || s.Selected || s.PanelDeclared {
		t.Fatal(s, err)
	}
	if !slices.Equal(prepared, []string{"local"}) || managerCalls != 2 {
		t.Fatal("repeated install or removal fetched a package", prepared)
	}
	// A window opened by the previous build still needs a checked native preview.
	originalAlerts := len(c.Alerts())
	var answered bool
	w.dispatchDSHPlugin(web.Request{Cmd: apply, Args: []byte(add)}, func(_ any, err error) {
		if err == nil || !strings.Contains(err.Error(), "取消") {
			t.Fatal("legacy frontend", err)
		}
		answered = true
	}, prepare, manager)
	c.WaitUntil(3*time.Second, func() bool { return len(c.Alerts()) > originalAlerts || answered })
	alerts := c.Alerts()
	if answered || len(alerts) <= originalAlerts || !strings.Contains(alerts[len(alerts)-1].Message, hostkit.Bridge.Version()) {
		t.Fatal("old request lacked versioned confirmation")
	}
	c.Answer(cancel)
	c.WaitUntil(3*time.Second, func() bool { return answered })
	const online = `{"profile":"independent","install":true,"source":"online"}`
	file := filepath.Join(root, "profiles", "independent", "package.json")
	const existing = `{"dependencies":{"specrune-panel":"0.1.0"}}`
	bindingFile(t, file, existing)
	preparationError = errors.New("下载校验失败")
	if _, err := call(apply, online, confirm); !errors.Is(err, preparationError) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != existing || !slices.Equal(prepared, []string{"local", "online"}) {
		t.Fatal("failed verification changed the profile or retried locally", prepared, err)
	}
	preparationError = nil
	if s, err := call(apply, online, confirm); err != nil || !s.Selected || s.PairedPanel || !s.PanelDeclared {
		t.Fatal(s, err)
	}
	if s, err := call(apply, `{"profile":"independent","install":false}`, confirm); err != nil || s.Declared || !s.PanelDeclared {
		t.Fatal("removed a separate installation of the panel", s, err)
	}
	if !slices.Equal(prepared, []string{"local", "online", "online"}) {
		t.Fatal("wrong package source", prepared)
	}
	if s, err := call(apply, `{"profile":"unselected","install":true,"source":"local"}`, confirm); s.Declared || err == nil || !strings.Contains(err.Error(), "尚未选用") {
		t.Fatal("unselected bundle reported as installed", err)
	}
	if s, err := call(apply, `{"profile":"unselected","install":false}`, confirm); err != nil || s.Declared || s.PanelDeclared {
		t.Fatal("could not remove a registered but unselected bundle", s, err)
	}
	if s, err := call(apply, `{"profile":"broken","install":true}`, confirm); s.Declared || s.Selected || err == nil || !strings.Contains(err.Error(), "链接") {
		t.Fatal("missing package links reported as installed", err)
	}
	if _, err := call(apply, `{"profile":"unchanged","install":true}`, confirm); err == nil || !strings.Contains(err.Error(), "清单") {
		t.Fatal("must verify manifest after a successful command", err)
	}
	if _, err := call(apply, `{"profile":"failed","install":true}`, confirm); err == nil || strings.Contains(err.Error(), "private log") || !strings.Contains(err.Error(), "退出码 44") {
		t.Fatal("unexpected package manager diagnostics", err)
	}
	const retry = `{"profile":"interrupted","install":true}`
	if s, err := call(apply, retry, confirm); err == nil || !strings.Contains(err.Error(), "退出码 44") || !strings.Contains(err.Error(), "已撤销") || s.Declared || s.Selected || s.Residual {
		t.Fatal("incomplete installation not rolled back", s, err)
	}
	interrupted := filepath.Join(root, "profiles", "interrupted", "package.json")
	if raw, err := os.ReadFile(interrupted); err != nil || !strings.Contains(string(raw), `"external":"^2.0.1"`) || strings.Contains(string(raw), dshPlugin) {
		t.Fatal("concurrent dependency not preserved", err)
	}
	if s, err := call(apply, retry, confirm); err != nil || !s.Selected || !s.BridgeOnly {
		t.Fatal("failed to retry after interrupted install", s, err)
	}
	// Only the desktop carrier can manage this profile. Even when available
	// the bridge must preserve the native confirmation and initialization gate.
	resources := filepath.Join(t.TempDir(), "Resources")
	bindingFile(t, filepath.Join(resources, "app.asar"), "fixture")
	launchers := filepath.Join(resources, "runtime", "cli", "bin")
	if err := os.MkdirAll(launchers, 0700); err != nil {
		t.Fatal(err)
	}
	cli = fixtureClient(t, launchers, "dsh")
	if err := w.cx.Storage().SetItem(clientPathKey("dsh"), cli); err != nil {
		t.Fatal(err)
	}
	cli, err = filepath.EvalSymlinks(cli)
	if err != nil {
		t.Fatal(err)
	}
	desktop, err := call("dsh_plugin_status", `{"profile":"DESKTOP"}`, noAlert)
	if err != nil || desktop.Profile != "desktop" || !desktop.Available || desktop.Initialized {
		t.Fatal(desktop, err)
	}
	const desktopAdd = `{"profile":"DeskTop","install":true}`
	if _, err := call(apply, desktopAdd, confirm); !errors.Is(err, errDesktopUninitialized) {
		t.Fatal("desktop must be initialized by DeepSeek Harness", err)
	}
	bindingFile(t, filepath.Join(desktop.Directory, "package.json"), "{}")
	prev := managerCalls
	if _, err := call(apply, desktopAdd, cancel); err == nil || managerCalls != prev {
		t.Fatal("ignored desktop cancellation", err)
	}
	manager = func(context.Context) (string, []string, error) {
		return "", nil, errors.New("private log /Users/private")
	}
	if _, err := call(apply, desktopAdd, confirm); err == nil || !strings.Contains(err.Error(), "pnpm") || strings.Contains(err.Error(), "private") {
		t.Fatal("must not fall back when the manager is unavailable", err)
	}
}
