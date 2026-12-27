//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActivityForkRevalidatesInsteadOfTrustingDiscovery(t *testing.T) {
	q := workspace(t, "codex", "thread")
	home := os.Getenv("CODEX_HOME")
	file := filepath.Join(home, "sessions/thread.jsonl")
	now := time.Now()
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"thread","cwd":%q}}`+"\n", q.Root)
	appendBytes(t, file, []byte(header+codexActivityLine(now, "task_started", "first")))
	parent := NewActivityReader()
	want := Activity{Host: "codex", Session: "thread", Cwd: q.Root, Updated: now.UnixMilli()}
	checkActivity(t, parent, now, want)
	index := parent.cache.Load()
	child := parent.Fork()
	if index == nil || index != child.cache.Load() {
		t.Fatal("child lost the last published cursors")
	}
	appendBytes(t, file, []byte(codexActivityLine(now, "task_complete", "first")))
	checkActivity(t, child, now)
	if child.cache.Load() == index || parent.cache.Load() != index {
		t.Fatal("cursor updates crossed workers")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if active := parent.Scan(ctx, now); len(active) != 0 || parent.cache.Load() != index {
		t.Fatal("partial scan published")
	}
	checkActivity(t, parent, now)
	t.Setenv("CODEX_HOME", t.TempDir())
	if parent.Fork().cache.Load() != nil {
		t.Fatal("session home changed")
	}
}

func TestActivityTurnRechecksOnlyItsCursor(t *testing.T) {
	q := workspace(t, "codex", "thread")
	cwd := filepath.Join(q.Root, "src")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/thread.jsonl")
	now := time.Now()
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"thread","cwd":%q}}`+"\n", cwd)
	start := codexActivityLine(now, "task_started", "one")
	end := codexActivityLine(now, "task_complete", "one")
	appendBytes(t, file, []byte(header+start))
	reader := NewActivityReader()
	rows := reader.ScanTurns(t.Context(), now)
	if len(rows) != 1 || rows[0].Turn == nil {
		t.Fatal("missing native cursor")
	}
	turn := rows[0].Turn
	index := reader.cache.Load()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if turn.Current(ctx, q.Root, now) || turn.Current(t.Context(), t.TempDir(), now) || turn.Current(t.Context(), q.Root, now.Add(activityTimeout+time.Second)) {
		t.Fatal("accepted canceled, unrelated or expired turn")
	}
	appendBytes(t, file, []byte(end[:len(end)-1]))
	if !turn.Current(t.Context(), q.Root, now) || turn.log.offset != int64(len(header+start)) {
		t.Fatal("advanced over a partial event")
	}
	appendBytes(t, file, []byte("\n"+start))
	if turn.Current(t.Context(), q.Root, now) || reader.cache.Load() != index {
		t.Fatal("reused an ended turn or changed the discovery index")
	}
	if rows := reader.ScanTurns(t.Context(), now); len(rows) != 1 || !rows[0].Turn.Current(t.Context(), q.Root, now) {
		t.Fatal("failed to discover the new turn with the same ID")
	}
}
