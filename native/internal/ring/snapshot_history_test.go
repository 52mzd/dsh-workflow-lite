//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMonitorDialogueHistoryCancellation(t *testing.T) {
	// Cancel both with another record pending and in the last record.
	for _, n := range []int{2, 1} {
		t.Run(fmt.Sprintf("records=%d", n), func(t *testing.T) {
			h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_a","codex_b"],"visits":[{"id":"2.2","at":30},{"id":"2.2","at":50}],"canvas":{}}`)}
			db, scope := fixture(t, h)
			dir, item := documentFixture(t, db, &scope)
			e := db.known[item.ID].entry
			putDocument(t, dir, ".runtime/sessions/codex_live.json", `{"current_task":"12-22-data"}`)
			codexLog(t, scope.Current, "live", 80)
			scope.Active = func(context.Context) []Target {
				return []Target{{Path: scope.Current, Sessions: []string{"codex_live"}}}
			}
			const lines = 64
			for i, id := range []string{"a", "b"}[:n] {
				putDocument(t, dir, "sessions/"+id+".md", "---\nid: "+id+"\ntask: data\nsession: codex_"+id+"\nplatform: codex\ncreated: 1970-01-01T00:00:00.070Z\n---\n")
				codexLog(t, scope.Current, id, 20+int64(i)*20)
				path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions", id+".jsonl")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				// Keep the activation and visit after the cancellation point.
				putDocument(t, filepath.Dir(path), id+".jsonl", strings.Replace(string(data), "\n", strings.Repeat("\n", lines), 1))
			}

			// The history reader creates a cursor before opening each log.
			// The live feed uses a separate reader. Either record can be first.
			cursors := reflect.ValueOf(db.logs).Elem().FieldByName("logs")
			base, cancel := context.WithCancel(t.Context())
			defer cancel()
			checks := 0
			ctx := watchWarmRead{base, func() {
				if len(h.requests) == 0 && cursors.Len() == 1 {
					checks++
					if checks == 16 {
						cancel()
					}
				}
			}}
			q := StepRequest{Root: scope.Current, Ref: e.Ref, Generation: e.Generation, StepID: "2.2", At: 30}
			out, err := db.ReadStep(ctx, scope, q)
			if cursors.Len() != 1 {
				t.Errorf("opened %d historical logs, want only the first", cursors.Len())
			}
			if base.Err() != context.Canceled || err != ErrInactive || out.Token != "" || len(out.Messages) != 0 || checks >= lines {
				t.Errorf("history scan ignored cancellation: canceled=%v err=%v checks=%d messages=%d", base.Err(), err, checks, len(out.Messages))
			}
			if len(h.requests) != 0 {
				t.Fatalf("projected a canceled history read: %d host calls", len(h.requests))
			}

			out, err = db.ReadStep(t.Context(), scope, q)
			if err != nil || out.Total != n || out.At != 30 || out.Token == "" || len(out.Messages) != 1 || out.Messages[0].Text != "visible" {
				t.Fatalf("incomplete retry: %+v err=%v", out, err)
			}
			if len(h.requests) != 1 || len(h.requests[0].Sessions) != n+1 {
				t.Fatal("retry lost historical or live evidence", h.requests)
			}

			// One full rescan would exceed the entire budget for an unchanged poll.
			checks = 0
			again, err := db.ReadStep(watchWarmRead{t.Context(), func() { checks++ }}, scope, q)
			if err != nil || again.Token != out.Token || len(h.requests) != 1 || checks >= lines {
				t.Fatalf("unchanged poll lost the recovered visit or rescanned history: err=%v calls=%d checks=%d", err, len(h.requests), checks)
			}
		})
	}
}
