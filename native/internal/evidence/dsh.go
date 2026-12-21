//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// DSH can complete parallel calls out of order. Keep only the observations
// extracted from each request, never its full arguments or result content.
type dshProposal struct {
	turn, step int
	id         string
	events     []Event
	done       bool
}

type dshPending []dshProposal

// The events in a proposal are immutable. A partial zstd frame must not
// consume the pending call from the last committed frame.
func (p dshPending) clone() dshPending { return slices.Clone(p) }

// An unfinished task switch blocks younger observations until it resolves.
// At step boundaries DSH abandons unanswered calls. Discard ambiguous work
// behind an unanswered switch, but do not stall the next step or turn.
func (l *sessionLog) drainDSH(closing bool) {
	uncertain := false
	for len(l.pending) != 0 {
		p := l.pending[0]
		if !p.done && !closing {
			return
		}
		l.pending = l.pending[1:]
		for _, e := range p.events {
			if _, switchTask := boundary(e.Command); switchTask {
				uncertain = !p.done
			}
			if p.done && !uncertain {
				if p.id != "" {
					e.Unconfirmed = false
				}
				l.events = append(l.events, e)
			}
		}
	}
	l.pending = nil
}

type dshResult struct {
	Role, ToolCallID, CallID string
	Source                   struct{ CallID, Kind string }
	IsError                  bool
	Content                  []struct{ Type, Text string }
}

func (m dshResult) id() string {
	var id string
	for _, candidate := range []string{m.ToolCallID, m.Source.CallID, m.CallID} {
		if candidate != "" {
			if id != "" && candidate != id {
				return ""
			}
			id = candidate
		}
	}
	return id
}

// Some shell tools report process failure as a status line on a successful
// tool response. Inspect that line only, never mine output for more steps.
func (m dshResult) failed() bool {
	if m.IsError || (m.Role != "" && m.Role != "tool") {
		return true
	}
	for _, part := range m.Content {
		if part.Type != "text" {
			continue
		}
		text := strings.TrimSpace(part.Text)
		tail := text[strings.LastIndexByte(text, '\n')+1:]
		for _, prefix := range []string{"[exit code:", "[killed by signal:", "[timed out after ", "[stopped:", "[still running after ", "[sandbox:"} {
			if strings.HasPrefix(tail, prefix) && tail != "[exit code: 0]" {
				return true
			}
		}
	}
	return false
}

func (l *sessionLog) readDSH(line []byte, root string) {
	if !bytes.Contains(line, []byte("tool/call")) && !bytes.Contains(line, []byte("session/end-seed")) {
		if len(l.pending) == 0 || (!bytes.Contains(line, []byte("tool/result")) &&
			!bytes.Contains(line, []byte("step/")) && !bytes.Contains(line, []byte("turn/"))) {
			return
		}
	}
	var row struct {
		Type      string
		Time      int64
		SurfaceOp json.RawMessage
		Data      struct {
			call
			Turn, Step int
			CallID     string
			Message    dshResult
			Error      json.RawMessage
		}
	}
	if json.Unmarshal(line, &row) != nil {
		return
	}
	if row.Type == "session/end-seed" {
		l.seeded, l.pending = false, nil
		return
	}
	if l.seeded {
		return
	}
	d := row.Data
	switch row.Type {
	case "turn/start", "turn/end", "step/start", "step/end":
		l.drainDSH(true)
	case "tool/call":
		if row.Time <= 0 || len(d.CallID) > 1024 {
			return
		}
		// Step/turn changes also bound the queue on older or interrupted
		// logs missing the corresponding end marker.
		if len(l.pending) != 0 && (len(l.pending) >= 256 ||
			l.pending[0].turn != d.Turn || l.pending[0].step != d.Step) {
			l.drainDSH(true)
		}
		// A pairable request is held until its result confirms success.
		// Legacy request-only logs carry no proof of execution order.
		var batch int
		if d.CallID != "" {
			batch = l.nextBatch()
		}
		events := appendCall(nil, root, l.cwd, d.call, row.Time, batch)
		if len(events) == 0 {
			return
		}
		// Legacy call-only records do not carry a pairable call ID.
		l.pending = append(l.pending, dshProposal{
			turn: d.Turn, step: d.Step, id: d.CallID, events: events, done: d.CallID == "",
		})
		l.drainDSH(false)
	case "tool/result":
		id := d.Message.id()
		if id == "" || (len(row.SurfaceOp) > 0 && string(row.SurfaceOp) != `"append"`) {
			return
		}
		for i := range l.pending {
			p := &l.pending[i]
			if p.id != id || p.turn != d.Turn || p.step != d.Step || p.done {
				continue
			}
			p.done = true
			if (len(d.Error) != 0 && string(d.Error) != "null") || d.Message.failed() {
				p.events = nil
			}
			l.drainDSH(false)
			return
		}
	}
}
