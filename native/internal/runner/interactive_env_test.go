package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInteractiveTaskCLI(t *testing.T) {
	t.Setenv("SPECRUNE_BIN", "original")
	t.Setenv("SPECRUNE_REPO", "unrelated")
	t.Setenv("SPECRUNE_AUTO_UPDATE", "1")
	t.Setenv("SPECRUNE_CONTEXT_ID", "external")
	dir := t.TempDir()
	cli := clientScript(t, filepath.Join(dir, "本地 CLI"), "specrune")
	parentPath := os.Getenv("PATH")
	for _, host := range []string{"pi", "opencode", "codex", "dsh"} {
		for _, source := range []string{"", cli} {
			turn := Turn{Engine: host, SpecRuneCLI: source, Executable: filepath.Join(dir, host)}
			cmd := exec.Command(turn.Executable)
			cmd.Dir = t.TempDir()
			values := map[string]string{}
			env, err := interactiveEnv(cmd, turn)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range env {
				k, v, _ := strings.Cut(entry, "=")
				k = strings.ToUpper(k)
				if k != "PATH" && !strings.HasPrefix(k, "SPECRUNE_") {
					continue
				}
				if _, ok := values[k]; ok {
					t.Fatal("duplicate variable", k)
				}
				values[k] = v
			}
			if values["SPECRUNE_CONTEXT_ID"] != "" || os.Getenv("SPECRUNE_BIN") != "original" || os.Getenv("PATH") != parentPath {
				t.Fatal("unrelated session or parent environment changed")
			}
			clientPath := ClientSearchPath(turn.Executable, cmd.Dir)
			if source != "" && (host == "pi" || host == "opencode") {
				if values["PATH"] != filepath.Dir(cli)+string(os.PathListSeparator)+clientPath {
					t.Fatal("wrong task search path", host, values["PATH"])
				}
				if values["SPECRUNE_BIN"] != cli || values["SPECRUNE_AUTO_UPDATE"] != "0" || values["SPECRUNE_REPO"] != "" {
					t.Fatal("wrong task CLI", host)
				}
			} else if values["SPECRUNE_BIN"] != "original" || values["SPECRUNE_AUTO_UPDATE"] != "1" || values["PATH"] != clientPath {
				t.Fatal("changed standalone settings", host)
			}
		}
	}
}

func TestInteractiveTaskCLILookup(t *testing.T) {
	if scenario := os.Getenv("TEST_TASK_CLI_LOOKUP"); scenario != "" {
		if scenario == "no-external" {
			// ClientSearchPath also adds conventional install directories even
			// with an empty parent PATH. Require the first entry to work alone.
			first, _, _ := strings.Cut(os.Getenv("PATH"), string(os.PathListSeparator))
			t.Setenv("PATH", first)
		}
		got, err := exec.LookPath("specrune")
		if err != nil || got != os.Getenv("SPECRUNE_BIN") {
			t.Fatalf("bare specrune resolved to %q (%v), want %q", got, err, os.Getenv("SPECRUNE_BIN"))
		}
		return
	}
	cli := clientScript(t, filepath.Join(t.TempDir(), "本地 CLI"), "specrune")
	old := clientScript(t, t.TempDir(), "specrune")
	for _, host := range []string{"pi", "opencode"} {
		for name, path := range map[string]string{"legacy-first": filepath.Dir(old), "no-external": ""} {
			t.Run(host+"/"+name, func(t *testing.T) {
				t.Setenv("PATH", path)
				turn := Turn{Engine: host, SpecRuneCLI: cli, Executable: filepath.Join(t.TempDir(), host)}
				cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestInteractiveTaskCLILookup$")
				cmd.Dir = t.TempDir()
				env, err := interactiveEnv(cmd, turn)
				if err != nil {
					t.Fatal(err)
				}
				cmd.Env = append(env, "TEST_TASK_CLI_LOOKUP="+name)
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("child lookup: %v\n%s", err, output)
				}
			})
		}
	}
}

func TestInteractiveTaskCLIRejectsInvalidPath(t *testing.T) {
	dir, workspace := t.TempDir(), t.TempDir()
	turn := Turn{Engine: "pi", Executable: filepath.Join(dir, "pi")}
	cmd := exec.Command(turn.Executable)
	cmd.Dir = workspace
	t.Setenv("PATH", filepath.Dir(clientScript(t, t.TempDir(), "specrune")))
	for _, cli := range []string{
		"specrune",
		filepath.Join(dir, "specrune"),
		clientScript(t, workspace, "specrune"),
		clientScript(t, filepath.Join(dir, "bad"+string(os.PathListSeparator)+"path"), "specrune"),
	} {
		turn.SpecRuneCLI = cli
		if env, err := interactiveEnv(cmd, turn); err == nil || env != nil {
			t.Fatal("accepted invalid task CLI", cli)
		}
	}
}
