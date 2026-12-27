//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import "bytes"

// A rollout often contains more compacted history and tool output than
// operations. Recognize only the writer's leading fields, before buffering a
// whole line. Never search inside user text. Short, reordered or non-standard
// headers go through the normal JSON decoder. Dialogue readers don't use this.
func codexEnvelope(prefix []byte) (kind, payload []byte) {
	rest, ok := bytes.CutPrefix(prefix, []byte(`{"timestamp":"`))
	if !ok {
		return nil, nil
	}
	_, rest, ok = bytes.Cut(rest, []byte(`"`))
	if !ok {
		return nil, nil
	}
	if tail, hasOrdinal := bytes.CutPrefix(rest, []byte(`,"ordinal":`)); hasOrdinal {
		rest = tail
		for len(rest) != 0 && rest[0] >= '0' && rest[0] <= '9' {
			rest = rest[1:]
		}
	}
	rest, ok = bytes.CutPrefix(rest, []byte(`,"type":"`))
	if !ok {
		return nil, nil
	}
	kind, rest, ok = bytes.Cut(rest, []byte(`"`))
	if !ok || bytes.IndexByte(kind, '\\') >= 0 {
		return nil, nil
	}
	payload, ok = bytes.CutPrefix(rest, []byte(`,"payload":`))
	if !ok {
		return nil, nil
	}
	return kind, payload
}

func skipNonEvent(prefix []byte) bool {
	kind, _ := codexEnvelope(prefix)
	return len(kind) != 0 && !bytes.Equal(kind, []byte("event_msg"))
}

func (l *sessionLog) skipNonCall(prefix []byte) bool {
	if !l.header {
		return false
	}
	kind, payload := codexEnvelope(prefix)
	switch string(kind) {
	case "", "event_msg":
		return false
	case "response_item":
		rest, known := bytes.CutPrefix(payload, []byte(`{"type":"`))
		if !known {
			return false
		}
		item, _, ok := bytes.Cut(rest, []byte(`"`))
		if !ok {
			return false
		}
		switch string(item) {
		case "message", "reasoning", "custom_tool_call_output", "agent_message", "additional_tools":
			return true
		case "custom_tool_call":
			return l.turn.shell && l.turn.patch
		case "function_call_output":
			// Desktop collaboration confirms a spawn in this record.
			return len(l.turn.spawns) == 0
		}
		return false
	}
	return true
}
