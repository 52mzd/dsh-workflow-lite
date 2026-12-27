//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMonitorDialogueDuringProjection(t *testing.T) {
	for _, surface := range []string{"step", "trail"} {
		for _, change := range []string{"append", "warm-append", "truncate", "rewrite-longer", "replace"} {
			t.Run(surface+"/"+change, func(t *testing.T) {
				h := &mockHost{result: []byte(`{"steps":[{"id":"2.2"}],"owners":["codex_s"],"visits":[{"id":"2.2","at":30}],"canvas":{}}`)}
				db, scope := fixture(t, h)
				dir, item := documentFixture(t, db, &scope)
				e := db.known[item.ID].entry
				putDocument(t, dir, ".runtime/sessions/codex_s.json", `{"current_task":"12-22-data"}`)
				scope.Active = func(context.Context) []Target {
					return []Target{{Path: scope.Current, Sessions: []string{"codex_s"}}}
				}
				q := StepRequest{Root: scope.Current, Generation: e.Generation, Ref: e.Ref, Temporary: true, StepID: "2.2", At: 30}
				command := func(at int64, cmd string) string {
					return strings.Replace(switchCommand(at, cmd), `"type":"CommandExecution"`, fmt.Sprintf(`"type":"CommandExecution","cwd":%q`, q.Root), 1)
				}
				prefix := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"s","cwd":%q}}`+"\n", q.Root) +
					turnMarker("task_started", "one", 10) + command(20, "specrune task start data")
				old := command(30, "specrune context --mode phase --step 2.2") + visibleMessage("one", "review", 31, false)
				next := command(40, "specrune context --mode phase --step 2.3") + visibleMessage("one", "repair", 41, false)
				path := putDocument(t, os.Getenv("CODEX_HOME"), "sessions/s.jsonl", prefix+old)
				if change != "append" {
					if ok, err := db.WarmMonitor(t.Context(), scope, q); err != nil || !ok {
						t.Fatal("warm-up failed", ok, err)
					}
				}
				appendLog := func(text string) {
					t.Helper()
					f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					if _, err := f.WriteString(text); err != nil {
						t.Fatal(err)
					}
				}
				h.beforeReturn = func() {
					h.beforeReturn = nil
					switch change {
					case "append", "warm-append":
						appendLog(next)
					case "truncate":
						if err := os.WriteFile(path, []byte(prefix+visibleMessage("one", "repair", 41, false)), 0600); err != nil {
							t.Fatal(err)
						}
					case "rewrite-longer":
						if err := os.WriteFile(path, []byte(prefix+next+"\n"), 0600); err != nil {
							t.Fatal(err)
						}
					case "replace":
						other := putDocument(t, filepath.Dir(path), "other", prefix+next)
						if err := os.Rename(other, path); err != nil {
							t.Fatal(err)
						}
					}
				}
				readText := func() string {
					t.Helper()
					if surface == "trail" {
						rows, err := db.ReadMonitorTrail(t.Context(), scope, q, []MonitorVisit{{ID: q.StepID, At: q.At}})
						if err != nil || len(rows) != 1 {
							t.Fatal(rows, err)
						}
						return rows[0].Text
					}
					dialogue, err := db.ReadStep(t.Context(), scope, q)
					if err != nil {
						t.Fatal(err)
					}
					var text []string
					for _, m := range dialogue.Messages {
						text = append(text, m.Text)
					}
					return strings.Join(text, "/")
				}
				want := ""
				if strings.HasSuffix(change, "append") {
					want = "review"
				}
				if got := readText(); got != want || len(h.requests) != 1 {
					t.Fatalf("step 2.2 got %q, want %q in one projection (calls=%d)", got, want, len(h.requests))
				}
				if want != "" {
					h.result = []byte(`{"steps":[{"id":"2.2"},{"id":"2.3"}],"owners":["codex_s","codex_s"],"visits":[{"id":"2.2","at":30},{"id":"2.3","at":40}],"canvas":{}}`)
					q.StepID, q.At = "2.3", 40
					if got := readText(); got != "repair" || len(h.requests) != 2 {
						t.Fatalf("step 2.3 missed the newly projected suffix: %q (calls=%d)", got, len(h.requests))
					}
					appendLog(visibleMessage("one", "done", 42, false))
					want = "repair/done"
					if surface == "trail" {
						want = "done"
					}
					if got := readText(); got != want || len(h.requests) != 2 {
						t.Fatalf("message-only update got %q, want %q with cached graph (calls=%d)", got, want, len(h.requests))
					}
				}
			})
		}
	}
}
