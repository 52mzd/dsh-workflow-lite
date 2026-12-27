package runner

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func isolatedWindowsDesktop(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "本地 数据 & (%TEMP%)!")
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("APPDATA", filepath.Join(root, "Roaming"))
	t.Setenv("ProgramFiles", filepath.Join(root, "Program Files"))
	t.Setenv("PATH", filepath.Join(os.Getenv("SystemRoot"), "System32"))
	t.Setenv("PATHEXT", ".EXE;.CMD;.BAT")
	RefreshClients()
	t.Cleanup(RefreshClients)
	return root
}

func windowsClient(t *testing.T, path string, gui bool) string {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	if gui {
		data[binary.LittleEndian.Uint32(data[60:])+92] = 2
	}
	return writeClientFile(t, path, string(data))
}

func TestWindowsCodexDesktopDiscovery(t *testing.T) {
	root := isolatedWindowsDesktop(t)
	store := filepath.Join(root, "OpenAI.Codex_1.0.0.0_x64__2p2nqsd0c76g0")
	gui := windowsClient(t, filepath.Join(store, "app/Codex.exe"), true)
	t.Setenv("PATH", filepath.Dir(gui))
	if _, err := Resolve("codex", gui); !errors.Is(err, errClientGUI) {
		t.Fatal("accepted desktop GUI as a CLI", err)
	}
	registered := func(string) []desktopClient { return []desktopClient{storeCodex(store)} }
	search := newClientSearch("")
	if exe, err := search.find("codex", desktopClients, registered); err == nil || exe != "" {
		t.Fatal("accepted Store app with no usable CLI", exe, err)
	}
	bundled := windowsClient(t, filepath.Join(store, "app/resources/codex.exe"), false)
	if exe, err := search.find("codex", desktopClients, registered); err != nil || exe != bundled {
		t.Fatal(exe, err)
	}
	t.Setenv("TEST_NATIVE_RUNNER_FIXTURE", "codex")
	var output string
	if err := invoke(t.Context(), Request{Engine: "codex", Executable: bundled, Workspace: t.TempDir()}, "test", func(s string) { output = s }); err != nil || output != "test" {
		t.Fatal(output, err)
	}
	standalone := windowsClient(t, filepath.Join(root, "Programs/OpenAI/Codex/bin/codex.exe"), false)
	if exe, err := Find("codex"); err != nil || exe != standalone {
		t.Fatal(exe, err)
	}
}

func TestWindowsPrivateCodexRefresh(t *testing.T) {
	bin := filepath.Join(isolatedWindowsDesktop(t), "OpenAI/Codex/bin")
	older := windowsClient(t, filepath.Join(bin, "d664d99528113e03/codex.exe"), false)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Dir(older), old, old); err != nil {
		t.Fatal(err)
	}
	windowsClient(t, filepath.Join(bin, ".staging-f03e20439e535547/codex.exe"), false)
	if exe, err := Find("codex"); err != nil || exe != older {
		t.Fatal(exe, err)
	}
	newer := windowsClient(t, filepath.Join(bin, "b99306303521e97e/codex.exe"), false)
	if exe, err := Find("codex"); err != nil || exe != older {
		t.Fatal("rescanned versions during polling", exe, err)
	}
	RefreshClients()
	if exe, err := Find("codex"); err != nil || exe != newer {
		t.Fatal("did not reload installed versions", exe, err)
	}
	if err := os.Remove(newer); err != nil {
		t.Fatal(err)
	}
	if exe, err := Find("codex"); err != nil || exe != older {
		t.Fatal("retained missing CLI", exe, err)
	}
}

func TestWindowsDSHDesktopDiscoveryAndNpm(t *testing.T) {
	root := isolatedWindowsDesktop(t)
	dir := filepath.Join(root, "自选目录", "DeepSeek Harness")
	registered := func(string) []desktopClient { return []desktopClient{dshDesktop(dir)} }
	path := clientScript(t, filepath.Join(dir, "resources/runtime/cli/bin"), "dsh")
	search := newClientSearch("")
	if exe, err := search.find("dsh", desktopClients, registered); err != nil || exe != path {
		t.Fatal(exe, err)
	}
	launcher := clientScript(t, filepath.Join(root, "Programs/DeepSeek Harness/resources/runtime/cli/bin"), "dsh")
	if exe, err := Find("dsh"); err != nil || exe != launcher {
		t.Fatal(exe, err)
	}
	npm := filepath.Join(os.Getenv("APPDATA"), "npm")
	shim := writeClientFile(t, filepath.Join(npm, "dsh.cmd"), "@node \"%~dp0\\node_modules\\@deepseek-ai\\dsh\\lib\\bin.js\" %*\r\n")
	clientScript(t, npm, "node")
	if _, err := Resolve("dsh", shim); err == nil {
		t.Fatal("accepted a broken npm shim")
	}
	writeClientFile(t, filepath.Join(npm, "node_modules/@deepseek-ai/dsh/lib/bin.js"), "// entry")
	if exe, err := Find("dsh"); err != nil || exe != shim {
		t.Fatal(exe, err)
	}
}
