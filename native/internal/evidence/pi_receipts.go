//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
)

type piChain struct {
	leaf      string
	pending   map[string]piTool
	switching bool
}

type piTool struct {
	name, cmd string
	at        int64
}

type piEntry struct {
	ID, ParentID, Type, Timestamp string
	Message                       struct {
		Role, ToolCallID, ToolName, StopReason string
		IsError, Content                       json.RawMessage
	}
}

type piBlock struct {
	Type, ID, Name, Text string
	Arguments            struct{ Command string }
}

func (l *relayLog) piEntry(q Query, line []byte) bool {
	var row piEntry
	if json.Unmarshal(line, &row) != nil || row.ID == "" || row.ParentID != l.pi.leaf || row.ID == l.pi.leaf {
		return false
	}
	l.pi.leaf = row.ID
	if row.Type != "message" {
		return true
	}
	m := row.Message
	when, err := time.Parse(time.RFC3339Nano, row.Timestamp)
	if err != nil {
		return false
	}
	at := when.UnixMilli()
	if m.Role == "toolResult" {
		p, ok := l.pi.pending[m.ToolCallID]
		delete(l.pi.pending, m.ToolCallID)
		if !ok || at < p.at || p.name != m.ToolName || string(m.IsError) != "false" || !piResultText(m.Content) {
			return true
		}
		if l.pi.switching {
			// Siblings can finish before the switch. Only its own confirmed
			// result can replace the last (private) request marker.
			if _, switches := boundary(p.cmd); !switches {
				return true
			}
			l.events = l.events[:len(l.events)-1]
			l.pi.switching = false
		}
		l.add(p.cmd, at, true)
		return true
	}
	clear(l.pi.pending)
	l.pi.switching = false
	if m.Role != "assistant" || at < l.started {
		return true
	}
	var blocks []piBlock
	if json.Unmarshal(m.Content, &blocks) != nil || len(blocks) > 256 {
		return true
	}
	seen := make(map[string]bool)
	switches := 0
	for _, b := range blocks {
		if b.Type != "toolCall" {
			continue
		}
		cmd := relayCommand(q, l.cwd, b.Name, b.Arguments.Command)
		if _, changes := boundary(cmd); changes {
			switches++
		}
		if m.StopReason != "toolUse" || b.ID == "" || len(b.ID) > 512 {
			continue
		}
		if seen[b.ID] {
			return false
		}
		seen[b.ID] = true
		if cmd != "" && cmd != foreignTaskSwitch {
			l.pi.pending[b.ID] = piTool{b.Name, cmd, at}
		}
	}
	if switches > 0 {
		l.add(foreignTaskSwitch, at, false)
		l.pi.switching = true
	}
	if switches > 1 {
		// Reply order does not establish the order of concurrent switches.
		clear(l.pi.pending)
	}
	return true
}

func piResultText(content json.RawMessage) bool {
	var blocks []piBlock
	if json.Unmarshal(content, &blocks) != nil {
		return false
	}
	text := false
	for _, b := range blocks {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			if client.MissingStep(b.Text) {
				return false
			}
			text = true
		}
	}
	return text
}

func readPiLog(ctx context.Context, q Query, prev *relayLog) *relayLog {
	f, st := findPiFile(q.Root, q.Session, true)
	if f == nil {
		return nil
	}
	defer f.Close()
	if prev != nil && unchanged(st, prev.file.stamp) && relayWorkspace(q.Root, prev.cwd) {
		return prev
	}
	turn, ok := piSession(f, st)
	if !ok || turn.id != q.Session || !relayWorkspace(q.Root, turn.cwd) || piFolder(turn.cwd) != filepath.Base(filepath.Dir(f.Name())) {
		return nil
	}
	l := &relayLog{cwd: turn.cwd, started: turn.created, pi: piChain{pending: map[string]piTool{}}}
	if prev != nil && prev.started == turn.created && prev.cwd == turn.cwd && prev.file.matches(f, st) {
		l.file = prev.file
		l.events = slices.Clone(prev.events)
		l.pi = prev.pi
		l.pi.pending = maps.Clone(prev.pi.pending)
	}
	r := bufio.NewReader(io.NewSectionReader(f, l.file.offset, st.Size()-l.file.offset))
	var record recordBuffer
	for l.file.offset < st.Size() {
		if ctx.Err() != nil {
			return nil
		}
		line, n, err := record.read(r)
		if err != nil || line == nil {
			return nil
		}
		// The first line has already been validated as a v3 session header.
		if l.file.offset > 0 && !l.piEntry(q, line) {
			return nil
		}
		l.file.offset += n
	}
	l.file.stamp = st
	l.file.tail = tailAt(f, l.file.offset)
	if after, err := f.Stat(); err != nil || !unchanged(after, st) {
		return nil
	}
	return l
}
