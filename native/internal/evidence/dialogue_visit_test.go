//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestReadVisitDSHTaskSwitch(t *testing.T) {
	logs := new(DialogueReader)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := t.TempDir()
	t.Setenv("DSH_HOME", home)
	file := filepath.Join(home, "sessions", DSHProjectKey(root), "session-q", "session.v4.jsonl.zstd")
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	header := fmt.Sprintf(`{"type":"session","id":"session-q","cwd":%q}`+"\n", root)
	first := header + `{"type":"turn/start","time":10,"data":{"turn":1}}
{"type":"user/message","time":14,"data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"for A"}]}}
{"type":"user/message","time":15,"data":{"turn":2,"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"other turn"}]}}
{"type":"tool/call","time":20,"data":{"turn":1,"step":1,"callId":"a","name":"bash","arguments":"{\"command\":\"specrune task start a\"}"}}
{"type":"tool/result","time":21,"data":{"turn":1,"step":1,"message":{"role":"tool","source":{"callId":"a"},"content":[{"type":"text","text":"specrune task start b"}]}}}
{"type":"assistant/message","time":22,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"A"}]}}}
{"type":"assistant/message","time":23,"data":{"turn":2,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"wrong turn"}]}}}
`
	check := func(task string, at int64, want ...string) {
		t.Helper()
		messages, ok := logs.ReadVisit(root, "dsh_q", task, at, 100, true)
		var got []string
		for _, m := range messages {
			got = append(got, m.Text)
		}
		if !ok || !slices.Equal(got, want) {
			t.Errorf("visit %s/%d got %q (ok=%v), want %q", task, at, got, ok, want)
		}
	}
	create(t, file, enc.EncodeAll([]byte(first), nil))
	check("12-22-a", 20, "for A", "A")
	frame := enc.EncodeAll([]byte(`{"type":"tool/call","time":30,"data":{"turn":1,"step":2,"callId":"b","name":"bash","arguments":{"command":"specrune task start b"}}}
{"type":"tool/result","time":31,"data":{"turn":1,"step":2,"message":{"role":"tool","toolCallId":"b"}}}
{"type":"assistant/message","time":32,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"B"}]}}}
{"type":"tool/call","time":40,"data":{"turn":1,"name":"shell","arguments":{"argv":["specrune","task","start","a"]}}}
{"type":"assistant/message","time":42,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"A resumed"}]}}}
{"type":"turn/end","time":50,"data":{"turn":1}}
`), nil)
	add(t, file, frame[:len(frame)-3])
	check("12-22-a", 20, "for A", "A")
	add(t, file, frame[len(frame)-3:])
	check("12-22-a", 20, "for A", "A")
	check("12-22-b", 30, "B")
	check("12-22-a", 40, "A resumed")
}

func TestDSHPendingSwitchCannotClaimMessages(t *testing.T) {
	var c dialogueLog
	for _, line := range []string{
		`{"type":"turn/start","time":10,"data":{"turn":1}}`,
		`{"type":"tool/call","time":20,"data":{"turn":1,"step":1,"callId":"b","name":"bash","arguments":{"command":"specrune task start b"}}}`,
	} {
		c.dsh([]byte(line))
	}
	check := func(w turnWindow, want bool) {
		t.Helper()
		// A direct document write can give B a visit even without a successful switch.
		_, _, ok := w.taskInterval("12-22-b", 25, 40)
		if ok != want {
			t.Errorf("B may claim replies = %v, want %v", ok, want)
		}
	}
	check(c.active, false)
	before := c
	c.dsh([]byte(`{"type":"tool/result","time":21,"data":{"turn":1,"step":1,"message":{"role":"tool","toolCallId":"b","isError":true}}}`))
	check(c.active, false)
	c = before
	c.dsh([]byte(`{"type":"tool/result","time":21,"data":{"turn":1,"step":1,"message":{"role":"tool","toolCallId":"b","content":[{"type":"text","text":"[exit code: 1]"}]}}}`))
	check(c.active, false)
	c = before
	c.dsh([]byte(`{"type":"tool/result","time":21,"data":{"turn":1,"step":1,"message":{"role":"tool","toolCallId":"b"}}}`))
	check(c.active, true)
	check(before.active, false)
}
