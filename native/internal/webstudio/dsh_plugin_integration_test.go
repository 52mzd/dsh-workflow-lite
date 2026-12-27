//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
)

// Opt in with the absolute DSH CLI and the panel directory that contains
// hostkit/. Only the application may download when explicitly testing online.
func TestDSHPluginInstalledCLI(t *testing.T) {
	for _, c := range []struct{ profile, variable string }{
		{"web", "WL_REAL_DSH_PLUGIN"},
		{"existing", "WL_REAL_DSH_PLUGIN"},
		{"desktop", "WL_REAL_DESKTOP_DSH_PLUGIN"},
	} {
		t.Run(c.profile, func(t *testing.T) {
			testDSHInstallation(t, c.profile, os.Getenv(c.variable))
		})
	}
}

func dshTestInstaller(t *testing.T, home, cli string) (context.Context, dshPluginChange) {
	t.Helper()
	resources := os.Getenv("WL_DSH_PLUGIN_PANEL")
	if cli == "" || resources == "" {
		t.Skip("set WL_REAL_DSH_PLUGIN or WL_REAL_DESKTOP_DSH_PLUGIN and WL_DSH_PLUGIN_PANEL to test a disposable DSH profile")
	}
	node, err := exec.LookPath("node")
	if err != nil || !filepath.IsAbs(cli) || !filepath.IsAbs(resources) {
		t.Fatal("expected absolute CLI and panel locations and an available Node runtime", err)
	}
	source := os.Getenv("WL_DSH_PLUGIN_SOURCE")
	if source == "" {
		source = "local"
	}
	t.Setenv("DSH_HOME", home)
	t.Setenv("DSH_AGENTS_HOME", filepath.Join(home, "agents"))
	t.Setenv("npm_config_registry", "http://127.0.0.1:1")
	t.Setenv("PNPM_CONFIG_REGISTRY", "http://127.0.0.1:1")
	data := filepath.Join(t.TempDir(), "临时 安装")
	svc := panel.New(node, filepath.Join(resources, "host.mjs"), data)
	t.Cleanup(func() { svc.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 130*time.Second)
	t.Cleanup(cancel)
	return ctx, dshPluginChange{program: cli, data: data, install: true, source: source, prepare: svc.DSHPlugin, manager: svc.DSHManager}
}

func testDSHInstallation(t *testing.T, profile, cli string) {
	root := pluginTestHome(t)
	ctx, change := dshTestInstaller(t, root, cli)
	p, err := newDSHProfile(root, profile, true)
	if err != nil {
		t.Fatal(err)
	}
	p = p.withClient(ctx, cli, change.workspace)
	if profile != "web" {
		testExistingDSHProfile(t, ctx, p, change)
		if !p.Desktop {
			testMissingDSHCache(t, ctx, change, root)
		}
		return
	}
	if s, err := p.apply(ctx, change); err != nil || !s.Declared || !s.Selected || s.PanelDeclared || !s.BridgeOnly ||
		s.InstalledVersion != p.bundle.Version() || s.PanelVersion != "" || !strings.Contains(s.Output, "退出码 0") {
		t.Fatal(s, err)
	}
	checkLoadedDSHEntries(t, ctx, p, change)
	// pnpm must leave the versioned package intact for the next invocation.
	if _, err := change.prepare(ctx, "local", p.bundle); err != nil {
		t.Fatal(err)
	}
	remove := change
	remove.install, remove.prepare = false, nil
	if s, err := p.apply(ctx, remove); err != nil || s.Declared || s.Selected || s.PanelDeclared {
		t.Fatal(s, err)
	}
	// Reuse the same profile after removal. A successful pnpm exit alone
	// does not guarantee that the links from the last install were removed.
	change.source = "local"
	if s, err := p.apply(ctx, change); err != nil || !s.Selected || s.PanelDeclared || !s.BridgeOnly {
		t.Fatal("reinstall", s, err)
	}
	if s, err := p.apply(ctx, remove); err != nil || s.Declared || s.PanelDeclared {
		t.Fatal("remove after reinstall", s, err)
	}
}

// Exercise the official CLI with a pre-existing third-party dependency, a
// removal outside the app, then a fresh inspection, reinstall and removal.
func testExistingDSHProfile(t *testing.T, ctx context.Context, p dshProfile, change dshPluginChange) {
	other := t.TempDir()
	const name = "third-party-test"
	bindingFile(t, filepath.Join(other, "package.json"), `{"name":"third-party-test","version":"1.0.0"}`)
	file := filepath.Join(p.Directory, "package.json")
	spec := "link:" + filepath.ToSlash(other)
	manifest, err := json.Marshal(map[string]any{
		"private": true, "dependencies": map[string]string{name: spec},
		"dsh":      map[string]any{"profile": map[string]any{"bundles": []string{}}},
		"preserve": "user setting",
	})
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, file, string(manifest))
	checkOther := func() {
		t.Helper()
		var pkg struct {
			Dependencies map[string]string
			Preserve     string
		}
		raw, err := os.ReadFile(file)
		if err != nil || json.Unmarshal(raw, &pkg) != nil || pkg.Preserve != "user setting" ||
			pkg.Dependencies[name] != spec || !p.linked(name, other) {
			t.Fatal("third-party dependency or user setting changed", err)
		}
	}
	for round := range 2 {
		s, err := p.apply(ctx, change)
		if err != nil || !s.Selected || s.PanelDeclared || !s.BridgeOnly || s.InstalledVersion != p.bundle.Version() || s.PanelVersion != "" {
			t.Fatal("install", round, s, err)
		}
		checkOther()
		remove := change
		remove.install, remove.prepare = false, nil
		if round == 0 {
			// An independent removal does not run Workflow Lite's link cleanup.
			s.Output = ""
			if _, _, err := remove.run(ctx, s, change.data); err != nil {
				t.Fatal("manual removal", err)
			}
			if runtime.GOOS != "windows" {
				// Also exercise versions of pnpm that leave one or both links.
				host := p.bundle.Path(change.data)
				for name, target := range map[string]string{dshPlugin: host} {
					if err := os.Symlink(target, filepath.Join(p.Directory, "node_modules", name)); err != nil && !os.IsExist(err) {
						t.Fatal(err)
					}
				}
			}
		} else if _, err := p.apply(ctx, remove); err != nil {
			t.Fatal("app removal", err)
		}
		fresh, err := p.inspect(change.data)
		if err != nil || fresh.Declared || fresh.Selected || fresh.PanelDeclared || fresh.InstalledVersion != "" || fresh.PanelVersion != "" {
			t.Fatal("after removal", fresh, err)
		}
		checkOther()
		change.source = "local"
	}
}

