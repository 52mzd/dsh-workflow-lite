//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDSHCommandSources(t *testing.T) {
	for _, tc := range []struct{ field, bin, command string }{
		{"dependencies", `"bin":"run.js"`, "some-pkg.CMD"},
		{"devDependencies", `"bin":{"other":"run.js"}`, "other.ps1"},
		{"optionalDependencies", `"bin":{"@scope/Tool":"run.js"}`, "tool.exe"},
		{"peerDependencies", `"bin":{"custom":"run.js"}`, "custom"},
		{"dependencies", `"directories":{"bin":"scripts"}`, "other"},
		{"dependencies", `"bin":[1]`, "other"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			p, _ := newDSHProfile(pluginTestHome(t), "web", true)
			dir := t.TempDir()
			bindingFile(t, filepath.Join(dir, "package.json"), `{"name":"@scope/some-pkg","version":"1.0.0",`+tc.bin+`}`)
			raw, _ := json.Marshal(map[string]map[string]string{tc.field: {"@scope/some-pkg": "link:" + filepath.ToSlash(dir)}})
			bindingFile(t, filepath.Join(p.Directory, "package.json"), string(raw))
			path := filepath.Join(p.Directory, "node_modules", ".bin", tc.command)
			bindingFile(t, path, "user script")
			if s, err := p.inspect(t.TempDir()); err != nil || !strings.Contains(s.ManagementError, ".bin") {
				t.Fatal("accepted conflicting or unverified command", s.ManagementError, err)
			}
			expectDSHFile(t, path, "user script")
		})
	}
}

func TestDSHCommandSourceChanged(t *testing.T) {
	p, _ := newDSHProfile(pluginTestHome(t), "web", true)
	data, dir := t.TempDir(), t.TempDir()
	setDSHDependencies(t, p, map[string]string{"some-pkg": "link:" + filepath.ToSlash(dir)})
	path := filepath.Join(p.Directory, "node_modules", ".bin", "own-command")
	bindingFile(t, path, "user script")
	manifest := filepath.Join(dir, "package.json")
	bindingFile(t, manifest, `{"name":"some-pkg","version":"1.0.0","bin":{"other":"run.js"}}`)
	before, err := p.inspect(data)
	if err != nil || before.ManagementError != "" {
		t.Fatal("unrelated command blocked", before.ManagementError, err)
	}
	bindingFile(t, manifest, `{"name":"some-pkg","version":"1.0.0","bin":{"own-command":"run.js"}}`)
	after, err := p.inspect(data)
	if err != nil || before.Revision == after.Revision || after.ManagementError == "" {
		t.Fatal("changed source kept the preview valid", err)
	}
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	if s, err := p.inspect(data); err != nil || s.ManagementError == "" {
		t.Fatal("unreadable source accepted", err)
	}
	setDSHDependencies(t, p, map[string]string{})
	bindingFile(t, path, "\uFEFF#!/bin/sh\nbasedir=custom\n")
	if s, err := p.inspect(data); err != nil || s.ManagementError == "" {
		t.Fatal("allowed pnpm to prune a script based on its prefix", err)
	}
}

func TestDSHCommandRollback(t *testing.T) {
	for _, replacement := range []bool{false, true} {
		dir := t.TempDir()
		bin := filepath.Join(dir, "node_modules", ".bin")
		path := filepath.Join(bin, dshLauncher)
		bindingFile(t, path, "original")
		file, err := readDSHLegacyFile(bin, dshLauncher)
		if err != nil {
			t.Fatal(err)
		}
		parent, err := os.Lstat(bin)
		if err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { root.Close() })
		plan := dshLegacyPlan{links: []dshLink{{dir: bin, name: dshLauncher, parent: parent, entry: file.info, script: file.raw}}}
		if err := plan.backup(root, "backup"); err != nil {
			t.Fatal(err)
		}
		if err := plan.commit(t.Context(), root, "backup"); err != nil {
			t.Fatal(err)
		}
		if replacement {
			bindingFile(t, path, "new user command")
		}
		if plan.rollback(root, "backup") == replacement {
			t.Fatal("unexpected rollback result", replacement)
		}
		if replacement {
			expectDSHFile(t, path, "new user command")
			expectDSHFile(t, filepath.Join(dir, "backup", dshLauncher), "original")
		} else {
			expectDSHFile(t, path, "original")
		}
	}
}
