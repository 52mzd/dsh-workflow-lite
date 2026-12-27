package runner

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// Even an always-accepting UI must never see or authorize a private payload.
func checkApproval(t *testing.T, engine, visible string, request func(*turnRPC) error) {
	t.Helper()
	var questions []Question
	unexpected := func(string) { t.Error("approval produced output, activity or a phase") }
	r := newTurnRPC(t.Context(), Turn{Engine: engine}, Hooks{
		Output: unexpected, Activity: unexpected, Phase: unexpected,
		Ask: func(_ context.Context, q Question) (Reply, error) {
			questions = append(questions, q)
			return Reply{Allow: true}, nil
		},
	})
	err := request(r)
	allow := visible != ""
	if allow {
		if err != nil || len(questions) != 1 || questions[0].Kind != "approval" || !strings.Contains(questions[0].Message, visible) {
			t.Error("ordinary approval did not show the requested operation exactly once")
		}
	} else if len(questions) != 0 || !errors.Is(err, errToolDeclined) || strings.Contains(err.Error(), "SYNTHETIC") {
		t.Errorf("unsafe approval reached UI or was not declined: questions=%d declined=%v", len(questions), errors.Is(err, errToolDeclined))
	}
	if len(r.writes) != 1 {
		t.Fatalf("expected one permission response, got %d", len(r.writes))
	}
	wire := <-r.writes
	var reply object
	if json.Unmarshal(wire, &reply) != nil || strings.Contains(string(wire), "SYNTHETIC") {
		t.Fatal("invalid or private permission response")
	}
	if engine == "pi" {
		if reply["type"] != "extension_ui_response" || reply["confirmed"] != allow || reply["cancelled"] != !allow {
			t.Error("wrong Pi extension decision")
		}
	} else {
		outcome := reply.get("result").get("outcome")
		if allow && (outcome["outcome"] != "selected" || outcome["optionId"] != "once") ||
			!allow && (outcome["outcome"] != "cancelled" || outcome["optionId"] != nil) {
			t.Error("wrong ACP permission decision")
		}
	}
}

