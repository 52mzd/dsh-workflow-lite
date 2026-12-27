//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// pnpm relinks direct dependencies even when only the bridge changes. Check
// the declared sources, including links that pnpm has not materialized yet.
// Read the same profile snapshot as the preview; never run a package script.
func (s dshPluginStatus) commandTargets(h hash.Hash) (map[string]string, bool) {
	var profile struct {
		Dependencies, DevDependencies, OptionalDependencies, PeerDependencies map[string]string
	}
	if s.Initialized {
		file, err := readDSHLegacyFile(s.Directory, "package.json")
		if err != nil || sha256.Sum256(file.raw) != s.manifestHash || json.Unmarshal(file.raw, &profile) != nil {
			return nil, false
		}
	}
	deps := make(map[string]string)
	for _, group := range []map[string]string{profile.Dependencies, profile.DevDependencies, profile.OptionalDependencies, profile.PeerDependencies} {
		for name, spec := range group {
			if prior, found := deps[name]; found && prior != spec {
				return nil, false
			}
			deps[name] = spec
		}
	}
	if !declaredDSHModules(filepath.Join(s.Directory, "node_modules"), "", deps) {
		return nil, false
	}
	targets := make(map[string]string)
	for _, name := range slices.Sorted(maps.Keys(deps)) {
		if name == dshPlugin {
			continue // Both verified bridge variants are command-free.
		}
		dir, ok := s.dependencySource(name, deps[name], h)
		if !ok || !collectDSHCommands(dir, name, h, targets) {
			return nil, false
		}
	}
	return targets, true
}

// Removing any plugin can also prune the bins of an installation whose
// dependency was deleted manually. Check top-level and scoped aliases.
func declaredDSHModules(modules, scope string, deps map[string]string) bool {
	entries, err := os.ReadDir(filepath.Join(modules, scope))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.Type().IsRegular() {
			continue
		}
		if scope == "" && strings.HasPrefix(name, "@") {
			if !entry.IsDir() || !declaredDSHModules(modules, name, deps) {
				return false
			}
			continue
		}
		if scope != "" {
			name = scope + "/" + name
		}
		if name != dshPlugin && deps[name] == "" {
			return false
		}
	}
	return true
}

// Match pnpm's two bin forms. An unscoped command name is used for scoped
// package names too. Unknown declarations cannot authorize a replacement.
func collectDSHCommands(dir, name string, h hash.Hash, targets map[string]string) bool {
	var pkg struct {
		Bin         json.RawMessage
		Directories struct{ Bin string }
	}
	if !readDSHMetadata(dir, "package.json", &pkg) || pkg.Directories.Bin != "" {
		return false
	}
	fmt.Fprintf(h, "%q %x", name, sha256.Sum256(pkg.Bin))
	if pkg.Bin == nil {
		return true
	}
	var bins map[string]string
	var script string
	if json.Unmarshal(pkg.Bin, &script) == nil {
		bins = map[string]string{name: script}
	} else if json.Unmarshal(pkg.Bin, &bins) != nil {
		return false
	}
	for command, target := range bins {
		if strings.HasPrefix(command, "@") {
			_, command, _ = strings.Cut(command, "/")
		}
		command = strings.ToLower(command)
		path := filepath.FromSlash(strings.ReplaceAll(target, "\\", "/"))
		if command == "" || targets[command] != "" || !filepath.IsLocal(path) {
			return false
		}
		targets[command] = filepath.Join(dir, path)
	}
	return true
}
