//go:build upstream && ((darwin && !ios) || (linux && !android))

package webstudio

import (
	"context"
	"crypto/rand"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Keep the first client live while its peer starts an unbound conversation,
// finishes, and starts a different task in the very same project. Exercise
// both storage formats as the peer, without inventing task pointers or logs.
func TestExternalClientsConcurrent(t *testing.T) {
	for _, first := range []string{"opencode", "pi"} {
		t.Run(first+"-first", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			peer := "pi"
			if first == peer {
				peer = "opencode"
			}
			ws, demo, clients := externalWorkspace(t, ctx, first, peer)
			script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
			if err != nil {
				t.Fatal(err)
			}
			h, err := upstream.Start("node", script, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			a := evidence.NewActivityReader()
			feed := follow.NewObservedFeed(nil)
			reader := launcherReader{root: ws.path, runs: t.TempDir(), host: h}
			scan := func(hosts ...string) map[string]string {
				t.Helper()
				chats := a.Scan(ctx, time.Now())
				if len(chats) != len(hosts) || len(activeTargets(launcherRegistry{}, chats)) != 0 {
					t.Fatalf("expected %d live conversations without automatic targets, got %d conversations", len(hosts), len(chats))
				}
				keys := map[string]string{}
				for _, chat := range chats {
					key, err := follow.SessionKey(chat.Host, chat.Session)
					if err != nil || !independentChat(chat) || chat.Cwd != ws.path {
						t.Fatal("invalid native activity", err)
					}
					keys[chat.Host] = key
				}
				for _, host := range hosts {
					if keys[host] == "" {
						t.Fatalf("missing active %s session", host)
					}
				}
				return keys
			}
			check := func(keys ...string) {
				t.Helper()
				if len(feed.LiveBindings(ws.path, keys)) != 0 {
					t.Fatal("native keys alone activated a task")
				}
				reader.sessions = keys
				assertIdleMonitor(t, &reader)
				assertStaticWorkspace(t, ws, 2)
			}
			// The manual continuation picker verifies each native session
			// independently, even when neither client supports workflow.read.
			bound := func(want map[string]string, busy ...string) {
				t.Helper()
				rows, err := ws.boundSessions()
				if err != nil || len(rows) != len(want) {
					t.Fatalf("expected %d bound conversations, got %d: %v", len(want), len(rows), err)
				}
				seen := map[string]bool{}
				for _, row := range rows {
					key := row.Host + "_" + row.Session
					if seen[key] || want[key] != row.Task || row.Generation == "" || (row.Task == "demo") != (row.Generation == demo.Generation) ||
						(row.Unavailable != "") != slices.Contains(busy, key) {
						t.Errorf("wrong ownership or availability for %s on %s", row.Host, row.Task)
					}
					seen[key] = true
				}
			}
			finishFirst := clients[first].start(t, ctx, rand.Text(), shellStart, shellPhase+"2.1")
			finishChat := clients[peer].start(t, ctx, rand.Text(), "pwd")
			keys := scan(first, peer)
			one, chat := keys[first], keys[peer]
			bound(map[string]string{one: "demo"}, one)
			check(one, chat)
			check(chat)
			finishChat()
			if scan(first)[first] != one {
				t.Fatal("unbound client exit displaced active task")
			}
			finishPeer := clients[peer].start(t, ctx, rand.Text(), shellOther, shellPhase+"2.2")
			keys = scan(first, peer)
			two := keys[peer]
			if keys[first] != one || two == chat {
				t.Fatal("client reused or displaced a conversation")
			}
			owners := map[string]string{one: "demo", two: "other"}
			bound(owners, one, two)
			check(one)
			check(two)
			assertStaticWorkflow(t, ws, h, demo)
			finishFirst()
			if scan(peer)[peer] != two {
				t.Fatal("stale client replaced remaining session")
			}
			bound(owners, two)
			check(two)
			finishPeer()
			if len(a.Scan(ctx, time.Now())) != 0 {
				t.Error("completed clients remained active")
			}
			bound(owners)
			check(one, two)
			if !t.Failed() {
				t.Log("verified unbound isolation, independent manual bindings, static views and both completion orders")
			}
		})
	}
}
