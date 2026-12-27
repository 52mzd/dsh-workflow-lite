//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

func previousDSHPackage() map[string]string {
	return map[string]string{
		"package.json":         `{"name":"specrune-dsh-host","version":"0.18.0","main":"plugin.js","dsh":{"bundle":{"patch":"./cordis.patch.yml"}}}`,
		"panel/package.json":   `{"name":"specrune-panel","version":"0.2.0"}`,
		"plugin.js":            "export function apply() {}",
		"bin/specrune-dsh.mjs": "export {}",
		dshPatchName:           strings.TrimPrefix(dshLegacyPatchFixture, dshManagedStart+"\n"),
	}
}

func seedPreviousDSH(t *testing.T, p dshProfile, data, variant string) string {
	t.Helper()
	host := hostkit.PreviousDSHPath(data)
	for name, content := range previousDSHPackage() {
		bindingFile(t, filepath.Join(host, name), content)
	}
	state, _ := json.Marshal(map[string]string{"cliPath": hostkit.CLIPath(data)})
	bindingFile(t, filepath.Join(host, "specrune-install.json"), string(state))
	modules := filepath.Join(p.Directory, "node_modules")
	if err := os.MkdirAll(filepath.Join(modules, ".bin"), 0700); err != nil {
		t.Fatal(err)
	}
	panel := filepath.Join(host, "panel")
	if variant == "independent" {
		panel = t.TempDir()
		bindingFile(t, filepath.Join(panel, "package.json"), `{"name":"specrune-panel","version":"2.0.0"}`)
	}
	testDSHLegacyLink(t, host, filepath.Join(modules, dshPlugin))
	testDSHLegacyLink(t, panel, filepath.Join(modules, dshPanel))
	testDSHLegacyLink(t, filepath.Join("..", dshPlugin, "bin", "specrune-dsh.mjs"), filepath.Join(modules, ".bin", dshLauncher))
	relative, err := filepath.Rel(p.Directory, panel)
	if err != nil {
		t.Fatal(err)
	}
	deps := map[string]string{"zen-remote": "1.0.0"}
	var bundles []string
	if variant != "orphan" {
		deps[dshPlugin] = "link:" + filepath.ToSlash(host)
		deps[dshPanel] = "link:" + filepath.ToSlash(relative)
		bundles = []string{dshPlugin}
	}
	raw, _ := json.Marshal(map[string]any{"dependencies": deps, "dsh": map[string]any{"profile": map[string]any{"bundles": bundles}}})
	bindingFile(t, filepath.Join(p.Directory, "package.json"), string(raw))
	bindingFile(t, filepath.Join(p.root, "profiles", "untouched", "package.json"), string(raw))
	bindingFile(t, filepath.Join(p.Directory, dshPatchName), legacyDSHUser)
	return string(raw)
}

func TestDSHPreviousBundleMigration(t *testing.T) {
	for _, variant := range []string{"registered", "orphan", "independent", "relinked", "tampered", "unknown-entry"} {
		t.Run(variant, func(t *testing.T) {
			p, _ := newDSHProfile(pluginTestHome(t), "web", true)
			data := t.TempDir()
			host := hostkit.PreviousDSHPath(data)
			raw := seedPreviousDSH(t, p, data, variant)
			file := filepath.Join(p.Directory, "package.json")
			modules := filepath.Join(p.Directory, "node_modules")
			launcher := filepath.Join(modules, ".bin", dshLauncher)
			before, err := p.inspect(data)
			if err != nil || !before.LegacyHostLink || !before.Legacy || !before.LegacyLauncherLink || before.LegacyPanelLink != (variant != "independent") || before.LegacyBundle != (variant != "orphan") ||
				before.LegacyPanelRegistration != (variant != "independent" && variant != "orphan") {
				t.Fatal(before, err)
			}
			if _, err := p.apply(t.Context(), dshPluginChange{data: data, install: true}); err == nil {
				t.Fatal("implicit migration")
			}
			expectDSHFile(t, file, raw)
			switch variant {
			case "relinked":
				if err := os.Remove(launcher); err != nil {
					t.Fatal(err)
				}
				bindingFile(t, launcher, "other command")
			case "tampered":
				bindingFile(t, filepath.Join(host, dshPatchName), "- insert: []\n")
			case "unknown-entry":
				bindingFile(t, filepath.Join(host, "package.json"), strings.Replace(previousDSHPackage()["package.json"], "plugin.js", "other.js", 1))
			}
			after, err := p.apply(t.Context(), dshPluginChange{data: data, legacyRevision: before.LegacyRevision})
			if variant == "relinked" || variant == "tampered" || variant == "unknown-entry" {
				if err == nil || !p.linked(dshPlugin, host) || !p.linked(dshPanel, filepath.Join(host, "panel")) {
					t.Fatal("removed changed installation", after, err)
				}
				expectDSHFile(t, file, raw)
				if variant == "relinked" {
					expectDSHFile(t, launcher, "other command")
				}
				return
			}
			if err != nil || after.Legacy || after.Selected || after.Declared || after.PanelDeclared != (variant == "independent") || after.ManagementError != "" {
				t.Fatal(after, err)
			}
			if _, err := os.Lstat(launcher); !os.IsNotExist(err) {
				t.Fatal("retired command still present", err)
			}
			if variant == "independent" && (after.PanelVersion != "2.0.0" || after.panelSpec != before.panelSpec) {
				t.Fatal("independent panel changed")
			}
			if _, err := p.apply(t.Context(), dshPluginChange{data: data, legacyRevision: before.LegacyRevision}); !errors.Is(err, errDSHLegacyChanged) {
				t.Fatal("stale confirmation", err)
			}
			expectDSHFile(t, filepath.Join(p.root, "profiles", "untouched", "package.json"), raw)
			expectDSHFile(t, filepath.Join(p.Directory, dshPatchName), legacyDSHUser)
			expectDSHFile(t, filepath.Join(host, "panel", "package.json"), previousDSHPackage()["panel/package.json"])
			remaining, err := os.ReadFile(file)
			if err != nil || !strings.Contains(string(remaining), `"zen-remote":"1.0.0"`) {
				t.Fatal("lost another plugin", err)
			}
		})
	}
}

