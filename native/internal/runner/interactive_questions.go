package runner

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Never upgrade a one-shot choice to a policy change. Only explicit,
// sufficiently described requests from the selected turn reach the UI.
func (r *turnRPC) respond(f frame, current bool, approval string) (bool, error) {
	q := Question{}
	dshMethod := f.Method == "approval/request" || f.Method == "user-question/ask"
	if current && dshMethod == r.dsh {
		switch f.Method {
		case "item/commandExecution/requestApproval", "item/fileChange/requestApproval", "approval/request":
			if approval != "" && len(approval) <= 16384 {
				q = Question{Kind: "approval", Message: approval}
			}
		case "item/tool/requestUserInput", "user-question/ask":
			if items := parseQuestions(f.Params, r.dsh); len(items) != 0 {
				q = Question{Kind: "input", Items: items}
			}
		}
	}
	var answer Reply
	if q.Kind == "" || r.ui.Ask == nil {
		r.activity("已拒绝不支持、信息不足或会话不符的客户端请求")
	} else {
		reply, withdrawn, err := r.ask(f, q)
		if err != nil || withdrawn {
			return false, err
		}
		if validReply(q, reply) && r.ctx.Err() == nil {
			answer = reply
		}
	}
	return answer.Allow, r.reply(f, answer)
}

func (r *turnRPC) reply(f frame, a Reply) error {
	result := object{}
	switch f.Method {
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
		result["decision"] = "decline"
		if a.Allow {
			result["decision"] = "accept"
		}
	case "approval/request":
		result["outcome"] = "rejected"
		if a.Allow {
			result["outcome"] = "allowed-once"
		}
	case "user-question/ask":
		if !a.Allow {
			result["cancelled"] = true
		} else {
			for i := range a.Answers {
				if a.Answers[i].Selected == nil {
					a.Answers[i].Selected = []string{}
				}
			}
			result["answers"] = a.Answers
		}
	case "item/tool/requestUserInput":
		answers := object{}
		if a.Allow {
			for _, answer := range a.Answers {
				values := append([]string{}, answer.Selected...)
				if answer.Custom != "" {
					values = append(values, answer.Custom)
				}
				answers[answer.ID] = object{"answers": values}
			}
		}
		result["answers"] = answers
	case "item/permissions/requestApproval":
		result = object{"permissions": object{}, "scope": "turn"}
	case "mcpServer/elicitation/request":
		result = object{"action": "decline", "content": nil}
	default:
		return r.unsupported(f.ID)
	}
	return r.send(object{"id": f.ID, "result": result})
}

// While the user is deciding, continue observing cancellation and expiration.
// Defer ordinary notifications to preserve callback order, with a fixed bound
// on memory even across several queued approvals. ACP and Pi can issue
// concurrent tool requests, which are answered individually in order.
func (r *turnRPC) ask(f frame, q Question) (Reply, bool, error) {
	ctx, cancel := context.WithTimeout(r.ctx, 15*time.Minute)
	done := make(chan struct{})
	var reply Reply
	var err error
	go func() {
		defer close(done)
		reply, err = r.ui.Ask(ctx, q)
	}()
	defer func() {
		cancel()
		<-done
	}()
	submitted := false
	ready := done
	for {
		// A reply racing with a queued withdrawal must not revive an
		// obsolete form. This loop is the only consumer of the frame queue.
		if submitted && len(r.frames) == 0 {
			if ctx.Err() != nil {
				return Reply{}, false, r.ctx.Err()
			}
			return reply, false, err
		}
		select {
		case <-ctx.Done():
			return Reply{}, false, r.ctx.Err()
		case <-ready:
			submitted, ready = true, nil
		case packet := <-r.frames:
			next, e := r.decodeFrame(packet)
			if e != nil {
				return Reply{}, false, e
			}
			if withdrawn(f, next) {
				r.backlog = append(r.backlog, next)
				return Reply{}, true, nil
			}
			if r.shared && (next.Params.str("threadId") != f.Params.str("threadId") ||
				codexTurnID(next.Params) != f.Params.str("turnId")) {
				continue
			}
			if next.ID != nil && next.Method != "" && r.engine != "opencode" {
				if e := r.reply(next, Reply{}); e != nil {
					return Reply{}, false, e
				}
				continue
			}
			r.backlogBytes += len(packet.data)
			if r.backlogBytes > 4<<20 || len(r.backlog) >= 512 {
				return Reply{}, false, errors.New("等待确认期间客户端消息过多，已中止。")
			}
			r.backlog = append(r.backlog, next)
		}
	}
}

func withdrawn(request, notification frame) bool {
	p, q := request.Params, notification.Params
	if request.Method == "extension_ui_request" {
		return notification.Method == "agent_settled"
	}
	if request.Method == "session/request_permission" {
		update := q.get("update")
		return notification.Method == "" || notification.Method == "session/update" &&
			p.str("sessionId") == q.str("sessionId") && p.get("toolCall").str("toolCallId") == update.str("toolCallId") &&
			(update.str("status") == "failed" || update.str("status") == "completed")
	}
	switch notification.Method {
	case "user-question.cancelled":
		return request.Method == "user-question/ask" && p.str("sessionId") == q.str("sessionId") && p.str("requestId") == q.str("requestId")
	case "serverRequest/resolved":
		return p.str("threadId") != "" && p.str("threadId") == q.str("threadId") && q["requestId"] == request.ID
	case "turn/completed":
		return p.str("threadId") != "" && p.str("threadId") == q.str("threadId") && p.str("turnId") == q.get("turn").str("id")
	case "session.event":
		return p.str("sessionId") != "" && p.str("sessionId") == q.str("sessionId") && q.get("event").str("type") == "turn/end"
	}
	return false
}

func parseQuestions(params object, dsh bool) []InputQuestion {
	requestID := "itemId"
	if dsh {
		requestID = "requestId"
	}
	if params.str(requestID) == "" || params["url"] != nil || params["intent"] != nil {
		return nil
	}
	raw, ok := params["questions"].([]any)
	if !ok || len(raw) == 0 {
		return nil
	}
	for _, item := range raw {
		q, _ := item.(map[string]any)
		if q["url"] != nil || q["intent"] != nil || (q["isSecret"] != nil && q["isSecret"] != false) {
			return nil
		}
	}
	data, err := json.Marshal(raw)
	var questions []InputQuestion
	if err != nil || len(data) > 65536 || json.Unmarshal(data, &questions) != nil {
		return nil
	}
	seen := map[string]bool{}
	for i := range questions {
		q := &questions[i]
		if strings.TrimSpace(q.ID) == "" || seen[q.ID] || strings.TrimSpace(q.Question) == "" || q.MultiSelect && !dsh {
			return nil
		}
		seen[q.ID] = true
		labels := map[string]bool{}
		for _, option := range q.Options {
			if strings.TrimSpace(option.Label) == "" || labels[option.Label] {
				return nil
			}
			labels[option.Label] = true
		}
		q.IsOther = q.IsOther || dsh || len(labels) == 0
	}
	return questions
}
