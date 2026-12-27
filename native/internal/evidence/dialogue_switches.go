//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// The native projection deliberately drops other tasks' events. Keep only
// switch times and normalized targets within each turn, never shell source.
type taskSwitch struct {
	at      int64
	target  string
	pending string
	step    int
}

func (w turnWindow) taskInterval(task string, at, until int64) (int64, bool, bool) {
	var last taskSwitch
	var tied bool
	for _, sw := range w.switches {
		if sw.at < w.from || w.until > 0 && sw.at > w.until {
			return 0, false, false
		}
		if sw.at > at {
			until = min(until, sw.at-1)
			continue
		}
		if sw.at >= last.at {
			tied = sw.at == last.at
			last = sw
		}
	}
	// A verified visit may come from an externally bound session. A switch
	// in this turn that contradicts it (e.g. a direct write to another task's
	// document) or two simultaneous switches invalidate the attribution.
	if tied || last.pending != "" || last.at != 0 && (last.target == "" || last.target != task && last.target != datePrefix.ReplaceAllString(task, "")) {
		return 0, false, false
	}
	// A user request preceding a later task's start is not its prompt.
	return until, last.at == at && w.firstSignal == at, true
}

// The same parser produces projection events and conversation boundaries.
// A switch outside this workspace also ends the current attribution.
func (w *turnWindow) observe(events []Event) {
	for _, event := range events {
		if w.id == "" || event.Tool != "exec" {
			continue
		}
		if strings.HasPrefix(event.Command, "specrune ") && (w.firstSignal == 0 || event.At < w.firstSignal) {
			w.firstSignal = event.At
		}
		if target, ok := boundary(event.Command); ok {
			w.switches = append(w.switches, taskSwitch{at: event.At, target: target})
		}
	}
}

// Legacy request-only turns. Modern Codex execution receipts supersede
// these tentative delimiters, as in native/internal/evidence/codex.go.
func (w *turnWindow) codexRequest(line []byte) {
	var row struct {
		Type, Timestamp string
		Payload         struct {
			Type, Name, Input string
			Arguments, Action json.RawMessage
		}
	}
	if json.Unmarshal(line, &row) != nil || row.Type != "response_item" {
		return
	}
	stamp, err := time.Parse(time.RFC3339Nano, row.Timestamp)
	if err != nil {
		return
	}
	p := row.Payload
	c := call{Type: p.Type, Name: p.Name, Arguments: p.Arguments, Input: p.Input}
	if p.Type == "local_shell_call" {
		c.Name, c.Arguments = "shell", p.Action
	} else if p.Type != "function_call" && p.Type != "custom_tool_call" {
		return
	}
	w.observe(appendCall(nil, w.root, w.cwd, c, stamp.UnixMilli(), 0))
}

// A pending DSH switch cuts off the previous task immediately. Only its
// own receipt can confirm the target. Older unpaired logs have no call ID.
func (w *turnWindow) dshCall(at int64, name string, raw json.RawMessage, id string, step int) {
	first := len(w.switches)
	w.observe(appendCall(nil, w.root, w.cwd, call{Name: name, Arguments: raw}, at, 0))
	for i := first; i < len(w.switches); i++ {
		sw := &w.switches[i]
		if len(id) > 1024 {
			sw.target = ""
		} else {
			sw.pending, sw.step = id, step
		}
	}
}

func (w turnWindow) waitingForSwitch() bool {
	return slices.ContainsFunc(w.switches, func(sw taskSwitch) bool { return sw.pending != "" })
}

func (w *turnWindow) dshReceipt(step int, m dshResult, err json.RawMessage) {
	id := m.id()
	if id == "" {
		return
	}
	i := slices.IndexFunc(w.switches, func(sw taskSwitch) bool { return sw.step == step && sw.pending == id })
	if i < 0 {
		return
	}
	// A decoder may discard this refresh on a torn zstd frame. Keep the
	// previous window and any concurrent reader's snapshot immutable.
	w.switches = slices.Clone(w.switches)
	sw := &w.switches[i]
	sw.pending = ""
	if len(err) > 0 && string(err) != "null" || m.failed() {
		sw.target = ""
	}
}
