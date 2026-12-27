//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package follow

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each poll exposes one completed tool call. The workflow service must
// distinguish a short history window from reuse of the same native ID.
func TestRelayFeedRunIdentity(t *testing.T) {
	for _, client := range []struct{ host, id, version string }{
		{"pi", "9977c5e3-6a21-4d98-8d58-349b19442bba", "v3"},
		{"opencode", "ses_abcdef0123456789ABCDEF", "v1"},
		{"opencode", "ses_abcdef0123456789ABCDEF", "v2"},
	} {
		t.Run(client.host+"/"+client.version, func(t *testing.T) {
			root, write := fixture(t)
			write("tasks/example/task.json", `{"title":"Example","status":"in_progress"}`)
			write("workflow.md", "#### 2.1 Work\n#### 2.2 Check\n")
			rpc := feedRPC(t, root)
			base := time.Now().UnixMilli()
			key := client.host + "_" + client.id
			write(pointer+key+".json", fmt.Sprintf(`{"current_task":"tasks/example","last_seen_at":%q}`, relayTime(base)))
			feed := NewFeed()
			poll := func(created, at int64, step string) map[string]struct{ Status string } {
				t.Helper()
				if client.host == "pi" {
					piReceipt(t, root, client.id, created, at, step)
				} else {
					openCodeReceipt(t, root, client.id, client.version, created, at, step)
				}
				_, sessions, err := feed.Read(root)
				if err != nil || len(sessions) != 1 || sessions[0].ID != "external:"+key {
					t.Fatal("expected a bound native session", sessions, err)
				}
				if got := sessions[0].Started; got != created {
					t.Errorf("session started = %d, want native creation time %d", got, created)
				}
				var graph struct {
					Progress struct {
						Nodes map[string]struct{ Status string }
					}
				}
				rpc("graph/load", map[string]string{"name": "Example"}, &graph)
				return graph.Progress.Nodes
			}
			if got := poll(base, base+10, "2.1"); len(got) != 1 || got["2.1"].Status != "running" {
				t.Fatal("missing initial step", got)
			}
			if got := poll(base, base+20, "2.2"); len(got) != 2 || got["2.1"].Status != "done" || got["2.2"].Status != "running" {
				t.Fatal("short poll lost same-run progress", got)
			}
			if got := poll(base+30, base+40, "2.1"); len(got) != 1 || got["2.1"].Status != "running" {
				t.Fatal("replacement run inherited old steps", got)
			}
		})
	}
}

func relayTime(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}

func piReceipt(t *testing.T, root, id string, created, at int64, step string) {
	t.Helper()
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	folder := strings.NewReplacer("/", "-", ":", "-").Replace(strings.TrimPrefix(filepath.ToSlash(root), "/"))
	dir := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", "--"+folder+"--")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}
{"type":"message","id":"a","timestamp":%q,"message":{"role":"assistant","stopReason":"toolUse","content":[{"type":"toolCall","id":"c","name":"bash","arguments":{"command":"specrune context --mode phase --step %s"}}]}}
{"type":"message","id":"b","parentId":"a","timestamp":%q,"message":{"role":"toolResult","toolCallId":"c","toolName":"bash","isError":false,"content":[{"type":"text","text":"ok"}]}}
`, id, root, relayTime(created), relayTime(at-1), step, relayTime(at))
	if err := os.WriteFile(filepath.Join(dir, "test_"+id+".jsonl"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func openCodeReceipt(t *testing.T, root, id, version string, created, at int64, step string) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "opencode")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "opencode.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	session, msg, part := "session", "message", "part"
	if version == "v2" {
		session, msg, part = "session_v2", "session_message", "session_part"
	}
	exec("CREATE TABLE "+session+` AS SELECT ? id, ? directory, ? time_created, NULL parent_id,
		NULL time_archived, NULL revert, NULL time_compacting, NULL time_suspended,
		'succeeded' idle_outcome, ? time_busy, ? time_idle`, id, root, created, created, at)
	exec("CREATE TABLE "+msg+` AS SELECT 'm' id, ? session_id, 'assistant' type, 1 seq,
		? time_created, ? time_updated, ? data`, id, at, at, fmt.Sprintf(`{"role":"assistant","path":{"cwd":%q}}`, root))
	exec("CREATE TABLE "+part+` AS SELECT 'p' id, ? session_id, 'm' message_id, 'tool' type,
		1 ordinal, 'c' call_id, ? time_created, ? data`, id, at, fmt.Sprintf(`{"id":"c","callID":"c","type":"tool",
		"tool":"bash","name":"shell","time":{"completed":%d},"state":{"status":"completed","metadata":{"exit":0},
		"input":{"command":"specrune context --mode phase --step %s"},"time":{"end":%d},
		"output":"ok","content":[{"type":"text","text":"ok"}]}}`, at, step, at))
}
