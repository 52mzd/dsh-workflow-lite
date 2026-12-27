//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package panel

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// Run the staged panel adapter against isolated project CLI and npx fixtures.
// No package is fetched and all state belongs to the test.
func TestPanelAdapter(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../.studio/panel/host.mjs")
	if err != nil {
		t.Fatal(err)
	}
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := func(name string) string {
		t.Helper()
		path := filepath.Join(tmp, name)
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	bin, home, data := dir("bin"), dir("home"), dir("private")
	repo, granted := dir("项目 A"), dir("selected")
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "DSH_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+filepath.Dir(node))
	t.Setenv("NODE_OPTIONS", "--must-not-inherit")
	t.Setenv("SPECRUNE_BIN_APP", filepath.Join(home, "unknown"))
	// Worktree discovery needs a real executable on Windows. Run the peer in
	// TestMain on every platform instead of depending on a system Git install.
	git := filepath.Join(bin, "git")
	if runtime.GOOS == "windows" {
		git += ".exe"
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	peer, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(git, peer, 0700); err != nil {
		t.Fatal(err)
	}
	tree := dir("工作树")
	write(filepath.Join(tree, ".git"), "gitdir: ../项目 A/.git/worktrees/demo")
	stub := func(name, body string) {
		t.Helper()
		if runtime.GOOS == "windows" {
			write(filepath.Join(bin, name+".cmd"), "@exit /b 1")
			if name == "npx" {
				write(filepath.Join(dir("bin/node_modules/npm/bin"), "npx-cli.js"), body)
			} else {
				write(filepath.Join(dir("bin/node_modules/specrune/bin"), "specrune.js"), body)
			}
		} else {
			write(filepath.Join(bin, name), "#!/usr/bin/env node\n"+body)
		}
	}
	stub("specrune", `
const [command, sub, ref] = process.argv.slice(2)
if (command === "version") console.log("v0.18.0")
else if (command === "task" && sub === "show")
  console.log(JSON.stringify({dir:"draft",path:process.cwd()+"/.specrune/tasks/"+ref}))
else process.exitCode=1`)
	stub("npx", `process.exit(42)`)
	write(filepath.Join(dir("项目 A/.specrune"), "workflow.md"), "流程")
	write(filepath.Join(dir("项目 A/.specrune/tasks/archive/2026-12/draft"), "prd.md"), "归档需求")
	s := New(node, script, data)
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	call := func(method, path string) Reply {
		t.Helper()
		reply, err := s.Request(ctx, Request{Method: method, Path: "/specrune/" + path,
			Active: repo, Roots: []string{repo}, Grants: []string{granted}})
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	var projects struct {
		Active   string
		Projects []struct{ HasSpecrune bool }
	}
	list := call("GET", "projects")
	if err := json.Unmarshal(list.Result, &projects); err != nil || projects.Active != repo || len(projects.Projects) != 1 || !projects.Projects[0].HasSpecrune {
		t.Fatalf("registry: %s %v", list.Result, err)
	}
	if got := call("POST", "project/register?dir="+url.QueryEscape(granted)); !slices.Equal(got.Add, []string{granted}) {
		t.Fatalf("register: %+v", got)
	}
	if got := call("POST", "project/remove?dir="+url.QueryEscape(repo)); !slices.Equal(got.Remove, []string{repo}) {
		t.Fatalf("remove: %+v", got)
	}
	var inspection struct {
		Dir   string
		IsGit bool
	}
	inspected := call("GET", "project/inspect?dir="+url.QueryEscape(tree))
	if json.Unmarshal(inspected.Result, &inspection) != nil || !inspection.IsGit || inspection.Dir != tree {
		t.Fatalf("registered worktree: %s", inspected.Result)
	}
	if got := call("GET", "project/inspect?dir="+url.QueryEscape(dir("unrelated"))); !strings.Contains(string(got.Result), "未授权") {
		t.Fatalf("unregistered project: %s", got.Result)
	}
	if got := call("GET", "task?repo="+url.QueryEscape(repo)+"&ref=archive%2F2026-12%2Fdraft"); !strings.Contains(string(got.Result), "归档需求") {
		t.Fatalf("archived document: %s", got.Result)
	}
	call("POST", "ui-state?key=projects&value=%5B1%5D")
	if _, err := os.Stat(filepath.Join(data, "panel-state/specrune/state/ui-state.json")); err != nil {
		t.Fatal(err)
	}
	got := call("POST", "host?host=pi&verb=install&dry=1&pscope=1&dir="+url.QueryEscape(repo))
	var preview struct {
		OK  bool
		Out string
	}
	if json.Unmarshal(got.Result, &preview) != nil || !preview.OK ||
		!strings.Contains(preview.Out, repo) || !strings.Contains(preview.Out, filepath.Join(home, ".agents", "skills")) {
		t.Fatalf("installer preview: %s", got.Result)
	}
}
