//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// A linked dependency may still need its first install. Once a profile entry
// exists, pnpm may replace it, so require the exact direct link it declares.
// A version alone cannot attest to a directory or an external installation.
func (s dshPluginStatus) dependencySource(name, spec string, h hash.Hash) (string, bool) {
	modules := filepath.Join(s.Directory, "node_modules")
	if !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") {
		return "", false
	}
	if scope, base, scoped := strings.Cut(name, "/"); scoped {
		if !strings.HasPrefix(scope, "@") || strings.Contains(base, "/") {
			return "", false
		}
		if info, err := os.Lstat(filepath.Join(modules, scope)); !os.IsNotExist(err) && (err != nil || !info.IsDir()) {
			return "", false
		}
	}
	entry := filepath.Join(modules, name)
	_, err := os.Lstat(entry)
	first := os.IsNotExist(err)
	target, linked := strings.CutPrefix(spec, "link:")
	if linked {
		if target == "" {
			return "", false
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(s.Directory, target)
		}
	} else {
		// Only an exact version in pnpm's local virtual store is verifiable
		// without re-resolving a tag, range, alias or registry dependency.
		if first || !dshVersion.MatchString(spec) {
			return "", false
		}
		target = modules
		for _, part := range append([]string{".pnpm", strings.ReplaceAll(name, "/", "+") + "@" + spec, "node_modules"}, strings.Split(name, "/")...) {
			target = filepath.Join(target, part)
			if info, err := os.Lstat(target); err != nil || !info.IsDir() {
				return "", false
			}
		}
	}
	info, err := os.Lstat(target)
	if err != nil || !info.IsDir() || stampDSHDirectory(h, target, info) != nil {
		return "", false
	}
	if !first {
		link, ok := s.directLink(name, "", target)
		if !ok {
			return "", false
		}
		fmt.Fprintf(h, "%q %q", name, dshLegacyIdentity(link.entry))
	}
	version := dshPackageVersion(target, name)
	fmt.Fprintf(h, "%q", version)
	return target, version != "" && (linked || version == spec)
}

func (s dshPluginStatus) independentPanelSafe(h hash.Hash) bool {
	if !s.PanelDeclared {
		return true
	}
	path := filepath.Join(s.Directory, "node_modules", dshPanel)
	if _, err := os.Lstat(path); os.IsNotExist(err) && !strings.HasPrefix(s.panelSpec, "link:") {
		return true // Nothing at this location for pnpm to replace.
	}
	_, ok := s.dependencySource(dshPanel, s.panelSpec, h)
	return ok
}
