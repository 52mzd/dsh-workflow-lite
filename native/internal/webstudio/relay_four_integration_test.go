//go:build upstream && ((darwin && !ios) || (linux && !android))

package webstudio

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner/testclient"
)

// Exercise the Responses API through the installed Codex app-server. Its
// only provider and the SDK's only model are disposable loopback fixtures.
func fixtureResponses(t *testing.T, answer string) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/responses" {
			http.NotFound(w, r)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil || !json.Valid(raw) {
			http.Error(w, "invalid request", 400)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		item := map[string]any{"id": "msg_relay", "type": "message", "status": "completed", "role": "assistant", "content": []any{map[string]string{"type": "output_text", "text": answer}}}
		for _, frame := range []any{
			map[string]any{"type": "response.created", "response": map[string]string{"id": "resp_relay", "status": "in_progress"}},
			map[string]any{"type": "response.output_item.done", "output_index": 0, "item": item},
			map[string]any{"type": "response.completed", "response": map[string]any{"id": "resp_relay", "status": "completed", "output": []any{item}}},
		} {
			data, _ := json.Marshal(frame)
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
	}))
	t.Cleanup(srv.Close)
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	bindingFile(t, filepath.Join(home, "config.toml"), `model = "mock"
model_provider = "relay"
check_for_update_on_startup = false
[model_providers.relay]
name = "Local fixture"
base_url = "`+srv.URL+`/v1"
wire_api = "responses"
requires_openai_auth = false
supports_websockets = false
`)
	return &calls
}

func TestInstalledFourClientRelay(t *testing.T) {
	panel := os.Getenv("WL_TEST_RELAY_PANEL")
	paths := map[string]string{"codex": os.Getenv("WL_TEST_CODEX"), "dsh": os.Getenv("WL_REAL_DSH_PLUGIN"), "pi": os.Getenv("WL_TEST_PI"), "opencode": os.Getenv("WL_TEST_OPENCODE")}
	if !filepath.IsAbs(panel) {
		t.Skip("set WL_TEST_RELAY_PANEL for the isolated SDK")
	}
	for k, p := range paths {
		if !filepath.IsAbs(p) {
			t.Skip("set absolute path for " + k)
		}
	}
	testclient.Isolate(t)
	ws, entry := bindingProject(t)
	t.Setenv("WL_REAL_DSH_PLUGIN", paths["dsh"])
	t.Setenv("WL_DSH_PLUGIN_PANEL", panel)
	t.Setenv("DSH_TELEMETRY_DISABLED", "1")
	t.Setenv("MOCK_LLM_KEY", "fixture")
	sdk := installBridgeSDK(t)
	m := testclient.New(t)
	sdk.localModel(t, m.BaseURL())
	t.Setenv("SPECRUNE_BIN_APP", sdk.cli)
	t.Setenv("PATH", filepath.Dir(sdk.cli)+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, host := range []string{"pi", "opencode"} {
		m.Configure(t, host)
	}
	write := func(rel, s string) { bindingFile(t, filepath.Join(ws.path, ".specrune", rel), s) }
	write(".developer", "name=relay-test\n")
	write("workflow.md", "# Workflow\n\n#### 1.2 Research\n\nGather evidence.\n\n#### 2.1 Implementation\n\nImplement.\n\n#### 2.2 Review\n\nCheck.\n")
	write("spec/index.md", "# Disposable guidance\n")
	write("tasks/demo/prd.md", "# Relay\n\n## Goal\n\nHandoff check.\n")
	for _, role := range []string{"research", "implement", "check"} {
		write("tasks/demo/"+role+".jsonl", `{"file":".specrune/spec/index.md","reason":"Fixture"}`+"\n")
	}
	c := executionScreen{clientHarness(t), t, ws.path}
	c.window.ws = ws
	t.Cleanup(c.window.Close)
	for host, p := range paths {
		if err := c.window.cx.Storage().SetItem(clientPathKey(host), p); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.window.cx.Storage().SetItem("studio.sdk", `{"provider":"localfixture","model":"fixture"}`); err != nil {
		t.Fatal(err)
	}
	stages := []stage{{"codex", "research", "规划", "阶段一"}, {"opencode", "implement", "实现", "阶段二"}, {"dsh", "check", "检查", "阶段三"}, {"pi", "implement", "收尾", "阶段四"}}
	markers := []string{rand.Text(), rand.Text(), rand.Text(), rand.Text()}
	calls := fixtureResponses(t, markers[0])
	for _, marker := range markers[1:] {
		m.Reply(marker, "")
	}
	plan := planInput{Root: ws.path, Name: "四端接力", Task: entry.ID, Generation: entry.Generation, Auto: true, Stages: stages}
	if _, err := c.invoke("studio_relay", plan, func(message string) int {
		for _, name := range []string{"Codex", "OpenCode", "DSH", "Pi"} {
			if !strings.Contains(message, name) {
				t.Fatalf("missing %s in consent", name)
			}
		}
		return 0
	}); err != nil {
		t.Fatal(err)
	}
	c.WaitUntil(75*time.Second, func() bool { return c.window.job == nil || c.window.run != nil && c.window.run.Question != nil })
	run := c.window.run
	requests := m.Requests()
	if run == nil {
		t.Fatal("no report")
	}
	if run.State != "finished" || len(run.Steps) != 4 || len(requests) != 3 || calls.Load() != 1 {
		t.Fatalf("state=%s stage=%d failure=%s codex=%d other=%d", run.State, run.Index, run.Failure, calls.Load(), len(requests))
	}
	for i, step := range run.Steps {
		if step.Host != stages[i].Host || step.Session == "" || strings.TrimSpace(step.Output) != markers[i] || ws.verifyBinding(entry, step.Host, step.Session) != nil {
			t.Errorf("stage %d: reply, session id or binding mismatch", i)
		}
		if i > 0 && !strings.Contains(requests[i-1], markers[i-1]) {
			t.Errorf("missing handoff before stage %d", i)
		}
	}
}
