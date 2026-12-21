package runner

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func (r *turnRPC) initializeCodex() error {
	if _, err := r.handshake("initialize", object{
		"clientInfo":   object{"name": "workflow_lite_go", "version": "0.1.0"},
		"capabilities": object{"experimentalApi": false},
	}); err != nil {
		return err
	}
	return r.send(object{"method": "initialized", "params": object{}})
}

func (r *turnRPC) codex(t Turn) error {
	if err := r.initializeCodex(); err != nil {
		return err
	}
	// Preserve the selected CLI's sandbox and policy. Only the user may
	// grant one-off requests, never the automated approval reviewer.
	params := object{"cwd": t.Workspace, "approvalsReviewer": "user"}
	if t.Model != "" {
		params["model"] = t.Model
	}
	if t.Provider != "" {
		params["modelProvider"] = t.Provider
	}
	method := "thread/start"
	if t.Resume != "" {
		method = "thread/resume"
		params["threadId"], params["excludeTurns"] = t.Resume, true
	}
	result, err := r.handshake(method, params)
	if err != nil {
		return err
	}
	thread := result.get("thread")
	threadID := thread.str("id")
	if thread.get("status").str("type") == "active" {
		return errors.New("Codex 会话已有正在执行的任务。")
	}
	if thread["cwd"] != nil && !sameWorkspace(t.Workspace, thread.str("cwd")) {
		return errors.New("Codex 会话的工作目录已变化。")
	}
	return r.runCodexTurn(t, threadID)
}

func (r *turnRPC) runCodexTurn(t Turn, threadID string) error {
	if err := r.bind(t, threadID); err != nil {
		return err
	}
	params := object{"threadId": threadID, "input": []object{{"type": "text", "text": t.Prompt}}}
	if r.shared {
		// Binding can scan local logs or wait for the workflow service.
		// The other client may have started a turn in the meantime.
		if err := r.checkSharedIdle(t); err != nil {
			return err
		}
		params["clientUserMessageId"] = rand.Text()
	}
	if err := r.ctx.Err(); err != nil {
		return err
	}
	sent, err := r.request("turn/start", params)
	if err != nil {
		return err
	}
	var turn string
	defer func() {
		if r.ctx.Err() != nil && turn != "" {
			_, _ = r.request("turn/interrupt", object{"threadId": threadID, "turnId": turn})
		}
	}()
	// A shared server broadcasts events for every subscriber. Only the
	// response to our request identifies which turn we may control.
	if r.shared {
		turn, err = r.confirmSharedTurn(threadID, sent, params.str("clientUserMessageId"))
		if err != nil {
			return err
		}
		if err := r.accepted(); err != nil {
			return err
		}
	}
	streamed := map[string]bool{}
	steps := phaseCalls{}
	accepted := r.shared
	for {
		f, err := r.next(r.ctx)
		if err != nil {
			return err
		}
		p := f.Params
		if f.Method == "" {
			if f.ID == sent && !accepted {
				active := f.Result.get("turn").str("id")
				if active == "" || turn != "" && turn != active {
					return errors.New("Codex 未确认本轮执行标识。")
				}
				turn, accepted = active, true
				if err := r.accepted(); err != nil {
					return err
				}
			}
			continue
		}
		same := p.str("threadId") == threadID
		if r.shared && (!same || turn == "" || codexTurnID(p) != turn) {
			continue
		}
		if f.ID != nil {
			current := same && turn != "" && p.str("turnId") == turn
			allowed, err := r.respond(f, current, codexApproval(f))
			if err != nil {
				return err
			}
			if current && !allowed && f.Method == "item/commandExecution/requestApproval" {
				steps.reject(p.str("itemId"))
			}
			continue
		}
		if !same {
			continue
		}
		if f.Method == "turn/started" {
			id := p.get("turn").str("id")
			if id == "" || turn != "" && turn != id {
				return errors.New("Codex 执行轮次不匹配。")
			}
			turn = id
		}
		if turn == "" || codexTurnID(p) != turn {
			continue
		}
		item := p.get("item")
		switch f.Method {
		case "item/agentMessage/delta":
			if id := p.str("itemId"); id != "" {
				streamed[id] = true
				_, _ = r.text.Write([]byte(p.str("delta")))
			}
		case "item/started":
			switch item.str("type") {
			case "commandExecution":
				r.activity("正在运行命令")
				steps.propose(item.str("id"), item.str("command"))
			case "fileChange":
				r.activity("正在修改文件")
			case "mcpToolCall":
				r.activity("调用工具 · " + cmp.Or(item.str("tool"), "MCP"))
			case "webSearch":
				r.activity("正在搜索网页")
			case "collabAgentToolCall":
				r.activity("正在与子代理协作")
			}
		case "item/completed":
			id := item.str("id")
			switch item.str("type") {
			case "agentMessage":
				if !streamed[id] {
					_, _ = r.text.Write([]byte(item.str("text")))
				}
				delete(streamed, id)
			case "commandExecution":
				success := item["status"] == "completed" && item["exitCode"] == json.Number("0") &&
					!missingStep(item.str("aggregatedOutput")) && phaseStep(item.str("command")) == steps[id]
				steps.finish(r, id, success)
			}
		case "turn/completed":
			finished := p.get("turn")
			if finished["id"] != turn || !accepted {
				return errors.New("Codex 未确认本轮执行。")
			}
			switch finished.str("status") {
			case "completed":
				return nil
			case "interrupted":
				return errors.New("Codex 本轮已中断。")
			default:
				return errors.New(shortMessage(cmp.Or(finished.get("error").str("message"), "Codex 本轮执行失败。")))
			}
		}
	}
}

func codexTurnID(p object) string {
	return cmp.Or(p.str("turnId"), p.get("turn").str("id"))
}

func codexApproval(f frame) string {
	p := f.Params
	reason := p.str("reason")
	switch f.Method {
	case "item/commandExecution/requestApproval":
		if cmd := p.str("command"); strings.TrimSpace(cmd) != "" {
			return fmt.Sprintf("Codex · 执行命令\n%s\n%s\n%s", p.str("cwd"), cmd, reason)
		}
	case "item/fileChange/requestApproval":
		if p["grantRoot"] == nil && strings.TrimSpace(reason) != "" {
			return "Codex · 修改文件\n" + reason
		}
	}
	return ""
}
