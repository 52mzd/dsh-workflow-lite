//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

// pnpm 11.29.1 prunes unclaimed files matching any of these prefixes, not
// just symlinks. A prefix alone is never proof that a file belongs to pnpm.
func pnpmPrunesCommand(name, content string) bool {
	if name == "node.exe" {
		return true
	}
	for _, prefix := range []string{"#!/bin/sh\n# Resolve $0 through symlinks", "#!/bin/sh\nbasedir=", "@SETLOCAL\r\n", "@IF EXIST", "#!/usr/bin/env pwsh\n$basedir="} {
		if strings.HasPrefix(content, prefix) {
			return true
		}
	}
	return false
}

func safeDSHCommand(dir, name, content string, targets map[string]string) bool {
	name = strings.ToLower(name)
	if ext := filepath.Ext(name); ext == ".cmd" || ext == ".ps1" || ext == ".exe" {
		// Windows shims have different formats. Never infer ownership from
		// an adjacent shell script or an extension alone.
		if targets[strings.TrimSuffix(name, ext)] != "" {
			return false
		}
	}
	if target := targets[name]; target != "" {
		return matchesDSHShellShim(dir, target, content)
	}
	return !pnpmPrunesCommand(name, strings.TrimPrefix(content, "\uFEFF"))
}

// The desktop CLI and the packaged pnpm produce different Node launchers.
// Pin the complete scripts from TestDSHPreviousPackageCLI and
// TestDSHProfileRelinkCLI with only their three path values substituted.
// A user edit between an authentic header and footer must fail this check.
func matchesDSHShellShim(dir, target, content string) bool {
	const (
		desktop = "715cb8b7c01e13223d7ad580b4f08c04678b70b8e2c57d0d0901227eee3da557"
		pnpm    = "2d1c2123d6959a8d6df8f4e7f9bdc654fcbbe5777fd25d1f149b992ccafcf64d"
		local   = "4a2935fb5157f6429f30cff0e8f1ee425aa056304ba8b891e907977cc71083d8"
	)
	if strings.Contains(content, "<relative>") || strings.Contains(content, "<nodepath>") || strings.Contains(content, "<target>") {
		return false
	}
	if info, err := os.Lstat(target); err != nil || !info.Mode().IsRegular() {
		return false
	}
	bin, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	if !strings.HasSuffix(content, "\n# cmd-shim-target="+filepath.ToSlash(target)+"\n") {
		target, err = filepath.EvalSymlinks(target)
		if err != nil || !strings.HasSuffix(content, "\n# cmd-shim-target="+filepath.ToSlash(target)+"\n") {
			return false
		}
	}
	rel, err := filepath.Rel(bin, target)
	if err != nil {
		return false
	}
	nodePath := filepath.Join(filepath.Dir(bin), ".pnpm", "node_modules")
	template := strings.NewReplacer(filepath.ToSlash(rel), "<relative>", filepath.ToSlash(nodePath), "<nodepath>", filepath.ToSlash(target), "<target>").Replace(content)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(template)))
	return digest == desktop || digest == pnpm || digest == local
}

// A previous desktop install may have a regular launcher instead of a link.
// Its confirmed transaction retains the entire file in the backup directory.
func (s dshPluginStatus) legacyCommand(data string) (dshLink, bool) {
	if link, ok := s.launcherLink(); ok {
		return link, true
	}
	host, ok := s.oldCacheLink(data, dshPlugin)
	if !ok {
		return dshLink{}, false
	}
	dir := filepath.Join(host.dir, ".bin")
	parent, err := os.Lstat(dir)
	if err != nil || !parent.IsDir() {
		return dshLink{}, false
	}
	pkg := hostkit.PreviousDSHPath(data)
	var manifest struct{ Bin map[string]string }
	if !readDSHMetadata(pkg, "package.json", &manifest) || manifest.Bin[dshLauncher] != "bin/specrune-dsh.mjs" {
		return dshLink{}, false
	}
	if info, err := os.Lstat(filepath.Join(pkg, "bin")); err != nil || !info.IsDir() {
		return dshLink{}, false
	}
	target := filepath.Join(pkg, "bin", "specrune-dsh.mjs")
	// Web can generate a launcher relative to the verified package link
	// instead of pointing at the installation directory directly.
	modules, err := filepath.EvalSymlinks(host.dir)
	if err != nil {
		return dshLink{}, false
	}
	linked := filepath.Join(modules, dshPlugin, "bin", "specrune-dsh.mjs")
	file, err := readDSHLegacyFile(dir, dshLauncher)
	if err != nil || file.info == nil || !(matchesDSHShellShim(dir, target, string(file.raw)) || matchesDSHShellShim(dir, linked, string(file.raw))) {
		return dshLink{}, false
	}
	return dshLink{dir: dir, name: dshLauncher, parent: parent, entry: file.info, script: file.raw}, true
}