func TestRelayToolApprovalPrivacy(t *testing.T) {
	const phase = "specrune context --mode phase --step 2.3"
	for _, tc := range []struct{ name, title, input, visible string }{
		{"ordinary", "bash", `{"command":"` + phase + `","description":"Check the current step"}`, phase},
		{"working directory", "bash", `{"command":"pwd"}`, "pwd"},
		{"ordinary user", "bash", `{"command":"tool --user alice"}`, "tool --user alice"},
		{"ordinary short flag", "bash", `{"command":"git status -u","description":"Check changes"}`, "git status -u"},
		{"ordinary edit", "edit", `{"path":"README.md","edits":[{"oldText":"before","newText":"after"}]}`, "after"},
		{"file edit", "edit", `{"filePath":"README.md","oldString":"before","newString":"after"}`, "README.md"},
		{"ordinary read", "read", `{"path":"README.md"}`, "README.md"},
		{"empty edit", "edit", `{}`, ""},
		{"blank edit", "edit", `{"path":"  ","edits":[{},null],"replaceAll":true}`, ""},
		{"untargeted edit", "edit", `{"description":"Edit a file","oldText":"before","newText":"after"}`, ""},
		{"empty read", "read", `{"path":null,"options":[{},[" "]]}`, ""},
		{"label only", "read", `{"description":"Read something"}`, ""},
		{"context prefix", "bash", `{"command":"export SPECRUNE_CONTEXT_ID='pi_test'; ` + phase + `"}`, "export SPECRUNE_CONTEXT_ID='pi_test'; " + phase},
		{"nested header", "bash", `{"command":"pwd","headers":{"Authorization":"Bearer SYNTHETIC"}}`, ""},
		{"nested key", "bash", `{"command":"pwd","options":[{"apiKey":"SYNTHETIC"}]}`, ""},
		{"cookie", "bash", `{"command":"pwd","headers":{"Set-Cookie":"SYNTHETIC"}}`, ""},
		{"messages", "bash", `{"command":"pwd","messages":[{"role":"user","content":"SYNTHETIC"}]}`, ""},
		{"nested dialogue", "bash", `{"command":"pwd","body":[{"role":"assistant","content":"SYNTHETIC"}]}`, ""},
		{"embedded dialogue", "bash", `{"command":"echo '{\"messages\":[\"SYNTHETIC\"]}'"}`, ""},
		{"command flag", "bash", `{"command":"tool --access-token SYNTHETIC"}`, ""},
		{"command env", "bash", `{"command":"APP_SECRET=SYNTHETIC tool"}`, ""},
		{"credential URL", "bash", `{"command":"curl https://name:SYNTHETIC@example.test"}`, ""},
		{"user password", "bash", `{"command":"curl --user alice:SYNTHETIC https://example.test"}`, ""},
		{"user equals", "bash", `{"command":"curl --user='alice:SYNTHETIC'"}`, ""},
		{"user short", "bash", `{"command":"curl -u alice:SYNTHETIC"}`, ""},
		{"user attached", "bash", `{"command":"curl -ualice:SYNTHETIC"}`, ""},
		{"user combined", "bash", `{"command":"curl -sSu 'alice smith:SYNTHETIC'"}`, ""},
		{"proxy user", "bash", `{"command":"curl --proxy-user \"alice:SYNTHETIC\""}`, ""},
		{"proxy short", "bash", `{"command":"curl -U'alice:SYNTHETIC'"}`, ""},
		{"split user", "bash", `{"command":"curl","args":["--user","alice:SYNTHETIC"]}`, ""},
		{"split proxy short", "bash", `{"command":"curl","args":["-U","alice:SYNTHETIC"]}`, ""},
		{"nested user", "bash", `{"command":"pwd","options":[{"note":"Run curl -u alice:SYNTHETIC"}]}`, ""},
		{"nested proxy user", "bash", `{"command":"pwd","options":{"proxyUser":"alice:SYNTHETIC"}}`, ""},
		{"user in title", "curl --user alice:SYNTHETIC", `{"command":"pwd"}`, ""},
		{"title", "Authorization: SYNTHETIC", `{"command":"pwd"}`, ""},
		{"missing command", "bash", `{"description":"run something"}`, ""},
		{"shell punctuation", "bash", `{"command":"pwd && echo done"}`, "pwd && echo done"},
		{"blank command", "bash", `{"command":"   "}`, ""},
		{"private key", "bash", `{"command":"echo -----BEGIN PRIVATE KEY----- SYNTHETIC"}`, ""},
		{"transcript", "bash", `{"command":"echo 'User: SYNTHETIC\nAssistant: SYNTHETIC'"}`, ""},
		{"flag array", "bash", `{"command":"tool","args":["--token","SYNTHETIC"]}`, ""},
		{"role option", "bash", `{"command":"tool --role reviewer"}`, "tool --role reviewer"},
		{"access key", "bash", `{"command":"pwd","settings":{"accessKey":"SYNTHETIC"}}`, ""},
		{"quoted username", "bash", `{"command":"curl --user 'alice':SYNTHETIC"}`, ""},
		{"line continuation", "bash", `{"command":"curl -u \\\n  alice:SYNTHETIC"}`, ""},
		{"separate arguments", "bash", `{"command":"curl --proxy-user","args":["alice:SYNTHETIC"]}`, ""},
		{"nested command", "edit", `{"path":"README.md","edits":[{"oldText":"before","newText":"curl -u alice:SYNTHETIC"}]}`, ""},
		{"patch", "edit", `{"patchText":"*** Begin Patch\n*** Add File: note.md\n+hello\n*** End Patch"}`, "note.md"},
		{"tool only", "read", `{"tool":"read","path":""}`, ""},
		{"path alone", "edit", `{"path":"README.md"}`, ""},
		{"file path alone", "edit", `{"filePath":"README.md","description":"Fix text"}`, ""},
		{"empty change", "edit", `{"path":"README.md","edits":[]}`, ""},
		{"invalid change", "edit", `{"path":"README.md","edits":[{}]}`, ""},
		{"partial change", "edit", `{"path":"README.md","edits":[{"oldText":"a","newText":"b"},{"oldText":"c"}]}`, ""},
		{"null change", "edit", `{"path":"README.md","edits":[null,{"oldText":"a","newText":"b"}]}`, ""},
		{"no change", "edit", `{"path":"README.md","edits":[{"oldText":"","newText":""}]}`, ""},
		{"missing new", "edit", `{"filePath":"README.md","oldString":"before"}`, ""},
		{"missing old", "edit", `{"path":"README.md","newString":"after"}`, ""},
		{"null new", "edit", `{"path":"README.md","oldString":"before","newString":null}`, ""},
		{"mismatched pair", "edit", `{"path":"README.md","oldString":"before","newText":"after"}`, ""},
		{"second file edit", "edit", `{"path":"README.md","oldString":"before","newString":"after"}`, "after"},
		{"insert text", "edit", `{"filePath":"README.md","oldString":"","newString":"added"}`, `"oldString":""`},
		{"delete text", "edit", `{"path":"README.md","oldString":"remove","newString":""}`, `"newString":""`},
		{"multiple changes", "edit", `{"path":"README.md","edits":[{"oldText":"remove","newText":""},{"oldText":"","newText":"added"}]}`, "added"},
		{"missing content", "write", `{"path":"README.md"}`, ""},
		{"invalid content", "write", `{"path":"README.md","content":null}`, ""},
		{"missing target", "write", `{"content":"after"}`, ""},
		{"write file", "write", `{"filePath":"README.md","content":"whole file"}`, "whole file"},
		{"empty file", "write", `{"path":"README.md","content":""}`, `"content":""`},
	} {
		t.Run("opencode/"+tc.name, func(t *testing.T) {
			checkApproval(t, "opencode", tc.visible, func(r *turnRPC) error {
				p := packet{data: []byte(`{"jsonrpc":"2.0","id":0,"method":"session/request_permission","params":{"sessionId":"` + acpTestID + `","toolCall":{"toolCallId":"call","title":"` + tc.title + `","rawInput":` + tc.input + `},"options":[{"kind":"allow_once","optionId":"once"}]}}`)}
				f, err := p.decode()
				if err != nil {
					t.Fatal(err)
				}
				kind := "execute"
				if tc.title == "write" {
					kind = "edit" // ACP groups whole-file writes with edits.
				} else if tc.title == "edit" || tc.title == "read" {
					kind = tc.title
				}
				return r.acpPermission(f, acpTestID, &pendingTool{name: kind})
			})
		})
		t.Run("pi/"+tc.name, func(t *testing.T) {
			checkApproval(t, "pi", tc.visible, func(r *turnRPC) error {
				tools := newTurnTools()
				if err := tools.begin("call", tc.title); err != nil {
					t.Fatal(err)
				}
				f := frame{Method: "extension_ui_request", Params: object{
					"id": "ask", "method": "confirm", "title": "workflow-lite-tool:call",
					"message": `{"tool":"` + tc.title + `","input":` + tc.input + `}`,
				}}
				err := tools.piRequest(r, f, piTestID)
				if tools.pending["call"].approved != (tc.visible != "") {
					t.Error("wrong Pi tool authorization state")
				}
				return err
			})
		})
	}
}

