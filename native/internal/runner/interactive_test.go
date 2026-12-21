package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Reuse the Tauri protocol fixture so both backends exercise exactly the
// same wire messages. It is copied to a disposable workspace; no model runs.
func interactiveFixture(t *testing.T, host, prompt string) Turn {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil || !Available() {
		t.Skip("requires Node.js and a desktop platform")
	}
	dir := t.TempDir()
	program := filepath.Join(dir, "client.cjs")
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "desktop", "src-tauri", "src", "engine", "fixtures", "client.cjs"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(program, data, 0700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		program = filepath.Join(dir, "client.cmd")
		if err = os.WriteFile(program, []byte("@node \"%~dp0client.cjs\" %*\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	turn := Turn{Engine: host, Workspace: dir, Executable: program, Prompt: prompt, Resume: "original"}
	if host == "dsh" {
		turn.Model, turn.Provider = "deepseek-flash", "deepseek-official"
	}
	return turn
}

func testInteractive(t *testing.T, turn Turn, hooks Hooks) error {
	t.Helper()
	if hooks.Session == nil {
		hooks.Session = func(id string) error {
			if id != turn.Resume {
				t.Errorf("wrong session: %q", id)
			}
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	return interact(ctx, turn, hooks)
}

func TestInteractiveApprovalsAndStream(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"codex", "dsh"} {
		t.Run(host, func(t *testing.T) {
			turn := interactiveFixture(t, host, "hello")
			var text string
			var accepted, approvals int
			err := testInteractive(t, turn, Hooks{
				Accepted: func() error { accepted++; return nil },
				Output:   func(s string) { text = s },
				Ask: func(_ context.Context, q Question) (Reply, error) {
					approvals++
					if q.Kind != "approval" || !strings.Contains(q.Message, map[string]string{"codex": "example command", "dsh": "edit"}[host]) {
						t.Errorf("unexpected approval: %+v", q)
					}
					return Reply{Allow: host == "codex"}, nil
				},
			})
			if err != nil || accepted != 1 || approvals != 1 || text != "hello" {
				t.Fatalf("accepted=%v approvals=%v text=%q err=%v", accepted, approvals, text, err)
			}
		})
	}
}

func TestInteractiveInputAndWithdrawal(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"codex", "dsh"} {
		for _, prompt := range []string{"question", "other-question", "secret-question", "approval-question", "withdraw-question"} {
			t.Run(host+"/"+prompt, func(t *testing.T) {
				t.Parallel()
				turn := interactiveFixture(t, host, prompt)
				asked := false
				err := testInteractive(t, turn, Hooks{Ask: func(ctx context.Context, q Question) (Reply, error) {
					asked = true
					if q.Kind != "input" || len(q.Items) != 2 || !q.Items[1].IsOther || q.Items[0].MultiSelect != (host == "dsh") {
						t.Errorf("unexpected input: %+v", q)
					}
					if prompt == "withdraw-question" {
						<-ctx.Done()
						return Reply{}, ctx.Err()
					}
					return Reply{Allow: true, Answers: []Answer{{ID: "pick", Selected: []string{"A"}}, {ID: "note", Custom: "回答"}}}, nil
				}})
				if err != nil || asked != (prompt == "question" || prompt == "withdraw-question") {
					t.Fatalf("asked=%v err=%v", asked, err)
				}
				data, err := os.ReadFile(filepath.Join(turn.Workspace, "response"))
				if prompt == "withdraw-question" {
					if !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("reply sent after withdrawal: %s", data)
					}
					return
				}
				var f frame
				if err != nil || json.Unmarshal(data, &f) != nil {
					t.Fatal("missing reply", err)
				}
				if prompt == "question" {
					if !strings.Contains(string(data), "回答") || strings.Contains(string(data), "selected\":null") {
						t.Fatalf("invalid answer: %s", data)
					}
				} else if host == "dsh" && f.Result["cancelled"] != true || host == "codex" && len(f.Result.get("answers")) != 0 {
					t.Fatalf("incorrect cancellation: %s", data)
				}
			})
		}
	}
}

func TestInteractiveValidateBeforeSubmitting(t *testing.T) {
	t.Parallel()
	for _, host := range []string{"codex", "dsh"} {
		turn := interactiveFixture(t, host, "blocked")
		rejected := errors.New("binding changed")
		err := testInteractive(t, turn, Hooks{Session: func(string) error { return rejected }})
		if !errors.Is(err, rejected) {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(turn.Workspace, "sent")); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("prompt sent before binding")
		}
	}
	turn := interactiveFixture(t, "dsh", "blocked")
	turn.Resume = "stale"
	if err := testInteractive(t, turn, Hooks{}); err == nil || !strings.Contains(err.Error(), "工作目录已变化") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(turn.Workspace, "sent")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("prompt sent after workspace changed")
	}
}

