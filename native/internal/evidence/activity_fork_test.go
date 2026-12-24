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
