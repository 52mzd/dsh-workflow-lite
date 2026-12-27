package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const piTestID = "01a2b300-29bc-7028-8c6e-ccecc88663c6"
const acpTestID = "ses_d4cffd329ffei81Nast2Ahyhwa"

// Replay protocol records without process timing or a model. No fallbacks to
// real clients are permitted in these tests.
func protocolFrames(t *testing.T, r *turnRPC, lines ...string) {
	t.Helper()
	r.frames = make(chan packet, len(lines)+1)
	for _, line := range lines {
		r.frames <- packet{data: []byte(line)}
	}
	r.frames <- packet{err: errors.New("client disconnected")}
}

func testACPUpdate(line string) string {
	return `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"` + acpTestID + `","update":` + line + `}}`
}

func TestOpenCodeACPPhaseAndTerminal(t *testing.T) {
	root := t.TempDir()
	turn := Turn{Engine: "opencode", Workspace: root, Prompt: "start"}
	const create = `{"jsonrpc":"2.0","id":2,"result":{"sessionId":"` + acpTestID + `"}}`
	const init = `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentInfo":{"name":"OpenCode"}}}`
	const end = `{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`
	start := testACPUpdate(`{"sessionUpdate":"tool_call","kind":"execute","toolCallId":"id","status":"pending","title":"bash"}`)
	call := testACPUpdate(`{"sessionUpdate":"tool_call_update","kind":"execute","toolCallId":"id","status":"in_progress","rawInput":{"command":"specrune context --mode phase --step 2.1"}}`)
	result := testACPUpdate(`{"sessionUpdate":"tool_call_update","toolCallId":"id","status":"completed","rawOutput":{"output":"#### 2.1 Implement","metadata":{"exit":0}}}`)
	structured := testACPUpdate(`{"sessionUpdate":"tool_call_update","toolCallId":"id","status":"completed","rawOutput":{"metadata":{"status":"completed","exit":0}},"content":[{"type":"content","content":{"type":"text","text":"#### 2.1 Implement"}}]}`)
	msg := testACPUpdate(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"answer"}}`)
	for _, tc := range []struct {
		name    string
		records []string
		success bool
		phases  string
	}{
		{"success", []string{start, call, call, result, msg, end}, true, "2.1"},
		{"structured output", []string{start, call, structured, msg, end}, true, "2.1"},
		{"no matching phase", []string{start, call, strings.Replace(structured, "#### 2.1 Implement", "workflow.md 里找不到该步骤", 1), msg, end}, false, ""},
		{"conflicting output", []string{start, call, strings.Replace(structured, `"metadata"`, `"output":"workflow.md 里找不到该步骤","metadata"`, 1), msg, end}, false, ""},
		{"nonzero", []string{start, call, strings.Replace(result, `"exit":0`, `"exit":1`, 1), msg, end}, false, ""},
		{"missing status", []string{start, call, strings.Replace(result, `"exit":0`, `"exit":null`, 1), msg, end}, false, ""},
		{"mismatched cwd", []string{start, call, strings.Replace(call, `"command"`, `"cwd":"/foreign","command"`, 1), result, msg, end}, true, ""},
		{"replay", []string{start, call, result, start, call, result, msg, end}, false, "2.1"},
		{"missing step", []string{start, call, strings.Replace(result, "#### 2.1 Implement", "workflow.md 里找不到该步骤", 1), msg, end}, false, ""},
		{"failure", []string{start, call, strings.Replace(result, "completed", "failed", 1), msg, end}, false, ""},
		{"terminal missing", []string{msg}, false, ""},
		{"terminal wrong", []string{msg, strings.Replace(end, "end_turn", "cancelled", 1)}, false, ""},
		{"no result", []string{start, call, msg, end}, false, ""},
		{"other session", []string{strings.Replace(msg, acpTestID, "ses_different", 1), end}, false, ""},
		{"provider error", []string{`{"jsonrpc":"2.0","id":3,"error":{"code":-32000,"message":"PRIVATE-CONTENT"}}`}, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var text, phases string
			bound := false
			accepted := 0
			r := newTurnRPC(t.Context(), turn, Hooks{
				Session:  func(id string) error { bound = id == acpTestID; return nil },
				Output:   func(s string) { text = s },
				Accepted: func() error { accepted++; return nil },
				Phase:    func(id string) { phases += id },
			})
			protocolFrames(t, r, append([]string{init, create}, tc.records...)...)
			err := r.finish(r.openCode(turn))
			if !bound || (err == nil) != tc.success || phases != tc.phases || tc.success && (text != "answer" || accepted != 1) || err != nil && strings.Contains(err.Error(), "PRIVATE-CONTENT") {
				t.Fatalf("bind=%v accepted=%d text=%q phases=%q err=%v", bound, accepted, text, phases, err)
			}
		})
	}
}

func TestOpenCodeRefusesWrongWorkspaceAndUnconfirmedResume(t *testing.T) {
	for _, wrongDir := range []bool{false, true} {
		turn := Turn{Engine: "opencode", Workspace: t.TempDir(), Prompt: "do not send", Resume: acpTestID}
		cwd := turn.Workspace
		if wrongDir {
			cwd = t.TempDir()
		}
		dir, _ := json.Marshal(cwd)
		r := newTurnRPC(t.Context(), turn, Hooks{Session: func(string) error { t.Fatal("unexpected binding"); return nil }})
		protocolFrames(t, r,
			`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentInfo":{"name":"OpenCode"},"agentCapabilities":{"sessionCapabilities":{"list":{},"resume":{}}}}}`,
			`{"jsonrpc":"2.0","id":2,"result":{"sessions":[{"sessionId":"`+acpTestID+`","cwd":`+string(dir)+`}]}}`,
			`{"jsonrpc":"2.0","id":3,"result":{"sessionId":"ses_wrong"}}`)
		if err := r.openCode(turn); err == nil {
			t.Fatal("resumed without confirmation")
		}
		close(r.writes)
		for wire := range r.writes {
			if strings.Contains(string(wire), "session/prompt") || strings.Contains(string(wire), "session/new") || wrongDir && strings.Contains(string(wire), "session/resume") {
				t.Fatalf("unexpected %s", wire)
			}
		}
	}
}

func TestPiRejectsUnverifiedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "foreign.jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"session","id":"`+piTestID+`","cwd":"/other"}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"", path, filepath.Join(t.TempDir(), "missing.jsonl")} {
		turn := Turn{Engine: "pi", Workspace: t.TempDir(), Resume: piTestID, SessionFile: file, Prompt: "do not send"}
		if err := checkPiResume(turn); err == nil {
			t.Fatalf("accepted %q", file)
		}
	}
}

func TestOpenCodeOnlyGrantsExplicitOneTimeApproval(t *testing.T) {
	permission := func(option, key string) frame {
		p := packet{data: []byte(`{"jsonrpc":"2.0","id":0,"method":"session/request_permission","params":{"sessionId":"` + acpTestID + `","toolCall":{"toolCallId":"call","title":"bash","rawInput":{"command":"pwd"}},"options":[{"kind":"` + option + `","optionId":"` + key + `"}]}}`)}
		f, err := p.decode()
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, tc := range []struct {
		kind, key   string
		grant, want bool
	}{{"allow_once", "once", true, true}, {"allow_always", "once", true, false}, {"allow_once", "always", true, false}, {"allow_once", "once", false, false}} {
		r := newTurnRPC(t.Context(), Turn{Engine: "opencode"}, Hooks{Ask: func(_ context.Context, q Question) (Reply, error) {
			if tc.kind != "allow_once" || tc.key != "once" || !strings.Contains(q.Message, "pwd") {
				t.Error("unsafe approval request")
			}
			return Reply{Allow: tc.grant}, nil
		}})
		err := r.acpPermission(permission(tc.kind, tc.key), acpTestID, &pendingTool{name: "execute"})
		if (err == nil) != tc.want {
			t.Fatalf("permission %s grant=%v: %v", tc.kind, tc.grant, err)
		}
		select {
		case data := <-r.writes:
			wire := string(data)
			if strings.Contains(wire, `"outcome":"selected"`) != tc.want || !strings.Contains(wire, `"id":0`) || !strings.Contains(wire, `"jsonrpc":"2.0"`) {
				t.Fatalf("wrong reply: %s", wire)
			}
		default:
			t.Fatal("no response")
		}
	}
}

func piHandshake(workspace string) []string {
	start, _ := json.Marshal(object{"id": piTestID, "cwd": workspace})
	event, _ := json.Marshal(object{"type": "extension_ui_request", "method": "notify", "message": "workflow-lite-ready:" + string(start)})
	return []string{
		string(event),
		`{"type":"response","id":"state","command":"get_state","success":true,"data":{"sessionId":"` + piTestID + `","model":{"provider":"mock","id":"model"},"isStreaming":false,"isCompacting":false,"pendingMessageCount":0}}`,
		`{"type":"response","id":"prompt","command":"prompt","success":true,"data":{"disposition":"started"}}`,
	}
}

func TestPiRequiresVerifiedSessionBeforeSending(t *testing.T) {
	turn := Turn{Engine: "pi", Workspace: t.TempDir(), Prompt: "do not send", Model: "mock/model"}
	parts := piHandshake(turn.Workspace)
	start, state := parts[0], parts[1]
	for name, records := range map[string][]string{
		"missing extension": {state},
		"foreign cwd":       {piHandshake(t.TempDir())[0], state},
		"changed session":   {start, strings.Replace(state, piTestID, "other", 1)},
		"streaming":         {start, strings.Replace(state, "false", "true", 1)},
		"compacting":        {start, strings.Replace(state, `"isCompacting":false`, `"isCompacting":true`, 1)},
		"queued":            {start, strings.Replace(state, `"pendingMessageCount":0`, `"pendingMessageCount":1`, 1)},
		"different model":   {start, strings.Replace(state, `"provider":"mock"`, `"provider":"else"`, 1)},
		"corrupt packet":    {start, state + "{}"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newTurnRPC(t.Context(), turn, Hooks{Session: func(string) error { t.Fatal("unexpected Pi binding"); return nil }})
			protocolFrames(t, r, records...)
			if err := r.piTurn(turn); err == nil || len(r.writes) != 1 || !strings.Contains(string(<-r.writes), `"get_state"`) {
				t.Fatal("prompt sent without a verified session", err)
			}
		})
	}
}

