package runner

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRelayProgramsKeepSeparateDiscoveryAndCapabilities(t *testing.T) {
	bin, project := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	for _, name := range []string{"codex", "dsh", "pi", "opencode"} {
		want := clientScript(t, bin, name)
		got, err := ResolveForWorkspace(name, "", project)
		if err != nil || got != want {
			t.Fatalf("%s: %q %v", name, got, err)
		}
	}
	for _, name := range []string{"pi", "opencode"} {
		if got := append(desktopClients(name), registeredClients(name)...); len(got) != 0 {
			t.Fatalf("wrong native application fallback for %s: %v", name, got)
		}
		if _, err := ResolveForWorkspace(name, clientScript(t, project, name), project); err == nil {
			t.Fatal("loaded project program", name)
		}
		if _, err := ResolveForWorkspace(name, filepath.Join(project, "gone"), project); err == nil {
			t.Fatal("ignored manual selection", name)
		}
		if _, err := Start(Request{Engine: name, Workspace: project, HistoryDir: t.TempDir(), Steps: []Step{{Prompt: "test"}}}, nil); err == nil {
			t.Fatal("enabled headless command", name)
		}
		for _, model := range []string{"", "example/model-1", "example/local/org/model:32b"} {
			if err := ValidateModel(name, model); err != nil {
				t.Fatal(name, model, err)
			}
		}
		for _, model := range []string{"bad", "/model", "provider/", "a//b", "a/--opt", "bad name", "foo/bar\nbaz"} {
			if ValidateModel(name, model) == nil {
				t.Error("accepted invalid model", name, model)
			}
		}
	}
	if _, err := ResolveForWorkspace("claude", clientScript(t, bin, "claude"), project); err == nil {
		t.Fatal("unsupported client accepted")
	}
}

func TestOpenCodeUserInstallFoundWithoutShell(t *testing.T) {
	home := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	} else {
		t.Setenv("HOME", home)
	}
	t.Setenv("PATH", t.TempDir())
	want := clientScript(t, filepath.Join(home, ".opencode", "bin"), "opencode")
	if _, err := os.Stat(want); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveForWorkspace("opencode", "", t.TempDir()); err != nil || got != want {
		t.Fatalf("%q %v", got, err)
	}
}