func testMissingDSHCache(t *testing.T, ctx context.Context, change dshPluginChange, root string) {
	p, err := newDSHProfile(root, "uncached", true)
	if err != nil {
		t.Fatal(err)
	}
	p = p.withClient(ctx, change.program, change.workspace)
	const original = `{"private":true,"dependencies":{"uncached-private-package":"1.0.0"}}`
	file := filepath.Join(p.Directory, "package.json")
	bindingFile(t, file, original)
	change.source = "local"
	_, err = p.apply(ctx, change)
	if err == nil || !strings.Contains(err.Error(), "离线缓存") || strings.Contains(err.Error(), "uncached-private-package") {
		t.Fatal("failed to diagnose an uncached dependency privately", err)
	}
	if raw, err := os.ReadFile(file); err != nil || string(raw) != original {
		t.Fatal("existing dependencies changed on failure", err)
	}
}

// A system-wide plugin can shadow even a correctly linked local host.
// Run only with an explicitly chosen conflicting installation.
func TestDSHShadowedPluginCLI(t *testing.T) {
	root := pluginTestHome(t)
	cli := os.Getenv("WL_CONFLICT_DSH_PLUGIN")
	if cli == "" {
		t.Skip("set WL_CONFLICT_DSH_PLUGIN for a DSH launcher with a conflicting plugin")
	}
	ctx, change := dshTestInstaller(t, root, cli)
	change.source = "local"
	p, _ := newDSHProfile(root, "web", true)
	p = p.withClient(ctx, cli, change.workspace)
	if _, err := p.apply(ctx, change); err == nil || !strings.Contains(err.Error(), "全局同名插件") {
		t.Fatal("did not detect conflicting global plugin", err)
	}
	if _, err := os.Stat(p.Directory); !os.IsNotExist(err) {
		t.Fatal("created a profile under a conflicting runtime")
	}
}

func TestDSHIndependentPanelCLI(t *testing.T) {
	root := pluginTestHome(t)
	cli := os.Getenv("WL_REAL_DSH_PLUGIN")
	ctx, change := dshTestInstaller(t, root, cli)
	change.source = "local"
	p, _ := newDSHProfile(root, "web", true)
	p = p.withClient(ctx, cli, change.workspace)
	panel := t.TempDir()
	spec := "link:" + filepath.ToSlash(panel)
	const independent = `{"name":"specrune-panel","version":"1.2.3"}`
	bindingFile(t, filepath.Join(panel, "package.json"), independent)
	file := filepath.Join(p.Directory, "package.json")
	raw, _ := json.Marshal(map[string]any{"private": true, "dependencies": map[string]string{dshPanel: spec}})
	bindingFile(t, file, string(raw))
	for _, install := range []bool{true, false, true, false} {
		change.install = install
		status, err := p.apply(ctx, change)
		if err != nil || status.Declared != install || status.Selected != install || !status.PanelDeclared || status.PairedPanel || status.panelSpec != spec || !p.linked(dshPanel, panel) {
			t.Fatal("independent panel changed", status, err)
		}
		if install {
			checkLoadedDSHEntries(t, ctx, p, change)
		}
		expectDSHFile(t, filepath.Join(panel, "package.json"), independent)
	}
}
