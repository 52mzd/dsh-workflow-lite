//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

const sdkFixture = `# unrelated plugins and dynamic settings must be ignored
- id: llm
  config:
    provider: other
    model: unrelated
    apiKey: !!js process.env.API_KEY
- id: agent-default-model
  name: '@deepseek-ai/dsh-agent-default-model'
  config:
    provider: test-company
    model: "family/local.model-1"
`

func TestSDKParserOnlyUsesActiveLiteralPair(t *testing.T) {
	want := sdkModel{Model: "family/local.model-1", Provider: "test-company"}
	if got, err := parseSDKModel([]byte(sdkFixture)); err != nil || got != want {
		t.Fatal(got, err)
	}
	for _, invalid := range []string{
		sdkFixture + sdkFixture,
		sdkFixture + "---\n" + sdkFixture,
		strings.Replace(sdkFixture, "agent-default-model", "another-plugin", 1),
		strings.Replace(sdkFixture, "  name:", "  disabled: true\n  name:", 1),
		strings.Replace(sdkFixture, "@deepseek-ai/dsh-agent-default-model", "third-party", 1),
		strings.Replace(sdkFixture, "test-company", "!!js expression", 1),
		strings.Replace(sdkFixture, "test-company", "", 1),
		strings.Replace(sdkFixture, "test-company", "--invalid", 1),
		"not a config: [PRIVATE-CONTENT",
	} {
		if got, err := parseSDKModel([]byte(invalid)); err != errSDKDefaults || got != (sdkModel{}) {
			t.Fatal("accepted invalid defaults or exposed diagnostics", got, err)
		}
	}
}

func TestSDKDetectOverrideAndReset(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable fixture")
	}
	c := clientHarness(t)
	dir := t.TempDir()
	program := filepath.Join(dir, "custom-dsh")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(program, []byte("#!/bin/sh\n[ \"$*\" = '--profile sdk --dump-config' ] || exit 99\n"+text+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.window.cx.Storage().SetItem(clientPathKey("dsh"), program); err != nil {
		t.Fatal(err)
	}
	read := func(args string) map[string]string {
		t.Helper()
		v, err := c.command(t, "studio_sdk", args)
		if err != nil {
			t.Fatal(err)
		}
		got := v.(map[string]string)
		if strings.Contains(fmt.Sprint(got), "PRIVATE-CONTENT") {
			t.Fatal("private diagnostic disclosed")
		}
		return got
	}
	write("cat <<'YAML'\n" + sdkFixture + "YAML")
	if got := read("{}"); got["model"] != "family/local.model-1" || got["provider"] != "test-company" || got["source"] != "sdk" {
		t.Fatal(got)
	}
	if _, err := c.command(t, "studio_sdk", `{"model":"explicit","provider":""}`); err == nil {
		t.Fatal("accepted partial override")
	}
	write("echo PRIVATE-CONTENT; echo PRIVATE-CONTENT >&2; exit 1")
	if got := read(`{"model":"my-model","provider":"my-provider"}`); got["model"] != "my-model" || got["source"] != "override" {
		t.Fatal(got)
	}
	if got := read(`{"model":"","provider":""}`); got["model"] != "" || got["provider"] != "" || got["sdkError"] == "" {
		t.Fatal("must not silently use another provider", got)
	}
	write("cat <<'YAML'\n" + strings.Replace(sdkFixture, "test-company", "new-provider", 1) + "YAML")
	if got := read("{}"); got["provider"] != "new-provider" || got["source"] != "sdk" {
		t.Fatal(got)
	}
	// Never probe a workspace program, even when the PATH exposes one.
	client := c.window.client("dsh")
	if _, err := (sdkModel{}).resolve(t.Context(), dir, client); err == nil {
		t.Fatal("accepted a project executable")
	}
	write("sleep 10")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := (sdkModel{}).resolve(ctx, "", client); err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatal("probe deadline was ignored", err)
	}
}

func TestInstalledSDKDefaults(t *testing.T) {
	if os.Getenv("WL_REAL_DSH_DEFAULTS") != "1" {
		t.Skip("requires local DSH CLI and SDK profile")
	}
	c := clientHarness(t)
	got, err := c.command(t, "studio_sdk", "{}")
	if err != nil {
		t.Fatal(err)
	}
	sdk := got.(map[string]string)
	if sdk["source"] != "sdk" || sdk["provider"] == "" || sdk["model"] == "" || sdk["sdkError"] != "" {
		t.Fatal("SDK default model not detected")
	}
	if want := os.Getenv("WL_EXPECT_DSH_PROFILE"); want != "" && sdk["provider"]+"/"+sdk["model"] != want {
		t.Fatal("unexpected SDK model selection")
	}
}

func TestResumeDSHFromBeforeModelRecording(t *testing.T) {
	original := runner.Result{Name: "Review", Role: "check", Host: "dsh", Session: "session-1"}
	report := runner.Run{Name: "Legacy", WorkspaceID: "workspace", Status: "finished", Steps: []runner.Result{original}}
	step, err := recordedStep(report, 0, "workspace")
	if err != nil {
		t.Fatal(err)
	}
	plan := executionPlan{original: &step, continuing: &continuation{}, planInput: planInput{Stages: []stage{{Host: "dsh"}}}}
	current := sdkModel{Provider: "company", Model: "family/default"}
	clients, alert, err := planClients(t.Context(), &plan, map[string]clientInfo{"dsh": {Host: "dsh", Available: true}}, current)
	if err != nil || clients["dsh"].Model != current.Model || clients["dsh"].Provider != current.Provider || !strings.Contains(alert.Message, "使用当前模型设置") {
		t.Fatalf("resume model=%+v alert=%q err=%v", clients, alert.Message, err)
	}
	for _, bad := range []sdkModel{{Provider: "company"}, {Model: "family/model"}} {
		report.Steps[0].Model, report.Steps[0].Provider = bad.Model, bad.Provider
		if _, err := recordedStep(report, 0, "workspace"); err == nil {
			t.Fatal("accepted partial model settings")
		}
	}
}
