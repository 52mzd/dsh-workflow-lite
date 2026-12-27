//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Keep configuration bytes, link destinations and installation records on
// the native side. Only an exact preview can authorize a subsequent write.
type dshLegacyStatus struct {
	Legacy                  bool   `json:"legacy,omitempty"`
	LegacyEntries           int    `json:"legacyEntries,omitempty"`
	LegacyHostLink          bool   `json:"legacyHostLink,omitempty"`
	LegacyLauncherLink      bool   `json:"legacyLauncherLink,omitempty"`
	LegacyPanelLink         bool   `json:"legacyPanelLink,omitempty"`
	LegacyHostRegistration  bool   `json:"legacyHostRegistration,omitempty"`
	LegacyPanelRegistration bool   `json:"legacyPanelRegistration,omitempty"`
	LegacyBundle            bool   `json:"legacyBundle,omitempty"`
	LegacyRevision          string `json:"legacyRevision,omitempty"`
}

type dshLegacyPlan struct {
	moved   int
	profile os.FileInfo
	files   []dshLegacyFile
	links   []dshLink
}

var (
	dshLegacyBundleVersion = regexp.MustCompile(`^0\.(10\.1|1[1-7]\.[0-9]+|18\.0)$`)
	dshLegacyRevision      = regexp.MustCompile("^[0-9a-f]{64}$")
	errDSHLegacyChanged    = errors.New("DSH 配置或链接已变化，请重新检测并确认卸载范围。")
	errDSHLegacyIdentity   = errors.New("无法核实旧版 SpecRune 的链接、版本或安装记录，请在 DSH 内核对宿主和面板的来源。")
)

const dshPatchName = "cordis.patch.yml"

func (plan *dshLegacyPlan) inspect(s *dshPluginStatus, data string) error {
	global, err := readDSHLegacyFile(s.root, dshPatchName)
	if err != nil {
		return err
	}
	if patch, err := inspectDSHLegacyPatch(global.raw); err != nil || patch.Entries != 0 {
		return errors.New("请先核对 DSH_HOME 下的 cordis.patch.yml 和 SpecRune 注入，当前配置不能更改全局补丁。")
	}
	file, err := readDSHLegacyFile(s.Directory, dshPatchName)
	if err != nil {
		return err
	}
	patch, err := inspectDSHLegacyPatch(file.raw)
	if err != nil {
		return err
	}
	s.LegacyEntries = patch.Entries
	if patch.Entries > 0 {
		file.next = patch.Clean
		plan.files = append(plan.files, file)
	}

	h := sha256.New()
	fmt.Fprintf(h, "%q %x %x %x", s.Directory, s.manifestHash, sha256.Sum256(file.raw), sha256.Sum256(global.raw))
	if err := plan.inspectPackages(s, data, h); err != nil {
		return err
	}
	s.ManagementError = dshBridgePatchIssue(global.raw, file.raw)
	if err := plan.inspectDesktop(s, data, h); err != nil {
		return err
	}
	if s.LegacyHostLink {
		if bin, ok := s.legacyCommand(data); ok {
			fmt.Fprintf(h, "%x", sha256.Sum256(bin.script))
			plan.links = append(plan.links, bin)
			s.LegacyLauncherLink = true
		}
	}
	if err := s.stampPreview(h); err != nil {
		return err
	}
	if len(plan.links) == 0 && patch.Entries == 0 {
		s.inspectCommands(h)
		s.Revision = fmt.Sprintf("%x", h.Sum(nil))
		return nil
	}
	plan.profile, err = os.Lstat(s.Directory)
	if err != nil || !plan.profile.IsDir() {
		return errDSHLegacyChanged
	}
	if err := stampDSHDirectory(h, s.Directory, plan.profile); err != nil {
		return err
	}
	if s.LegacyHostRegistration || s.LegacyPanelRegistration || s.LegacyBundle {
		manifest, err := readDSHLegacyFile(s.Directory, "package.json")
		if err != nil || sha256.Sum256(manifest.raw) != s.manifestHash {
			return errDSHLegacyChanged
		}
		manifest.next, err = s.cleanLegacyManifest(manifest.raw)
		if err != nil {
			return err
		}
		plan.files = append(plan.files, manifest)
	}
	for _, file := range plan.files {
		fmt.Fprintf(h, "%q %q %d", file.name, dshLegacyIdentity(file.info), file.info.Mode())
	}
	s.Legacy = true
	s.LegacyRevision = fmt.Sprintf("%x", h.Sum(nil))
	return nil
}

