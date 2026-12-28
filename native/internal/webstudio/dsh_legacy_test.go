//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

const (
	legacyDSHHostJSON  = "{\"name\":\"specrune-dsh-host\",\"private\":true,\"main\":\"plugin.js\",\"version\":\"0.9.4\"}\r\n"
	legacyDSHPanelJSON = `{"name":"specrune-panel","version":"0.1.1"}`
	legacyDSHManifest  = `{
 "dependencies": {"specrune-dsh-host":"link:../../specrune", "zen-remote":"1.0.0", "specrune-panel":"link:../../specrune/panel"},
 "dsh":{"profile":{"bundles":["zen-remote","specrune-dsh-host","other"]}},
 "custom": {"specrune-dsh-host":100000000000000000001, "token":"private value"}
}`
	legacyDSHClean = `{
 "dependencies": { "zen-remote":"1.0.0"},
 "dsh":{"profile":{"bundles":["zen-remote","other"]}},
 "custom": {"specrune-dsh-host":100000000000000000001, "token":"private value"}
}`
	legacyDSHUser = "- id: llm-deepseek\n  config: {model: 'private value'}\n"
)

func testDSHLegacyLink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("creating symlinks requires Windows developer mode")
		}
		t.Fatal(err)
	}
}

func testDSHLegacyProfile(t *testing.T, registered bool) dshProfile {
	t.Helper()
	p, err := newDSHProfile(pluginTestHome(t), "desktop", false)
	if err != nil {
		t.Fatal(err)
	}
	host := filepath.Join(p.root, "specrune")
	bindingFile(t, filepath.Join(host, "package.json"), legacyDSHHostJSON)
	bindingFile(t, filepath.Join(host, "panel", "package.json"), legacyDSHPanelJSON)
	bindingFile(t, filepath.Join(host, "state", "private"), "user data")
	manifest := "{}"
	if registered {
		manifest = legacyDSHManifest
	}
	bindingFile(t, filepath.Join(p.Directory, "package.json"), manifest)
	bindingFile(t, filepath.Join(p.Directory, dshPatchName), dshLegacyPatchFixture+legacyDSHUser)
	bindingFile(t, filepath.Join(p.root, dshPatchName), legacyDSHUser)
	bindingFile(t, filepath.Join(p.root, "profiles", "other", dshPatchName), dshLegacyPatchFixture)
	modules := filepath.Join(p.Directory, "node_modules")
	bindingFile(t, filepath.Join(modules, ".bin", "specrune-dsh"), "custom command")
	testDSHLegacyLink(t, filepath.FromSlash("../../../specrune"), filepath.Join(modules, dshPlugin))
	testDSHLegacyLink(t, filepath.Join(host, "panel"), filepath.Join(modules, dshPanel))
	return p
}

func writeDSHLegacyRecord(t *testing.T, p dshProfile) {
	t.Helper()
	writeDSHRecord(t, p, "0.9.4", map[string]string{"package.json": legacyDSHHostJSON, "panel/package.json": legacyDSHPanelJSON})
}

func writeDSHRecord(t *testing.T, p dshProfile, version string, files map[string]string) {
	t.Helper()
	var hashes []map[string]string
	for name, raw := range files {
		sum := sha256.Sum256([]byte(strings.ReplaceAll(raw, "\r\n", "\n")))
		hashes = append(hashes, map[string]string{"path": name, "sha256": fmt.Sprintf("%x", sum)})
	}
	record, err := json.Marshal(map[string]any{
		"protocol": 1, "version": version, "home": p.root, "profile": p.Profile, "cli": "path", "files": hashes,
	})
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(p.root, "specrune", "specrune-install.json"), string(record))
}

func expectDSHFile(t *testing.T, path, want string) {
	t.Helper()
	if raw, err := os.ReadFile(path); err != nil || string(raw) != want {
		t.Fatalf("unexpected change to %s: %q %v", path, raw, err)
	}
}

