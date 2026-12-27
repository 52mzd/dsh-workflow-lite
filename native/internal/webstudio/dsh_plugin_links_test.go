//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

func TestDSHPluginUndeclaredLinks(t *testing.T) {
	p, err := newDSHProfile(pluginTestHome(t), "desktop", true)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	host := seedDSHBridge(t, data)
	manifest := filepath.Join(host, "package.json")
	state := filepath.Join(host, "specrune-install.json")
	identity, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"dependencies":{"another-plugin":"^1.0.0"}}`)
	modules := filepath.Join(p.Directory, "node_modules")
	if err := os.MkdirAll(modules, 0700); err != nil {
		t.Fatal(err)
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(modules, name)); err != nil {
			if runtime.GOOS == "windows" {
				t.Skip("creating symlinks requires Windows developer mode")
			}
			t.Fatal(err)
		}
	}
	empty, err := p.inspect(data)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := json.Marshal(empty); err != nil || strings.Contains(string(raw), `"residual"`) {
		t.Fatal("empty profile reported residual links", err)
	}
	link(host, dshPlugin)
	expectConflict := func(name string) {
		t.Helper()
		if _, err := p.inspect(data); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatal("accepted a foreign, damaged or changed link", name, err)
		}
	}
	expectConflict(dshPlugin) // missing install marker
	marker := func(path string) {
		t.Helper()
		raw, err := json.Marshal(map[string]string{"cliPath": path})
		if err != nil {
			t.Fatal(err)
		}
		bindingFile(t, state, string(raw))
	}
	marker(filepath.Join(t.TempDir(), "foreign"))
	expectConflict(dshPlugin)
	marker(hostkit.CLIPath(data))
	bindingFile(t, manifest, `{"name":"specrune-dsh-host","version":"0.0.1"}`)
	expectConflict(dshPlugin)
	bindingFile(t, manifest, string(identity))
	fresh, err := p.inspect(data)
	if err != nil || fresh.Legacy || fresh.Declared || fresh.PanelDeclared || fresh.InstalledVersion != "" {
		t.Fatal(fresh, err)
	}
	if raw, err := json.Marshal(fresh); err != nil || !strings.Contains(string(raw), `"residual":true`) {
		t.Fatal("status omitted verified app links", err)
	}
	if !p.linked(dshPlugin, host) {
		t.Fatal("reading status removed unregistered links")
	}
	other := t.TempDir()
	change := dshPluginChange{data: data, install: true, prepare: func(context.Context, string, hostkit.DSHBundle) (string, error) { return other, nil }}
	if _, err := p.apply(t.Context(), change); err == nil || !strings.Contains(err.Error(), "校验") {
		t.Fatal("mismatched installation target accepted", err)
	}
	link(other, dshPanel)
	expectConflict(dshPanel)
	if _, err := p.apply(t.Context(), change); err == nil || !strings.Contains(err.Error(), dshPanel) {
		t.Fatal("accepted a foreign panel next to a verified host link", err)
	}
	if !p.linked(dshPanel, other) {
		t.Fatal("removed a user's panel")
	}
}

func TestDSHEraseOnlyUnchangedOwnedLinks(t *testing.T) {
	p, err := newDSHProfile(pluginTestHome(t), "web", true)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	host := hostkit.PreviousDSHPath(data)
	panel := filepath.Join(host, "panel")
	bindingFile(t, filepath.Join(host, "bin", "specrune-dsh.mjs"), "script")
	bindingFile(t, filepath.Join(panel, "package.json"), "{}")
	modules := filepath.Join(p.Directory, "node_modules")
	if err := os.MkdirAll(filepath.Join(modules, ".bin"), 0700); err != nil {
		t.Fatal(err)
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(modules, name)); err != nil {
			if runtime.GOOS == "windows" {
				t.Skip("creating symlinks requires Windows developer mode")
			}
			t.Fatal(err)
		}
	}
	bin := filepath.Join(".bin", "specrune-dsh")
	link(host, dshPlugin)
	link(panel, dshPanel)
	link(filepath.Join("..", dshPlugin, "bin", "specrune-dsh.mjs"), bin)
	status := dshPluginStatus{dshProfile: p, Declared: true, hostLink: host}
	if got := status.managedLinks(t.TempDir()); len(got) != 0 {
		t.Fatal("claimed another installation")
	}
	if got := status.managedLinks(data); len(got) != 2 {
		t.Fatalf("a separate panel should not be selected: %v", got)
	}
	status.PairedPanel = true
	links := status.managedLinks(data)
	if len(links) != 3 {
		t.Fatal(links)
	}
	// Another window relinked the panel and wrote a custom binary shim while
	// pnpm was running. Preserve both and never recurse into the host itself.
	other := t.TempDir()
	for _, name := range []string{bin, dshPanel} {
		if err := os.Remove(filepath.Join(modules, name)); err != nil {
			t.Fatal(err)
		}
	}
	link(other, dshPanel)
	bindingFile(t, filepath.Join(modules, bin), "mine")
	for range 2 {
		if err := p.unlinkLeftovers(links); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(filepath.Join(modules, dshPlugin)); !os.IsNotExist(err) {
		t.Fatal("host link survived")
	}
	if !p.linked(dshPanel, other) {
		t.Fatal("changed panel removed")
	}
	for name, want := range map[string]string{filepath.Join(modules, bin): "mine", filepath.Join(panel, "package.json"): "{}"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Fatal(name, err)
		}
	}
}
