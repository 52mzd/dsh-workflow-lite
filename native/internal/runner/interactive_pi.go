package runner

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
)

//go:embed pi_approval.ts
var piApproval []byte

func checkPiResume(t Turn) error {
	if t.Resume == "" && t.SessionFile == "" {
		return nil
	}
	invalid := errors.New("无法核实 Pi 原会话文件和工作目录，指令未发送。")
	if t.Resume == "" || !filepath.IsAbs(t.SessionFile) || filepath.Ext(t.SessionFile) != ".jsonl" {
		return invalid
	}
	info, err := os.Lstat(t.SessionFile)
	if err != nil || !info.Mode().IsRegular() {
		return invalid
	}
	f, err := os.Open(t.SessionFile)
	if err != nil {
		return invalid
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) {
		return invalid
	}
	scanner := bufio.NewScanner(f)
	var header struct{ Type, ID, Cwd string }
	if !scanner.Scan() || json.Unmarshal(scanner.Bytes(), &header) != nil || header.Type != "session" || header.ID != t.Resume || !sameWorkspace(t.Workspace, header.Cwd) {
		return invalid
	}
	return nil
}

func piSubprocess(ctx context.Context, t Turn, h Hooks) error {
	if err := checkPiResume(t); err != nil {
		return err
	}
	// An explicit extension augments the user's existing configuration.
	// Never modify the project's own extension list or grant tools globally.
	dir, err := os.MkdirTemp("", "workflow-lite-pi-")
	if err != nil {
		return errors.New("无法创建 Pi 的临时审批目录。")
	}
	defer os.Remove(dir)
	file := filepath.Join(dir, "approval.ts")
	defer os.Remove(file)
	if err := os.WriteFile(file, piApproval, 0600); err != nil {
		return errors.New("无法准备 Pi 单次审批。")
	}
	args := []string{"--mode", "rpc", "-e", file}
	if t.Model != "" {
		args = append(args, "--model", t.Model)
	}
	if t.Resume != "" {
		args = append(args, "--session", t.SessionFile)
	}
	return subprocessTurn(ctx, t, h, args)
}

// Pi uses plain JSONL, not JSON-RPC. Preserve the original data as Params
// so queued records stay in order during a pending desktop approval.
func (p packet) piFrame() (frame, error) {
	if p.err != nil {
		return frame{}, p.err
	}
	d := json.NewDecoder(bytes.NewReader(p.data))
	d.UseNumber()
	var msg object
	if err := d.Decode(&msg); err != nil || len(bytes.TrimSpace(p.data[d.InputOffset():])) != 0 || msg.str("type") == "" {
		return frame{}, errors.New("Pi 未返回有效的 RPC 消息。")
	}
	return frame{Method: msg.str("type"), Params: msg}, nil
}

func (r *turnRPC) piReady(t Turn) (string, error) {
	ctx, cancel := context.WithTimeout(r.ctx, 90*time.Second)
	defer cancel()
	if err := r.send(object{"type": "get_state", "id": "state"}); err != nil {
		return "", err
	}
	var ready struct{ ID, Cwd string }
	for {
		f, err := r.next(ctx)
		if err != nil {
			return "", errors.New("Pi 启动失败，指令未发送。请检查客户端版本、模型和原会话。")
		}
		p := f.Params
		switch f.Method {
		case "extension_ui_request":
			switch p.str("method") {
			case "notify":
				if text, ok := strings.CutPrefix(p.str("message"), "workflow-lite-ready:"); ok {
					if ready.ID != "" || json.Unmarshal([]byte(text), &ready) != nil {
						return "", errors.New("Pi 审批扩展没有正确初始化。")
					}
				}
			case "confirm", "select", "editor", "input":
				return "", errors.New("Pi 启动需要额外确认。请在 Pi 中完成设置后重试。")
			}
		case "agent_start", "tool_execution_start":
			return "", errors.New("Pi 会话已有任务正在执行。")
		case "response":
			if p["id"] != "state" || p["command"] != "get_state" || p["success"] != true {
				return "", errors.New("无法读取 Pi 会话状态。")
			}
			state := p.get("data")
			id := state.str("sessionId")
			if ready.ID == "" || ready.ID != id || !sameWorkspace(t.Workspace, ready.Cwd) {
				return "", errors.New("Pi 未加载单次审批或工作区不符，指令未发送。")
			}
			if state["isStreaming"] != false || state["isCompacting"] != false || state["pendingMessageCount"] != json.Number("0") {
				return "", errors.New("Pi 尚未确认会话空闲，指令未发送。")
			}
			if t.Resume != "" && (!sameWorkspace(t.SessionFile, state.str("sessionFile")) || checkPiResume(t) != nil) {
				return "", errors.New("Pi 恢复的会话文件已变化，指令未发送。")
			}
			m := state.get("model")
			if m.str("id") == "" || m.str("id") == "unknown" || t.Model != "" && m.str("provider")+"/"+m.str("id") != t.Model {
				return "", errors.New("Pi 未确认模型，请检查客户端配置。")
			}
			return id, nil
		}
	}
}

