//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

func TestDSHBridgePatchOverrides(t *testing.T) {
	for _, tc := range []struct{ layer, id, override string }{
		{"profile", "specrune-subagent-check", "disabled: true"},
		{"global", "specrune-subagent-check", "config: {toolName: overridden_check}"},
		{"profile", "specrune-subagent-research", "name: other-plugin"},
		{"global", "specrune-subagent-implement", "config: {provider: other}"},
		{"profile", "specrune", "disabled: !!js private_value"},
	} {
		t.Run(tc.layer+"/"+tc.id, func(t *testing.T) {
			p, _ := newDSHProfile(pluginTestHome(t), "web", true)
			data := t.TempDir()
			dir := p.Directory
			if tc.layer == "global" {
				dir = p.root
			}
			file := filepath.Join(dir, dshPatchName)
			raw := legacyDSHUser + "- id: " + tc.id + "\n  " + tc.override + "\n"
			bindingFile(t, file, raw)
			status, err := p.inspect(data)
			if err != nil || !strings.Contains(status.ManagementError, dshPatchName) || strings.Contains(status.ManagementError, "private") {
				t.Fatalf("unreported or unsafe override: %q %v", status.ManagementError, err)
			}
			prepared := false
			change := dshPluginChange{data: data, install: true, revision: status.Revision, version: status.LocalVersion, source: "online",
				prepare: func(context.Context, string, hostkit.DSHBundle) (string, error) {
					prepared = true
					return "", errors.New("unexpected preparation")
				},
			}
			if _, err := p.apply(t.Context(), change); err == nil || prepared {
				t.Fatal("configuration conflict reached package preparation", err)
			}
			expectDSHFile(t, file, raw)
			if _, err := os.Lstat(filepath.Join(p.Directory, "package.json")); !os.IsNotExist(err) {
				t.Fatal("created profile manifest", err)
			}
		})
	}
}

func TestDSHBridgeDisabledRegistration(t *testing.T) {
	host := seedDSHBridge(t, t.TempDir())
	raw, err := os.ReadFile(filepath.Join(host, dshPatchName))
	if err != nil || !bridgePatch(raw, hostkit.Bridge) {
		t.Fatal("invalid base fixture", err)
	}
	for _, id := range []string{"specrune", "specrune-subagent-check"} {
		disabled := strings.Replace(string(raw), "id: "+id+"\n", "id: "+id+"\n      disabled: true\n", 1)
		if bridgePatch([]byte(disabled), hostkit.Bridge) {
			t.Errorf("accepted disabled registration %s", id)
		}
	}
}

