//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOversizedDialogueColdSelection(t *testing.T) {
	q := workspace(t, "codex", "s")
	cwd := filepath.Join(q.Root, "client")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/s.jsonl")
	data := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s","cwd":%q}}
{"type":"event_msg","timestamp":"1970-01-01T00:00:00.001Z","payload":{"type":"task_started","turn_id":"turnA"}}
`, cwd) + strings.Repeat(visible("s", "AgentMessage", "commentary", "Text", "reply", 5), 8193)
	create(t, path, []byte(data))
	events := New()
	v := events.Read(q).Version
	var logs DialogueReader
	click := VisitRead{Logs: &logs}
	msg, ok := click.ReadVisitAt(t.Context(), &v, q.Root, "codex_s", "canvas", 2, 10, false)
	if !ok || len(msg) != 8193 || click.Version == nil || len(logs.files) != 1 {
		t.Fatalf("unprepared click: ok=%v messages=%d markers=%d", ok, len(msg), len(logs.files))
	}
	var source dialogueSource
	for src, c := range logs.files {
		source = src
		if !c.oversized || c.warm || c.messages != nil || c.windows != nil || c.active.id != "" {
			t.Fatal("cold selection cached an oversized log")
		}
	}
	marker := logs.files[source]
	refresh := func(version LogVersion, keep bool) {
		t.Helper()
		poll := VisitRead{Logs: &logs, Automatic: true, Previous: click.Version}
		msg, ok := poll.ReadVisitAt(t.Context(), &version, q.Root, "codex_s", "canvas", 2, 10, false)
		if logs.files[source] != marker {
			t.Fatal("automatic refresh replaced a marker by rescanning the file")
		}
		if ok || len(msg) != 0 || (poll.Version != nil) != keep {
			t.Fatalf("automatic read: ok=%v messages=%d retained=%v, want %v", ok, len(msg), poll.Version != nil, keep)
		}
	}
	refresh(v, true)
	// A registered selection can remain authorized after its session
	// leaves the warm set. A dropped marker must not force a new scan.
	logs.Warm(t.Context(), q.Root, []string{"codex_s"})
	logs.Warm(t.Context(), q.Root, nil)
	if len(logs.files) != 0 {
		t.Fatal("ended warm subscription retained its cache")
	}
	// The same selection can be verified without borrowing a ninth slot.
	var keys []string
	for i := range 8 {
		id := fmt.Sprintf("other%d", i)
		keys = append(keys, "codex_"+id)
		create(t, filepath.Join(filepath.Dir(path), id+".jsonl"),
			[]byte(fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}`+"\n", id, cwd)))
	}
	if !logs.Warm(t.Context(), q.Root, keys) || len(logs.files) != 8 {
		t.Fatal("failed to fill all eight slots")
	}
	marker = nil
	refresh(v, true)
	if len(logs.files) != 8 {
		t.Fatal("selection grew the file budget")
	}
	logs.Warm(t.Context(), q.Root, nil)
	poll := VisitRead{Logs: &logs, Automatic: true, Previous: click.Version}
	if rows, ok := poll.ReadVisitAt(t.Context(), &v, q.Root, "codex_s", "canvas", 2, 10, false); ok || len(rows) != 0 || poll.Version != click.Version {
		t.Fatalf("lost authorized display after marker removal: messages=%d retained=%v", len(rows), poll.Version != nil)
	}
	marker = logs.files[source]
	if marker == nil || !marker.oversized || marker.warm || marker.messages != nil || marker.windows != nil {
		t.Fatal("poll did not restore a bounded marker for other automatic reads")
	}
	refresh(v, true)
	// The path of a previously valid turn can become a nested project.
	nested := filepath.Join(cwd, ".specrune")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	refresh(v, false)
	if err := os.Remove(nested); err != nil {
		t.Fatal(err)
	}
	// A write after the event projection invalidates a displayed selection
	// even though the previous committed prefix is still safe to read.
	add(t, path, []byte("\n"))
	refresh(v, false)
	// Replace the file while preserving all metadata except file identity.
	create(t, path+".new", []byte(data))
	if err := os.Chtimes(path+".new", v.stamp.ModTime(), v.stamp.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	refresh(events.Read(q).Version, false)
}
