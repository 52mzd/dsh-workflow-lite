//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"cmp"
	"encoding/json"
	"slices"
	"time"
)

// A turn boundary is authoritative only when the client supplied the ID
// and a timestamp. No user text, tool output or model data belongs here.
type turnWindow struct {
	root, cwd   string
	id          string
	from, until int64
	switches    []taskSwitch
	firstSignal int64
	receipts    bool // Codex rolls out shell receipts per turn.
}

func (c *dialogueLog) window(at int64) (turnWindow, bool) {
	var found turnWindow
	if c.active.from > 0 && !c.foreign && at >= c.active.from {
		found = c.active
	}
	for _, w := range c.windows {
		if w.from <= at && at <= w.until {
			// Millisecond precision may put one turn's end on the next one's start.
			if found.id != "" {
				return turnWindow{}, false
			}
			found = w
		}
	}
	return found, found.id != ""
}

// ReadVisit resolves the turn, task switches and visible messages from one
// immutable log snapshot. The caller supplies the task's next step / archive
// limit. A missing or ambiguous turn never authorizes a time-only fallback.
func (logs *DialogueReader) ReadVisit(root, key, task string, at, until int64, initial bool) ([]Message, bool) {
	if at <= 0 || until < at || task == "" {
		return nil, false
	}
	c := logs.snapshot(root, key)
	if c == nil {
		return nil, false
	}
	w, ok := c.window(at)
	if !ok || !matchesWorkspace(w.root, w.cwd) {
		return nil, false
	}
	if w.until > 0 {
		until = min(until, w.until)
	}
	until, initiating, ok := w.taskInterval(task, at, until)
	if !ok {
		return nil, false
	}
	var prompt Message
	var result []Message
	for _, m := range c.messages {
		if m.Turn != w.id || m.At < w.from || m.At > until {
			continue
		}
		if m.At >= at {
			result = append(result, m)
		} else if initial && initiating && m.Role == "user" && m.At >= at-3*60*1000 && m.At >= prompt.At {
			prompt = m
		}
	}
	slices.SortStableFunc(result, func(a, b Message) int { return cmp.Compare(a.At, b.At) })
	if prompt.At > 0 {
		result = slices.Insert(result, 0, prompt)
	}
	return result, true
}

func (l *dialogueLog) startTurn(id string, at int64) {
	// Missing terminal records must not make a previous turn unbounded.
	l.active = turnWindow{}
	if id != "" && at > 0 {
		l.active = turnWindow{id: id, from: at, root: l.root, cwd: l.cwd}
	}
}
func (l *dialogueLog) endTurn(id string, at int64) {
	w := l.active
	l.active = turnWindow{}
	if l.foreign || w.id == "" || w.id != id || at < w.from {
		return
	}
	w.until = at
	l.windows = append(l.windows, w)
}

func (l *dialogueLog) codexBoundary(line []byte) bool {
	var r struct {
		Type, Timestamp string
		Payload         struct {
			Type string
			Turn string `json:"turn_id"`
		}
	}
	if json.Unmarshal(line, &r) != nil || r.Type != "event_msg" {
		return false
	}
	stamp, err := time.Parse(time.RFC3339Nano, r.Timestamp)
	var at int64
	if err == nil {
		at = stamp.UnixMilli()
	}
	switch r.Payload.Type {
	case "task_started":
		l.startTurn(r.Payload.Turn, at)
	case "task_complete", "turn_aborted":
		l.endTurn(r.Payload.Turn, at)
	default:
		return false
	}
	return true
}