func TestDSHBridgeChangedClient(t *testing.T) {
	p, _ := newDSHProfile(pluginTestHome(t), "independent", true)
	data := t.TempDir()
	host := seedDSHBridge(t, data)
	t.Setenv("TEST_EXPECT_HOME", p.root)
	t.Setenv("TEST_EXPECT_CWD", data)
	t.Setenv("TEST_EXPECT_PACKAGE", host)
	cli := fixtureClient(t, t.TempDir(), "dsh")
	bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"dependencies":{"specrune-panel":"0.1.0"}}`)
	patch := filepath.Join(p.Directory, dshPatchName)
	raw := legacyDSHUser + "- id: specrune-panel\n  disabled: true\n- id: zen-remote\n  config: !!js private_value\n"
	bindingFile(t, patch, raw)
	before, err := p.inspect(data)
	if err != nil || before.ManagementError != "" {
		t.Fatal("unrelated settings rejected", before, err)
	}
	change := dshPluginChange{program: cli, data: data, install: true, source: "local",
		prepare: func(context.Context, string, hostkit.DSHBundle) (string, error) { return host, nil }}
	installed, err := p.apply(t.Context(), change)
	if err != nil || !installed.BridgeOnly || installed.ClientMismatch || !installed.PanelDeclared {
		t.Fatal("initial install", installed, err)
	}
	// An override that arrives during installation must also fail the final check.
	conflict := raw + "- id: specrune-subagent-check\n  disabled: true\n"
	bindingFile(t, patch, conflict)
	current, err := p.inspect(data)
	if err != nil || current.ManagementError == "" {
		t.Fatal("missed override after install", current, err)
	}
	if err := current.verifyChange(before, host); err == nil || !strings.Contains(err.Error(), dshPatchName) {
		t.Fatal("accepted or misreported override after install", err)
	}
	if _, err := p.apply(t.Context(), change); err == nil {
		t.Fatal("reported success for an overridden installation")
	}
	expectDSHFile(t, patch, conflict)
	bindingFile(t, patch, raw)
	p.bundle = hostkit.CompatBridge
	status, err := p.inspect(data)
	if err != nil || !status.BridgeOnly || !status.ClientMismatch || !status.Selected || status.ManagementError != "" || status.LocalVersion == status.InstalledVersion {
		t.Fatal("lost verified ownership after changing client", status, err)
	}
	change.revision, change.version = status.Revision, status.LocalVersion
	if result, err := p.apply(t.Context(), change); err == nil || !strings.Contains(err.Error(), "客户端") {
		t.Fatalf("reported repeat install for a mismatched client: %q %v", result.Output, err)
	}
	remove := dshPluginChange{program: cli, data: data, revision: status.Revision}
	after, err := p.apply(t.Context(), remove)
	if err != nil || after.Declared || after.Selected || !after.PanelDeclared || after.panelSpec != "0.1.0" {
		t.Fatal("cannot remove verified bridge after changing client", after, err)
	}
	expectDSHFile(t, patch, raw)
}

// Opt in with a second client that either uses a different protocol or
// resolves a global host instead of the selected profile's bridge.
func TestDSHBridgeChangedClientCLI(t *testing.T) {
	other := os.Getenv("WL_OTHER_DSH_PLUGIN")
	if !filepath.IsAbs(other) {
		t.Skip("set WL_OTHER_DSH_PLUGIN to an absolute DSH path with another protocol or a conflicting global host")
	}
	root := pluginTestHome(t)
	ctx, change := dshTestInstaller(t, root, os.Getenv("WL_REAL_DSH_PLUGIN"))
	change.source = "local"
	p, _ := newDSHProfile(root, "web", true)
	p = p.withClient(ctx, change.program, change.workspace)
	if installed, err := p.apply(ctx, change); err != nil || !installed.BridgeOnly || installed.ClientMismatch {
		t.Fatal("install", installed, err)
	}
	checkLoadedDSHEntries(t, ctx, p, change)
	original, err := p.inspectStatus(ctx, change.data, change.workspace)
	if err != nil || !original.BridgeOnly || original.ClientMismatch || original.BridgeUnverified || original.ManagementError != "" {
		t.Fatal("valid bridge not recognized", original, err)
	}
	if _, err := p.apply(ctx, change); err != nil {
		t.Fatal("matching repeat install", err)
	}
	next := p.withClient(ctx, other, change.workspace)
	status, err := next.inspectStatus(ctx, change.data, change.workspace)
	if err != nil || !status.BridgeOnly || status.ManagementError != "" {
		t.Fatal("client switch", status, err)
	}
	sameProtocol := next.bundle == p.bundle
	wire, _ := json.Marshal(status)
	if sameProtocol && !strings.Contains(string(wire), `"bridgeUnverified":true`) || !sameProtocol && !status.ClientMismatch {
		t.Errorf("reported verified loading after switching clients: %s", wire)
	}
	change.program, change.revision, change.version = other, status.Revision, status.LocalVersion
	if got, err := next.apply(ctx, change); err == nil || !strings.Contains(err.Error(), "客户端") || sameProtocol && !strings.Contains(err.Error(), "全局同名插件") {
		t.Fatalf("unexpected repeat install: %q %v", got.Output, err)
	}
	change.install, change.prepare, change.version = false, nil, ""
	if after, err := next.apply(ctx, change); err != nil || after.Declared || after.Selected || after.Residual {
		t.Fatal("uninstall with other client", after, err)
	}
}

func TestDSHBridgeUnverifiableClient(t *testing.T) {
	p, _ := newDSHProfile(pluginTestHome(t), "web", true)
	p.program = filepath.Join(t.TempDir(), "missing-dsh")
	data := t.TempDir()
	if status, err := p.inspectStatus(t.Context(), data, ""); err != nil || status.BridgeUnverified {
		t.Fatal("checked loading without an installation", status, err)
	}
	host := seedDSHBridge(t, data)
	modules := filepath.Join(p.Directory, "node_modules")
	if err := os.MkdirAll(modules, 0700); err != nil {
		t.Fatal(err)
	}
	testDSHLegacyLink(t, host, filepath.Join(modules, dshPlugin))
	spec, _ := json.Marshal("link:" + filepath.ToSlash(host))
	manifest := filepath.Join(p.Directory, "package.json")
	bindingFile(t, manifest, `{"dependencies":{"specrune-dsh-host":`+string(spec)+`}}`)
	if status, err := p.inspectStatus(t.Context(), data, ""); err != nil || status.BridgeUnverified || !status.BridgeOnly {
		t.Fatal("checked loading before selection", status, err)
	}
	raw := `{"dependencies":{"specrune-dsh-host":` + string(spec) + `},"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}`
	bindingFile(t, manifest, raw)
	status, err := p.inspectStatus(t.Context(), data, "")
	if err != nil || !status.BridgeUnverified || status.ClientMismatch || !status.BridgeOnly || status.ManagementError != "" {
		t.Fatal("lost ownership or accepted an unavailable client", status, err)
	}
	change := dshPluginChange{program: p.program, data: data, install: true, source: "online", revision: status.Revision}
	if got, err := p.apply(t.Context(), change); err == nil || !got.BridgeUnverified || got.Output != "" {
		t.Fatal("unverified repeat install succeeded", got, err)
	}
	expectDSHFile(t, manifest, raw)
}