func (plan *dshLegacyPlan) inspectPackages(s *dshPluginStatus, data string, h hash.Hash) error {
	modules := filepath.Join(s.Directory, "node_modules")
	parent, err := os.Lstat(modules)
	if !os.IsNotExist(err) && (err != nil || !parent.IsDir()) {
		return errors.New("DSH 配置的 node_modules 不可读或含链接，请在 DSH 内管理。")
	}
	host := filepath.Join(s.root, "specrune")
	panel, linked := strings.CutPrefix(s.panelSpec, "link:")
	if !linked {
		panel = ""
	}
	for _, pkg := range []struct {
		name, target, declaration string
		declared                  bool
		version                   *string
	}{
		{dshPlugin, host, s.hostLink, s.Declared, &s.InstalledVersion},
		{dshPanel, filepath.Join(host, "panel"), panel, s.PanelDeclared, &s.PanelVersion},
	} {
		path := filepath.Join(modules, pkg.name)
		entry, err := os.Lstat(path)
		registered := dshDirectPath(s.Directory, pkg.declaration, pkg.target)
		if os.IsNotExist(err) && !registered {
			continue
		}
		if err != nil || parent == nil {
			return errDSHLegacyIdentity
		}
		if pkg.declared {
			*pkg.version = dshPackageVersion(path, pkg.name)
		}
		target, _ := os.Readlink(path)
		direct := dshDirectPath(modules, target, pkg.target)
		matches := s.linked(pkg.name, pkg.target)
		if direct || registered || matches {
			// A matching final destination alone could be a two-hop link
			// controlled by another installation.
			if !direct || registered != pkg.declared || !matches {
				return errDSHLegacyIdentity
			}
			plan.links = append(plan.links, dshLink{dir: modules, name: pkg.name, target: target, parent: parent, entry: entry})
			continue
		}
		if !pkg.declared {
			// pnpm add may otherwise replace a user's undeclared package.
			_, previous := s.oldCacheLink(data, pkg.name)
			if _, current := s.bridge(data); !previous && (pkg.name != dshPlugin || !current) {
				return fmt.Errorf("DSH 配置中已有未登记的 %s，请先在 DSH 内检查，避免覆盖。", pkg.name)
			}
			s.Residual = true
		}
	}
	if len(plan.links) == 0 {
		return nil
	}
	if err := stampDSHDirectory(h, modules, parent); err != nil {
		return err
	}
	return plan.identifyLinks(s, host, h)
}

// DSH can spell /var as /private/var. Accept that spelling of the parent
// only, never a redirect at specrune or panel itself.
func dshDirectPath(base, path, expected string) bool {
	if path == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	if filepath.Clean(path) == expected {
		return true
	}
	real, err := filepath.EvalSymlinks(expected)
	return err == nil && filepath.Clean(path) == real
}

type dshLegacyPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Main    string `json:"main"`
	Private bool   `json:"private"`
	DSH     struct {
		Bundle struct {
			Patch string `json:"patch"`
		} `json:"bundle"`
	} `json:"dsh"`
}

