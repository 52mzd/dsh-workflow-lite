//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

// Only an opt-in, disposable SDK profile ever receives a local model URL.
type bridgeSDK struct {
	ctx               context.Context
	profile           dshProfile
	cwd, program, cli string
}

func TestDSHBridgeModelCLI(t *testing.T) {
	installBridgeSDK(t).prompt(t, nil, nil)
}

func installBridgeSDK(t *testing.T) bridgeSDK {
	t.Helper()
	root := pluginTestHome(t)
	cli := os.Getenv("WL_REAL_DSH_PLUGIN")
	parent, change := dshTestInstaller(t, root, cli)
	change.source = "local"
	p, _ := newDSHProfile(root, "sdk", true)
	p = p.withClient(parent, cli, change.workspace)
	if s, err := p.apply(parent, change); err != nil || !s.BridgeOnly {
		t.Fatal("install", err)
	}
	checkLoadedDSHEntries(t, parent, p, change)
	cwd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return bridgeSDK{ctx: parent, profile: p, cwd: cwd, program: cli, cli: hostkit.CLIPath(change.data)}
}

// The request for the next turn confirms that the preceding command has
// returned. Hold the next response while the app inspects that log prefix.
func (sdk bridgeSDK) prompt(t *testing.T, commands []string, observe func(int)) {
	t.Helper()
	type turn struct {
		names []string
		reply chan string
	}
	seen := make(chan turn)
	ctx, cancel := context.WithTimeout(sdk.ctx, 40*time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Tools []struct{ Function struct{ Name string } }
		}
		if json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&body) != nil {
			w.WriteHeader(400)
			return
		}
		var tools []string
		for _, tool := range body.Tools {
			if strings.HasPrefix(tool.Function.Name, "specrune_") {
				tools = append(tools, tool.Function.Name)
			}
		}
		req := turn{tools, make(chan string, 1)}
		select {
		case seen <- req:
		case <-r.Context().Done():
			return
		case <-ctx.Done():
			return
		}
		select {
		case command := <-req.reply:
			respondDSHModel(w, command)
		case <-r.Context().Done():
		case <-ctx.Done():
		}
	}))
	defer server.Close()
	defer cancel()
	root, cwd, cli := sdk.profile.root, sdk.cwd, sdk.program
	sdk.localModel(t, server.URL+"/v1")
	cmd, err := runner.ClientCommand(ctx, cli, "--profile", "sdk")
	if err != nil {
		t.Fatal(err)
	}
	runner.PrepareCommand(cmd)
	cmd.Dir = cwd
	cmd.WaitDelay = time.Second
	inherited := cmd.Environ()
	cmd.Env = []string{
		"PATH=" + filepath.Dir(sdk.cli) + string(os.PathListSeparator) + runner.ClientSearchPath(cli, cwd),
		"SPECRUNE_BIN_APP=" + sdk.cli,
		"DSH_HOME=" + root, "DSH_AGENTS_HOME=" + filepath.Join(root, "agents"), "DSH_TELEMETRY_DISABLED=1",
		"HOME=" + cwd, "USERPROFILE=" + cwd, "MOCK_LLM_KEY=fixture", "NO_COLOR=1",
	}
	for _, v := range inherited {
		key, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(key) {
		case "SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT", "WORKFLOW_LITE_CLIENT", "NODEFAULTCURRENTDIRECTORYINEXEPATH":
			cmd.Env = append(cmd.Env, v)
		}
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	send := func(id int, method string, args map[string]any) {
		t.Helper()
		if err := json.NewEncoder(in).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": args}); err != nil {
			t.Fatal(err)
		}
	}
	send(1, "initialize", map[string]any{"cwd": cwd, "provider": "localfixture", "model": "fixture", "approvalRequests": true})
	dec := json.NewDecoder(out)
	for {
		var msg struct {
			ID     int
			Error  json.RawMessage
			Method string
		}
		if err := dec.Decode(&msg); err != nil {
			t.Fatal("no model request", err, ctx.Err())
		}
		if msg.ID == 1 {
			if len(msg.Error) > 0 {
				t.Fatal("initialize rejected")
			}
			send(2, "session/prompt", map[string]any{"sessionId": "session-19d600fa-8d00-4d00-b020-fd3114318fa3", "contentBlocks": []map[string]string{{"type": "text", "text": "Reply ok."}}})
			break
		}
	}
	go io.Copy(io.Discard, out)
	for i := 0; i <= len(commands); i++ {
		select {
		case req := <-seen:
			slices.Sort(req.names)
			if !slices.Equal(req.names, []string{"specrune_check", "specrune_implement", "specrune_research"}) {
				t.Fatal("unexpected SpecRune tools", req.names)
			}
			if i == 0 {
				t.Log("verified DSH model tools", req.names)
			}
			if observe != nil {
				observe(i)
			}
			if i < len(commands) {
				req.reply <- commands[i]
			} else {
				req.reply <- ""
			}
		case <-ctx.Done():
			t.Fatal("no loopback model request for turn", i)
		}
	}
	send(3, "shutdown", map[string]any{})
}

func (sdk bridgeSDK) localModel(t *testing.T, baseURL string) {
	t.Helper()
	bindingFile(t, filepath.Join(sdk.profile.Directory, dshPatchName), `- id: llm-pi-ai
  name: "@deepseek-ai/dsh-llm-pi-ai"
  config:
    providers:
      localfixture:
        apiKeyEnv: MOCK_LLM_KEY
        api: openai-completions
        baseURL: `+baseURL+`
        models:
          - id: fixture
            name: fixture
            contextWindow: 100000
            input: [text]
- id: agent-default-model
  name: "@deepseek-ai/dsh-agent-default-model"
  config: {provider: localfixture, model: fixture}
`)
}

// All tool calls are fixed by the test, never taken from the conversation.
func respondDSHModel(w http.ResponseWriter, command string) {
	w.Header().Set("Content-Type", "text/event-stream")
	delta := map[string]any{"role": "assistant", "content": "ok"}
	reason := "stop"
	if command != "" {
		args, _ := json.Marshal(map[string]string{"command": command, "description": "Read the isolated test task"})
		delta["content"] = ""
		delta["tool_calls"] = []map[string]any{{
			"index": 0, "id": fmt.Sprintf("fixture-%d", time.Now().UnixNano()), "type": "function",
			"function": map[string]string{"name": "bash", "arguments": string(args)},
		}}
		reason = "tool_calls"
	}
	chunk, _ := json.Marshal(map[string]any{
		"id": "local", "object": "chat.completion.chunk", "model": "fixture",
		"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": reason}},
	})
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
}
