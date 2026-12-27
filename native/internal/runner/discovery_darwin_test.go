package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMacDesktopClientsWithMinimalPath(t *testing.T) {
	home := filepath.Join(t.TempDir(), "本机 用户")
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")
	search := newClientSearch("")
	search.paths = filepath.SplitList(os.Getenv("PATH")) // exclude installed Homebrew clients
	apps := filepath.Join(home, "Applications")
	clientScript(t, filepath.Join(apps, "ChatGPT.app/Contents/MacOS"), "ChatGPT")
	for _, c := range []struct{ host, dir string }{
		{"codex", "Codex.app/Contents/Resources"},
		{"codex", "ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS"},
		{"dsh", "DeepSeek Harness.app/Contents/Resources/runtime/cli/bin"},
	} {
		expected := clientScript(t, filepath.Join(apps, c.dir), c.host)
		got, err := search.find(c.host, desktopClients)
		if err != nil || got != expected {
			t.Fatal(got, err)
		}
		cmd, err := ClientCommand(t.Context(), got, "--version")
		if err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(cmd.Environ(), "PATH="+ClientSearchPath(got, ""))
		if out, err := cmd.Output(); err != nil || string(out) != "fixture --version\n" {
			t.Fatal(string(out), err)
		}
	}
}
