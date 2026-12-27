//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

const codexPrefix = `{"timestamp":"2026-12-22T00:00:01.002Z","ordinal":197,"type":`

func TestSkipCodexHistoryWithoutBufferingOrLosingCursor(t *testing.T) {
	const event = codexPrefix + `"event_msg","payload":{"type":"task_started"}}` + "\n"
	history := codexPrefix + `"compacted","payload":{"body":"` + strings.Repeat("x", 1<<20) + `"}}`
	log := sessionLog{header: true}
	for _, skip := range []func([]byte) bool{skipNonEvent, log.skipNonCall} {
		reader := bufio.NewReaderSize(strings.NewReader(history+"\n"+event+history), 256)
		b := recordBuffer{skip: skip}
		for _, want := range []struct {
			value string
			n     int
			err   error
		}{{"", len(history) + 1, nil}, {event, len(event), nil}, {"", len(history), io.EOF}} {
			got, n, err := b.read(reader)
			if err != want.err || string(got) != want.value || n != int64(want.n) || cap(b.scratch) != 0 {
				t.Fatalf("returned %d bytes, consumed %d, error %v, allocated scratch %d", len(got), n, err, cap(b.scratch))
			}
		}
	}
}

func TestCodexPrefixFallbackAndReceipts(t *testing.T) {
	var log sessionLog
	if log.skipNonCall([]byte(codexPrefix + `"session_meta","payload":{}`)) {
		t.Fatal("skipped header")
	}
	log.header = true
	for _, line := range []string{
		`{"type":"response_item","timestamp":"...","payload":{"type":"function_call"}}`,
		codexPrefix + `"event_msg","payload":{"type":"item_completed"}}`,
		codexPrefix + `"\u0065vent_msg","payload":{"type":"task_complete"}}`,
		codexPrefix + `"event_msg","payload":{"body":"compacted"}}`,
		`{"timestamp":"...","extra":{"type":"compacted","payload":{}},"type":"event_msg"}`,
	} {
		if log.skipNonCall([]byte(line)) || skipNonEvent([]byte(line)) {
			t.Fatalf("discarded a possible event %s", line)
		}
	}
	const item = codexPrefix + `"response_item","payload":{"type":"`
	for _, kind := range []string{"function_call", "local_shell_call", "custom_tool_call"} {
		s := item + kind + `"}}`
		for i := 0; i <= len(s); i++ {
			if log.skipNonCall([]byte(s[:i])) {
				t.Fatalf("discarded %s at offset %d", kind, i)
			}
		}
	}
	out := []byte(item + `function_call_output","call_id":"id"}}`)
	if !log.skipNonCall(out) || !skipNonEvent(out) {
		t.Fatal("buffering unrelated output")
	}
	log.turn.recordSpawn("id", "collaboration", 0)
	if log.skipNonCall(out) {
		t.Fatal("lost acknowledgement")
	}
}
