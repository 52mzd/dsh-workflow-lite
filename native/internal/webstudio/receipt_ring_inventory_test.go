//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
)

// The receipt stops before the native turn. A response with only the
// receipt active would describe a state that never existed.
func TestRingInventoryDuringStop(t *testing.T) {
	for _, route := range []string{"live", "list"} {
		t.Run(route, func(t *testing.T) {
			ws, win := receiptProject(t, "pi")
			end := ringNativeTurn(t, ws.path, "codex")
			armed := route == "live"
			reads := 0
			w := receiptHostWindow(t, ws, &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				if !armed {
					return win, nil
				}
				before := win
				reads++
				if reads == 2 {
					stopReceipt(&win)
					end(false, 1)
				}
				return before, nil
			}})
			reader := w.newRingReader()
			defer reader.receipts.Close()
			scope := reader.scope(ws, w.ringRegistry(), t.TempDir())
			type card struct {
				Root  string
				Live  bool
				Hosts []string
			}
			read := func(query string, dest any) {
				t.Helper()
				v, err := reader.service.Read(t.Context(), scope, []byte(query))
				raw, _ := json.Marshal(v)
				if err != nil || json.Unmarshal(raw, dest) != nil {
					t.Fatalf("read %s: %v", query, err)
				}
			}
			var live struct{ Items []card }
			if route == "list" {
				read(`{"route":"live"}`, &live)
				if len(live.Items) != 1 || len(live.Items[0].Hosts) != 2 {
					t.Fatal("expected both sources before stop", live)
				}
				armed = true
				scope.Active = func(context.Context) []ring.Target { t.Fatal("history triggered discovery"); return nil }
				var rows []card
				read(fmt.Sprintf(`{"route":"list","root":%q}`, live.Items[0].Root), &rows)
				if len(rows) != 1 || rows[0].Live || slices.Contains(rows[0].Hosts, "pi") {
					t.Errorf("history lost the task or retained a stopped source: %+v", rows)
				}
			} else {
				read(`{"route":"live"}`, &live)
				if len(live.Items) != 0 {
					t.Errorf("stopped receipt survived its native peer: %+v", live.Items)
				}
			}
			if reads < 2 {
				t.Fatal("fixture missed the overlapping read")
			}
		})
	}
}

// Reading the last project can invalidate a previously checked project.
// Keep an independent peer and never resurrect a withdrawn selection.
func TestRingInventoryDuringRecheck(t *testing.T) {
	for _, change := range []string{"first", "stop", "stop-both", "restart"} {
		t.Run(change, func(t *testing.T) {
			first, a := receiptProject(t, "pi")
			last, b := receiptProject(t, "opencode")
			ringNativeTurn(t, first.path, "codex")
			var mu sync.Mutex
			firstReads, reads := 0, 0
			w := receiptHostWindow(t, first, &receiptStub{read: func(_ context.Context, path string) (receipts.Window, error) {
				mu.Lock()
				defer mu.Unlock()
				if path == first.path {
					firstReads++
					if firstReads == 3 && change == "first" {
						stopReceipt(&b)
						stopReceipt(&a)
					}
					return a, nil
				}
				reads++
				if reads == 3 && change != "first" {
					if change == "restart" {
						a.Events = slices.Clone(a.Events)
						for i := range a.Events {
							a.Events[i].Run = "123456789012345678901234"
						}
					} else {
						stopReceipt(&a)
					}
					if change == "stop-both" {
						stopReceipt(&b)
					}
				}
				return b, nil
			}})
			reader := w.newRingReader()
			defer reader.receipts.Close()
			reg := w.ringRegistry()
			reg.roots = []string{first.path, last.path}
			scope := reader.scope(first, reg, t.TempDir())
			scope.Recent = []string{last.path}
			reply, err := reader.service.Read(t.Context(), scope, []byte(`{"route":"live"}`))
			raw, _ := json.Marshal(reply)
			var live struct{ Items []struct{ Hosts []string } }
			if err != nil || json.Unmarshal(raw, &live) != nil {
				t.Fatal("read live", err)
			}
			var got []string
			for _, item := range live.Items {
				got = append(got, item.Hosts...)
			}
			slices.Sort(got)
			want := []string{"codex", "opencode"}
			if change == "stop-both" || change == "first" {
				want = []string{"codex"}
			}
			if !slices.Equal(got, want) {
				t.Errorf("want surviving owners %v, got %v (last project reads %d)", want, got, reads)
			}
		})
	}
}
