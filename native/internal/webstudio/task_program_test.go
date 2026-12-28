//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

func TestTaskProgramSource(t *testing.T) {
	ws, entry := bindingProject(t)
	base := t.TempDir()
	tools := newStudioTools(paths{ui: filepath.Join(base, "ui"), data: t.TempDir()})
	w := &Window{tools: tools}
	w.useWorkspace(ws)
	dir := t.TempDir()
	first := fixtureClient(t, dir, "specrune")
	t.Setenv("PATH", dir)
	ctx := t.Context()
	program, err := ws.taskProgram(ctx)
	if err != nil || program.exe != first || program.bundled {
		t.Fatal("no optional kit", program, err)
	}
	// Neither a broken kit nor a changed PATH can inherit the first approval.
	marker := filepath.Join(base, "panel", "hostkit", "receipt-version")
	bindingFile(t, marker, hostkit.ReceiptVersion())
	if _, err := ws.taskPrompt(ctx, entry, "check"); err == nil {
		t.Fatal("incomplete kit fell back to PATH")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	replacement := t.TempDir()
	fixtureClient(t, replacement, "specrune")
	t.Setenv("PATH", replacement)
	if err := ws.bindTask(ctx, entry, "dsh", "session-local"); err == nil || !strings.Contains(err.Error(), "CLI 已变化") {
		t.Fatal("executable change", err)
	}
	if b, err := ws.pointer("dsh", "session-local"); err != nil || b.Ref != "" {
		t.Fatal("changed CLI wrote a pointer", err)
	}
	t.Setenv("PATH", dir)
	if err := os.Rename(first, first+".old"); err != nil {
		t.Fatal(err)
	}
	fixtureClient(t, dir, "specrune")
	if _, err = ws.taskProgram(ctx); err == nil {
		t.Fatal("replacement in place accepted")
	}
	if _, err = specProgram(ws.path, fixtureClient(t, ws.path, "specrune")); err == nil {
		t.Fatal("project binary selected")
	}
}

// The test deliberately puts a functional but incompatible CLI on PATH.
// Only the application's verified CLI can create compatible task identities.
func TestPackagedTaskBindingAndFollow(t *testing.T) {
	panelDir := os.Getenv("WL_TEST_ENHANCED_PANEL")
	if panelDir == "" {
		t.Skip("set WL_TEST_ENHANCED_PANEL to the staged enhanced panel")
	}
	if !filepath.IsAbs(panelDir) {
		t.Fatal("absolute panel path required")
	}
	ws, entry := bindingProject(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := t.TempDir()
	fixtureClient(t, dir, "specrune")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SPECRUNE_CONTEXT_ID", "pi_other")
	t.Setenv("SPECRUNE_REPO", t.TempDir())
	write := func(name, text string) { bindingFile(t, filepath.Join(ws.path, ".specrune", name), text) }
	write(".developer", "name=fixture\n")
	write("workflow.md", "# Workflow\n")
	write("spec/index.md", "# Packaged task instructions\n")
	for _, role := range []string{"implement", "check"} {
		write("tasks/demo/"+role+".jsonl", `{"file":".specrune/spec/index.md","reason":"Fixture"}`+"\n")
	}
	w := &Window{tools: &studioTools{kit: hostkit.New(panelDir, t.TempDir())}}
	w.useWorkspace(ws)
	ctx := t.Context()
	program, err := ws.taskProgram(ctx)
	if err != nil || !program.bundled {
		t.Fatal("expected enhanced task CLI", err)
	}
	plan := executionPlan{program: program, planInput: planInput{Task: entry.ID, Stages: []stage{{Host: "pi"}, {Host: "opencode"}, {Host: "codex"}, {Host: "dsh"}}}}
	relay := plan.build(ws, t.TempDir(), nil, nil)
	for index, stage := range relay.Stages {
		if (stage.Turn.SpecRuneCLI == program.exe) != (index < 2) {
			t.Fatal("receipt CLI assigned to wrong client", stage.Turn.Engine)
		}
	}
	reader := w.tools.receiptReader()
	defer reader.Close()
	feed := follow.NewObservedFeed(reader)
	if block, err := ws.taskPrompt(ctx, entry, "check"); err != nil || !strings.Contains(block, "Packaged task instructions") {
		t.Fatalf("compile %q %v", block, err)
	}
	for _, host := range []string{"pi", "opencode"} {
		key := host + "_fixture"
		if err := ws.bindTask(ctx, entry, host, "fixture"); err != nil {
			t.Fatal(host, err)
		}
		if _, ok := feed.LiveBindings(ws.path, []string{key})[key]; ok {
			t.Fatal("binding alone selected", host)
		}
		body, err := json.Marshal(map[string]any{"id": 1, "method": "workflow.record", "params": map[string]string{"repoRoot": ws.path, "contextKey": key, "kind": "active"}})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, program.exe, "hook-serve")
		cmd.Dir = ws.path
		cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "SPECRUNE_AUTO_UPDATE=0"}
		cmd.Stdin = strings.NewReader(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body))
		out, err := cmd.Output()
		if err != nil || bytes.Contains(out, []byte(`"error"`)) {
			t.Fatalf("%s heartbeat %s, %v", host, out, err)
		}
		if selected := feed.LiveBindings(ws.path, []string{key})[key]; selected.Generation != entry.Generation || selected.Ref != entry.Ref {
			t.Fatal("failed to follow new " + host + " binding")
		}
	}
	if got := feed.LiveBindings(ws.path, []string{"pi_fixture", "opencode_fixture", "pi_other"}); len(got) != 2 {
		t.Fatalf("wrong active sessions: %d", len(got))
	}
}
