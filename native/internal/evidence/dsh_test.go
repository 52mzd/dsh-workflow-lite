//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func dshRequest(at int64, step int, id, command string) string {
	return fmt.Sprintf(`{"type":"tool/call","time":%d,"data":{"turn":1,"step":%d,"callId":%q,"name":"bash","arguments":%q}}`,
		at, step, id, fmt.Sprintf(`{"command":%q}`, command))
}

func dshAnswer(step int, id string, failed bool) string {
	return fmt.Sprintf(`{"type":"tool/result","surfaceOp":"append","data":{"turn":1,"step":%d,"message":{"role":"tool","source":{"callId":%q},"toolCallId":%q,"isError":%t}}}`,
		step, id, id, failed)
}

func TestDSHDispatchRequiresReceiptForTrail(t *testing.T) {
	root := canonical(t.TempDir())
	l := sessionLog{cwd: root}
	request := func(ms int, id string) string {
		return fmt.Sprintf(`{"type":"tool/call","time":%d,"data":{"turn":1,"step":1,"callId":%q,"name":"specrune_implement"}}`, ms, id)
	}
	l.readDSH([]byte(`{"type":"tool/call","time":100,"data":{"turn":1,"step":1,"name":"specrune_implement"}}`), root)
	l.readDSH([]byte(request(200, "paired")), root)
	pending := l.pending[0].events
	for _, line := range []string{
		dshAnswer(1, "paired", false),
		request(300, "failed"), dshAnswer(1, "failed", true),
		request(400, "missing"), `{"type":"step/end"}`,
	} {
		l.readDSH([]byte(line), root)
	}
	want := []Event{
		{At: 100, Tool: "specrune_implement", Via: "main", Unconfirmed: true},
		{At: 200, Tool: "specrune_implement", Via: "main"},
	}
	if !slices.Equal(l.events, want) || !pending[0].Unconfirmed {
		t.Fatalf("events %+v, original pending proposal %+v", l.events, pending)
	}
}

func TestDSHBatchRequiresOneConfirmedShellCall(t *testing.T) {
	root := canonical(t.TempDir())
	l := sessionLog{cwd: root}
	const phase = "specrune context --mode phase --step "
	const start = "specrune task start canvas && " + phase + "2.1"
	for _, line := range []string{
		dshRequest(100, 1, "a", start),
		dshRequest(100, 1, "b", phase+"2.2; "+phase+"2.3"),
		dshAnswer(1, "b", false),
	} {
		l.readDSH([]byte(line), root)
	}
	if len(l.events) != 0 {
		t.Fatal("published before the earlier call settled", l.events)
	}
	for _, line := range []string{
		dshAnswer(1, "a", false),
		dshRequest(100, 1, "c", start), dshAnswer(1, "c", true),
		dshRequest(100, 1, "", start),
	} {
		l.readDSH([]byte(line), root)
	}
	events := l.events
	if len(events) != 6 || events[0].Batch <= 0 || events[2].Batch <= 0 ||
		events[0].Batch != events[1].Batch || events[2].Batch != events[3].Batch ||
		events[0].Batch == events[2].Batch || events[4].Batch != 0 || events[5].Batch != 0 ||
		events[1].Command != phase+"2.1" || events[2].Command != phase+"2.2" {
		t.Fatal("lost shell or receipt boundaries", events)
	}
}

func TestDSHConfirmsCallsInRequestOrder(t *testing.T) {
	q := workspace(t, "dsh", "session-test")
	file := filepath.Join(os.Getenv("DSH_HOME"), "sessions", DSHProjectKey(q.Root), q.Session, "session.v4.jsonl.zstd")
	w, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	frame := func(lines ...string) []byte {
		return w.EncodeAll([]byte(strings.Join(lines, "\n")+"\n"), nil)
	}
	appendBytes(t, file, frame(
		fmt.Sprintf(`{"type":"session","id":%q,"cwd":%q,"version":4,"isSeeded":true}`, q.Session, q.Root),
		dshRequest(10, 1, "seed", "git commit"), `{"type":"session/end-seed"}`, dshAnswer(1, "seed", false),
		dshRequest(20, 2, "a", "specrune task start canvas"), dshAnswer(2, "a", false),
		dshRequest(30, 2, "b", "specrune task start other"),
		dshRequest(40, 2, "c", "specrune context --mode phase --step 2.1"), dshAnswer(2, "c", false),
	))
	r := New()
	if out := r.Read(q); len(out.Events) != 1 || out.Updated != 20 {
		t.Fatalf("published before the task switch was settled: %#v", out)
	}
	// The reader may parse the successful completion of b before noticing
	// the next frame is torn. Retry must see exactly the same pending state.
	first := frame(dshAnswer(2, "b", false))
	last := frame(dshRequest(50, 3, "d", "git commit"), dshAnswer(3, "d", true))
	appendBytes(t, file, append(first, last[:len(last)-4]...))
	if out := r.Read(q); len(out.Events) != 1 || out.Updated != 20 {
		t.Fatal(out)
	}
	appendBytes(t, file, last[len(last)-4:])
	if out := r.Read(q); len(out.Events) != 1 || out.Updated != 20 {
		t.Fatalf("foreign step attributed to canvas: %#v", out)
	}
	q.Dir = filepath.Join(q.Root, ".specrune/tasks/12-20-other")
	if out := r.Read(q); len(out.Events) != 2 || out.Events[0].At != 30 || out.Events[1].At != 40 {
		t.Fatalf("lost ordered results after frame retry: %#v", out)
	}
}

