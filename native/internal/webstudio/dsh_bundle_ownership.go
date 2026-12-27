//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

// A dependency is not proof of ownership. Match the declaration, direct link,
// installation record and physical package before allowing any mutation.
func (s dshPluginStatus) directLink(name, spec, target string) (dshLink, bool) {
	modules := filepath.Join(s.Directory, "node_modules")
	parent, err := os.Lstat(modules)
	if err != nil || !parent.IsDir() {
		return dshLink{}, false
	}
	path := filepath.Join(modules, name)
	info, err := os.Lstat(path)
	link, readErr := os.Readlink(path)
	if err != nil || readErr != nil || !dshDirectPath(modules, link, target) ||
		spec != "" && !dshDirectPath(s.Directory, spec, target) || !s.linked(name, target) {
		return dshLink{}, false
	}
	return dshLink{dir: modules, name: name, target: link, parent: parent, entry: info}, true
}

func (s dshPluginStatus) cachedHost(data, host, version string) bool {
	if !filepath.IsAbs(data) {
		return false
	}
	for _, dir := range []string{filepath.Join(data, "hosts"), filepath.Dir(host), host} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return false
		}
	}
	var state struct{ CLIPath string }
	if dshPackageVersion(host, dshPlugin) != version ||
		!readDSHMetadata(host, "specrune-install.json", &state) || !filepath.IsAbs(state.CLIPath) {
		return false
	}
	return dshDirectPath("", state.CLIPath, hostkit.CLIPath(data))
}

func (s dshPluginStatus) bridge(data string) (string, bool) {
	if s.Declared && s.hostLink == "" {
		return "", false
	}
	for _, bundle := range []hostkit.DSHBundle{hostkit.Bridge, hostkit.CompatBridge} {
		host := bundle.Path(data)
		if _, ok := s.directLink(dshPlugin, s.hostLink, host); !ok || !s.cachedHost(data, host, bundle.Version()) {
			continue
		}
		var pkg dshLegacyPackage
		patch, err := readDSHLegacyFile(host, dshPatchName)
		_, panel := os.Lstat(filepath.Join(host, "panel"))
		if err == nil && os.IsNotExist(panel) && readDSHMetadata(host, "package.json", &pkg) &&
			pkg.Main == "plugin.js" && pkg.DSH.Bundle.Patch == "./cordis.patch.yml" && bridgePatch(patch.raw, bundle) {
			return host, true
		}
	}
	return "", false
}

// Only v0.18 app-cache links can use this migration. The separate machine
// installation has its own installer record and follows identifyLinks.
func (s dshPluginStatus) oldCacheLink(data, name string) (dshLink, bool) {
	host := hostkit.PreviousDSHPath(data)
	dest, spec := host, s.hostLink
	if name == dshPanel {
		dest = filepath.Join(host, "panel")
		var ok bool
		spec, ok = strings.CutPrefix(s.panelSpec, "link:")
		if s.PanelDeclared && !ok {
			return dshLink{}, false
		}
	} else if s.Declared && spec == "" {
		return dshLink{}, false
	}
	link, ok := s.directLink(name, spec, dest)
	var pkg dshLegacyPackage
	if !ok || !s.cachedHost(data, host, "0.18.0") || !readDSHMetadata(host, "package.json", &pkg) ||
		pkg.Main != "plugin.js" || pkg.DSH.Bundle.Patch != "./cordis.patch.yml" {
		return dshLink{}, false
	}
	return link, true
}

func legacyBundlePatch(raw []byte) bool {
	root, err := parseDSHPatch(raw)
	if err != nil || len(root.Content) != 1 || len(root.Content[0].Content) != 2 {
		return false
	}
	rows := dshPatchField(root.Content[0], "insert")
	if len(rows.Content) != dshLegacyEntryCount {
		return false
	}
	seen := map[string]bool{}
	for _, row := range rows.Content {
		id := dshPatchField(row, "id").Value
		if seen[id] || !matchesDSHLegacyEntry(row, id) {
			return false
		}
		seen[id] = true
	}
	return true
}

