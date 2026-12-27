package studio

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// The temporary POSIX or npm-style launcher re-execs this binary. Keep the
// same stdin and stdout contract even on Windows without a Unix shell.
func TestMain(m *testing.M) {
	if os.Getenv("TEST_NATIVE_STUDIO_FIXTURE") != "" && len(os.Args) > 1 && os.Args[1] == "exec" {
		prompt, err := io.ReadAll(os.Stdin)
		if err != nil || os.WriteFile("request", prompt, 0600) != nil {
			os.Exit(1)
		}
		fmt.Println("fixture output")
		return
	}
	os.Exit(m.Run())
}

func testRunDocument(t *testing.T) workflow.Document {
	t.Helper()
	d := workflow.New("检查报告")
	d.Nodes = []workflow.Node{
		{ID: "q", Kind: workflow.Input, Name: "检查范围", Description: "填写路径", Prompt: "默认目录"},
		{ID: "first", Kind: workflow.Step, Name: "检查", Prompt: "列出变更", Pause: true},
		{ID: "last", Kind: workflow.Step, Name: "汇总", Prompt: "整理结果"},
	}
	for _, edge := range [][2]string{{"q", "first"}, {"first", "last"}} {
		if err := d.Connect(edge[0], edge[1]); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func TestRunPlanSnapshot(t *testing.T) {
	d := testRunDocument(t)
	p, err := prepareRun(&d)
	if err != nil {
		t.Fatal(err)
	}
	p.questions[0].Prompt = "本次目录"
	if d.Node("q").Prompt != "默认目录" || len(p.request.Steps) != 2 || p.request.Steps[0].ID != "first" || !p.request.Steps[0].Pause {
		t.Fatal("plan mutated editor or lost a pause", p)
	}
	if text := p.preview(); !strings.Contains(text, "本次目录") || !strings.Contains(text, "等用户确认") || !strings.Contains(text, "整理结果") {
		t.Fatal(text)
	}
	d.Node("last").Prompt = ""
	if _, err := prepareRun(&d); err == nil {
		t.Fatal("incomplete workflow accepted")
	}
}

func TestRunPlanDependencies(t *testing.T) {
	d := example()
	p, err := prepareRun(&d)
	if err != nil {
		t.Fatal(err)
	}
	steps := p.request.Steps
	if len(steps) != 4 || len(steps[0].DependsOn) != 0 || len(steps[1].DependsOn) != 1 || len(steps[2].DependsOn) != 1 || steps[1].DependsOn[0] != steps[0].ID || steps[2].DependsOn[0] != steps[0].ID {
		t.Fatal("unexpected branch dependencies", steps)
	}
	want := "依赖 " + steps[1].Name + "、" + steps[2].Name
	if p.dependencies(steps[3]) != want || !strings.Contains(p.preview(), want) {
		t.Fatal(p.preview())
	}
}

func testRunScreen(t *testing.T, width core.Points) (*app, *nsgotest.App) {
	t.Helper()
	l := library{Version: 1, Engine: "codex", Folder: t.TempDir()}
	l.insert(testRunDocument(t))
	var a *app
	screen := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		ui.SetAdapt(cx, ui.Adapt{Touch: ui.TouchAuto, Compact: ui.CompactAuto, System: ui.SystemAuto})
		a = newApp(cx, cx.Storage(), l)
		a.initRuns()
		return a.window()
	}, nsgotest.Size(width, 700), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true}))
	return a, screen
}

func TestRunCopyDoesNotExecute(t *testing.T) {
	a, screen := testRunScreen(t, 390)
	screen.Press("run")
	screen.Find("id:plan-dialog >> text:填写路径")
	screen.Clear("answer-q")
	screen.Type("answer-q", "src/测试")
	screen.Press("copy-plan")
	if !strings.Contains(screen.Clipboard, "src/测试") || a.activeJob() != nil {
		t.Fatal("copy must include the typed answer without launching")
	}
	screen.Press("run-cancel")
	if a.modal.Get() != "" || a.lib.doc().Node("q").Prompt != "默认目录" {
		t.Fatal("cancel changed the workflow")
	}
}

// The executable selected before pressing confirm is always a fixture in a
// fresh directory. Never talk to an installed client or to a model.
func TestRunControlsOffline(t *testing.T) {
	if !runner.Available() {
		t.Skip("desktop client execution unavailable")
	}
	path := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_NATIVE_STUDIO_FIXTURE", exe)
	cli := filepath.Join(path, "codex")
	script := "#!/bin/sh\nexec \"$TEST_NATIVE_STUDIO_FIXTURE\" \"$@\"\n"
	if runtime.GOOS == "windows" {
		cli += ".cmd"
		t.Setenv("PATHEXT", ".EXE;.CMD")
		script = "@\"%TEST_NATIVE_STUDIO_FIXTURE%\" %*\r\n"
	}
	if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", path)
	if exe, err := runner.Find("codex"); err != nil || exe != cli {
		t.Fatal("fixture not found", exe, err)
	}
	for _, tt := range []struct {
		action string
		width  core.Points
	}{{"continue", 1000}, {"stop", 390}} {
		t.Run(tt.action, func(t *testing.T) {
			a, screen := testRunScreen(t, tt.width)
			a.lib.Folder = ""
			if tt.action == "stop" {
				a.lib.Folder = filepath.Join(t.TempDir(), "no-longer-mounted")
			}
			screen.Press("run")
			if a.runs.plan.request.Executable != cli || a.activeJob() != nil {
				t.Fatal("refusing to launch unexpected client")
			}
			if len(screen.DirectoryPicks) != 0 || !screen.Find("run-confirm").Props.Disabled {
				t.Fatal("must preview before selecting a folder")
			}
			if tt.action == "stop" {
				screen.Find("id:plan-dialog >> text:工作区不可用")
			}
			screen.Find("id:plan-dialog >> text:依赖 检查范围")
			field := screen.Find("answer-q")
			screen.Clear("answer-q")
			screen.Type("answer-q", "edited-before-pick")
			for _, path := range []string{t.TempDir(), t.TempDir()} {
				screen.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: path}} }
				screen.Press("run-workspace")
				if screen.Find("answer-q") != field || !field.Focused || field.Text != "edited-before-pick" || screen.Find("run-confirm").Props.Disabled || a.runs.plan.request.Workspace != path || a.runs.plan.revision != a.revision.Get() {
					t.Fatalf("folder change disturbed the plan: %q, focus=%v, path=%q", field.Text, field.Focused, a.runs.plan.request.Workspace)
				}
			}
			screen.Press("run-confirm")
			screen.WaitFor("continue-run", 5*time.Second)
			screen.Find("text:fixture output")
			if a.runs.records[0].Steps[1].Status != "pending" {
				t.Fatal("skipped pause")
			}
			expected := "finished"
			if tt.action == "continue" {
				screen.Press("continue-run")
			} else {
				screen.Press("stop-run")
				screen.Answer(1)
				expected = "stopped"
			}
			screen.WaitUntil(5*time.Second, func() bool { return a.activeJob() == nil })
			if len(a.runs.records) != 1 || a.runs.records[0].Status != expected {
				t.Fatal(a.runs.records)
			}
			data, err := os.ReadFile(filepath.Join(a.lib.Folder, "request"))
			if err != nil || !strings.Contains(string(data), "edited-before-pick") {
				t.Fatal(string(data), err)
			}
			if tt.action == "stop" {
				screen.Press("history-back")
				screen.Press("history-" + a.runs.records[0].ID)
				screen.Find("output-first")
			}
		})
	}
}
