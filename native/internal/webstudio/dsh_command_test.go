//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDSHCommandPreview(t *testing.T) {
	p, err := newDSHProfile(pluginTestHome(t), "web", true)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	dir := filepath.Join(p.Directory, "node_modules", ".bin")
	bindingFile(t, filepath.Join(dir, dshLauncher), "own command")
	before, err := p.inspect(data)
	if err != nil || before.ManagementError != "" || before.Revision == "" {
		t.Fatal(before, err)
	}
	for _, name := range []string{dshLauncher + ".cmd", "another-command"} {
		path := filepath.Join(dir, name)
		testDSHLegacyLink(t, "missing-target", path)
		status, err := p.inspect(data)
		if err != nil || !strings.Contains(status.ManagementError, ".bin") {
			t.Fatal("accepted a dangling link", name, status, err)
		}
		if _, err := p.apply(t.Context(), dshPluginChange{data: data, install: true, revision: before.Revision}); err == nil {
			t.Fatal("used stale preview")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, dshLauncher+".exe"), 0700); err != nil {
		t.Fatal(err)
	}
	if status, err := p.inspect(data); err != nil || !strings.Contains(status.ManagementError, ".bin") {
		t.Fatal("accepted a directory", status, err)
	}
	expectDSHFile(t, filepath.Join(dir, dshLauncher), "own command")
}

func TestDSHCommandModifiedBridge(t *testing.T) {
	p, err := newDSHProfile(pluginTestHome(t), "web", true)
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	host := seedDSHBridge(t, data)
	manifest := filepath.Join(host, "package.json")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	spec, _ := json.Marshal("link:" + filepath.ToSlash(host))
	bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"dependencies":{"specrune-dsh-host":`+string(spec)+`}}`)
	modules := filepath.Join(p.Directory, "node_modules")
	command := filepath.Join(modules, ".bin", dshLauncher)
	bindingFile(t, command, "own command")
	testDSHLegacyLink(t, host, filepath.Join(modules, dshPlugin))
	for _, field := range []string{`"bin":{"specrune-dsh":"script.js"}`, `"directories":{"bin":"bin"}`} {
		bindingFile(t, manifest, "{"+field+","+string(raw[1:]))
		status, err := p.apply(t.Context(), dshPluginChange{data: data})
		if err == nil || !strings.Contains(status.ManagementError, "命令声明") {
			t.Fatal("accepted modified command declaration", status, err)
		}
		expectDSHFile(t, command, "own command")
	}
}

// pnpm can prune unrelated symlinks even when the added package has no bin.
// Opt in with the same isolated resources as TestDSHPluginInstalledCLI.
func TestDSHCommandInstalledCLI(t *testing.T) {
	root, cli := pluginTestHome(t), os.Getenv("WL_REAL_DSH_PLUGIN")
	ctx, change := dshTestInstaller(t, root, cli)
	p, err := newDSHProfile(root, "web", true)
	if err != nil {
		t.Fatal(err)
	}
	p = p.withClient(ctx, cli, "")
	t.Log("testing commands with", p.bundle.Version())
	bindingFile(t, filepath.Join(p.Directory, "package.json"), `{"name":"dsh-profile-web","private":true,"dependencies":{},"dsh":{"profile":{"bundles":["@deepseek-ai/dsh-base","@deepseek-ai/dsh-web-app"]}}}`)
	dir := filepath.Join(p.Directory, "node_modules", ".bin")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "own-command")
	bindingFile(t, target, "original")
	names := []string{dshLauncher, dshLauncher + ".cmd", dshLauncher + ".ps1", dshLauncher + ".exe", "another-command"}
	for _, name := range names {
		bindingFile(t, filepath.Join(dir, name), "own "+name)
	}
	saved := filepath.Join(root, "saved")
	for _, install := range []bool{true, false} {
		change.install = install
		for _, name := range names {
			path := filepath.Join(dir, name)
			if err := os.Rename(path, saved); err != nil {
				t.Fatal(err)
			}
			testDSHLegacyLink(t, target, path)
			s, err := p.apply(ctx, change)
			if err == nil || !strings.Contains(err.Error(), ".bin") || s.Declared == install {
				t.Fatalf("unsafe command accepted at install=%t for %s: %v", install, name, err)
			}
			if dest, err := os.Readlink(path); err != nil || dest != target {
				t.Fatal("changed link", name, err)
			}
			expectDSHFile(t, target, "original")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(saved, path); err != nil {
				t.Fatal(err)
			}
		}
		s, err := p.apply(ctx, change)
		if err != nil || s.Declared != install {
			t.Fatal("ordinary scripts blocked", install, err)
		}
		for _, name := range names {
			path := filepath.Join(dir, name)
			if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
				t.Fatal("lost ordinary command", name, err)
			}
			expectDSHFile(t, path, "own "+name)
		}
	}
}