func TestPiRequiresConfirmedTerminal(t *testing.T) {
	turn := Turn{Engine: "pi", Workspace: t.TempDir(), Prompt: "test"}
	header := piHandshake(turn.Workspace)
	start := header[2]
	const stream = `{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"ans"}}`
	const answer = `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"text","text":"answer"}]}}`
	const settled = `{"type":"agent_settled","aborted":false}`
	for _, tc := range []struct {
		name    string
		records []string
		success bool
	}{
		{"final snapshot", []string{start, stream, answer, settled}, true},
		{"not started", []string{strings.Replace(start, "started", "queued", 1), answer, settled}, false},
		{"aborted", []string{start, answer, strings.Replace(settled, "false", "true", 1)}, false},
		{"pending retry", []string{start, answer, `{"type":"agent_end"}`}, false},
		{"missing assistant", []string{start, stream, settled}, false},
		{"provider failure", []string{start, strings.Replace(answer, `"stop"`, `"error","errorMessage":"PRIVATE-CONTENT"`, 1), settled}, false},
		{"unsolicited tool", []string{start, `{"type":"tool_execution_start","toolName":"bash","toolCallId":"foo"}`, `{"type":"tool_execution_end","toolName":"bash","toolCallId":"foo","isError":false}`, answer, settled}, false},
		{"session changed", []string{start, header[0], answer, settled}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var text string
			var bound, accepted int
			r := newTurnRPC(t.Context(), turn, Hooks{
				Session: func(s string) error {
					if s != piTestID {
						t.Fatal("wrong Pi id")
					}
					bound++
					return nil
				},
				Accepted: func() error { accepted++; return nil }, Output: func(s string) { text = s },
			})
			protocolFrames(t, r, append(header[:2:2], tc.records...)...)
			err := r.finish(r.piTurn(turn))
			if bound != 1 || (err == nil) != tc.success || tc.success && (text != "answer" || accepted != 1) || err != nil && strings.Contains(err.Error(), "PRIVATE-CONTENT") {
				t.Fatalf("bound=%d accepted=%d text=%q err=%v", bound, accepted, text, err)
			}
			close(r.writes)
			prompts := 0
			for wire := range r.writes {
				if strings.Contains(string(wire), `"type":"prompt"`) {
					prompts++
				}
			}
			if prompts != 1 {
				t.Fatalf("sent %d prompts", prompts)
			}
		})
	}
}

