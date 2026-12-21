//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
)

func pluginTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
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
		if s, err := p.inspect(); err != nil || s.Initialized || s.Available {
			t.Fatal(s, err)
		}
	}
	p, err := newDSHProfile(root, "DESKTOP", true)
	if err != nil || !p.Desktop || filepath.Base(p.Directory) != "desktop" {
		t.Fatal(p, err)
	}
	if _, err := p.apply(t.Context(), "unused", t.TempDir(), true); !errors.Is(err, errDesktopPlugin) {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inspection must not initialize a DSH home")
	}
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
		if s, err := p.inspect(); err != nil || !s.Initialized || !s.Declared || s.Selected {
			t.Fatal(s, err)
		}
	}
	bindingFile(t, path, `{"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}`)
	if s, err := p.inspect(); err != nil || !s.Selected || s.Declared {
		t.Fatal(s, err)
	}
	for _, bad := range []string{"{", "null", "[]", `{"dependencies":null}`, `{"devDependencies":[]}`, strings.Repeat(" ", 1<<20) + "{}"} {
		bindingFile(t, path, bad)
		if _, err := p.inspect(); err == nil {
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
			if _, err := p.inspect(); err == nil || !strings.Contains(err.Error(), "链接") {
				t.Fatal(target, err)
			}
		}
	}
}

func TestDSHPluginBridge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX script")
	}
	root := pluginTestHome(t)
	c := clientHarness(t)
	w := c.window
	t.Setenv("TEST_EXPECT_HOME", root)
	t.Setenv("TEST_EXPECT_CWD", w.data)
	t.Setenv("NODE_OPTIONS", "--must-not-be-forwarded")
	t.Setenv("PATH", ".")
	cli := filepath.Join(t.TempDir(), "selected dsh")
	if err := os.WriteFile(cli, []byte(`#!/bin/sh
set -eu
[ "$PWD" -ef "$TEST_EXPECT_CWD" ] && [ "$DSH_HOME" = "$TEST_EXPECT_HOME" ] || exit 41
[ "$GIT_TERMINAL_PROMPT" = 0 ] && [ -z "${NODE_OPTIONS+x}" ] || exit 42
[ "$#" = 5 ] && [ "$1" = plugin ] && [ "$2" = --profile ] && [ "$5" = specrune-dsh-host ] || exit 43
case "$3" in
  unchanged) exit 0 ;;
  test-box) ;;
  *) echo "private log" >&2; exit 44 ;;
esac
dir="$DSH_HOME/profiles/test-box"
mkdir -p "$dir"
case "$4" in
  add) test ! -f "$dir/package.json" || exit 45
       printf '%s' '{"dependencies":{"specrune-dsh-host":"0.3.0"},"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}' > "$dir/package.json" ;;
  remove) printf '%s' '{}' > "$dir/package.json" ;;
  *) exit 46 ;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	if err := w.cx.Storage().SetItem(clientPathKey("dsh"), cli); err != nil {
		t.Fatal(err)
	}
	call := func(name, args string, choice int) (dshPluginStatus, error) {
		t.Helper()
		var status dshPluginStatus
		var failure error
		answered := false
		w.handle(web.Request{Cmd: name, Args: []byte(args)}, func(v any, err error) {
			status, _ = v.(dshPluginStatus)
			failure, answered = err, true
		})
		c.Settle()
		if choice >= 0 {
			alerts := c.Alerts()
			if !w.launching || len(alerts) == 0 || !strings.Contains(alerts[len(alerts)-1].Message, cli) {
				t.Fatal(alerts, failure)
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
	for _, args := range []string{`{"profile":"web"}`, `{"profile":"web","install":null}`, `{"profile":"desktop","install":true}`, `{"profile":"web","install":false,"path":"/other"}`} {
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
	for range 2 {
		added, err := call(apply, add, confirm)
		if err != nil || !added.Initialized || !added.Declared || !added.Selected {
			t.Fatal(added, err)
		}
		data, _ := json.Marshal(added)
		if !strings.Contains(string(data), `"profile":"test-box"`) || strings.Contains(string(data), `"root"`) {
			t.Fatalf("unexpected bridge shape: %s", data)
		}
	}
	if s, err := call(apply, `{"profile":"test-box","install":false}`, confirm); err != nil || s.Declared || s.Selected {
		t.Fatal(s, err)
	}
	if _, err := call(apply, `{"profile":"unchanged","install":true}`, confirm); err == nil || !strings.Contains(err.Error(), "清单") {
		t.Fatal("must verify manifest after a successful command", err)
	}
	if _, err := call(apply, `{"profile":"failed","install":true}`, confirm); err == nil || strings.Contains(err.Error(), "private log") {
		t.Fatal("unexpected package manager diagnostics", err)
	}
}
