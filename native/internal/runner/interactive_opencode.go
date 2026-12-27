package runner

import (
	"encoding/json"
	"errors"
	"strings"
)

// OpenCode owns its permission rules. Never rewrite them or turn a single
// approval into a persistent grant. The ACP process is private to this turn.
func (r *turnRPC) openCode(t Turn) error {
	init, err := r.handshake("initialize", object{
		"protocolVersion": 1, "clientCapabilities": object{},
		"clientInfo": object{"name": "workflow-lite", "version": "1"},
	})
	if err != nil || init["protocolVersion"] != json.Number("1") || !strings.EqualFold(init.get("agentInfo").str("name"), "OpenCode") {
		return errors.New("OpenCode ACP 初始化失败，请检查客户端路径和版本。")
	}
	params := object{"cwd": t.Workspace, "mcpServers": []object{}}
	id := t.Resume
	if id == "" {
		result, err := r.handshake("session/new", params)
		if err != nil || !strings.HasPrefix(result.str("sessionId"), "ses_") {
			return errors.New("OpenCode 未返回新会话，请检查登录状态和模型设置。")
		}
		id = result.str("sessionId")
	} else {
		caps := init.get("agentCapabilities").get("sessionCapabilities")
		if caps.get("resume") == nil || caps.get("list") == nil {
			return errors.New("当前 OpenCode 无法核对并续接原会话，请更新客户端。")
		}
		if !strings.HasPrefix(id, "ses_") || !r.acpOwnsSession(t) {
			return errors.New("无法确认 OpenCode 原会话属于当前工作区，指令未发送。")
		}
		params["sessionId"] = id
		// Unlike session/load, resume does not replay old tool events as
		// live updates. The result may omit the ID already in the request.
		result, err := r.handshake("session/resume", params)
		if err != nil || result["sessionId"] != nil && result.str("sessionId") != id {
			return errors.New("OpenCode 未能恢复所选会话，指令未发送。")
		}
	}
	if t.Model != "" {
		result, err := r.handshake("session/set_config_option", object{"sessionId": id, "configId": "model", "value": t.Model})
		if err != nil || !acpModelMatches(result, t.Model) {
			return errors.New("OpenCode 未确认所选模型，请检查提供方和模型设置。")
		}
	}
	if err := r.bind(t, id); err != nil {
		return err
	}
	request, err := r.request("session/prompt", object{"sessionId": id, "prompt": []object{{"type": "text", "text": t.Prompt}}})
	if err != nil {
		return err
	}
	return r.acpTurn(t.Workspace, id, request)
}

func acpModelMatches(result object, expected string) bool {
	options, _ := result["configOptions"].([]any)
	for _, raw := range options {
		opt, _ := raw.(map[string]any)
		if opt["id"] == "model" {
			return opt["currentValue"] == expected
		}
	}
	return false
}

// session/resume takes a cwd argument which may differ from the original
// session. Check the CLI's own directory listing before giving it that cwd.
func (r *turnRPC) acpOwnsSession(t Turn) bool {
	params := object{"cwd": t.Workspace}
	for range 10 {
		result, err := r.handshake("session/list", params)
		if err != nil {
			return false
		}
		sessions, _ := result["sessions"].([]any)
		for _, raw := range sessions {
			s, _ := raw.(map[string]any)
			if s["sessionId"] == t.Resume {
				return sameWorkspace(t.Workspace, object(s).str("cwd"))
			}
		}
		next := result.str("nextCursor")
		if next == "" || params["cursor"] == next {
			break
		}
		params["cursor"] = next
	}
	return false
}