func TestDSHBridgeLegacyPatchConflict(t *testing.T) {
	for _, layer := range []string{"global", "profile"} {
		t.Run(layer, func(t *testing.T) {
			p, _ := newDSHProfile(pluginTestHome(t), "web", true)
			data := t.TempDir()
			manifest := seedPreviousDSH(t, p, data, "registered")
			dir := p.Directory
			if layer == "global" {
				dir = p.root
			}
			file := filepath.Join(dir, dshPatchName)
			raw := legacyDSHUser + "- id: specrune-subagent-check\n  disabled: true\n"
			bindingFile(t, file, raw)
			status, err := p.inspect(data)
			if err != nil || status.LegacyRevision == "" || !strings.Contains(status.ManagementError, dshPatchName) {
				t.Fatal("expected a conflicting legacy preview", status, err)
			}
			change := dshPluginChange{data: data, legacyRevision: status.LegacyRevision}
			if after, err := p.apply(t.Context(), change); err == nil || !strings.Contains(err.Error(), dshPatchName) {
				t.Fatalf("legacy confirmation bypassed patch conflict: %q %v", after.Output, err)
			}
			expectDSHFile(t, file, raw)
			expectDSHFile(t, filepath.Join(p.Directory, "package.json"), manifest)
			backups, _ := filepath.Glob(filepath.Join(p.Directory, ".specrune-backup-*"))
			if len(backups) != 0 || !p.linked(dshPlugin, hostkit.PreviousDSHPath(data)) {
				t.Fatal("legacy uninstall touched a conflicted profile")
			}
			bindingFile(t, file, legacyDSHUser)
			clean, err := p.inspect(data)
			if err != nil || clean.ManagementError != "" || clean.LegacyRevision == "" {
				t.Fatal("ordinary legacy cleanup unavailable", clean, err)
			}
			change.legacyRevision = clean.LegacyRevision
			if after, err := p.apply(t.Context(), change); err != nil || after.Declared || after.Legacy {
				t.Fatal("ordinary legacy cleanup failed", after, err)
			}
			expectDSHFile(t, file, legacyDSHUser)
		})
	}
}