func TestInteractiveFailureAndInterrupt(t *testing.T) {
	t.Parallel()
	turn := interactiveFixture(t, "dsh", "fail")
	if err := testInteractive(t, turn, Hooks{}); err == nil || !strings.Contains(err.Error(), "模型调用失败") || strings.Contains(err.Error(), "model offline") {
		t.Fatalf("lost model failure: %v", err)
	}
	turn = interactiveFixture(t, "codex", "cancel")
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	err := interact(ctx, turn, Hooks{Session: func(string) error { return nil }, Output: func(string) { stop() }})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(turn.Workspace, "interrupt")); err != nil {
		t.Fatal("turn/interrupt not sent", err)
	}
}

func TestInteractiveDeclinesUntrustedAndOversizedRequests(t *testing.T) {
	r := &turnRPC{ctx: t.Context(), writes: make(chan []byte, 1)}
	r.ui.Ask = func(context.Context, Question) (Reply, error) {
		t.Error("untrusted request shown to user")
		return Reply{Allow: true}, nil
	}
	for _, tc := range []struct {
		method  string
		params  object
		current bool
		want    string
	}{
		{"item/commandExecution/requestApproval", object{"command": "unrelated"}, false, "decline"},
		{"item/commandExecution/requestApproval", object{"command": strings.Repeat("x", 16385)}, true, "decline"},
		{"item/fileChange/requestApproval", object{"grantRoot": "/", "reason": "expand"}, true, "decline"},
		{"item/permissions/requestApproval", object{}, true, "permissions"},
		{"mcpServer/elicitation/request", object{"url": "https://example.invalid/"}, true, "decline"},
		{"example/request", object{}, true, "-32601"},
	} {
		request := frame{Method: tc.method, ID: "request", Params: tc.params}
		if allowed, err := r.respond(request, tc.current, codexApproval(request)); err != nil || allowed {
			t.Fatalf("%s: allowed=%v, err=%v", tc.method, allowed, err)
		}
		if raw := string(<-r.writes); !strings.Contains(raw, tc.want) {
			t.Fatalf("%s: %s", tc.method, raw)
		}
	}
}

func TestInteractiveWithdrawnBeforeAnswer(t *testing.T) {
	r := &turnRPC{ctx: t.Context(), frames: make(chan packet, 1), writes: make(chan []byte, 1)}
	r.ui.Ask = func(context.Context, Question) (Reply, error) {
		r.frames <- packet{data: []byte(`{"method":"serverRequest/resolved","params":{"threadId":"current","requestId":12}}`)}
		return Reply{Allow: true}, nil
	}
	req := frame{Method: "item/fileChange/requestApproval", ID: json.Number("12"), Params: object{"threadId": "current", "reason": "change"}}
	if allowed, err := r.respond(req, true, codexApproval(req)); err != nil || allowed || len(r.writes) != 0 {
		t.Fatalf("withdrawn request was answered: allowed=%t err=%v", allowed, err)
	}
}

func TestInteractivePhasesRequireCompletion(t *testing.T) {
	var activity, phases []string
	r := &turnRPC{ctx: t.Context(), ui: Hooks{
		Activity: func(s string) { activity = append(activity, s) },
		Phase:    func(s string) { phases = append(phases, s) },
	}}
	var state dshTurn
	state.reset()
	emit := func(raw string) {
		t.Helper()
		f, err := (packet{data: []byte(raw)}).decode()
		if err != nil {
			t.Fatal(err)
		}
		state.observe(r, f.Params)
	}
	const call = `{"params":{"type":"tool/call","data":{"turn":1,"step":1,"name":"bash","arguments":{"command":"specrune context --mode phase --step 2.1"},"callId":"call"}}}`
	const result = `{"params":{"type":"tool/result","data":{"turn":1,"step":1,"message":{"toolCallId":"call","role":"tool","isError":false,"content":[{"type":"text","text":"ok"}]}}}}`
	emit(call)
	state.steps.reject("call")
	emit(call)
	emit(result)
	if len(phases) != 0 {
		t.Fatalf("rejected step reported: %v", phases)
	}
	emit(strings.ReplaceAll(call, `"step":1`, `"step":2`))
	emit(result)
	emit(strings.ReplaceAll(result, `"step":1`, `"step":2`))
	emit(strings.ReplaceAll(result, `"step":1`, `"step":2`))
	text := strings.Join(activity, "\n")
	if len(phases) != 1 || phases[0] != "2.1" || strings.Count(text, "SpecRune · 2.1") != 1 || strings.Contains(text, "--step") {
		t.Fatal(text, phases)
	}
}

