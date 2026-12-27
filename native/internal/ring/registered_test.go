//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Exercise a real pre-v1 pointer and a matching native command/result pair.
// Keep the session key in discovery even after the turn stops.
func ringPiTurn(t *testing.T, root, id string) (string, func()) {
	t.Helper()
	key := "pi_" + id
	bound := time.Now().UTC().Format(time.RFC3339Nano)
	putDocument(t, root, ".specrune/.runtime/sessions/"+key+".json",
		fmt.Sprintf(`{"current_task":".specrune/%s","last_seen_at":%q,"platform":"pi","current_run":null}`, docTask, bound))
	folder := "--" + strings.NewReplacer("/", "-", ":", "-").Replace(strings.TrimPrefix(filepath.ToSlash(root), "/")) + "--"
	dir := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", folder)
	name := "session_" + id + ".jsonl"
	at := time.Now().UTC().Format(time.RFC3339Nano)
	log := fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}
{"type":"message","id":"1","timestamp":%q,"message":{"role":"user"}}
{"type":"message","id":"2","parentId":"1","timestamp":%q,"message":{"role":"assistant","stopReason":"toolUse","content":[{"type":"toolCall","id":"op","name":"bash","arguments":{"command":"specrune context --mode phase --step 2.2"}}]}}
{"type":"message","id":"3","parentId":"2","timestamp":%q,"message":{"role":"toolResult","toolCallId":"op","toolName":"bash","isError":false,"content":[{"type":"text","text":"ok"}]}}
`, id, root, at, at, at, at)
	putDocument(t, dir, name, log)
	return key, func() {
		putDocument(t, dir, name, log+fmt.Sprintf(`{"type":"message","id":"4","parentId":"3","timestamp":%q,"message":{"role":"assistant","stopReason":"stop"}}`+"\n", time.Now().UTC().Format(time.RFC3339Nano)))
	}
}

func TestRegisteredRingWithoutReceipts(t *testing.T) {
	h := &mockHost{result: []byte(graph)}
	db, scope := fixture(t, h)
	t.Setenv("PI_CODING_AGENT_DIR", tempDir(t))
	dir, item := documentFixture(t, db, &scope)
	putDocument(t, dir, ".runtime/sessions/codex_idle.json", `{"current_task":"12-22-data"}`)
	codexLog(t, scope.Current, "idle", 20)
	key, stop := ringPiTurn(t, scope.Current, "12345678-1234-1234-1234-123456789abc")
	scope.Active = func(context.Context) []Target { return []Target{{Path: scope.Current, Sessions: []string{key}}} }
	list := request{Route: "list", Root: item.Root}
	task := request{Route: "task", ID: item.ID}
	check := func(history clients) {
		t.Helper()
		if live := read[liveList](t, db, scope, request{Route: "live"}); len(live.Items) != 0 || len(live.Chats) != 0 {
			t.Fatal("native Pi session selected a live task or conversation")
		}
		if cards := read[[]card](t, db, scope, list); len(cards) != 1 || cards[0].Live || cards[0].ID != item.ID {
			t.Fatal("lost static task")
		}
		detail := read[snapshot](t, db, scope, task)
		if detail.Live || detail.Current != "" || !slices.Equal(detail.Hosts, history) || len(detail.Visits) != 0 || len(detail.Steps) == 0 {
			t.Fatal("native turn or record changed the static view", detail.Hosts)
		}
		rows := h.requests[len(h.requests)-1].Sessions
		if len(rows) != 1 || rows[0].ID != "external:codex_idle" {
			t.Error("expected only independent Codex history")
		}
	}
	check(clients{"codex"})
	stop()
	check(clients{"codex"})
	// A saved record keeps the historical host searchable. It grants no
	// activity and contributes no native visits to the workflow service.
	for _, host := range []string{"pi", "opencode"} {
		record := fmt.Sprintf("---\nid: %s\ntask: data\nsession: %s_client\nplatform: %s\ncreated: %s\n---\nvisible", host, host, host, time.Now().UTC().Format(time.RFC3339))
		putDocument(t, dir, "sessions/"+host+".md", record)
	}
	if records := documents(t, db, scope, item).Records; len(records) != 2 {
		t.Fatal("missing registered session documents")
	}
	check(clients{"codex", "opencode", "pi"})
	if len(h.requests) != 1 {
		t.Error("irrelevant Pi activity invalidated the graph")
	}
	preview := Scope{Active: scope.Active}
	if items := read[liveList](t, db, preview, request{Route: "live"}).Items; len(items) != 0 {
		t.Fatal("native session granted a temporary task")
	}
	reject(t, db, preview, task, missing)
	if _, ok := db.known[task.ID]; ok || db.cache[task.ID] != nil {
		t.Error("revoked selection retained its reader or graph")
	}
}
