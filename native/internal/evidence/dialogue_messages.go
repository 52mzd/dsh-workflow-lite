//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type part = struct{ Type, Text string }

func (l *dialogueLog) codex(line []byte, key sessionKey) {
	// When a client resumes a thread elsewhere, do not assume that the original
	// workspace remains authoritative for the next turn.
	if bytes.Contains(line, []byte(`"turn_context"`)) {
		var row struct {
			Type    string
			Payload struct{ Cwd string }
		}
		if json.Unmarshal(line, &row) == nil && row.Type == "turn_context" {
			l.foreign = !matchesWorkspace(key.root, row.Payload.Cwd)
			l.cwd = row.Payload.Cwd
			l.active.cwd = row.Payload.Cwd
			if l.foreign {
				l.active = turnWindow{}
			}
			return
		}
	}
	if !l.seeded && (bytes.Contains(line, []byte(`"task_started"`)) || bytes.Contains(line, []byte(`"task_complete"`)) || bytes.Contains(line, []byte(`"turn_aborted"`))) {
		if l.codexBoundary(line) {
			return
		}
	}
	if l.foreign || l.seeded {
		return
	}
	if !bytes.Contains(line, []byte(`"item_completed"`)) {
		if !l.active.receipts && l.active.id != "" && bytes.Contains(line, []byte("specrune")) && bytes.Contains(line, []byte("_call")) {
			l.active.codexRequest(line)
		}
		return
	}
	if !bytes.Contains(line, []byte(`"UserMessage"`)) && !bytes.Contains(line, []byte(`"AgentMessage"`)) && !bytes.Contains(line, []byte(`"CommandExecution"`)) {
		return
	}
	var r struct {
		Type, Timestamp string
		Payload         struct {
			Type   string
			Thread string `json:"thread_id"`
			Turn   string `json:"turn_id"`
			At     int64  `json:"completed_at_ms"`
			Item   struct {
				Type, Phase, Status, Cwd string
				ExitCode                 *int `json:"exit_code"`
				Command                  []string
				Content                  []part
			}
		}
	}
	if json.Unmarshal(line, &r) != nil {
		return
	}
	p := r.Payload
	if r.Type != "event_msg" || p.Type != "item_completed" {
		return
	}
	if p.Item.Type == "CommandExecution" {
		if l.active.id == "" || p.Thread != "" && p.Thread != key.id || p.Turn != "" && p.Turn != l.active.id {
			return
		}
		// Match the projection's timestamp and precedence. A modern code
		// cell may wrap many calls, each with its own execution receipt.
		if !l.active.receipts {
			l.active.receipts = true
			l.active.switches = nil
			l.active.firstSignal = 0
		}
		if p.Item.Status == "completed" && p.Item.ExitCode != nil && *p.Item.ExitCode == 0 {
			if stamp, err := time.Parse(time.RFC3339Nano, r.Timestamp); err == nil {
				p.At = stamp.UnixMilli()
			}
			cwd := l.active.cwd
			if p.Item.Cwd != "" {
				cwd = executionDir(p.Item.Cwd)
				if cwd == "" {
					l.active = turnWindow{}
					return
				}
			}
			l.active.observe(appendInvocation(nil, l.root, cwd, "exec", arguments{Argv: p.Item.Command}, p.At, 0))
		}
		return
	}
	if p.Thread != key.id || p.Turn == "" {
		return
	}
	if p.At == 0 {
		t, e := time.Parse(time.RFC3339Nano, r.Timestamp)
		if e != nil {
			return
		}
		p.At = t.UnixMilli()
	}
	switch p.Item.Type {
	case "UserMessage":
		l.add("user", p.Turn, p.At, p.Item.Content, "text")
	case "AgentMessage":
		if p.Item.Phase == "commentary" || p.Item.Phase == "final_answer" {
			l.add("assistant", p.Turn, p.At, p.Item.Content, "Text")
		}
	}
}

