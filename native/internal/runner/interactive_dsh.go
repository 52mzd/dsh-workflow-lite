package runner

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func newDSHSession() string {
	var id [16]byte
	_, _ = rand.Read(id[:])
	id[6], id[8] = id[6]&0x0f|0x40, id[8]&0x3f|0x80
	return fmt.Sprintf("session-%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

// SDK error frames can contain private provider or session details. Only
// describe the request we issued before binding or dispatching any input.
func dshHandshakeError(method string) error {
	switch method {
	case "initialize":
		return errors.New("DSH SDK 初始化失败，指令未发送。请检查 DSH 的模型、提供方和登录状态。")
	case "session/resume":
		return errors.New("DSH 恢复会话失败，指令未发送。请在 DSH 中检查原会话是否可用，或新建会话。")
	case "session/working-directory/get":
		return errors.New("无法读取 DSH 会话的工作目录，指令未发送。请核对原会话的工作区，或在当前工作区新建会话。")
	default:
		return errors.New("DSH SDK 握手失败，指令未发送。请检查 SDK 配置。")
	}
}

func (r *turnRPC) deepseek(t Turn) error {
	init, err := r.handshake("initialize", object{
		"cwd": t.Workspace, "approvalRequests": true,
		"capabilities": object{"userQuestions": true},
		"provider":     t.Provider,
		"model":        t.Model,
	})
	if err != nil {
		return err
	}
	if init.get("serverInfo").str("name") != "deepseek-harness-sdk-runtime" {
		return errors.New("请使用支持 SDK 的 DSH 客户端。")
	}
	defer func() { _, _ = r.request("shutdown", object{}) }()
	// The selected program or its user profile may differ from the
	// isolated probe. Never change clients or repeat input in this process.
	if err := r.checkDSHMethods(t.Resume != ""); err != nil {
		return err
	}
	id := t.Resume
	if id == "" {
		id = newDSHSession()
	} else {
		resumed, err := r.handshake("session/resume", object{"sessionId": id})
		if err != nil {
			return err
		}
		if resumed["sessionId"] != nil && resumed.str("sessionId") != id {
			return errors.New("DSH 恢复的会话与所选会话不符。")
		}
		dir, err := r.handshake("session/working-directory/get", object{"sessionId": id})
		if err != nil {
			return err
		}
		if !sameWorkspace(t.Workspace, dir.str("cwd")) {
			return errors.New("DSH 会话的工作目录已变化，请在当前工作区新建会话。")
		}
	}
	if err := r.bind(t, id); err != nil {
		return err
	}
	prompt, err := r.request("session/prompt", object{
		"sessionId": id, "contentBlocks": []object{{"type": "text", "text": t.Prompt}},
	})
	if err != nil {
		return err
	}
	var wait json.Number
	var state dshTurn
	state.reset()
	for {
		f, err := r.next(r.ctx)
		if err != nil {
			// A failed reply cannot prove that followup did not enqueue
			// the prompt. Never expose provider diagnostics or retry.
			return errors.New("DSH 未确认本轮执行结果，指令可能已送达。请先检查原会话，应用不会自动重发。")
		}
		p := f.Params
		switch {
		case f.Method != "" && f.ID != nil:
			current := p.str("sessionId") == id
			allowed, err := r.respond(f, current, state.approval(p))
			if err != nil {
				return err
			}
			if current && !allowed && f.Method == "approval/request" {
				state.steps.reject(p.str("callId"))
			}
		case f.Method == "session.event" && p.str("sessionId") == id:
			state.observe(r, p.get("event"))
		case f.Method == "subagent.started" && p.str("parentSessionId") == id:
			r.activity("DSH 正在运行子代理")
		case f.Method == "" && f.ID == prompt && wait == "":
			if f.Result.str("messageId") == "" || f.Result["sessionId"] != nil && f.Result.str("sessionId") != id {
				return errors.New("DSH 未确认接收任务。")
			}
			if err := r.accepted(); err != nil {
				return err
			}
			// Queue receipt does not indicate success. Wait until the root
			// and all managed descendants have delivered their final events.
			wait, err = r.request("session/wait", object{"sessionId": id})
			if err != nil {
				return err
			}
		case f.Method == "" && wait != "" && f.ID == wait:
			if f.Result == nil || !state.ended {
				return errors.New("DSH 未返回本轮结束记录。")
			}
			return state.err
		}
	}
}

type dshTurn struct {
	turn, step                int64
	identified, closed, ended bool
	err                       error
	steps                     phaseCalls
	commands, approvals       map[string]string
}

func (s *dshTurn) reset() {
	s.closed = false
	s.steps = phaseCalls{}
	s.commands = map[string]string{}
	s.approvals = map[string]string{}
}

func (s *dshTurn) observe(r *turnRPC, event object) {
	kind, data := event.str("type"), event.get("data")
	turnNumber, _ := data["turn"].(json.Number)
	stepNumber, _ := data["step"].(json.Number)
	turn, e1 := turnNumber.Int64()
	step, e2 := stepNumber.Int64()
	identified := e1 == nil && e2 == nil
	// IDs are scoped to a single SDK step and may be recycled in the next.
	if (kind == "step/start" || kind == "tool/call") && identified &&
		(!s.identified || turn > s.turn || turn == s.turn && step > s.step) {
		s.reset()
		s.identified, s.turn, s.step = true, turn, step
	}
	current := !s.closed && !s.ended && s.identified == identified && s.turn == turn && s.step == step
	msg := data.get("message")
	switch kind {
	case "llm/retry":
		if current {
			r.activity(dshRetryActivity(data))
		}
	case "step/end":
		if current {
			s.closed = true
		}
	case "assistant/message":
		blocks, _ := msg["content"].([]any)
		for _, value := range blocks {
			block, _ := value.(map[string]any)
			if block["type"] == "text" {
				_, _ = r.text.Write([]byte(object(block).str("text")))
			}
		}
	case "tool/call":
		if !current {
			return
		}
		tool := data.str("name")
		r.activity("调用工具 · " + cmp.Or(tool, "DSH"))
		if tool != "bash" && tool != "shell" && tool != "exec" {
			return
		}
		args := data.get("arguments")
		if raw := data.str("arguments"); raw != "" && json.Unmarshal([]byte(raw), &args) != nil {
			return
		}
		id, command := data.str("callId"), args.str("command")
		if id == "" || command == "" {
			return
		}
		if args["run_in_background"] != true {
			s.steps.propose(id, command)
		}
		if len(s.commands) < 32 && len(command) <= 16384 {
			s.commands[id] = command
		}
	case "approval/asked":
		if id, call := data.str("id"), data.str("callId"); id != "" && call != "" {
			s.approvals[id] = call
		}
	case "approval/decided":
		id := data.str("id")
		if data["outcome"] != "allowed-once" {
			s.steps.reject(s.approvals[id])
		}
		delete(s.approvals, id)
	case "tool/result":
		call := dshResultCall(msg)
		if !current || call == "" {
			return
		}
		delete(s.commands, call)
		for _, pending := range s.approvals {
			if pending == call {
				s.steps.reject(call)
			}
		}
		s.steps.finish(r, call, data["error"] == nil && successfulDSHResult(msg))
	case "turn/end":
		s.ended = true
		reason := data.get("reason")
		switch reason.str("kind") {
		case "completed":
		case "error":
			switch reason.get("error").str("code") {
			case "SERVER":
				s.err = errors.New("DSH 模型服务暂时不可用，请稍后继续会话。")
			default:
				s.err = errors.New("DSH 模型调用失败，请在 DSH 客户端检查模型和登录状态。")
			}
		case "blocked":
			s.err = errors.New("DSH 请求被阻止。")
		case "max-tokens":
			s.err = errors.New("DSH 达到模型输出上限。")
		default:
			s.err = errors.New("DSH 本轮未完成。")
		}
	}
}

// Only report the SDK retry counters and recognised failure classes. The
// provider's free-form message can include request details or credentials.
func dshRetryActivity(data object) string {
	label := "DSH 正在重试模型请求"
	if data.get("failure").str("code") == "SERVER" {
		label = "DSH 模型服务异常，正在重试"
	}
	retry, _ := data["retry"].(json.Number)
	limit, _ := data["maxRetries"].(json.Number)
	n, e1 := retry.Int64()
	maximum, e2 := limit.Int64()
	if e1 == nil && e2 == nil && n > 0 && n <= maximum {
		return fmt.Sprintf("%s（%d/%d）", label, n, maximum)
	}
	return label
}

func (s *dshTurn) approval(p object) string {
	tool := p.str("toolName")
	if strings.TrimSpace(tool) == "" {
		return ""
	}
	reason := cmp.Or(p.str("reason"), "客户端未提供说明")
	if tool == "bash" || tool == "shell" || tool == "exec" {
		cmd := s.commands[p.str("callId")]
		// Never offer a truncated or unidentifiable shell command for approval.
		if cmd == "" || s.closed {
			return ""
		}
		reason = cmd + "\n" + reason
	}
	return fmt.Sprintf("DSH · %s\n%s", tool, reason)
}

func dshResultCall(m object) string {
	id := ""
	for _, v := range []string{m.get("source").str("callId"), m.str("toolCallId"), m.str("callId")} {
		if v != "" {
			if id != "" && id != v {
				return ""
			}
			id = v
		}
	}
	return id
}

func successfulDSHResult(m object) bool {
	blocks, _ := m["content"].([]any)
	if m["role"] != "tool" || m["isError"] != false || len(blocks) != 1 {
		return false
	}
	block, _ := blocks[0].(map[string]any)
	text := object(block).str("text")
	if block["type"] != "text" || text == "" || missingStep(text) {
		return false
	}
	text = strings.TrimSpace(text)
	tail := text[strings.LastIndexByte(text, '\n')+1:]
	for _, prefix := range []string{"[exit code:", "[killed by signal:", "[timed out after ", "[stopped:", "[still running after ", "[sandbox:"} {
		if strings.HasPrefix(tail, prefix) {
			return false
		}
	}
	return true
}
