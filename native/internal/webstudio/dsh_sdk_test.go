//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

func fixtureSDK(program string, args []string) int {
	if slices.Equal(args, []string{"--profile", "sdk"}) {
		lines := bufio.NewScanner(os.Stdin)
		for lines.Scan() {
			var q struct {
				ID     int
				Method string
				Params map[string]any
			}
			if json.Unmarshal(lines.Bytes(), &q) != nil || q.Params == nil || len(q.Params) != 0 {
				return 99
			}
			if q.Method == "shutdown" {
				fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{}}`+"\n", q.ID)
				return 0
			}
			message := map[string]string{
				"session/wait":                  "session/wait requires a sessionId string",
				"session/resume":                "session/resume requires a non-empty sessionId string",
				"session/working-directory/get": "working-directory requests require a non-empty sessionId",
			}[q.Method]
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-32603,"message":%q}}`+"\n", q.ID, message)
		}
		return 99
	}
	if !slices.Equal(args, []string{"--profile", "sdk", "--dump-config"}) {
		return 99
	}
	data, err := os.ReadFile(program + ".sdk")
	switch {
	case os.IsNotExist(err):
		fmt.Print(sdkFixture)
	case err != nil:
		return 1
	case string(data) == "timeout":
		time.Sleep(10 * time.Second)
		return 1
	case string(data) == "error":
		fmt.Println("PRIVATE-CONTENT")
		fmt.Fprintln(os.Stderr, "PRIVATE-CONTENT")
		return 1
	default:
		fmt.Print(string(data))
	}
	return 0
}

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
	t.Setenv("DSH_HOME", t.TempDir())
	c := clientHarness(t)
	dir := t.TempDir()
	program := fixtureClient(t, dir, "用户 配置 & (%TEMP%)! custom-dsh")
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
	setDump := func(content string) {
		t.Helper()
		if err := os.WriteFile(program+".sdk", []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := read("{}"); got["model"] != "family/local.model-1" || got["provider"] != "test-company" || got["source"] != "sdk" {
		t.Fatal(got)
	}
	if _, err := c.command(t, "studio_sdk", `{"model":"explicit","provider":""}`); err == nil {
		t.Fatal("accepted partial override")
	}
	setDump("error")
	if got := read(`{"model":"my-model","provider":"my-provider"}`); got["model"] != "my-model" || got["source"] != "override" {
		t.Fatal(got)
	}
	if got := read(`{"model":"","provider":""}`); got["model"] != "" || got["provider"] != "" || got["sdkError"] == "" {
		t.Fatal("must not silently use another provider", got)
	}
	setDump(strings.Replace(sdkFixture, "test-company", "new-provider", 1))
	if got := read("{}"); got["provider"] != "new-provider" || got["source"] != "sdk" {
		t.Fatal(got)
	}
	// Never probe a workspace program, even when the PATH exposes one.
	client := c.window.client("dsh")
	if _, err := (sdkModel{}).resolve(t.Context(), dir, client); err == nil {
		t.Fatal("accepted a project executable")
	}
	setDump("timeout")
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
	if _, err := runner.ResolveDSHSDK(t.Context(), c.window.client("dsh").Path, "", true, true); err != nil {
		t.Fatal(err)
	}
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

func TestSDKSnapshotOnlyCopiesSelectedConfig(t *testing.T) {
	src, dest, pkg := t.TempDir(), t.TempDir(), t.TempDir()
	const dir = "profiles/sdk"
	const linked = dir + "/node_modules/@test/linked"
	const manifest = `{"dsh":{"profile":{"bundles":["@test/linked","@deepseek-ai/dsh-sdk-app"]}}}`
	const bundle = `{"dsh":{"bundle":{"patch":["./model.yaml","./second.yml"]}}}`
	bindingFile(t, filepath.Join(src, dir, "package.json"), manifest)
	bindingFile(t, filepath.Join(src, "cordis.patch.yml"), "root")
	bindingFile(t, filepath.Join(src, dir, "cordis.patch.yml"), "profile")
	bindingFile(t, filepath.Join(src, dir, "cordis.yml"), "must not copy")
	bindingFile(t, filepath.Join(src, "sessions/session"), "must not copy")
	bindingFile(t, filepath.Join(pkg, "package.json"), bundle)
	bindingFile(t, filepath.Join(pkg, "model.yaml"), "linked")
	bindingFile(t, filepath.Join(pkg, "second.yml"), "second")
	bindingFile(t, filepath.Join(pkg, "plugin.js"), "must not copy")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(src, linked)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(pkg, filepath.Join(src, linked)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := snapshotSDKConfig(src, dest); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"cordis.patch.yml": "root", dir + "/cordis.patch.yml": "profile", dir + "/package.json": manifest,
		linked + "/package.json": bundle, linked + "/model.yaml": "linked", linked + "/second.yml": "second",
	} {
		data, err := os.ReadFile(filepath.Join(dest, path))
		if err != nil || string(data) != want {
			t.Fatal(path, err)
		}
	}
	for _, path := range []string{dir + "/cordis.yml", "sessions", linked + "/plugin.js"} {
		if _, err := os.Lstat(filepath.Join(dest, path)); !os.IsNotExist(err) {
			t.Fatal("copied non-profile data", path, err)
		}
	}
	bindingFile(t, filepath.Join(pkg, "package.json"), `{"dsh":{"bundle":{"patch":"../PRIVATE"}}}`)
	if err := snapshotSDKConfig(src, t.TempDir()); err != errSDKDefaults {
		t.Fatal("accepted a patch outside its package", err)
	}
}

func TestDSHPlanResumeRequirements(t *testing.T) {
	p := executionPlan{managed: &managementRequest{Implement: participant{Host: "dsh"}, Origin: participant{Host: "codex", Session: "original"}}}
	if p.needsDSHResume() {
		t.Fatal("required resume for a new DSH session")
	}
	p.managed.MaxRepairs = 1
	if !p.needsDSHResume() {
		t.Fatal("ignored a potential DSH repair")
	}
	p.managed.MaxRepairs = 0
	p.managed.Review = participant{Host: "dsh", Session: "review"}
	if !p.needsDSHResume() {
		t.Fatal("ignored the later DSH reviewer's session")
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
	program := fixtureClient(t, t.TempDir(), "dsh")
	clients, alert, err := planClients(t.Context(), &plan, map[string]clientInfo{"dsh": {Host: "dsh", Available: true, Path: program}}, current)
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
