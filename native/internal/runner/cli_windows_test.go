package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsBatchAcceptsProtocolArgumentsOnly(t *testing.T) {
	shim := filepath.Join(t.TempDir(), "cli.cmd")
	for _, bad := range []string{"a&b", "%variable%", "a|b", "a>b", "a<b", "a!b", "a^b", "a\"b", "a\nb"} {
		if _, err := ClientCommand(t.Context(), shim, "--profile", bad); err == nil {
			t.Errorf("accepted shell syntax %q", bad)
		}
	}
	if _, err := ClientCommand(t.Context(), "relative.cmd", "--profile", "sdk"); err == nil {
		t.Fatal("accepted relative launcher")
	}
	if _, err := ClientCommand(t.Context(), shim, "plugin", "--profile", "本地开发-1", "add", "specrune-dsh-host"); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsNpmLauncherWithMinimalPath(t *testing.T) {
	root, workspace := t.TempDir(), t.TempDir()
	t.Setenv("PATH", filepath.Join(os.Getenv("SystemRoot"), "System32"))
	t.Setenv("PATHEXT", ".EXE;.CMD")
	t.Setenv("APPDATA", filepath.Join(root, "用户 配置 & (%TEMP%)!"))
	t.Setenv("ProgramFiles", filepath.Join(root, "程序 文件"))
	t.Setenv("LOCALAPPDATA", filepath.Join(root, "本地 数据"))
	write := func(path, script string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(script+"\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	launcher := filepath.Join(os.Getenv("APPDATA"), "npm", "dsh.cmd")
	write(launcher, "@node %*")
	write(filepath.Join(os.Getenv("ProgramFiles"), "nodejs", "node.cmd"), "@echo %*")
	exe, err := Resolve("dsh", "")
	if err != nil || exe != launcher {
		t.Fatal(exe, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var result string
	err = invoke(ctx, Request{Engine: "dsh", Executable: exe, Workspace: workspace}, "hello", func(s string) { result = s })
	if err != nil || result != "--profile headless --permission-mode read-only -" {
		t.Fatal(result, err)
	}
	checkSDK := func(want string) {
		t.Helper()
		cmd, err := ClientCommand(ctx, exe, "--profile", "sdk")
		if err != nil {
			t.Fatal(err)
		}
		cmd.Dir = workspace
		cmd.Env, err = interactiveEnv(cmd, Turn{Executable: exe})
		if err != nil {
			t.Fatal(err)
		}
		prepare(cmd)
		if out, err := cmd.Output(); err != nil || strings.TrimSpace(string(out)) != want {
			t.Fatal(string(out), err)
		}
	}
	write(filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "nodejs", "node.cmd"), "@echo local %*")
	checkSDK("local --profile sdk")
	custom := filepath.Join(root, "已有 路径")
	write(filepath.Join(custom, "node.cmd"), "@echo custom %*")
	t.Setenv("PATH", custom+";"+os.Getenv("PATH"))
	checkSDK("custom --profile sdk")
}
