//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"go.yaml.in/yaml/v3"
)

// Opt in with the same offline host kit and Desktop CLI as TestDSHPluginInstalledCLI.
// Test both sides of a partial uninstall: the dependencies can be gone while
// the original Cordis entries and both links still exist.
func TestDSHLegacyInstalledCLI(t *testing.T) {
	for _, c := range []struct {
		profile    string
		registered bool
	}{{"desktop", true}, {"desktop", false}, {"web", false}, {"tui", true}} {
		name := "unregistered"
		if c.registered {
			name = "registered"
		}
		t.Run(c.profile+"/"+name, func(t *testing.T) {
			cli := os.Getenv("WL_REAL_DSH_PLUGIN")
			if c.profile == "desktop" {
				cli = os.Getenv("WL_REAL_DESKTOP_DSH_PLUGIN")
			}
			if cli == "" {
				t.Skip("set the DSH CLI location to run the migration test")
			}
			p := testDSHLegacyProfile(t, false)
			if c.profile != p.Profile {
				other, err := newDSHProfile(p.root, c.profile, true)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(p.Directory, other.Directory); err != nil {
					t.Fatal(err)
				}
				p = other
			}
			p.Available = true
			ctx, install := dshTestInstaller(t, p.root, cli)
			install.source = "local"
			p = p.withClient(ctx, cli, install.workspace)
			patch, other := seedOldDSHForInstall(t, p, c.registered)
			file := filepath.Join(p.Directory, "package.json")
			source, err := os.ReadFile(patch)
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			before, err := p.inspect(install.data)
			if err != nil || !before.Legacy || before.Declared != c.registered || before.LegacyEntries != 5 || before.InstalledVersion != "0.9.4" || before.PanelVersion != "0.1.1" {
				t.Fatal("legacy inspection", before, err)
			}
			if _, err = p.apply(ctx, install); err == nil {
				t.Fatal("install bypassed the required confirmation")
			}
			expectDSHFile(t, patch, string(source))
			expectDSHFile(t, file, string(manifest))
			after, err := p.apply(ctx, dshPluginChange{data: install.data, legacyRevision: before.LegacyRevision})
			if err != nil || after.Legacy || after.Declared || after.Selected || after.PanelDeclared {
				t.Fatal("remove legacy", after, err)
			}
			expectDSHFile(t, patch, "- insert:\n"+zenEntry+modelEntry)
			for round := range 2 {
				active, err := p.apply(ctx, install)
				if err != nil || !active.Selected || active.PanelDeclared || !active.BridgeOnly || active.InstalledVersion != p.bundle.Version() || !p.linked("dsh-zen-remote", other) {
					t.Fatal("install", round, active, err)
				}
				checkLoadedDSHEntries(t, ctx, p, install, "zen-remote")
				remove := install
				remove.install, remove.prepare = false, nil
				if s, err := p.apply(ctx, remove); err != nil || s.Legacy || s.Declared || s.Selected || s.PanelDeclared || !p.linked("dsh-zen-remote", other) {
					t.Fatal("remove", round, s, err)
				}
				expectDSHFile(t, patch, "- insert:\n"+zenEntry+modelEntry)
				expectDSHFile(t, filepath.Join(p.root, "specrune", "state", "private"), "user data")
			}
		})
	}
}

const zenEntry = "    - id: zen-remote\n      name: dsh-zen-remote\n      config: {enabled: false}\n"
const modelEntry = "- id: llm-deepseek\n  config: {model: 'test-model'}\n"

func seedOldDSHForInstall(t *testing.T, p dshProfile, registered bool) (string, string) {
	t.Helper()
	// Third-party plugins may have entries in the very same insert and in
	// the same marker range, as well as dependencies in the same package.
	patch := filepath.Join(p.Directory, dshPatchName)
	source := strings.Replace(dshLegacyPatchFixture, "    - id: specrune-panel", zenEntry+"    - id: specrune-panel", 1)
	source = strings.Replace(source, dshManagedEnd, modelEntry+dshManagedEnd, 1)
	bindingFile(t, patch, source)
	other := t.TempDir()
	bindingFile(t, filepath.Join(other, "package.json"), `{"name":"dsh-zen-remote","version":"1.0.0"}`)
	deps := map[string]string{"dsh-zen-remote": "link:" + filepath.ToSlash(other)}
	if registered {
		deps[dshPlugin] = "link:../../specrune"
		deps[dshPanel] = "link:../../specrune/panel"
		writeDSHLegacyRecord(t, p)
	}
	manifest, err := json.Marshal(map[string]any{"private": true, "dependencies": deps, "dsh": map[string]any{"profile": map[string]any{"bundles": []string{}}}})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(p.Directory, "package.json")
	bindingFile(t, file, string(manifest))
	return patch, other
}

// Only Electron can dump the desktop runtime. Verify its actual selected
// bundle and the bridge patch. On web and TUI also inspect the effective
// Cordis rows, ignoring headings that mention a package name a second time.
func checkLoadedDSHEntries(t *testing.T, ctx context.Context, p dshProfile, install dshPluginChange, preserved ...string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.Directory, "package.json"))
	var pkg struct {
		DSH struct{ Profile struct{ Bundles []string } }
	}
	if err != nil || json.Unmarshal(raw, &pkg) != nil {
		t.Fatal("invalid profile after install", err)
	}
	bundles := 0
	for _, b := range pkg.DSH.Profile.Bundles {
		if b == dshPlugin {
			bundles++
		}
	}
	if bundles != 1 || !p.linked(dshPlugin, p.bundle.Path(install.data)) {
		t.Fatal("expected a single bundled host")
	}
	patch, err := os.ReadFile(filepath.Join(p.bundle.Path(install.data), dshPatchName))
	if err != nil || !bridgePatch(patch, p.bundle) {
		t.Fatal("selected package does not contain four expected registrations", err)
	}
	if p.Desktop {
		return
	}
	cmd, err := runner.ClientCommand(ctx, install.program, "--profile", p.Profile, "--dump-config")
	if err != nil {
		t.Fatal(err)
	}
	cmd.Dir = install.data
	runner.PrepareCommand(cmd)
	dump, err := cmd.Output()
	if err != nil {
		t.Fatal("DSH could not read the result", err)
	}
	var rows []yaml.Node
	if err := yaml.Unmarshal(dump, &rows); err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	var active []dshRegistration
	for i := range rows {
		entry := &rows[i]
		id, name := dshPatchField(entry, "id").Value, dshPatchField(entry, "name").Value
		tool := dshPatchField(dshPatchField(entry, "config"), "toolName").Value
		if strings.HasPrefix(id, "specrune") || name == dshPlugin || name == dshPanel || strings.HasPrefix(tool, "specrune_") {
			var row dshRegistration
			if err := entry.Decode(&row); err != nil {
				t.Fatal(err)
			}
			active = append(active, row)
		}
		count[id]++
	}
	if !hasDSHBridge(active, "specrune", p.bundle) {
		t.Fatalf("invalid effective registrations for %s (%d rows)", p.bundle.Version(), len(active))
	}
	for _, id := range preserved {
		if count[id] != 1 {
			t.Errorf("expected one %s in effective configuration, got %d", id, count[id])
		}
	}
}