func (plan *dshLegacyPlan) identifyLinks(s *dshPluginStatus, host string, h hash.Hash) error {
	info, err := os.Lstat(host)
	if err != nil || !info.IsDir() || stampDSHDirectory(h, host, info) != nil {
		return errDSHLegacyIdentity
	}
	meta, err := readDSHLegacyFile(host, "package.json")
	var pkg dshLegacyPackage
	if err != nil || json.Unmarshal(meta.raw, &pkg) != nil || pkg.Name != dshPlugin {
		return errDSHLegacyIdentity
	}
	panelVersion := "0.1.1"
	manifests := map[string][]byte{"package.json": meta.raw}
	bundle := dshLegacyBundleVersion.MatchString(pkg.Version)
	if bundle {
		// A registered bundle is owned separately unless its own patch
		// is the exact five-entry template and its installer record agrees.
		if pkg.DSH.Bundle.Patch != "./cordis.patch.yml" || !pkg.Private || pkg.Main != "plugin.js" {
			return errDSHLegacyIdentity
		}
		patch, err := readDSHLegacyFile(host, dshPatchName)
		if err != nil || patch.info == nil {
			return errDSHLegacyIdentity
		}
		if s.Declared && !legacyBundlePatch(patch.raw) {
			for _, link := range plan.links {
				if link.name == dshPanel && !s.PanelDeclared {
					return errDSHLegacyIdentity
				}
			}
			plan.links = nil
			return nil
		}
		manifests[dshPatchName] = patch.raw
		panelVersion = "0.2.0"
	} else if pkg.Version != "0.9.4" && pkg.Version != "0.10.0" || pkg.DSH.Bundle.Patch != "" {
		return errDSHLegacyIdentity
	}
	remove := plan.links[:0]
	for _, link := range plan.links {
		if link.name == dshPanel && s.PanelDeclared && (!s.LegacyHostLink || !s.Declared) {
			// A separately registered panel has its own lifecycle.
			continue
		}
		remove = append(remove, link)
		fmt.Fprintf(h, "%q %q %q", link.name, link.target, dshLegacyIdentity(link.entry))
		if link.name == dshPlugin {
			s.LegacyHostLink, s.LegacyHostRegistration, s.LegacyBundle = true, s.Declared, s.Selected
			s.InstalledVersion = pkg.Version
			continue
		}
		panel := filepath.Join(host, "panel")
		info, err := os.Lstat(panel)
		if err != nil || !info.IsDir() || stampDSHDirectory(h, panel, info) != nil {
			return errDSHLegacyIdentity
		}
		meta, err := readDSHLegacyFile(panel, "package.json")
		var sub dshLegacyPackage
		if err != nil || json.Unmarshal(meta.raw, &sub) != nil || sub.Name != dshPanel || sub.Version != panelVersion {
			return errDSHLegacyIdentity
		}
		manifests["panel/package.json"] = meta.raw
		s.LegacyPanelLink, s.LegacyPanelRegistration = true, s.PanelDeclared
		s.PanelVersion = sub.Version
	}
	plan.links = remove
	if len(remove) == 0 {
		return nil
	}
	fmt.Fprintf(h, "%x %x %x", sha256.Sum256(meta.raw), sha256.Sum256(manifests["panel/package.json"]), sha256.Sum256(manifests[dshPatchName]))
	state, err := readDSHLegacyFile(host, "specrune-install.json")
	if err != nil {
		return errDSHLegacyIdentity
	}
	// A verified profile template corroborates a historical manual link.
	// Without it, require the original installer record and package hashes.
	if state.info == nil {
		if bundle || s.LegacyEntries == 0 || !s.LegacyHostLink || !pkg.Private || pkg.Main != "plugin.js" {
			return errDSHLegacyIdentity
		}
		return nil
	}
	fmt.Fprintf(h, "%x", sha256.Sum256(state.raw))
	return s.verifyLegacyRecord(state.raw, pkg.Version, manifests)
}

func (p dshProfile) verifyLegacyRecord(raw []byte, version string, manifests map[string][]byte) error {
	var state struct {
		Protocol int    `json:"protocol"`
		Version  string `json:"version"`
		Home     string `json:"home"`
		Profile  string `json:"profile"`
		Files    []struct {
			Path string `json:"path"`
			Hash string `json:"sha256"`
		} `json:"files"`
	}
	if json.Unmarshal(raw, &state) != nil || state.Protocol != 1 || state.Version != version ||
		state.Profile != p.Profile || !filepath.IsAbs(state.Home) || !dshDirectPath("", state.Home, p.root) {
		return errDSHLegacyIdentity
	}
	seen := map[string]bool{}
	for _, item := range state.Files {
		// Never open a path supplied by the record, including its CLI.
		content, ok := manifests[item.Path]
		if !ok {
			continue
		}
		sum := sha256.Sum256(bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n")))
		if seen[item.Path] || item.Hash != fmt.Sprintf("%x", sum) {
			return errDSHLegacyIdentity
		}
		seen[item.Path] = true
	}
	if len(seen) != len(manifests) {
		return errDSHLegacyIdentity
	}
	return nil
}
