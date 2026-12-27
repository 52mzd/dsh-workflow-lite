//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWarmDialogueIncrementalAndReplaced(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	t.Setenv("DSH_HOME", t.TempDir())
	root, _ = filepath.EvalSymlinks(root)
	file := filepath.Join(home, "sessions/s.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s","cwd":%q}}
{"type":"event_msg","timestamp":"1970-01-01T00:00:00.001Z","payload":{"type":"task_started","turn_id":"turnA"}}
`, root)
	message := func(text string) string { return visible("s", "AgentMessage", "commentary", "Text", text, 5) }
	create(t, file, []byte(header+message("first")))
	dsh := filepath.Join(os.Getenv("DSH_HOME"), "sessions", DSHProjectKey(root), "session-other/session.v4.jsonl")
	create(t, dsh, []byte(fmt.Sprintf(`{"type":"session","id":"session-other","cwd":%q}
{"type":"turn/start","time":1,"data":{"turn":1}}
`, root)))
	var logs DialogueReader
	keys := []string{"codex_s", "dsh_other"}
	if !logs.Warm(t.Context(), root, keys) || len(logs.files) != 2 {
		t.Fatal("did not prepare both live clients")
	}
	var log *dialogueLog
	for src, c := range logs.files {
		if src.key.host == "codex" {
			log = c
		}
	}
	if log == nil || len(log.messages) != 1 {
		t.Fatal("missing Codex cursor before first visit")
	}
	first := log.messages[0].Text
	offset := log.offset
	second := message("second")
	add(t, file, []byte(strings.TrimSuffix(second, "\n")))
	if !logs.Warm(t.Context(), root, keys[:1]) || len(logs.files) != 1 || log.offset != offset {
		t.Fatal("retained an idle client or committed a partial line")
	}
	add(t, file, []byte("\n"))
	logs.Warm(t.Context(), root, keys[:1])
	if log.offset != offset+int64(len(second)) || len(log.messages) != 2 || log.messages[0].Text != first {
		t.Fatal("did not advance the existing cursor")
	}
	check := func(want string) {
		t.Helper()
		rows, ok := logs.ReadVisit(root, keys[0], "demo", 2, 10, false)
		if !ok || len(rows) != 1 || rows[0].Text != want {
			t.Fatalf("stale visit after rewrite: %+v", rows)
		}
	}
	create(t, file, []byte(header+message("short")))
	check("short")
	logs.Warm(t.Context(), root, keys[:1])
	create(t, file+".new", []byte(header+message("other")))
	if err := os.Rename(file+".new", file); err != nil {
		t.Fatal(err)
	}
	check("other")
	if logs.Warm(t.Context(), root, nil) || len(logs.files) != 0 {
		t.Fatal("last binding left cached messages")
	}
}

func TestWarmDialogueHonorsCancellationAndRetentionLimit(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	file := filepath.Join(home, "sessions/s.jsonl")
	data := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s","cwd":%q}}
{"type":"event_msg","timestamp":"1970-01-01T00:00:00.001Z","payload":{"type":"task_started","turn_id":"turnA"}}
`, root) + strings.Repeat(visible("s", "AgentMessage", "commentary", "Text", "reply", 5), 8193)
	create(t, file, []byte(data))
	var logs DialogueReader
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	keys := []string{"codex_s"}
	if logs.Warm(ctx, root, keys) || len(logs.files) != 0 {
		t.Fatal("canceled preparation opened a log")
	}
	if logs.Warm(t.Context(), root, keys) || len(logs.files) != 1 {
		t.Fatal("oversized conversation marked ready")
	}
	for src, c := range logs.files {
		if len(c.messages) != 0 || !c.oversized {
			t.Fatal("retained an oversized conversation")
		}
		add(t, file, []byte("\n"))
		if logs.Warm(t.Context(), root, keys) || logs.files[src] != c {
			t.Fatal("continuously reloaded an uncacheable file")
		}
		if _, ok := logs.Batch(root).ReadVisitAt(t.Context(), nil, root, keys[0], "demo", 2, 10, false); ok || logs.files[src] != c {
			t.Fatal("history excerpt rescanned an oversized log")
		}
	}
	rows, ok := logs.ReadVisit(root, keys[0], "demo", 2, 10, false)
	if !ok || len(rows) != 8193 {
		t.Fatal("cache limit changed the explicit visit")
	}
}