func TestPiOnlyCreditsApprovedExecutedPhase(t *testing.T) {
	const command = "specrune context --mode phase --step 2.2"
	for _, tc := range []struct {
		prefix, step string
	}{
		{"", "2.2"},
		{"export SPECRUNE_CONTEXT_ID='pi_" + piTestID + "'; ", "2.2"},
		{"export SPECRUNE_CONTEXT_ID='pi_other'; ", ""},
		{"echo ", ""},
	} {
		var phases string
		r := newTurnRPC(t.Context(), Turn{Engine: "pi"}, Hooks{
			Phase: func(s string) { phases += s },
			Ask:   func(context.Context, Question) (Reply, error) { return Reply{Allow: true}, nil },
		})
		tools := newTurnTools()
		if err := tools.begin("call", "bash"); err != nil {
			t.Fatal(err)
		}
		tools.pending["call"].phase = "2.2"
		data, _ := json.Marshal(object{"tool": "bash", "input": object{"command": command}})
		request := frame{Method: "extension_ui_request", Params: object{"id": "ask", "method": "confirm", "title": "workflow-lite-tool:call", "message": string(data)}}
		if err := tools.piRequest(r, request, piTestID); err != nil {
			t.Fatal(err)
		}
		receipt, _ := json.Marshal(object{"id": "call", "tool": "bash", "command": tc.prefix + command})
		if err := tools.piRequest(r, frame{Params: object{"method": "notify", "message": "workflow-lite-result:" + string(receipt)}}, piTestID); err != nil {
			t.Fatal(err)
		}
		if err := tools.end(r, "call", json.Number("0"), "Review"); err != nil || phases != tc.step {
			t.Fatal(tc.prefix, err, phases)
		}
		if err := tools.piRequest(r, request, piTestID); !errors.Is(err, errToolDeclined) {
			t.Fatal("reused stale request", err)
		}
	}
}

func TestNewClientsCancelWithoutRetry(t *testing.T) {
	for _, engine := range []string{"pi", "opencode"} {
		t.Run(engine, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			turn := Turn{Engine: engine, Workspace: t.TempDir(), Prompt: "one prompt"}
			r := newTurnRPC(ctx, turn, Hooks{
				Session:  func(string) error { return nil },
				Accepted: func() error { cancel(); return nil },
			})
			var err error
			switch engine {
			case "pi":
				protocolFrames(t, r, piHandshake(turn.Workspace)...)
				err = r.piTurn(turn)
			case "opencode":
				protocolFrames(t, r,
					`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentInfo":{"name":"OpenCode"}}}`,
					`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"`+acpTestID+`"}}`,
					testACPUpdate(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"partial"}}`))
				err = r.openCode(turn)
			}
			if !errors.Is(r.finish(err), context.Canceled) {
				t.Fatal("cancel not honored", err)
			}
			close(r.writes)
			var sent string
			for wire := range r.writes {
				sent += string(wire)
			}
			if strings.Count(sent, "one prompt") != 1 || engine == "pi" && (!strings.Contains(sent, "clear_queue") || !strings.Contains(sent, "abort")) || engine == "opencode" && !strings.Contains(sent, "session/cancel") {
				t.Fatalf("unexpected wire transcript: %s", sent)
			}
		})
	}
}

func TestOpenCodeRejectsAbnormalExitAfterAnswer(t *testing.T) {
	turn := interactiveFixture(t, "opencode", "start")
	turn.Resume = ""
	const script = `#!/usr/bin/env node
const input = require("node:readline").createInterface({input:process.stdin})
input.on("line", line => {
  const {method, id} = JSON.parse(line)
  const send = item => console.log(JSON.stringify({jsonrpc:"2.0", ...item}))
  if (method === "initialize") send({id,result:{protocolVersion:1,agentInfo:{name:"OpenCode"}}})
  if (method === "session/new") send({id,result:{sessionId:"` + acpTestID + `"}})
  if (method === "session/prompt") {
    send({method:"session/update",params:{sessionId:"` + acpTestID + `",update:{sessionUpdate:"agent_message_chunk",content:{type:"text",text:"ok"}}}})
    send({id,result:{stopReason:"end_turn"}})
    process.exitCode=17
  }
})
`
	if err := os.WriteFile(filepath.Join(filepath.Dir(turn.Executable), "client.cjs"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	var text string
	err := testInteractive(t, turn, Hooks{Session: func(string) error { return nil }, Output: func(s string) { text = s }})
	if err == nil || text != "ok" || !strings.Contains(err.Error(), "17") {
		t.Fatal("client exit status not propagated", text, err)
	}
}
