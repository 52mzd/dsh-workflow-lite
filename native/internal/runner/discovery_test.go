package runner

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func writeClientFile(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func clientScript(t *testing.T, dir, engine string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return writeClientFile(t, filepath.Join(dir, engine+".cmd"), "@echo fixture %*\r\n")
	}
	return writeClientFile(t, filepath.Join(dir, engine), "#!/bin/sh\necho fixture \"$@\"\n")
}

func TestDesktopProfileNeverUsesStandaloneDSH(t *testing.T) {
	standalone := clientScript(t, t.TempDir(), "dsh")
	project := t.TempDir()
	resource := filepath.Join(t.TempDir(), "Desktop 安装", "Resources")
	desktop := clientScript(t, filepath.Join(resource, "runtime/cli/bin"), "dsh")
	untrusted := clientScript(t, filepath.Join(project, "Resources/runtime/cli/bin"), "dsh")
	writeClientFile(t, filepath.Join(project, "Resources/app.asar"), "fixture")
	t.Setenv("PATH", filepath.Dir(standalone))
	s := newClientSearch(project)
	lookup := func(string) []desktopClient {
		return []desktopClient{{program: untrusted}, {program: desktop}}
	}
	if got := s.dshDesktop(standalone, lookup); got != "" {
		t.Fatal("selected standalone, project or incomplete bundle", got)
	}
	writeClientFile(t, filepath.Join(resource, "app.asar"), "fixture")
	real, err := filepath.EvalSymlinks(desktop)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.dshDesktop(standalone, lookup); got != real {
		t.Fatal("desktop not found", got)
	}
	if got := s.dshDesktop(desktop); got != real {
		t.Fatal("missed explicit desktop launcher", got)
	}
}

func TestClientDiscoveryPrecedenceAndLaunch(t *testing.T) {
	cwd, project, user := t.TempDir(), t.TempDir(), t.TempDir()
	t.Chdir(cwd)
	projectBin := filepath.Join(project, "bin")
	localBin := filepath.Join(user, "node_modules", ".bin")
	trusted := filepath.Join(user, "可信 命令")
	for _, dir := range []string{cwd, filepath.Join(cwd, "relative"), projectBin, localBin} {
		clientScript(t, dir, "dsh")
	}
	explicit := clientScript(t, user, "手选 dsh")
	expected := clientScript(t, trusted, "dsh")
	t.Setenv("PATH", strings.Join([]string{".", "", "relative", cwd, localBin, projectBin, trusted}, string(os.PathListSeparator)))
	if got, err := ResolveForWorkspace("dsh", "", project); err != nil || got != expected {
		t.Fatal(got, err)
	}
	if got, err := ResolveForWorkspace("dsh", explicit, project); err != nil || got != explicit {
		t.Fatal(got, err)
	}
	for _, bad := range []string{filepath.Base(explicit), filepath.Join(user, "gone"), clientScript(t, projectBin, "custom"), writeClientFile(t, filepath.Join(user, "empty"), "")} {
		if got, err := ResolveForWorkspace("dsh", bad, project); err == nil || got != "" {
			t.Fatal("fell back from invalid selection", bad, got)
		}
	}
	dirs := filepath.SplitList(ClientSearchPath(expected, project))
	if len(dirs) == 0 || dirs[0] != trusted || slices.Contains(dirs, cwd) || slices.Contains(dirs, projectBin) || slices.Contains(dirs, localBin) || slices.Contains(dirs, ".") {
		t.Fatal("unsafe child PATH", dirs)
	}
	var result string
	if err := invoke(t.Context(), Request{Engine: "dsh", Workspace: project, Executable: expected}, "sample", func(s string) { result = s }); err != nil || result != "fixture --profile headless --permission-mode read-only -" {
		t.Fatal(result, err)
	}
}

func TestClientDiscoveryGuiOnlyAndUnavailableNode(t *testing.T) {
	dir := t.TempDir()
	var search clientSearch
	guiOnly := func(string) []desktopClient {
		return []desktopClient{{program: filepath.Join(dir, "missing"), app: dir}}
	}
	if exe, err := search.find("codex", guiOnly); err == nil || exe != "" || !strings.Contains(err.Error(), "桌面应用") {
		t.Fatal("misidentified a GUI-only install", exe, err)
	}
	var wrapper string
	if runtime.GOOS == "windows" {
		wrapper = writeClientFile(t, filepath.Join(dir, "codex.cmd"), "@node %*\r\n")
	} else {
		wrapper = writeClientFile(t, filepath.Join(dir, "codex"), "#!/usr/bin/env node\n")
	}
	search.paths = []string{dir}
	if exe, err := search.find("codex"); !errors.Is(err, errClientNode) || exe != "" {
		t.Fatal("accepted npm wrapper with no runtime", exe, err)
	}
	clientScript(t, dir, "node")
	if exe, err := search.find("codex", func(string) []desktopClient { t.Fatal("unexpected installation scan"); return nil }); err != nil || exe != wrapper {
		t.Fatal(exe, err)
	}
}

const shellNodeDispatch = `if [ -x "$basedir/node" ]; then
  exec "$basedir/node" "$@"
else
  exec node "$@"
fi
`

func TestClientDiscoveryShimNode(t *testing.T) {
	req := fixture(t, "dsh")
	project, bin, trusted := req.Workspace, t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+trusted)
	fallback := clientScript(t, trusted, "dsh")
	clientScript(t, trusted, "node")
	var shim string
	if runtime.GOOS == "windows" {
		shim = writeClientFile(t, filepath.Join(bin, "dsh.cmd"), `@IF EXIST "%~dp0\node.exe" (
  "%~dp0\node.exe" %*
) ELSE (
  node %*
)
`)
	} else {
		shim = writeClientFile(t, filepath.Join(bin, "dsh"), "#!/bin/sh\nbasedir=${0%/*}\n"+shellNodeDispatch)
	}
	check := func(t *testing.T, valid bool) {
		t.Helper()
		automatic, selected := shim, shim
		var problem error
		if !valid {
			automatic, selected, problem = fallback, "", errClientNode
		}
		if got, err := ResolveForWorkspace("dsh", "", project); got != automatic || err != nil {
			t.Errorf("automatic selection got %q, %v, want %q", got, err, automatic)
		}
		if got, err := ResolveForWorkspace("dsh", shim, project); got != selected || !errors.Is(err, problem) {
			t.Errorf("explicit selection got %q, %v, want %q, %v", got, err, selected, problem)
		}
	}
	node := filepath.Join(bin, programNames("node")[0])
	data, err := os.ReadFile(req.Executable)
	if err != nil {
		t.Fatal(err)
	}
	check(t, true) // No sibling, so the shim can use PATH.
	t.Run("invalid", func(t *testing.T) {
		writeClientFile(t, node, "")
		defer os.Remove(node)
		check(t, false)
	})
	t.Run("linked", func(t *testing.T) {
		target := writeClientFile(t, filepath.Join(project, filepath.Base(node)), string(data))
		if err := os.Symlink(target, node); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("Windows symlinks unavailable: %v", err)
			}
			t.Fatal(err)
		}
		check(t, false)
		moved := filepath.Join(t.TempDir(), filepath.Base(node))
		if err := os.Rename(target, moved); err != nil {
			t.Fatal(err)
		}
		check(t, false)
		if err := os.Remove(node); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, node); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(node)
		check(t, true)
	})
	writeClientFile(t, node, string(data))
	check(t, true)
	req.Executable = shim
	var result string
	if err := invoke(t.Context(), req, "local", func(s string) { result = s }); err != nil || result != "local" {
		t.Fatal(result, err)
	}
}