func (l *dialogueLog) dsh(line []byte) {
	if !bytes.Contains(line, []byte("turn/")) && !bytes.Contains(line, []byte("end-seed")) {
		if !bytes.Contains(line, []byte("message")) && !bytes.Contains(line, []byte("tool/call")) {
			return
		}
		if bytes.Contains(line, []byte(`"tool/result"`)) && !l.active.waitingForSwitch() {
			return
		}
	}
	var r struct {
		Type      string
		Time      int64
		SurfaceOp json.RawMessage
		Data      struct {
			Step      int
			CallID    string
			Error     json.RawMessage
			Turn      *int
			Name      string
			Arguments json.RawMessage
			Role      string
			Source    struct{ Kind string }
			Content   []part
			Message   dshResult
		}
	}
	if json.Unmarshal(line, &r) != nil {
		return
	}
	if r.Type == "session/end-seed" {
		l.seeded = false
		l.turn = ""
		return
	}
	if l.seeded {
		return
	}
	d := r.Data
	turn := l.turn
	if d.Turn != nil {
		turn = strconv.Itoa(*d.Turn)
	}
	switch r.Type {
	case "turn/start":
		if d.Turn == nil {
			l.turn = ""
		} else {
			l.turn = strconv.Itoa(*d.Turn)
		}
		l.startTurn(l.turn, r.Time)
	case "turn/end":
		id := ""
		if d.Turn != nil {
			id = strconv.Itoa(*d.Turn)
		}
		l.endTurn(id, r.Time)
		l.turn = ""
	case "tool/call":
		if turn == l.active.id && turn != "" {
			l.active.dshCall(r.Time, d.Name, d.Arguments, d.CallID, d.Step)
		}
	case "tool/result":
		if turn == l.active.id && turn != "" && (len(r.SurfaceOp) == 0 || string(r.SurfaceOp) == `"append"`) {
			l.active.dshReceipt(d.Step, d.Message, d.Error)
		}
	case "user/message":
		if d.Role == "user" && d.Source.Kind == "user" {
			l.add("user", turn, r.Time, d.Content, "text")
		}
	case "assistant/message":
		m := d.Message
		if m.Role == "assistant" && m.Source.Kind == "model" {
			l.add("assistant", turn, r.Time, m.Content, "text")
		}
	}
}

func (l *dialogueLog) add(role, turn string, at int64, parts []part, kind string) {
	if at <= 0 || turn == "" || l.active.id != turn {
		return
	}
	var texts []string
	for _, p := range parts {
		if p.Type != kind {
			continue
		}
		t := strings.TrimSpace(p.Text)
		if role == "user" {
			t = cleanInput(t)
		}
		if t != "" {
			texts = append(texts, t)
		}
	}
	if len(texts) == 0 {
		return
	}
	value := strings.Join(texts, "\n")
	if len(value) > 64<<10 {
		value = value[:64<<10]
		for !utf8.ValidString(value) {
			value = value[:len(value)-1]
		}
		value += "\n（长消息已截断）"
	}
	value = mask(value)
	if l.root != "" {
		value = strings.ReplaceAll(value, l.root, ".")
	}
	l.messages = append(l.messages, Message{role, value, at, turn})
}

func cleanInput(t string) string {
	if strings.Contains(t, "## My request:") {
		_, t, _ = strings.Cut(t, "## My request:")
		t = strings.TrimSpace(t)
	}
	if strings.HasPrefix(t, "<send_user_message_question_reply>") {
		t = strings.TrimPrefix(t, "<send_user_message_question_reply>")
		body, _, ok := strings.Cut(t, "</send_user_message_question_reply>")
		var rows []struct{ Answer string }
		if !ok || json.Unmarshal([]byte(body), &rows) != nil {
			return ""
		}
		var result []string
		for _, row := range rows {
			if a := strings.TrimSpace(row.Answer); a != "" {
				result = append(result, a)
			}
		}
		return strings.Join(result, "\n")
	}
	for _, tag := range []string{"# AGENTS.md instructions", "# Files mentioned by the user:", "<environment_context>", "<permissions instructions>", "<INSTRUCTIONS>", "<turn_aborted>", "<system", "<developer", "<app-context", "<subagent_notification", "<in-app-browser-context", "<skill", "<runtime-context", "<workflow-state"} {
		if strings.HasPrefix(t, tag) {
			return ""
		}
	}
	return t
}

// Avoid displaying common credential formats even in otherwise visible text.
// The browser must still render all returned data as untrusted plain text.
var credentials = regexp.MustCompile(`(?i)(\b(?:[a-z0-9]+[_-])*(?:api[_-]?key|access[_-]?token|refresh[_-]?token|token|password|passwd|secret|authorization|cookie|private[_-]?key)\b["']?\s*[:=]\s*["']?(?:(?:bearer|basic)\s+)?|\b(?:bearer|basic)\s+|(?:密码|密钥|口令)\s*[：:=]\s*)[^"'&\s,;]{3,}`)
var secretTokens = regexp.MustCompile(`(?i)(?:\b(?:sk-(?:proj-)?|gh[pours]_|github_pat_|xox[baprs]-)[A-Za-z0-9_.-]{12,}|\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+|https?://[^/:\s]+:[^@\s]+@)`)
var privateKey = regexp.MustCompile(`(?s)-----BEGIN [^-]*PRIVATE KEY-----.*?(?:-----END [^-]*PRIVATE KEY-----|$)`)

func mask(s string) string {
	s = privateKey.ReplaceAllString(s, "[已隐藏私钥]")
	s = credentials.ReplaceAllString(s, "${1}[已隐藏]")
	return secretTokens.ReplaceAllString(s, "[已隐藏]")
}
