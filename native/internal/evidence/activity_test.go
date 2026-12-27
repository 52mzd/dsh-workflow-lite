//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func codexActivityLine(at time.Time, typ, turn string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":%q,"turn_id":%q}}`+"\n",
		at.UTC().Format(time.RFC3339Nano), typ, turn)
}

func dshActivityLine(at time.Time, typ string, turn int) string {
	return fmt.Sprintf(`{"time":%d,"type":%q,"data":{"turn":%d}}`+"\n", at.UnixMilli(), typ, turn)
}

func checkActivity(t *testing.T, r *ActivityReader, now time.Time, want ...Activity) {
	t.Helper()
	if got := r.Scan(t.Context(), now); !slices.Equal(got, want) {
		t.Fatalf("activities: got %+v, want %+v", got, want)
	}
}

func TestActivityCodexResumeAndBoundaries(t *testing.T) {
	q := workspace(t, "codex", "thread")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/2023/05/01/rollout-2023-05-01T00-00-00-thread.jsonl")
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"thread","cwd":%q,"thread_source":"user","source":"vscode"}}`+"\n", q.Root)
	now := time.Now()
	stale := now.Add(-time.Hour)
	open := codexActivityLine(now, "task_started", "new")
	closed := codexActivityLine(now, "task_complete", "new")
	want := Activity{Host: "codex", Session: "thread", Cwd: q.Root, Updated: now.UnixMilli()}
	r := NewActivityReader()
	appendBytes(t, file, []byte(header+codexActivityLine(stale, "task_started", "old")+
		`{"type":"response_item","payload":{"type":"message","content":"task_started"}}`+"\n"))
	checkActivity(t, r, now)
	appendBytes(t, file, []byte(open+codexActivityLine(now, "task_complete", "old")))
	// An event can land just after Scan starts, while it walks older logs.
	checkActivity(t, r, now.Add(-8*time.Millisecond), want)
	checkActivity(t, r, now, want)
	checkActivity(t, r, now, want)
	appendBytes(t, file, []byte(strings.TrimSuffix(closed, "\n")))
	checkActivity(t, r, now, want)
	appendBytes(t, file, []byte("\n"))
	checkActivity(t, r, now)
	appendBytes(t, file, []byte(open+codexActivityLine(now, "turn_aborted", "new")))
	checkActivity(t, r, now)
	appendBytes(t, file, []byte(open))
	checkActivity(t, r, now, want)
	checkActivity(t, r, now.Add(activityTimeout+time.Second))
	// A rewrite that grew on the same inode must invalidate the old cursor.
	if err := os.WriteFile(file, []byte(header+strings.Repeat("{}\n", 900)), 0600); err != nil {
		t.Fatal(err)
	}
	checkActivity(t, r, now)
}

func TestActivityLargeRollout(t *testing.T) {
	q := workspace(t, "codex", "thread")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/thread.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"thread","cwd":%q}}`+"\n", q.Root)
	now := time.Now()
	open := codexActivityLine(now.Add(-time.Hour), "task_started", "turn")
	event := codexActivityLine(now, "item_completed", "turn")
	history := strings.Repeat(`{"type":"response_item","payload":{"type":"message","content":"`+strings.Repeat("x", 1024)+`"}}`+"\n", 2100)
	want := Activity{Host: "codex", Session: "thread", Cwd: q.Root, Updated: now.UnixMilli()}
	// A long current turn on an older rollout needs a wider tail scan.
	old := strings.Repeat(history, 7)
	for _, body := range []string{open + history + event, history + open + event, old + open + history + event} {
		if err := os.WriteFile(file, []byte(header+body), 0600); err != nil {
			t.Fatal(err)
		}
		r := NewActivityReader()
		checkActivity(t, r, now, want)
		appendBytes(t, file, []byte(codexActivityLine(now, "turn_aborted", "turn")))
		checkActivity(t, r, now)
	}
}