func (r *turnRPC) piTurn(t Turn) error {
	id, err := r.piReady(t)
	if err != nil {
		return err
	}
	if err := r.bind(t, id); err != nil {
		return err
	}
	if err := r.send(object{"type": "prompt", "id": "prompt", "message": t.Prompt}); err != nil {
		return err
	}
	accepted, settled, complete := false, false, false
	defer func() {
		if !settled {
			_ = r.send(object{"type": "clear_queue", "id": "clear"})
			_ = r.send(object{"type": "abort", "id": "abort"})
		}
	}()
	tools := newTurnTools()
	for {
		f, err := r.next(r.ctx)
		if err != nil {
			return errors.New("Pi 未确认执行结果，指令可能已送达。请检查原会话，应用不会自动重发。")
		}
		p := f.Params
		if !accepted {
			if f.Method != "response" || p["id"] != "prompt" || p["command"] != "prompt" || p["success"] != true || p.get("data")["disposition"] != "started" {
				return errors.New("Pi 没有确认启动本轮，已停止接力。")
			}
			if err := r.accepted(); err != nil {
				return err
			}
			accepted = true
			continue
		}
		switch f.Method {
		case "extension_ui_request":
			if err := tools.piRequest(r, f, id); err != nil {
				return err
			}
		case "tool_execution_start":
			call := p.str("toolCallId")
			if err := tools.begin(call, p.str("toolName")); err != nil {
				return err
			}
			tools.pending[call].phase = phaseStep(p.get("args").str("command"))
		case "tool_execution_end":
			call := p.str("toolCallId")
			pending := tools.pending[call]
			result := p.get("result")
			if pending == nil || pending.name != p.str("toolName") || !pending.approved || p["isError"] != false || result["isError"] == true {
				return errors.New("Pi 工具未获批准或执行失败，已停止接力。")
			}
			raw := result.get("structuredContent")
			if err := tools.end(r, call, raw["exit_code"], raw.str("output")); err != nil {
				return err
			}
		case "message_start":
			if p.get("message")["role"] == "assistant" {
				complete = false
				r.text.buf.Reset()
				r.text.truncated = false
			}
		case "message_update":
			event := p.get("assistantMessageEvent")
			if event["type"] == "text_delta" {
				_, _ = r.text.Write([]byte(event.str("delta")))
			}
		case "message_end":
			m := p.get("message")
			if m["role"] == "assistant" {
				complete = m["stopReason"] == "stop"
				r.text.buf.Reset()
				r.text.truncated = false
				blocks, _ := m["content"].([]any)
				for _, block := range blocks {
					part, _ := block.(map[string]any)
					if part["type"] == "text" {
						_, _ = r.text.Write([]byte(object(part).str("text")))
					}
				}
			}
		case "agent_settled":
			settled = true
			if p["aborted"] != false || !complete || len(tools.pending) != 0 || r.text.text() == "" {
				return errors.New("Pi 没有完整结束本轮，已停止接力。")
			}
			return nil
		}
	}
}

func (s *turnTools) piRequest(r *turnRPC, f frame, session string) error {
	p := f.Params
	switch p.str("method") {
	case "confirm", "input", "editor", "select":
	case "notify":
		if strings.HasPrefix(p.str("message"), "workflow-lite-ready:") {
			return errors.New("Pi 会话已切换，已停止接力。")
		}
		if value, ok := strings.CutPrefix(p.str("message"), "workflow-lite-result:"); ok {
			var result struct{ ID, Tool, Command string }
			if json.Unmarshal([]byte(value), &result) != nil {
				return errors.New("Pi 工具回执无效，已停止接力。")
			}
			call := s.pending[result.ID]
			if call != nil && call.approved && call.name == result.Tool && call.phase != "" {
				command := client.PiCommand(session, call.name, result.Command)
				if phaseStep(command) == call.phase {
					s.steps.propose(result.ID, command)
				} else {
					s.steps.reject(result.ID)
				}
			}
		}
		return nil
	default:
		return nil
	}
	id := p.str("id")
	if id == "" {
		return errToolDeclined
	}
	title, hasTitle := p["title"].(string)
	message, hasMessage := p["message"].(string)
	call, ours := strings.CutPrefix(title, "workflow-lite-tool:")
	var allowed bool
	var err error
	if p["method"] == "confirm" && p["timeout"] == nil && hasTitle && hasMessage && len(message) <= maxApprovalBytes {
		if ours {
			var request struct {
				Tool  string
				Input object
			}
			pending := s.pending[call]
			if pending != nil && !pending.approved && json.Unmarshal([]byte(message), &request) == nil && request.Tool == pending.name {
				allowed, err = r.confirmTool(f, pending, "Pi · "+request.Tool, request.Input)
				if allowed {
					pending.approved = true
					if phaseStep(client.PiCommand(session, request.Tool, request.Input.str("command"))) != pending.phase {
						pending.phase = ""
					}
				}
			}
		} else if strings.TrimSpace(title+message) != "" {
			allowed, err = r.confirm(f, "Pi · "+title+"\n"+message)
		}
	}
	if err != nil {
		return err
	}
	if err := r.send(object{"type": "extension_ui_response", "id": id, "confirmed": allowed, "cancelled": !allowed}); err != nil {
		return err
	}
	if !allowed {
		return errToolDeclined
	}
	return nil
}