func TestDSHLegacyRemoval(t *testing.T) {
	for _, variant := range []string{"registered", "unregistered", "links-only"} {
		t.Run(variant, func(t *testing.T) {
			registered := variant == "registered"
			p := testDSHLegacyProfile(t, registered)
			patch := filepath.Join(p.Directory, dshPatchName)
			entries := 5
			if variant == "links-only" {
				bindingFile(t, patch, legacyDSHUser)
				writeDSHLegacyRecord(t, p)
				entries = 0
			}
			s, err := p.inspect("")
			if err != nil || !s.Legacy || s.LegacyEntries != entries || !s.LegacyHostLink || !s.LegacyPanelLink ||
				s.Declared != registered || s.PanelDeclared != registered || s.Selected != registered ||
				s.LegacyHostRegistration != registered || s.LegacyPanelRegistration != registered || s.LegacyBundle != registered ||
				s.InstalledVersion != "0.9.4" || s.PanelVersion != "0.1.1" || !dshLegacyRevision.MatchString(s.LegacyRevision) {
				t.Fatal(s, err)
			}
			if raw, err := json.Marshal(s); err != nil || strings.Contains(string(raw), "private value") || !strings.Contains(string(raw), `"legacy":true`) {
				t.Fatal("unsafe or missing preview", err)
			}
			for _, change := range []dshPluginChange{
				{}, {install: true}, {legacyRevision: s.LegacyRevision, install: true}, {legacyRevision: s.LegacyRevision, source: "online"},
			} {
				if _, err := p.apply(t.Context(), change); err == nil {
					t.Fatal("ordinary operation reached legacy installation")
				}
			}
			if paths, _ := filepath.Glob(filepath.Join(p.Directory, ".specrune-*")); len(paths) != 0 {
				t.Fatal("inspection or rejected command wrote to profile", paths)
			}
			change := dshPluginChange{legacyRevision: s.LegacyRevision}
			after, err := p.apply(t.Context(), change)
			if err != nil || after.Legacy || after.Declared || after.PanelDeclared || after.Selected || after.Available || after.InstalledVersion != "" || after.PanelVersion != "" {
				t.Fatal(after, err)
			}
			paths, _ := filepath.Glob(filepath.Join(p.Directory, ".specrune-*"))
			if len(paths) != 1 || !strings.Contains(after.Output, filepath.Base(paths[0])) || strings.Contains(after.Output, p.root) {
				t.Fatal(after.Output, paths)
			}
			backup := paths[0]
			if st, err := os.Stat(backup); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0700 {
				t.Fatal("backup is not private", st, err)
			}
			if registered {
				expectDSHFile(t, filepath.Join(backup, "package.json"), legacyDSHManifest)
				expectDSHFile(t, filepath.Join(p.Directory, "package.json"), legacyDSHClean)
			}
			if entries > 0 {
				expectDSHFile(t, filepath.Join(backup, dshPatchName), dshLegacyPatchFixture+legacyDSHUser)
			}
			links, err := os.ReadFile(filepath.Join(backup, "links.json"))
			var targets map[string]string
			if err != nil || json.Unmarshal(links, &targets) != nil || targets["node_modules/"+dshPlugin] != filepath.FromSlash("../../../specrune") ||
				targets["node_modules/"+dshPanel] != filepath.Join(p.root, "specrune", "panel") {
				t.Fatal("link recovery information missing", err)
			}
			for _, name := range []string{dshPlugin, dshPanel} {
				if _, err := os.Lstat(filepath.Join(p.Directory, "node_modules", name)); !os.IsNotExist(err) {
					t.Fatal("link survived", name, err)
				}
			}
			expectDSHFile(t, patch, legacyDSHUser)
			expectDSHFile(t, filepath.Join(p.root, dshPatchName), legacyDSHUser)
			expectDSHFile(t, filepath.Join(p.root, "profiles", "other", dshPatchName), dshLegacyPatchFixture)
			expectDSHFile(t, filepath.Join(p.root, "specrune", "state", "private"), "user data")
			expectDSHFile(t, filepath.Join(p.root, "specrune", "panel", "package.json"), legacyDSHPanelJSON)
			expectDSHFile(t, filepath.Join(p.Directory, "node_modules", ".bin", "specrune-dsh"), "custom command")
			if _, err := p.apply(t.Context(), change); !errors.Is(err, errDSHLegacyChanged) {
				t.Fatal("reused an expired preview", err)
			}
		})
	}
}

