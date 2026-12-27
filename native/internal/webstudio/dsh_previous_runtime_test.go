//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

// Let DSH and pnpm create the real previous links and command wrappers.
// A hand-made symlink alone misses the script produced by Desktop.
func TestDSHPreviousPackageCLI(t *testing.T) {
	for _, tc := range []struct{ profile, key string }{
		{"web", "WL_REAL_DSH_PLUGIN"}, {"desktop", "WL_REAL_DESKTOP_DSH_PLUGIN"},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			root := pluginTestHome(t)
			ctx, change := dshTestInstaller(t, root, os.Getenv(tc.key))
			change.source = "local"
			p, _ := newDSHProfile(root, tc.profile, true)
			p = p.withClient(ctx, change.program, change.workspace)
			if p.Desktop {
				bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"private":true,"dependencies":{},"dsh":{"profile":{"bundles":[]}}}`)
			}
			if _, err := change.prepare(ctx, change.source, p.bundle); err != nil {
				t.Fatal(err)
			}
			previous := hostkit.PreviousDSHPath(change.data)
			writePreviousDSH(t, previous, hostkit.CLIPath(change.data))
			bin, env, err := change.manager(ctx)
			if err != nil {
				t.Fatal(err)
			}
			cmd, err := runner.ClientCommand(ctx, change.program, "plugin", "--profile", p.Profile, "add", "--offline", "--ignore-scripts", "link:.", "link:./panel")
			if err != nil {
				t.Fatal(err)
			}
			cmd.Dir = previous
			cmd.Env = dshPluginEnvironment(cmd.Environ(), env, bin+string(os.PathListSeparator)+runner.ClientSearchPath(change.program, ""), root)
			runner.PrepareCommand(cmd)
			if err := cmd.Run(); err != nil {
				t.Fatal("previous install", err)
			}

			legacy, err := p.inspect(change.data)
			if err != nil || !legacy.Legacy || !legacy.LegacyHostRegistration || !legacy.LegacyPanelRegistration ||
				legacy.InstalledVersion != "0.18.0" || legacy.PanelVersion != "0.2.0" {
				t.Fatal("old bundle not recognized", legacy, err)
			}
			command := filepath.Join(p.Directory, "node_modules", ".bin", dshLauncher)
			var shim []byte
			if info, err := os.Lstat(command); err == nil && info.Mode().IsRegular() {
				shim, err = os.ReadFile(command)
				if err != nil || len(shim) == 0 || !legacy.LegacyLauncherLink {
					t.Fatal("missing old command in preview", err)
				}
				// Keep both the original header and target. A change inside
				// the script must still invalidate its previous confirmation.
				edited := strings.Replace(string(shim), "\n# cmd-shim-target=", "\n# user edit\n# cmd-shim-target=", 1)
				if edited == string(shim) {
					t.Fatal("missing expected pnpm marker")
				}
				if err := os.WriteFile(command, []byte(edited), 0700); err != nil {
					t.Fatal(err)
				}
				if now, err := p.inspect(change.data); err == nil && now.LegacyLauncherLink {
					t.Fatal("claimed custom command")
				}
				if _, err := p.apply(ctx, dshPluginChange{data: change.data, legacyRevision: legacy.LegacyRevision}); err == nil {
					t.Fatal("applied stale preview to custom command")
				}
				expectDSHFile(t, command, edited)
				if !p.linked(dshPlugin, previous) || !p.linked(dshPanel, filepath.Join(previous, "panel")) {
					t.Fatal("links lost after stale preview")
				}
				if err := os.WriteFile(command, shim, 0700); err != nil {
					t.Fatal(err)
				}
				legacy, err = p.inspect(change.data)
				if err != nil || !legacy.LegacyLauncherLink {
					t.Fatal("could not refresh previous preview", err)
				}
			}
			removed, err := p.apply(ctx, dshPluginChange{data: change.data, legacyRevision: legacy.LegacyRevision})
			if err != nil || removed.Legacy || removed.Selected || removed.Declared || removed.PanelDeclared || removed.ManagementError != "" {
				t.Fatal("previous uninstall", removed.ManagementError, err)
			}
			if _, err := os.Lstat(command); !os.IsNotExist(err) {
				t.Fatal("old launcher remains", err)
			}
			if shim != nil {
				backups, err := filepath.Glob(filepath.Join(p.Directory, ".specrune-backup-*", dshLauncher))
				if err != nil || len(backups) != 1 {
					t.Fatal("old command backup", err, len(backups))
				}
				expectDSHFile(t, backups[0], string(shim))
			}
			for range 2 {
				active, err := p.apply(ctx, change)
				if err != nil || !active.BridgeOnly || !active.Selected || active.PanelDeclared {
					t.Fatal("bridge", active.ManagementError, err)
				}
				checkLoadedDSHEntries(t, ctx, p, change)
				remove := change
				remove.install, remove.prepare = false, nil
				if s, err := p.apply(ctx, remove); err != nil || s.Declared || s.Selected || s.PanelDeclared {
					t.Fatal("remove", s.ManagementError, err)
				}
			}
		})
	}
}

func writePreviousDSH(t *testing.T, dir, cli string) {
	t.Helper()
	if source := os.Getenv("WL_ORIG_DSH_NPM"); source != "" {
		if !filepath.IsAbs(source) || dshPackageVersion(source, dshPlugin) != "0.18.0" || dshPackageVersion(filepath.Join(source, "panel"), dshPanel) != "0.2.0" {
			t.Fatal("expected an extracted specrune-dsh-host 0.18.0 package with its original panel")
		}
		if err := os.CopyFS(dir, os.DirFS(source)); err != nil {
			t.Fatal(err)
		}
	} else {
		files := previousDSHPackage()
		files["package.json"] = strings.Replace(files["package.json"], `"main":`, `"bin":{"specrune-dsh":"bin/specrune-dsh.mjs"},"main":`, 1)
		files["bin/specrune-dsh.mjs"] = "#!/usr/bin/env node\nexport {}\n"
		for name, content := range files {
			bindingFile(t, filepath.Join(dir, name), content)
		}
	}
	state, _ := json.Marshal(map[string]string{"cliPath": cli})
	bindingFile(t, filepath.Join(dir, "specrune-install.json"), string(state))
}