func TestInteractiveCodexOnlyConfirmsSuccessfulPhases(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var phases []string
	r := turnRPC{ctx: ctx, writes: make(chan []byte, 8), ui: Hooks{
		Session: func(string) error { return nil },
		Phase:   func(s string) { phases = append(phases, s) },
		Ask:     func(context.Context, Question) (Reply, error) { return Reply{Allow: false}, nil },
	}}
	frameText := func(raw string) {
		t.Helper()
		f, err := (packet{data: []byte(raw)}).decode()
		if err != nil {
			t.Fatal(err)
		}
		r.backlog = append(r.backlog, f)
	}
	frameText(`{"id":1,"result":{}}`)
	frameText(`{"id":2,"result":{"thread":{"id":"thread"}}}`)
	frameText(`{"id":3,"result":{"turn":{"id":"turn"}}}`)
	for _, step := range []string{"2.1", "2.2", "2.3", "2.4"} {
		item := `"type":"commandExecution","command":"/bin/zsh -lc 'specrune context --mode phase --step ` + step + `'","id":"` + step + `"`
		frameText(`{"method":"item/started","params":{"threadId":"thread","turnId":"turn","item":{` + item + `}}}`)
		completion := `"status":"completed","exitCode":0`
		switch step {
		case "2.1":
			// A contradictory success arriving after a decline cannot count.
			frameText(`{"method":"item/commandExecution/requestApproval","id":"q","params":{"threadId":"thread","turnId":"turn","itemId":"2.1","command":"specrune context --mode phase --step 2.1"}}`)
		case "2.2":
			completion = `"status":"completed","exitCode":1`
		case "2.3":
			completion += `,"aggregatedOutput":"workflow.md 里找不到该步骤"`
		}
		frameText(`{"method":"item/completed","params":{"threadId":"thread","turnId":"turn","item":{` + item + `,` + completion + `}}}`)
	}
	frameText(`{"method":"turn/completed","params":{"threadId":"thread","turn":{"id":"turn","status":"completed"}}}`)
	if err := r.codex(Turn{Workspace: t.TempDir(), Resume: "thread", Prompt: "run"}); err != nil || len(phases) != 1 || phases[0] != "2.4" {
		t.Fatal(phases, err)
	}
}

func TestInteractiveDSHRetryActivity(t *testing.T) {
	var notes []string
	r := &turnRPC{ui: Hooks{Activity: func(s string) { notes = append(notes, s) }}}
	var state dshTurn
	state.reset()
	for _, event := range []string{
		`{"type":"step/start","data":{"turn":6,"step":1}}`,
		`{"type":"llm/retry","data":{"turn":5,"step":1,"retry":1,"maxRetries":3}}`,
		`{"type":"llm/retry","data":{"turn":6,"step":1,"retry":2,"maxRetries":5,"failure":{"code":"SERVER","message":"provider private details"}}}`,
		`{"type":"llm/retry","data":{"turn":6,"step":1,"retry":"invalid","failure":{"code":"other-private-info"}}}`,
		`{"type":"step/end","data":{"turn":6,"step":1}}`,
		`{"type":"llm/retry","data":{"turn":6,"step":1,"retry":1,"maxRetries":3}}`,
	} {
		f, err := (packet{data: []byte(`{"params":` + event + `}`)}).decode()
		if err != nil {
			t.Fatal(err)
		}
		state.observe(r, f.Params)
	}
	if len(notes) != 2 || notes[0] != "DSH 模型服务异常，正在重试（2/5）" || notes[1] != "DSH 正在重试模型请求" {
		t.Fatalf("retry details: %q", notes)
	}
}

func TestInteractiveDSHProviderDiagnosticsStayPrivate(t *testing.T) {
	var state dshTurn
	state.observe(&turnRPC{}, object{"type": "turn/end", "data": map[string]any{"reason": map[string]any{"kind": "error", "error": map[string]any{"code": "SERVER", "message": "private provider details"}}}})
	if state.err == nil || strings.Contains(state.err.Error(), "private") {
		t.Fatal("expected safe terminal error")
	}
}
