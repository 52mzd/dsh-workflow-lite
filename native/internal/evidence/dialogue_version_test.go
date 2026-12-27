//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestProjectedDialogueUsesCommittedDSHFrames(t *testing.T) {
	q := workspace(t, "dsh", "session-q")
	path := filepath.Join(os.Getenv("DSH_HOME"), "sessions", DSHProjectKey(q.Root), q.Session, "session.v4.jsonl.zstd")
	w, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	frame := func(lines ...string) []byte {
		return w.EncodeAll([]byte(strings.Join(lines, "\n")+"\n"), nil)
	}
	first := frame(
		fmt.Sprintf(`{"type":"session","id":%q,"cwd":%q}`, q.Session, q.Root),
		`{"type":"turn/start","time":10,"data":{"turn":1}}`,
		dshRequest(20, 1, "a", "specrune context --mode phase --step 2.2"), dshAnswer(1, "a", false),
		`{"type":"assistant/message","time":21,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"review"}]}}}`,
	)
	second := frame(
		dshRequest(30, 2, "b", "specrune context --mode phase --step 2.3"), dshAnswer(2, "b", false),
		`{"type":"assistant/message","time":31,"data":{"turn":1,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"repair"}]}}}`,
	)
	appendBytes(t, path, first)
	events := New()
	if len(events.Read(q).Events) != 1 {
		t.Fatal("missing first event")
	}
	appendBytes(t, path, second[:len(second)-3])
	during := events.Read(q)
	appendBytes(t, path, second[len(second)-3:])
	var logs DialogueReader
	read := func(v LogVersion, at int64, want string) {
		t.Helper()
		got, ok := logs.ReadVisitAt(t.Context(), &v, q.Root, "dsh_q", "canvas", at, 100, false)
		if !ok || len(got) != 1 || got[0].Text != want {
			t.Fatalf("visit %d got %+v (ok=%v), want %s", at, got, ok, want)
		}
	}
	read(during.Version, 20, "review")
	if !logs.Warm(t.Context(), q.Root, []string{"dsh_q"}) || len(logs.files) != 1 {
		t.Fatal("warm cache could not catch up")
	}
	for src, c := range logs.files {
		if len(c.messages) != 2 {
			t.Fatal("lost a compressed frame", c.messages)
		}
		firstMessage := &c.messages[0]
		if _, ok := logs.ReadVisitAt(t.Context(), &during.Version, q.Root, "dsh_q", "canvas", 20, 100, false); ok {
			t.Fatal("stale projection used newer messages")
		}
		read(events.Read(q).Version, 30, "repair")
		if logs.files[src] != c || &c.messages[0] != firstMessage {
			t.Fatal("a lagging projection rewound the warm cache")
		}
	}
}
