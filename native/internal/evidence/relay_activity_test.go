//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeRelayDiscovery(t *testing.T) {
	root := canonical(t.TempDir())
	for host, id := range map[string]string{"pi": testPi, "opencode": testOC} {
		turn := storedTurn{id: id, cwd: root, latest: 1000, active: true}
		chat, ok := turn.recent(host, 999, 1001)
		if !ok || !chat.NativeRelay() || chat.SpecRune != "" || chat.SpecRuneAt != 0 {
			t.Errorf("%s active turn must identify only a discovery source", host)
		}
		// A materialized receipt may contain the exact same public values.
		receipt := Activity{Host: host, Session: id, Cwd: root, Updated: turn.latest}
		if receipt.NativeRelay() {
			t.Errorf("%s receipt introduced its own root", host)
		}
	}
}

func TestPiDiscoveryRechecksActivity(t *testing.T) {
	q := workspace(t, "pi", testPi)
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	now := time.Now()
	stamp := now.UTC().Format(time.RFC3339Nano)
	name := filepath.Join(piHome(), piFolder(q.Root), "test_"+q.Session+".jsonl")
	active := fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}
{"type":"message","id":"turn","timestamp":%q,"message":{"role":"assistant","stopReason":"toolUse","content":"specrune context --mode phase --step 2.3"}}
`, q.Session, q.Root, stamp, stamp)
	appendBytes(t, name, []byte(active))
	r := NewActivityReader()
	want := Activity{Host: q.Host, Session: q.Session, Cwd: q.Root, Updated: now.UnixMilli(), nativeRelay: true}
	checkActivity(t, r, now, want)
	checkActivity(t, r, now, want)
	rows := r.ScanTurns(t.Context(), now)
	if len(rows) != 1 || rows[0].Turn == nil || !rows[0].Turn.Current(t.Context(), q.Root, now) {
		t.Fatal("missing live Pi cursor")
	}

	// A same-size correction with restored mtime must retire the cached root.
	old, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	// Leave a clock tick between writes on filesystems with coarse ctime.
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(name, []byte(strings.Replace(active, "toolUse", "aborted", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(name, old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	if rows[0].Turn.Current(t.Context(), q.Root, now) {
		t.Error("Pi cursor accepted a corrected terminal message")
	}
	checkActivity(t, r.Fork(), now)
	checkActivity(t, r, now)
}

func TestOpenCodeActivityCursor(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			q := workspace(t, "opencode", testOC)
			t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			if err := os.MkdirAll(filepath.Dir(openCodePath()), 0700); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", openCodePath())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			exec := func(stmt string, args ...any) {
				t.Helper()
				if _, err := db.Exec(stmt, args...); err != nil {
					t.Fatal(err)
				}
			}
			session, messages := "session", "message"
			if version == 2 {
				session, messages = "session_v2", "session_message"
			}
			now := time.Now()
			at := now.UnixMilli()
			exec("CREATE TABLE "+session+" AS SELECT ? id, ? directory, ? time_created, ? time_updated, NULL parent_id, NULL time_archived, NULL revert, NULL time_compacting, NULL time_suspended, NULL idle_outcome, ? time_busy, NULL time_idle", testOC, q.Root, at-2, at, at-1)
			exec("CREATE TABLE "+messages+` AS SELECT 'm1' id, ? session_id, 'user' type, 1 seq, ? time_created, ? time_updated, '{"role":"user"}' data`, testOC, at, at)
			reader := NewActivityReader()
			scan := func() *NativeTurn {
				t.Helper()
				rows := reader.ScanTurns(t.Context(), now)
				if len(rows) != 1 || rows[0].Turn == nil || !rows[0].Turn.Current(t.Context(), q.Root, now) {
					t.Fatal("missing live OpenCode cursor")
				}
				return rows[0].Turn
			}
			first := scan()
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if !first.Same(scan()) || first.Current(ctx, q.Root, now) || first.Current(t.Context(), q.Root, now.Add(activityTimeout+time.Second)) {
				t.Fatal("unstable, canceled or expired cursor")
			}
			exec("UPDATE "+session+" SET time_created=?", at-1)
			second := scan()
			if first.Same(second) || first.Current(t.Context(), q.Root, now) {
				t.Error("recreated session reused the old grant")
			}
			if version == 2 {
				exec("UPDATE session_v2 SET time_idle=?", at)
			} else {
				exec(`UPDATE message SET data='{"role":"assistant","finish":"stop","time":{"completed":1}}'`)
			}
			if second.Current(t.Context(), q.Root, now) {
				t.Error("stopped OpenCode session retained its grant")
			}
		})
	}
}