func TestDSHRegisteredMachineBundle(t *testing.T) {
	p := testDSHLegacyProfile(t, true)
	host := filepath.Join(p.root, "specrune")
	files := previousDSHPackage()
	files["package.json"] = strings.Replace(files["package.json"], `"main"`, `"private":true,"main"`, 1)
	for name, content := range files {
		bindingFile(t, filepath.Join(host, name), content)
	}
	writeDSHRecord(t, p, "0.18.0", files)
	bindingFile(t, filepath.Join(p.Directory, dshPatchName), legacyDSHUser)
	s, err := p.inspect("")
	if err != nil || !s.Legacy || !s.LegacyBundle || !s.LegacyPanelRegistration || !s.LegacyHostRegistration {
		t.Fatal(s, err)
	}
	after, err := p.apply(t.Context(), dshPluginChange{legacyRevision: s.LegacyRevision})
	if err != nil || after.Legacy || after.Declared || after.Selected || after.PanelDeclared {
		t.Fatal(after, err)
	}
	expectDSHFile(t, filepath.Join(p.Directory, "package.json"), legacyDSHClean)
	expectDSHFile(t, filepath.Join(p.Directory, "node_modules", ".bin", dshLauncher), "custom command")
}

func TestDSHBridgePreviewConflicts(t *testing.T) {
	p, _ := newDSHProfile(pluginTestHome(t), "web", true)
	data := t.TempDir()
	file := filepath.Join(p.Directory, "package.json")
	bindingFile(t, file, `{"dependencies":{}}`)
	empty, err := p.inspect(data)
	if err != nil {
		t.Fatal(err)
	}
	change := dshPluginChange{data: data, install: true, version: hostkit.CompatBridge.Version(), revision: empty.Revision}
	if _, err := p.apply(t.Context(), change); !errors.Is(err, errDSHLegacyChanged) {
		t.Fatal("different version after confirmation", err)
	}
	host := seedDSHBridge(t, data)
	spec, _ := json.Marshal("link:" + filepath.ToSlash(host))
	declared := `{"dependencies":{"specrune-dsh-host":` + string(spec) + `},"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}`
	bindingFile(t, file, declared)
	link := filepath.Join(p.Directory, "node_modules", dshPlugin)
	if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
		t.Fatal(err)
	}
	testDSHLegacyLink(t, host, link)
	installed, err := p.inspect(data)
	if err != nil || !installed.BridgeOnly || installed.Revision == empty.Revision {
		t.Fatal("bad bridge status", installed, err)
	}
	remove := dshPluginChange{data: data, revision: installed.Revision}
	bindingFile(t, filepath.Join(host, "plugin.js"), "// another install")
	if _, err := p.apply(t.Context(), remove); !errors.Is(err, errDSHLegacyChanged) {
		t.Fatal("removed changed package", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	bindingFile(t, filepath.Join(other, "package.json"), `{"name":"specrune-dsh-host","version":"0.18.0"}`)
	testDSHLegacyLink(t, other, link)
	if _, err := p.apply(t.Context(), remove); !errors.Is(err, errDSHLegacyChanged) {
		t.Fatal("removed replaced host", err)
	}
	if _, err := empty.recoverDSHInstall(data, errors.New("interrupted")); err == nil || !strings.Contains(err.Error(), "保留现场") {
		t.Fatal("recovered a foreign link", err)
	}
	expectDSHFile(t, file, declared)
	if !p.linked(dshPlugin, other) {
		t.Fatal("lost foreign link")
	}
}
