//go:build !windows

package runner

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClientDiscoverySymlinksAndInterpreters(t *testing.T) {
	root, bin, safe := t.TempDir(), t.TempDir(), t.TempDir()
	for _, name := range []string{"node", "dsh"} {
		if err := os.Symlink(clientScript(t, root, name), filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+safe)
	exe := clientScript(t, safe, "dsh")
	if got, err := ResolveForWorkspace("dsh", "", root); err != nil || got != exe {
		t.Fatal(got, err)
	}
	if slices.Contains(filepath.SplitList(ClientSearchPath(exe, root)), bin) {
		t.Fatal("allowed a node symlink back into the workspace")
	}
	for _, interpreter := range []string{filepath.Join(root, "node"), "/missing/node", "/usr/bin/env missing-runtime"} {
		program := writeClientFile(t, filepath.Join(safe, "bad"), "#!"+interpreter+"\n")
		if got, err := ResolveForWorkspace("dsh", program, root); err == nil || got != "" {
			t.Fatal(interpreter, got)
		}
	}
	gui := clientScript(t, filepath.Join(safe, "Codex.app/Contents/MacOS"), "Codex")
	if err := os.Symlink(gui, filepath.Join(safe, "codex")); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve("codex", filepath.Join(safe, "codex")); !errors.Is(err, errClientGUI) {
		t.Fatal("accepted GUI through a symlink", err)
	}
}

func TestClientDiscoveryLinkedPnpmShim(t *testing.T) {
	project, bin, store := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	clientScript(t, bin, "node")
	// pnpm resolves the shim itself and can emit a long NODE_PATH first.
	body := "#!/bin/sh\nlink=$(readlink \"$0\")\nbasedir=$(dirname \"$link\")\nexport NODE_PATH=" +
		strings.Repeat("lib:", 600) + "\n" + shellNodeDispatch
	shim := filepath.Join(bin, "dsh")
	if err := os.Symlink(writeClientFile(t, filepath.Join(store, "dsh"), body), shim); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(clientScript(t, project, "node"), filepath.Join(store, "node")); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveForWorkspace("dsh", shim, project); got != "" || !errors.Is(err, errClientNode) {
		t.Fatal("accepted pnpm shim using workspace Node", got, err)
	}
}