func TestWarmDialogueBoundsMetadata(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := t.TempDir()
	t.Setenv("DSH_HOME", home)
	file := filepath.Join(home, "sessions", DSHProjectKey(root), "session-q", "session.v4.jsonl")
	keys := []string{"dsh_q"}
	header := fmt.Sprintf(`{"type":"session","id":"session-q","cwd":%q}`+"\n", root)
	const opening = `{"type":"turn/start","time":1,"data":{"turn":1}}` + "\n"
	const closing = `{"type":"turn/end","time":10,"data":{"turn":1}}` + "\n"
	const active = `{"type":"turn/start","time":20,"data":{"turn":2}}` + "\n"
	const change = `{"type":"tool/call","time":5,"data":{"name":"shell","arguments":{"argv":["specrune","task","start","demo"]}}}` + "\n"
	pending := strings.Replace(change, `"name"`, `"callId":"`+strings.Repeat("x", 1024)+`","name"`, 1)
	for _, tc := range []struct{ name, body string }{
		{"empty turns", strings.Repeat(opening+closing, 8193) + active},
		{"switches across turns", opening + strings.Repeat(change, 4096) + closing + active +
			strings.Repeat(strings.Replace(change, `"time":5`, `"time":25`, 1), 4097)},
		{"pending ID bytes", opening + strings.Repeat(pending, 8192) + closing + active},
	} {
		t.Run(tc.name, func(t *testing.T) {
			create(t, file, []byte(header+tc.body))
			var logs DialogueReader
			if logs.Warm(t.Context(), root, keys) || len(logs.files) != 1 {
				t.Fatal("cached unbounded turn metadata without any visible messages")
			}
			for src, marker := range logs.files {
				if !marker.oversized || len(marker.windows) != 0 || len(marker.active.switches) != 0 {
					t.Fatal("oversized marker retained turn metadata")
				}
				add(t, file, []byte(`{"type":"turn/end","time":30,"data":{"turn":2}}
{"type":"turn/start","time":40,"data":{"turn":3}}
{"type":"assistant/message","time":42,"data":{"turn":3,"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"text","text":"latest"}]}}}
`))
				if logs.Warm(t.Context(), root, keys) || logs.files[src] != marker {
					t.Fatal("optional refresh rescanned an oversized log")
				}
				rows, ok := logs.ReadVisit(root, keys[0], "demo", 41, 50, false)
				if !ok || len(rows) != 1 || rows[0].Text != "latest" || logs.files[src] == nil || !logs.files[src].oversized {
					t.Fatal("explicit visit lost the current turn or retained an oversized log")
				}
				create(t, file, []byte(header+active))
				if !logs.Warm(t.Context(), root, keys) {
					t.Fatal("oversized marker prevented preparation after truncation")
				}
			}
		})
	}
}

func TestWarmEventCancellationLeavesSuffixReadable(t *testing.T) {
	q := workspace(t, "codex", "demo")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/demo.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"demo","cwd":%q}}`+"\n", q.Root)
	appendBytes(t, file, []byte(header+codexCall(1000, "specrune context --mode phase --step 2.1")))
	r := New()
	if len(r.Read(q).Events) != 1 {
		t.Fatal("missing initial event")
	}
	key := sessionKey{q.Host, q.Root, q.Session}
	log := r.logs[key]
	offset := log.offset
	appendBytes(t, file, []byte(codexCall(2000, "specrune context --mode phase --step 2.2")))
	root, err := os.OpenRoot(os.Getenv("CODEX_HOME"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	info, err := root.Lstat(log.path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	log.refresh(ctx, root, info, key)
	if log.offset != offset || unchanged(info, log.stamp) || len(r.Read(q).Events) != 2 {
		t.Fatal("canceled scan consumed the appended event")
	}
}
