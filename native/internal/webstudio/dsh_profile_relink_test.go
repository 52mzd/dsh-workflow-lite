//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func setDSHDependencies(t *testing.T, p dshProfile, deps map[string]string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"private": true, "dependencies": deps})
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(p.Directory, "package.json"), string(raw))
}

const dshIndependentPanelJSON = `{"name":"specrune-panel","version":"1.2.3"}`

// All changes are attempted against a fresh preview, including when a
// previously consistent link was changed by another application.
func TestDSHProfileRelinkCLI(t *testing.T) {
	for _, variant := range []string{"command", "panel-link", "panel-directory"} {
		for _, action := range []string{"install", "remove"} {
			t.Run(variant+"/"+action, func(t *testing.T) {
				root, cli := pluginTestHome(t), os.Getenv("WL_REAL_DSH_PLUGIN")
				ctx, change := dshTestInstaller(t, root, cli)
				p, err := newDSHProfile(root, "web", true)
				if err != nil {
					t.Fatal(err)
				}
				p = p.withClient(ctx, cli, "")
				declared, other := t.TempDir(), t.TempDir()
				dep, manifest := dshPanel, dshIndependentPanelJSON
				modules := filepath.Join(p.Directory, "node_modules")
				path := filepath.Join(modules, dep)
				if variant == "command" {
					dep = "some-pkg"
					manifest = `{"name":"some-pkg","version":"1.2.3","bin":{"specrune-dsh":"run.js"}}`
					bindingFile(t, filepath.Join(declared, "run.js"), "#!/usr/bin/env node\n")
					path = filepath.Join(modules, ".bin", dshLauncher)
				}
				bindingFile(t, filepath.Join(declared, "package.json"), manifest)
				setDSHDependencies(t, p, map[string]string{dep: "link:" + filepath.ToSlash(declared)})
				if action == "remove" {
					if s, err := p.apply(ctx, change); err != nil || !s.Declared {
						t.Fatal("initial installation", err)
					}
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					change.install = false
				}
				switch variant {
				case "command":
					bindingFile(t, path, "user command")
				case "panel-link":
					bindingFile(t, filepath.Join(other, "package.json"), dshIndependentPanelJSON)
					if err := os.MkdirAll(modules, 0700); err != nil {
						t.Fatal(err)
					}
					testDSHLegacyLink(t, other, path)
				case "panel-directory":
					bindingFile(t, filepath.Join(path, "package.json"), dshIndependentPanelJSON)
					bindingFile(t, filepath.Join(path, "custom.txt"), "original")
				}
				before, err := p.inspect(change.data)
				if err != nil {
					t.Fatal(err)
				}
				change.revision = before.Revision
				after, err := p.apply(ctx, change)
				if err == nil || before.ManagementError == "" || after.Declared != before.Declared {
					t.Error("unsafe change allowed", err)
				}
				switch variant {
				case "command":
					expectDSHFile(t, path, "user command")
					if !change.install {
						testDSHPrunedCommand(t, p, change, dep, path)
					}
				case "panel-link":
					if !p.linked(dshPanel, other) {
						t.Fatal("independent panel relinked")
					}
				case "panel-directory":
					expectDSHFile(t, filepath.Join(path, "custom.txt"), "original")
				}
				expectDSHFile(t, filepath.Join(declared, "package.json"), manifest)
			})
		}
	}
}

func TestDSHIndependentPanelSources(t *testing.T) {
	for _, tc := range []struct {
		name string
		safe bool
	}{{"direct", true}, {"virtual-store", true}, {"indirect", false}, {"external", false}, {"directory", false}, {"redirect", false}} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newDSHProfile(pluginTestHome(t), "web", true)
			modules := filepath.Join(p.Directory, "node_modules")
			if err := os.MkdirAll(modules, 0700); err != nil {
				t.Fatal(err)
			}
			entry := filepath.Join(modules, dshPanel)
			panel := t.TempDir()
			spec := "link:" + filepath.ToSlash(panel)
			if tc.name == "virtual-store" {
				panel = filepath.Join(modules, ".pnpm", dshPanel+"@1.2.3", "node_modules", dshPanel)
			}
			if tc.name == "directory" {
				panel = entry
			}
			bindingFile(t, filepath.Join(panel, "package.json"), dshIndependentPanelJSON)
			target := panel
			switch tc.name {
			case "external", "virtual-store", "directory":
				spec = "1.2.3"
			case "indirect", "redirect":
				target = filepath.Join(p.root, "alias")
				testDSHLegacyLink(t, panel, target)
				if tc.name == "redirect" {
					spec = "link:" + filepath.ToSlash(target)
				}
			}
			if tc.name != "directory" {
				testDSHLegacyLink(t, target, entry)
			}
			setDSHDependencies(t, p, map[string]string{dshPanel: spec})
			s, err := p.inspect(t.TempDir())
			if err != nil || (s.ManagementError == "") != tc.safe {
				t.Fatal("wrong panel ownership", s.ManagementError, err)
			}
			expectDSHFile(t, filepath.Join(panel, "package.json"), dshIndependentPanelJSON)
		})
	}
}

// A manual manifest edit can leave the package link (and pnpm lock data)
// behind. On the next remove pnpm would delete its same-named bin first.
func testDSHPrunedCommand(t *testing.T, p dshProfile, change dshPluginChange, dep, path string) {
	file := filepath.Join(p.Directory, "package.json")
	raw, err := os.ReadFile(file)
	var profile map[string]any
	if err != nil || json.Unmarshal(raw, &profile) != nil {
		t.Fatal("read existing dependencies", err)
	}
	delete(profile["dependencies"].(map[string]any), dep)
	raw, _ = json.Marshal(profile)
	bindingFile(t, file, string(raw))
	before, err := p.inspect(change.data)
	if err != nil {
		t.Fatal(err)
	}
	change.revision = before.Revision
	if _, err := p.apply(t.Context(), change); err == nil || before.ManagementError == "" {
		t.Fatal("allowed pruning an undeclared package's command")
	}
	expectDSHFile(t, path, "user command")
}