func stampDSHPackage(h hash.Hash, host string, panel bool) error {
	info, err := os.Lstat(host)
	if err != nil || !info.IsDir() || stampDSHDirectory(h, host, info) != nil {
		return errDSHLegacyIdentity
	}
	names := []string{"package.json", dshPatchName, "plugin.js", "specrune-install.json"}
	if panel {
		dir := filepath.Join(host, "panel")
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || stampDSHDirectory(h, dir, info) != nil {
			return errDSHLegacyIdentity
		}
		names = append(names, "panel/package.json")
	}
	for _, name := range names {
		file, err := readDSHLegacyFile(host, name)
		if err != nil || file.info == nil {
			return errDSHLegacyIdentity
		}
		fmt.Fprintf(h, "%q %q %x", name, dshLegacyIdentity(file.info), sha256.Sum256(file.raw))
	}
	return nil
}

func (plan *dshLegacyPlan) inspectDesktop(s *dshPluginStatus, data string, h hash.Hash) error {
	if len(plan.links) != 0 {
		return nil
	}
	if s.Declared || s.Residual {
		if host, ok := s.bridge(data); ok && !s.PairedPanel {
			s.BridgeOnly = s.Declared
			// Switching clients does not change ownership or prevent removal.
			s.ClientMismatch = s.Declared && s.Available && host != s.bundle.Path(data)
			if !s.Declared && host != s.bundle.Path(data) {
				s.ManagementError = "配置中仍有其他版本的宿主链接，请先在 DSH 中核对。"
			}
			return stampDSHPackage(h, host, false)
		}
	}
	host, ownsHost := s.oldCacheLink(data, dshPlugin)
	panel, ownsPanel := s.oldCacheLink(data, dshPanel)
	if !ownsHost && (!ownsPanel || s.PanelDeclared) {
		if s.Declared && s.LegacyEntries == 0 {
			s.ManagementError = "无法核实当前宿主的安装来源，请在 DSH 插件页检查后再操作。"
		}
		return nil
	}
	root := hostkit.PreviousDSHPath(data)
	patch, err := readDSHLegacyFile(root, dshPatchName)
	if err != nil || !legacyBundlePatch(patch.raw) || s.PairedPanel && !ownsPanel ||
		ownsPanel && dshPackageVersion(filepath.Join(root, "panel"), dshPanel) != "0.2.0" {
		return errDSHLegacyIdentity
	}
	if err := stampDSHPackage(h, root, ownsPanel); err != nil {
		return err
	}
	if ownsHost {
		plan.links = append(plan.links, host)
		s.LegacyHostLink, s.LegacyHostRegistration, s.LegacyBundle = true, s.Declared, s.Selected
		s.InstalledVersion = "0.18.0"
	}
	if ownsPanel && (!s.PanelDeclared || (s.Declared && ownsHost && s.PairedPanel)) {
		plan.links = append(plan.links, panel)
		s.LegacyPanelLink, s.LegacyPanelRegistration, s.PanelVersion = true, s.PanelDeclared, "0.2.0"
	}
	return nil
}

// Invalidate a preview on link replacement, even when a concurrent installer
// recreated the same target. Never follow a redirected node_modules directory.
func (s *dshPluginStatus) stampPreview(h hash.Hash) error {
	fmt.Fprintf(h, "%q %q %t", s.LocalVersion, s.program, s.LegacyLauncherLink)
	for _, path := range []string{"", "node_modules", "node_modules/" + dshPlugin, "node_modules/" + dshPanel, "node_modules/.bin", "node_modules/.bin/specrune-dsh"} {
		name := filepath.Join(s.Directory, path)
		info, err := os.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return errDSHLegacyChanged
		}
		if path == "node_modules/.bin/specrune-dsh" {
			s.launcherPresent = true
		}
		if info.IsDir() {
			if err := stampDSHDirectory(h, name, info); err != nil {
				return err
			}
		} else {
			if path == "" || path == "node_modules" || path == "node_modules/.bin" {
				return errDSHLegacyChanged
			}
			dest, _ := os.Readlink(name)
			fmt.Fprintf(h, "%q %q %q", path, dshLegacyIdentity(info), dest)
		}
	}
	return nil
}
