//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Exercise the real process boundary with the same fixture on every desktop.
// On Windows the .cmd wrapper also exercises the npm launcher path.
func fixtureClient(t *testing.T, dir, name string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The SDK probe deliberately drops inherited test variables too.
	path := filepath.Join(dir, name)
	cmd := "#!/bin/sh\nexec '" + strings.ReplaceAll(exe, "'", "'\\''") + "' -test.run=TestFixtureClient -- \"$0\" \"$@\"\n"
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".EXE;.CMD")
		path += ".cmd"
		cmd = "@\"" + strings.ReplaceAll(exe, "%", "%%") + "\" -test.run=TestFixtureClient -- \"%~f0\" %*\r\n"
	}
	if err := os.WriteFile(path, []byte(cmd), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFixtureClient(t *testing.T) {
	if len(os.Args) < 5 || os.Args[2] != "--" {
		return
	}
	// The caller reads stdout as protocol data; omit the Go test report.
	os.Exit(runFixtureClient(os.Args[4:]))
}

func runFixtureClient(args []string) int {
	switch args[0] {
	case "exec":
		if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
			return 1
		}
		fmt.Println("fixture", strings.Join(args, " "))
		return 0
	case "--profile":
		if slices.Equal(args, []string{"--profile", "sdk", "--dump-config"}) && fixtureDSHBundle() {
			return 0
		}
		return fixtureSDK(os.Args[3], args)
	case "plugin":
		return fixturePlugin(args)
	case "task", "context":
		return fixtureSpec(args)
	}
	return 1
}

func fixturePlugin(args []string) int {
	if len(args) < 5 || args[1] != "--profile" {
		return 43
	}
	dir := os.Getenv("TEST_EXPECT_CWD")
	if args[3] == "add" {
		dir = os.Getenv("TEST_EXPECT_PACKAGE")
	}
	cwd, err := os.Stat(".")
	want, statErr := os.Stat(dir)
	if err != nil || statErr != nil || !os.SameFile(cwd, want) || os.Getenv("DSH_HOME") != os.Getenv("TEST_EXPECT_HOME") {
		return 41
	}
	if _, ok := os.LookupEnv("NODE_OPTIONS"); ok || os.Getenv("GIT_TERMINAL_PROMPT") != "0" {
		return 42
	}
	if os.Getenv("PNPM_CONFIG_OFFLINE") != "true" || os.Getenv("npm_config_offline") != "true" ||
		os.Getenv("COREPACK_ENABLE_NETWORK") != "0" || os.Getenv("PNPM_CONFIG_IGNORE_SCRIPTS") != "true" {
		return 43
	}
	switch args[2] {
	case "unchanged":
		return 0
	case "test-box", "unselected", "broken", "independent", "interrupted":
		return fixtureDSHChange(args[2], args[3:])
	default:
		fmt.Fprintln(os.Stderr, "private log")
		return 44
	}
}

func fixtureSpec(args []string) int {
	for _, key := range []string{"DSH_SESSION_ID", "CODEX_THREAD_ID", "SPECRUNE_CONTEXT_ID"} {
		if os.Getenv(key) != "" {
			return 1
		}
	}
	const dir = ".specrune/tasks/demo"
	switch {
	case slices.Equal(args, []string{"task", "validate", dir, "--json", "--repo", "."}):
		if value := os.Getenv("TEST_VALIDATION"); value != "" {
			fmt.Println(value)
			if os.Getenv("TEST_INVALID") == "yes" {
				return 1
			}
		} else {
			fmt.Println(`{"ok":true,"problems":null}`)
		}
	case slices.Equal(args, []string{"task", "start", "--repo", ".", "--json", "--context-key", "dsh_local", dir}):
		const sessions = ".specrune/.runtime/sessions"
		if os.MkdirAll(sessions, 0700) != nil || os.WriteFile(sessions+"/dsh_local.json", []byte(`{"current_task":".specrune/tasks/demo"}`), 0600) != nil {
			return 1
		}
		fmt.Println(`{"taskRef":".specrune/tasks/demo","degraded":false}`)
	case slices.Equal(args, []string{"context", "compile", "--repo", ".", "--role", "check", "--task", dir}):
		fmt.Println(`{"task":".specrune/tasks/demo","role":"check","context":"the task","warnings":["warning"]}`)
	default:
		return 1
	}
	if _, err := os.Stat("replace"); err == nil {
		const before = ".specrune/tasks/before"
		if os.Rename(dir, before) != nil || os.CopyFS(dir, os.DirFS(before)) != nil {
			return 1
		}
	}
	return 0
}