func (r *turnRPC) acpTurn(workspace, id string, request json.Number) error {
	active := false
	ended := false
	defer func() {
		if !ended {
			_ = r.send(object{"method": "session/cancel", "params": object{"sessionId": id}})
		}
	}()
	tools := newTurnTools()
	for {
		f, err := r.next(r.ctx)
		if err != nil {
			return errors.New("OpenCode 未确认执行结果，指令可能已送达。请检查原会话，应用不会自动重发。")
		}
		if f.Method == "" && f.ID == request {
			ended = true
			if f.Result.str("stopReason") != "end_turn" || !active || len(tools.pending) != 0 || r.text.text() == "" {
				return errors.New("OpenCode 没有完整结束本轮，已停止接力。")
			}
			return nil
		}
		if f.Method != "" && f.ID != nil {
			if f.Method == "session/request_permission" {
				call := tools.pending[f.Params.get("toolCall").str("toolCallId")]
				if err := r.acpPermission(f, id, call); err != nil {
					return err
				}
			} else if err := r.unsupported(f.ID); err != nil {
				return err
			}
			continue
		}
		if f.Method != "session/update" || f.Params.str("sessionId") != id {
			continue
		}
		u := f.Params.get("update")
		kind := u.str("sessionUpdate")
		switch kind {
		case "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update":
			if !active {
				if err := r.accepted(); err != nil {
					return err
				}
				active = true
			}
		default:
			continue
		}
		if kind == "agent_message_chunk" && u.get("content").str("type") == "text" {
			_, _ = r.text.Write([]byte(u.get("content").str("text")))
		}
		if kind == "tool_call" || kind == "tool_call_update" {
			if err := tools.acpUpdate(r, workspace, u); err != nil {
				return err
			}
		}
	}
}

func (tools *turnTools) acpUpdate(r *turnRPC, workspace string, u object) error {
	id := u.str("toolCallId")
	switch u.str("status") {
	case "pending":
		return tools.begin(id, u.str("kind"))
	case "in_progress":
		call := tools.pending[id]
		if call == nil {
			return errors.New("OpenCode 工具缺少对应的调用记录，已停止接力。")
		}
		in := u.get("rawInput")
		if call.name == "execute" && in["command"] != nil {
			if u.str("kind") != "execute" || in["cwd"] != nil && !sameWorkspace(workspace, in.str("cwd")) ||
				in["workdir"] != nil && !sameWorkspace(workspace, in.str("workdir")) {
				tools.steps.reject(id)
			} else {
				tools.steps.propose(id, in.str("command"))
			}
		}
	case "failed":
		return errors.New("OpenCode 工具执行失败，已停止接力。")
	case "completed":
		raw := u.get("rawOutput")
		exit := raw.get("metadata")["exit"]
		if in := u.get("rawInput"); tools.steps[id] != "" && in != nil {
			if phaseStep(in.str("command")) != tools.steps[id] ||
				in["cwd"] != nil && !sameWorkspace(workspace, in.str("cwd")) ||
				in["workdir"] != nil && !sameWorkspace(workspace, in.str("workdir")) {
				tools.steps.reject(id)
			}
		}
		return tools.end(r, id, exit, acpToolText(u))
	}
	return nil
}

// v1 puts the result in rawOutput.output. v2 separates the exit code
// from the ACP content blocks. A tool-repair notice alone is not output.
func acpToolText(update object) string {
	var result strings.Builder
	result.WriteString(update.get("rawOutput").str("output"))
	blocks, _ := update["content"].([]any)
	for _, item := range blocks {
		block, _ := item.(map[string]any)
		content := object(block).get("content")
		text := strings.TrimSpace(content.str("text"))
		if block["type"] == "content" && content.str("type") == "text" && !strings.HasPrefix(text, "<tool-repair>") {
			result.WriteString(text)
		}
	}
	return result.String()
}

func (r *turnRPC) acpPermission(f frame, id string, current *pendingTool) error {
	p := f.Params
	call := p.get("toolCall")
	outcome := object{"outcome": "cancelled"}
	option := acpAllowOnce(p)
	allowed := false
	if current != nil && p.str("sessionId") == id && option != "" && call.str("toolCallId") != "" {
		info := call.get("rawInput")
		title := strings.TrimSpace(call.str("title"))
		if title != "" || len(info) > 0 {
			var err error
			allowed, err = r.confirmTool(f, current, "OpenCode · "+title, info)
			if err != nil {
				return err
			}
		}
	}
	if allowed {
		outcome = object{"outcome": "selected", "optionId": option}
	}
	if err := r.send(object{"id": f.ID, "result": object{"outcome": outcome}}); err != nil {
		return err
	}
	if !allowed {
		return errToolDeclined
	}
	return nil
}

func acpAllowOnce(params object) string {
	options, _ := params["options"].([]any)
	seen := map[string]bool{}
	id := ""
	for _, raw := range options {
		row, _ := raw.(map[string]any)
		key := object(row).str("optionId")
		if key == "" || seen[key] {
			return ""
		}
		seen[key] = true
		if row["kind"] == "allow_once" {
			// OpenCode chooses its persistent policy by optionId.
			if key != "once" || id != "" {
				return ""
			}
			id = key
		}
	}
	return id
}