func TestDSHRejectsFailedAndMismatchedResults(t *testing.T) {
	root := canonical(t.TempDir())
	l := sessionLog{cwd: root}
	for _, line := range []string{
		dshRequest(10, 1, "a", "specrune task start other"),
		dshRequest(20, 1, "b", "specrune context --mode phase --step 2.2"),
		dshAnswer(1, "b", false), dshAnswer(1, "a", true),
		dshRequest(30, 1, "c", "git commit"),
		dshAnswer(2, "c", false),
		`{"type":"tool/result","data":{"turn":1,"step":1,"message":{"source":{"callId":"other"},"toolCallId":"c"}}}`,
		`{"type":"tool/result","surfaceOp":{"op":"replace"},"data":{"turn":1,"step":1,"message":{"toolCallId":"c"}}}`,
		`{"type":"tool/result","data":{"turn":1,"step":1,"message":{"source":{"callId":"c"},"content":[{"type":"text","text":"some output\n[exit code: 1]"}]}}}`,
		dshRequest(40, 1, "d", "git commit"),
		`{"type":"tool/result","data":{"turn":1,"step":1,"error":{"code":"interrupted"},"message":{"toolCallId":"d"}}}`,
		dshAnswer(1, "d", false),
		dshRequest(50, 1, "e", "git commit"),
		`{"type":"tool/result","data":{"turn":1,"step":1,"message":{"source":{"callId":"e"}}}}`,
	} {
		l.readDSH([]byte(line), root)
	}
	if len(l.pending) != 0 || len(l.events) != 2 || l.events[0].At != 20 || l.events[1].At != 50 {
		t.Fatal(l.events, l.pending)
	}
}

func TestDSHMissingResultDoesNotStallFollowingSteps(t *testing.T) {
	root := canonical(t.TempDir())
	l := sessionLog{cwd: root}
	for _, line := range []string{
		dshRequest(10, 1, "a", "git commit"),
		dshRequest(20, 1, "b", "specrune context --mode phase --step 2.2"), dshAnswer(1, "b", false),
		`{"type":"step/end","data":{"turn":1,"step":1}}`,
		dshRequest(30, 2, "c", "specrune task start other"),
		dshRequest(40, 2, "d", "git commit"), dshAnswer(2, "d", false),
		dshRequest(50, 3, "a", "specrune task start canvas"), dshAnswer(1, "a", false),
		dshAnswer(3, "a", false),
		dshRequest(60, 3, "", "specrune task finish"),
	} {
		l.readDSH([]byte(line), root)
	}
	if len(l.pending) != 0 || len(l.events) != 3 || l.events[0].At != 20 || l.events[1].At != 50 || l.events[2].At != 60 {
		t.Fatal(l.events, l.pending)
	}
}

func TestDSHBatchRejectsMaskedFailures(t *testing.T) {
	root := canonical(t.TempDir())
	const phase = "specrune context --mode phase --step "
	const conditional = "cat /dev/null/missing && " + phase + "2.1"
	for _, tt := range []struct {
		cmd     string
		ordered bool
	}{
		{"! exit 0; " + phase + "2.1; " + phase + "2.2", false},
		{"eval 'exit 0'; " + phase + "2.1; " + phase + "2.2", false},
		{"set -n; " + phase + "2.1; " + phase + "2.2", false},
		{"set -e; mkdir -p docs; " + phase + "2.1; " + phase + "2.2", true},
		{"cat /dev/null/missing || exit 0; " + phase + "2.1; " + phase + "2.2", false},
		{"if true; then exit 0; fi; " + phase + "2.1; " + phase + "2.2", false},
		{conditional + "; " + phase + "2.2", false},
		{conditional + " || true\n" + phase + "2.2", false},
		{phase + "2.2; " + conditional + " || true", false},
		{phase + "2.2; " + phase + "2.3 && " + phase + "2.4", true},
		{phase + "2.2 && " + phase + "2.3 && " + phase + "2.4", true},
		{phase + "2.2\n" + phase + "2.3", true},
	} {
		l := sessionLog{cwd: root}
		l.readDSH([]byte(dshRequest(100, 1, "call", tt.cmd)), root)
		l.readDSH([]byte(dshAnswer(1, "call", false)), root)
		if len(l.events) < 2 {
			t.Fatal("missing legacy signals", tt.cmd)
		}
		for _, event := range l.events {
			if (event.Batch != 0) != tt.ordered {
				t.Errorf("batch=%d, ordered=%t for %q", event.Batch, tt.ordered, tt.cmd)
				break
			}
		}
	}
}