func TestPiExtensionApprovalPrivacy(t *testing.T) {
	for _, tc := range []struct{ name, title, message, visible string }{
		{"ordinary", "Continue?", "Read README.md", "Read README.md"},
		{"private title", "Bearer SYNTHETIC", "Read README.md", ""},
		{"private message", "Continue?", "password=SYNTHETIC", ""},
		{"user in title", "curl --user alice:SYNTHETIC", "Continue?", ""},
		{"user in message", "Continue?", "Run curl -u 'alice:SYNTHETIC'?", ""},
		{"proxy in arguments", "Continue?", `["curl","--proxy-user","alice:SYNTHETIC"]`, ""},
		{"serialized history", "Continue?", `{"messages":["SYNTHETIC"]}`, ""},
		{"transcript", "Continue?", "User: SYNTHETIC\nAssistant: SYNTHETIC", ""},
		{"private label", "Password", "SYNTHETIC", ""},
		{"label in text", "Continue?", "API key: SYNTHETIC", ""},
		{"quoted user in JSON", "Continue?", `{"command":"curl --user \"alice:SYNTHETIC\""}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkApproval(t, "pi", tc.visible, func(r *turnRPC) error {
				f := frame{Method: "extension_ui_request", Params: object{
					"id": "ask", "method": "confirm", "title": tc.title, "message": tc.message,
				}}
				return newTurnTools().piRequest(r, f, piTestID)
			})
		})
	}
}