func TestActivityCompressedDSH(t *testing.T) {
	q := workspace(t, "dsh", "session-shared")
	file := filepath.Join(os.Getenv("DSH_HOME"), "sessions", DSHProjectKey(q.Root), q.Session, "session.v4.jsonl.zstd")
	w, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	now := time.Now()
	header := fmt.Sprintf(`{"type":"session","id":"session-shared","cwd":%q,"version":4,"isSeeded":true}`+"\n", q.Root)
	appendBytes(t, file, w.EncodeAll([]byte(header+dshActivityLine(now, "turn/start", 1)), nil))
	r := NewActivityReader()
	checkActivity(t, r, now)
	want := Activity{Host: "dsh", Session: q.Session, Cwd: q.Root, Updated: now.UnixMilli()}
	start := w.EncodeAll([]byte(`{"type":"session/end-seed"}`+"\n"+
		dshActivityLine(now, "turn/start", 2)+dshActivityLine(now, "turn/end", 1)), nil)
	appendBytes(t, file, start[:len(start)-2])
	checkActivity(t, r, now)
	appendBytes(t, file, start[len(start)-2:])
	checkActivity(t, r, now, want)
	end := w.EncodeAll([]byte(dshActivityLine(now, "turn/end", 2)), nil)
	appendBytes(t, file, end[:len(end)-1])
	checkActivity(t, r, now, want)
	appendBytes(t, file, end[len(end)-1:])
	checkActivity(t, r, now)
}

func TestActivityMainConversationsOnly(t *testing.T) {
	q := workspace(t, "codex", "main")
	now := time.Now()
	codex, dsh := os.Getenv("CODEX_HOME"), os.Getenv("DSH_HOME")
	header := func(id, src string) []byte {
		return []byte(fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q%s}}`+"\n", id, q.Root, src) + codexActivityLine(now, "task_started", "turn"))
	}
	for id, src := range map[string]string{"agent": `,"thread_source":"subagent"`, "worker": `,"source":{"subagent":{"thread_spawn":{}}}`, "child": `,"parent_thread_id":"parent"`} {
		appendBytes(t, filepath.Join(codex, "sessions", id+".jsonl"), header(id, src))
	}
	appendBytes(t, filepath.Join(codex, "sessions", "mismatch.jsonl"), header("another", ""))
	appendBytes(t, filepath.Join(codex, "archived_sessions", "archived.jsonl"), header("archived", ""))
	appendBytes(t, filepath.Join(codex, "ignored", "link.jsonl"), header("link", ""))
	if err := os.Symlink("../ignored/link.jsonl", filepath.Join(codex, "sessions", "link.jsonl")); err != nil {
		t.Log("symlink unavailable", err)
	}
	for _, depth := range []int{0, 1} {
		id := fmt.Sprintf("session-%d", depth)
		log := fmt.Sprintf(`{"type":"session","id":%q,"cwd":%q,"delegationDepth":%d}`+"\n", id, q.Root, depth)
		appendBytes(t, filepath.Join(dsh, "sessions", DSHProjectKey(q.Root), id, "session.v4.jsonl"), []byte(log+dshActivityLine(now, "turn/start", 1)))
	}
	appendBytes(t, filepath.Join(codex, "sessions", "main.jsonl"), header("main", ""))
	r := NewActivityReader()
	want := Activity{Host: "dsh", Session: "session-0", Cwd: q.Root, Updated: now.UnixMilli()}
	checkActivity(t, r, now, Activity{Host: "codex", Session: "main", Cwd: q.Root, Updated: now.UnixMilli()}, want)
	sessions := filepath.Join(codex, "sessions")
	if err := os.RemoveAll(sessions); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("ignored", sessions); err != nil {
		t.Log("symlink unavailable", err)
	} else {
		t.Cleanup(func() {
			if err := os.Remove(sessions); err != nil {
				t.Error(err)
			}
		})
	}
	checkActivity(t, r, now, want)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if len(r.Scan(ctx, now)) != 0 {
		t.Fatal("a cancelled scan should not publish an activity")
	}
}