func TestDSHLegacyPatchOnlyAndIndependentPanel(t *testing.T) {
	for _, mode := range []string{"patch-only", "registered-bundle", "independent-panel"} {
		t.Run(mode, func(t *testing.T) {
			p, err := newDSHProfile(pluginTestHome(t), "desktop", false)
			if err != nil {
				t.Fatal(err)
			}
			bindingFile(t, filepath.Join(p.Directory, dshPatchName), dshLegacyPatchFixture)
			var manifest string
			if mode == "registered-bundle" {
				manifest = `{"dependencies":{"specrune-dsh-host":"1.0.0"},"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}`
				bindingFile(t, filepath.Join(p.Directory, "node_modules", dshPlugin, "package.json"), `{"name":"specrune-dsh-host","version":"1.0.0"}`)
			}
			if mode == "independent-panel" {
				manifest = `{"dependencies":{"specrune-panel":"1.2.3"}}`
				bindingFile(t, filepath.Join(p.Directory, "node_modules", dshPanel, "package.json"), `{"name":"specrune-panel","version":"1.2.3"}`)
			}
			if manifest != "" {
				bindingFile(t, filepath.Join(p.Directory, "package.json"), manifest)
			}
			s, err := p.inspect("")
			if err != nil || !s.Legacy || s.LegacyHostLink || s.LegacyPanelLink || s.LegacyBundle {
				t.Fatal(s, err)
			}
			after, err := p.apply(t.Context(), dshPluginChange{legacyRevision: s.LegacyRevision})
			if err != nil || after.Legacy || after.Declared != s.Declared || after.PanelDeclared != s.PanelDeclared ||
				after.Selected != s.Selected || after.PanelVersion != s.PanelVersion || after.InstalledVersion != s.InstalledVersion {
				t.Fatal(after, err)
			}
			if manifest != "" {
				expectDSHFile(t, filepath.Join(p.Directory, "package.json"), manifest)
			}
		})
	}
}

func TestDSHLegacyStalePreview(t *testing.T) {
	for _, change := range []string{"patch", "manifest", "global", "profile", "link", "same-link", "same-patch", "version", "state"} {
		t.Run(change, func(t *testing.T) {
			p := testDSHLegacyProfile(t, true)
			status, err := p.inspect("")
			if err != nil {
				t.Fatal(err)
			}
			host := filepath.Join(p.root, "specrune")
			patch := filepath.Join(p.Directory, dshPatchName)
			link := filepath.Join(p.Directory, "node_modules", dshPlugin)
			switch change {
			case "patch":
				bindingFile(t, patch, dshLegacyPatchFixture+"# user edit\n")
			case "manifest":
				bindingFile(t, filepath.Join(p.Directory, "package.json"), legacyDSHManifest+"\n")
			case "global":
				bindingFile(t, filepath.Join(p.root, dshPatchName), "# new setting\n[]")
			case "profile":
				p, err = newDSHProfile(p.root, "other", false)
				if err != nil {
					t.Fatal(err)
				}
			case "link":
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				testDSHLegacyLink(t, host, link)
			case "same-link":
				if err := os.Rename(link, link+".moved"); err != nil {
					t.Fatal(err)
				}
				testDSHLegacyLink(t, filepath.FromSlash("../../../specrune"), link)
			case "same-patch":
				if err := os.Rename(patch, patch+".moved"); err != nil {
					t.Fatal(err)
				}
				bindingFile(t, patch, dshLegacyPatchFixture+legacyDSHUser)
			case "version":
				bindingFile(t, filepath.Join(host, "package.json"), strings.ReplaceAll(legacyDSHHostJSON, "0.9.4", "0.10.0"))
			case "state":
				writeDSHLegacyRecord(t, p)
			}
			_, err = p.apply(t.Context(), dshPluginChange{legacyRevision: status.LegacyRevision})
			if !errors.Is(err, errDSHLegacyChanged) {
				t.Fatal("accepted stale preview", err)
			}
			if paths, _ := filepath.Glob(filepath.Join(p.Directory, ".specrune-*")); len(paths) != 0 {
				t.Fatal("stale write", paths)
			}
			if _, err := os.Lstat(link); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDSHLegacyUnsafe(t *testing.T) {
	for _, kind := range []string{"unknown-registration", "wrong-panel", "indirect", "broken", "external", "ordinary", "wrong-profile", "corrupt-hash", "no-proof", "duplicate-key", "duplicate-bundle", "machine-patch", "patch-alias", "package-alias"} {
		t.Run(kind, func(t *testing.T) {
			p := testDSHLegacyProfile(t, true)
			patch := filepath.Join(p.Directory, dshPatchName)
			manifest := filepath.Join(p.Directory, "package.json")
			host := filepath.Join(p.root, "specrune")
			link := filepath.Join(p.Directory, "node_modules", dshPlugin)
			switch kind {
			case "unknown-registration":
				bindingFile(t, manifest, strings.Replace(legacyDSHManifest, "link:../../specrune", "link:../other", 1))
			case "wrong-panel":
				bindingFile(t, filepath.Join(host, "panel", "package.json"), `{"name":"specrune-panel","version":"1.0.0"}`)
			case "indirect", "broken", "external", "ordinary":
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "indirect":
					mid := filepath.Join(p.root, "other")
					testDSHLegacyLink(t, host, mid)
					testDSHLegacyLink(t, mid, link)
				case "broken":
					testDSHLegacyLink(t, filepath.Join(p.root, "missing"), link)
				case "external":
					other := t.TempDir()
					bindingFile(t, filepath.Join(other, "package.json"), legacyDSHHostJSON)
					testDSHLegacyLink(t, other, link)
				case "ordinary":
					bindingFile(t, filepath.Join(link, "package.json"), legacyDSHHostJSON)
				}
			case "wrong-profile":
				other := p
				other.Profile = "another"
				writeDSHLegacyRecord(t, other)
			case "corrupt-hash":
				writeDSHLegacyRecord(t, p)
				bindingFile(t, filepath.Join(host, "package.json"), legacyDSHHostJSON+" ")
			case "no-proof":
				bindingFile(t, patch, legacyDSHUser)
			case "duplicate-key":
				bindingFile(t, manifest, strings.Replace(legacyDSHManifest, `"dependencies":`, `"dependencies":{}, "dependencies":`, 1))
			case "duplicate-bundle":
				bindingFile(t, manifest, strings.Replace(legacyDSHManifest, `"other"`, `"specrune-dsh-host"`, 1))
			case "machine-patch":
				bindingFile(t, filepath.Join(p.root, dshPatchName), dshLegacyPatchFixture)
			case "patch-alias", "package-alias":
				file := patch
				if kind == "package-alias" {
					file = filepath.Join(host, "package.json")
				}
				if err := os.Rename(file, file+".moved"); err != nil {
					t.Fatal(err)
				}
				testDSHLegacyLink(t, file+".moved", file)
			}
			s, err := p.inspect("")
			if err == nil || s.LegacyRevision != "" || strings.Contains(err.Error(), "private value") || strings.Contains(err.Error(), p.root) {
				t.Fatal("unsafe preview", s, err)
			}
			if _, err := p.apply(t.Context(), dshPluginChange{legacyRevision: strings.Repeat("a", 64)}); err == nil {
				t.Fatal("unsafe apply")
			}
			if _, err := os.Lstat(link); err != nil {
				t.Fatal("changed unsafe link", err)
			}
			if paths, _ := filepath.Glob(filepath.Join(p.Directory, ".specrune-*")); len(paths) != 0 {
				t.Fatal(paths)
			}
		})
	}
}

func TestDSHLegacyRollback(t *testing.T) {
	for _, edited := range []bool{false, true} {
		t.Run(fmt.Sprint(edited), func(t *testing.T) {
			p := testDSHLegacyProfile(t, true)
			_, plan, err := p.inspectPlan("")
			if err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(p.Directory)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			const backup = ".test-backup"
			if err := plan.backup(root, backup); err != nil {
				t.Fatal(err)
			}
			// Another installer changes the second link after the snapshot.
			panel := filepath.Join(p.Directory, "node_modules", dshPanel)
			if err := os.Remove(panel); err != nil {
				t.Fatal(err)
			}
			replacement := t.TempDir()
			testDSHLegacyLink(t, replacement, panel)
			if err := plan.commit(t.Context(), root, backup); err == nil || plan.moved != 1 {
				t.Fatal("did not stop at changed panel", plan.moved, err)
			}
			patch := filepath.Join(p.Directory, dshPatchName)
			want := dshLegacyPatchFixture + legacyDSHUser
			if edited {
				want = "# new user content\n[]"
				bindingFile(t, patch, want)
			}
			if ok := plan.rollback(root, backup); ok == edited {
				t.Fatal("wrong rollback status", ok)
			}
			expectDSHFile(t, patch, want)
			expectDSHFile(t, filepath.Join(p.Directory, "package.json"), legacyDSHManifest)
			expectDSHFile(t, filepath.Join(p.Directory, backup, dshPatchName), dshLegacyPatchFixture+legacyDSHUser)
			if !p.linked(dshPlugin, filepath.Join(p.root, "specrune")) || !p.linked(dshPanel, replacement) {
				t.Fatal("link rollback overwrote a user's panel")
			}
		})
	}
}

func TestDSHLegacyBundleLinks(t *testing.T) {
	for _, variant := range []string{"registered", "orphan", "panel-registered", "bad-record"} {
		t.Run(variant, func(t *testing.T) {
			registered := variant == "registered"
			p := testDSHLegacyProfile(t, registered)
			files := map[string]string{
				"package.json":       `{"name":"specrune-dsh-host","version":"0.18.0","private":true,"main":"plugin.js","dsh":{"bundle":{"patch":"./cordis.patch.yml"}}}`,
				"panel/package.json": `{"name":"specrune-panel","version":"0.2.0"}`,
				dshPatchName:         "- insert: []\n",
			}
			for name, content := range files {
				bindingFile(t, filepath.Join(p.root, "specrune", name), content)
			}
			if variant == "bad-record" {
				files[dshPatchName] = "modified"
			}
			writeDSHRecord(t, p, "0.18.0", files)
			if !registered {
				bindingFile(t, filepath.Join(p.Directory, dshPatchName), legacyDSHUser)
			}
			if variant == "panel-registered" {
				bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"dependencies":{"specrune-panel":"link:../../specrune/panel"}}`)
			}
			s, err := p.inspect("")
			if variant == "bad-record" {
				if !errors.Is(err, errDSHLegacyIdentity) {
					t.Fatal("accepted unverified bundle patch", err)
				}
				return
			}
			keepPanel := registered || variant == "panel-registered"
			if err != nil || !s.Legacy || s.LegacyHostLink == registered || s.LegacyPanelLink == keepPanel || s.LegacyHostRegistration || s.LegacyPanelRegistration || s.LegacyBundle {
				t.Fatal(s, err)
			}
			after, err := p.apply(t.Context(), dshPluginChange{legacyRevision: s.LegacyRevision})
			if err != nil || after.Legacy || after.Declared != registered || after.Selected != registered || after.PanelDeclared != keepPanel ||
				p.linked(dshPlugin, filepath.Join(p.root, "specrune")) != registered || p.linked(dshPanel, filepath.Join(p.root, "specrune", "panel")) != keepPanel {
				t.Fatal(after, err)
			}
		})
	}
}

func TestDSHLegacyConfirmation(t *testing.T) {
	p := testDSHLegacyProfile(t, false)
	c := clientHarness(t)
	if err := c.window.cx.Storage().SetItem(clientPathKey("dsh"), filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Fatal(err)
	}
	invoke := func(cmd, args string, choice int) (dshPluginStatus, error) {
		t.Helper()
		var answered bool
		var status dshPluginStatus
		var failure error
		c.window.dispatchDSHPlugin(web.Request{Cmd: cmd, Args: []byte(args)}, func(value any, err error) {
			status, _ = value.(dshPluginStatus)
			failure, answered = err, true
		}, func(context.Context, string, hostkit.DSHBundle) (string, error) {
			return "", errors.New("unexpected download")
		}, func(context.Context) (string, []string, error) {
			return "", nil, errors.New("unexpected pnpm")
		})
		if choice >= 0 {
			c.WaitUntil(3*time.Second, func() bool { return answered || c.window.launching && len(c.Alerts()) > 0 })
			alerts := c.Alerts()
			if answered || len(alerts) == 0 {
				t.Fatal("native confirmation missing", failure)
			}
			prompt := alerts[len(alerts)-1]
			if !strings.Contains(prompt.Title, "卸载旧版") || !strings.Contains(prompt.Message, "备份") || !strings.Contains(prompt.Message, "完全退出") || !strings.Contains(prompt.Message, p.Directory) {
				t.Fatal(prompt)
			}
			c.Answer(choice)
		}
		c.WaitUntil(3*time.Second, func() bool { return answered })
		if c.window.launching {
			t.Fatal("window lock remained held")
		}
		return status, failure
	}
	const apply = "dsh_plugin_apply"
	before, err := invoke("dsh_plugin_status", `{"profile":"desktop"}`, -1)
	if err != nil || !before.Legacy {
		t.Fatal(before, err)
	}
	args := `{"profile":"desktop","install":false,"legacyRevision":"` + before.LegacyRevision + `"}`
	for _, bad := range []string{
		strings.Replace(args, "false", "true", 1),
		strings.Replace(args, before.LegacyRevision, "", 1),
		strings.Replace(args, `"`+before.LegacyRevision+`"`, "null", 1),
		strings.Replace(args, `"install"`, `"source":"local","install"`, 1),
		strings.Replace(args, `"install"`, `"source":"online","install"`, 1),
	} {
		if _, err := invoke(apply, bad, -1); err == nil {
			t.Fatal("bad request accepted", bad)
		}
	}
	if _, err := invoke(apply, args, 0); err == nil || err.Error() != "已取消卸载。" {
		t.Fatal("ignored cancellation", err)
	}
	expectDSHFile(t, filepath.Join(p.Directory, dshPatchName), dshLegacyPatchFixture+legacyDSHUser)
	if paths, _ := filepath.Glob(filepath.Join(p.Directory, ".specrune-*")); len(paths) != 0 {
		t.Fatal("cancelled confirmation wrote backup", paths)
	}
	if s, err := invoke(apply, args, 1); err != nil || s.Legacy || !strings.Contains(s.Output, "备份") {
		t.Fatal(s, err)
	}
}

func TestDSHLegacyBackupFailure(t *testing.T) {
	p := testDSHLegacyProfile(t, true)
	before, plan, err := p.inspectPlan("")
	if err != nil {
		t.Fatal(err)
	}
	// The second O_EXCL must fail. No profile writes should have begun.
	plan.files = append(plan.files, plan.files[0])
	if _, err := plan.apply(t.Context(), before, ""); err == nil || !strings.Contains(err.Error(), "备份") || strings.Contains(err.Error(), p.root) {
		t.Fatal("failed to stop at an incomplete backup", err)
	}
	if paths, _ := filepath.Glob(filepath.Join(p.Directory, ".specrune-*")); len(paths) != 0 {
		t.Fatal("left partial backup", paths)
	}
	expectDSHFile(t, filepath.Join(p.Directory, dshPatchName), dshLegacyPatchFixture+legacyDSHUser)
	expectDSHFile(t, filepath.Join(p.Directory, "package.json"), legacyDSHManifest)
	if !p.linked(dshPlugin, filepath.Join(p.root, "specrune")) || !p.linked(dshPanel, filepath.Join(p.root, "specrune", "panel")) {
		t.Fatal("changed a link before backup completed")
	}
}

func TestDSHLegacyHostPreservesSeparatePanel(t *testing.T) {
	p := testDSHLegacyProfile(t, true)
	panel := filepath.Join(p.Directory, "node_modules", dshPanel)
	if err := os.Remove(panel); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(p.root, "separate")
	bindingFile(t, filepath.Join(external, "package.json"), legacyDSHPanelJSON)
	testDSHLegacyLink(t, external, panel)
	const registration = "link:../../separate"
	manifest := filepath.Join(p.Directory, "package.json")
	bindingFile(t, manifest, strings.Replace(legacyDSHManifest, "link:../../specrune/panel", registration, 1))
	before, err := p.inspect("")
	if err != nil || !before.LegacyHostRegistration || before.LegacyPanelLink || before.LegacyPanelRegistration || !before.PanelDeclared {
		t.Fatal(before, err)
	}
	after, err := p.apply(t.Context(), dshPluginChange{legacyRevision: before.LegacyRevision})
	if err != nil || !after.PanelDeclared || after.panelSpec != registration || !p.linked(dshPanel, external) {
		t.Fatal("independent same-version panel removed", after, err)
	}
}
