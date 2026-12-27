//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/nsgo-dev/nsgo/core"
)

// Exercise the real shared reader and its file-change checks. The executable
// returns only the supplied public response frame, never a private store.
func lifetimeWindow(t *testing.T) *Window {
	t.Helper()
	for _, key := range []string{"HOME", "USERPROFILE", "PI_CODING_AGENT_DIR", "XDG_DATA_HOME", "CODEX_HOME", "DSH_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	cli := filepath.Join(t.TempDir(), "specrune")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n/bin/cat >/dev/null\n/bin/cat response\n"), 0700); err != nil {
		t.Fatal(err)
	}
	w := clientHarness(t).window
	w.receipts = receipts.New(func(context.Context) (string, error) { return cli, nil })
	w.host = &capture{result: []byte(`{"steps":[],"visits":[],"owners":[],"canvas":{}}`)}
	t.Cleanup(w.Close)
	return w
}

func publishLifetimeWindow(t *testing.T, root string, win receipts.Window) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"id": 1, "protocol": 1, "window": win})
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(root, "response"), fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body))
	path := filepath.Join(root, ".specrune/.runtime/workflow-v1.json")
	bindingFile(t, path+".tmp", "opaque")
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}

func lifetimeChat(t *testing.T, log, root string) func() {
	t.Helper()
	at := time.Now().UTC().Format(time.RFC3339Nano)
	raw := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"one"}}
`, strings.TrimSuffix(filepath.Base(log), ".jsonl"), root, at)
	bindingFile(t, log, raw)
	return func() {
		bindingFile(t, log, raw+fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_complete","turn_id":"one"}}`+"\n", at))
	}
}

type observedCard struct {
	ID    string
	Hosts []string
}

func lifetimeQuery(t *testing.T, r *ringReader, scope ring.Scope, query string, out any) {
	t.Helper()
	v, err := r.service.Read(t.Context(), scope, []byte(query))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
}

func lifetimeLive(t *testing.T, r *ringReader, scope ring.Scope) []observedCard {
	t.Helper()
	var list struct{ Items []observedCard }
	lifetimeQuery(t, r, scope, `{"route":"live"}`, &list)
	return list.Items
}

func TestReceiptObserverLifetime(t *testing.T) {
	for _, remaining := range []string{"workspace", "monitor", "ring", "second monitor", "workspace alias", "monitor alias"} {
		t.Run(remaining, func(t *testing.T) {
			w := lifetimeWindow(t)
			ws, active := receiptProject(t, "pi")
			root := ws.path
			alias := strings.Replace(root, "Observer", "OBSERVER", 1)
			if strings.HasSuffix(remaining, "alias") {
				info, err := os.Stat(alias)
				if os.IsNotExist(err) {
					t.Skip("case-sensitive volume")
				}
				if err != nil || !os.SameFile(info, ws.identity) || alias == root {
					t.Fatal("expected another spelling of the same directory", err)
				}
			}
			publishLifetimeWindow(t, root, active)
			end := lifetimeChat(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/owner.jsonl"), root)
			w.useWorkspace(ws)
			studio := func() int {
				_, rows, err := w.ws.snapshot()
				if err != nil {
					t.Fatal(err)
				}
				return len(rows)
			}
			selectRoot := func(path string) {
				next, err := openWorkspace(path)
				if err != nil {
					t.Fatal(err)
				}
				w.useWorkspace(next)
			}
			var monitor, other receiptDiscovery
			defer monitor.release(nil)
			defer other.release(nil)
			discover := func(d *receiptDiscovery, paths ...string) int {
				reg := launcherRegistry{roots: paths, registeredOnly: true, receipts: w.receipts}
				d.start(t.Context(), reg, nil, reg.receiptRoots(nil))
				return len(<-d.done)
			}
			r := w.newRingReader()
			scope := r.scope(&workspace{}, launcherRegistry{receipts: w.receipts}, t.TempDir())
			ringCount := func() int { return len(lifetimeLive(t, &r, scope)) }
			if studio() != 1 || discover(&monitor, root) != 1 || ringCount() != 1 {
				t.Fatal("expected a live task in all three views")
			}
			stopped := active
			stopReceipt(&stopped)
			publishLifetimeWindow(t, root, stopped)
			if studio() != 0 || discover(&monitor, root) != 0 || ringCount() != 0 {
				t.Fatal("stop did not propagate")
			}
			if remaining == "second monitor" && discover(&other, root) != 0 {
				t.Fatal("second monitor restored a stopped source")
			}
			if remaining != "ring" {
				end()
				if ringCount() != 0 {
					t.Fatal("ring retained expired activity")
				}
			}
			switch remaining {
			case "monitor":
			case "monitor alias":
				discover(&monitor, alias)
			default:
				discover(&monitor)
			}
			switch remaining {
			case "workspace":
			case "workspace alias":
				selectRoot(alias)
			default:
				selectRoot(t.TempDir())
			}
			publishLifetimeWindow(t, root, active)
			var count int
			switch remaining {
			case "ring":
				count = ringCount()
			case "monitor":
				count = discover(&monitor, root)
			case "monitor alias":
				count = discover(&monitor, alias)
			case "second monitor":
				count = discover(&other, root)
			default:
				count = studio()
			}
			if count != 0 {
				t.Fatal("surviving observer restored a stopped task")
			}
			if got, err := w.receipts.Read(t.Context(), root); err != receipts.ErrInvalid || got.Seq != 0 {
				t.Fatalf("lost stop boundary: seq=%d err=%v", got.Seq, err)
			}
		})
	}
}

func TestReceiptRingReleasesTemporaryProjects(t *testing.T) {
	for _, mode := range []string{"replace", "capacity"} {
		t.Run(mode, func(t *testing.T) {
			w := lifetimeWindow(t)
			r := w.newRingReader()
			scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
			home := os.Getenv("CODEX_HOME")
			live := func() []observedCard { return lifetimeLive(t, &r, scope) }
			var slot string
			for i := 1; i <= 65; i++ {
				ws, win := receiptProject(t, "pi")
				t.Setenv("CODEX_HOME", home)
				root := ws.path
				if mode == "replace" {
					if i == 1 {
						slot = root
					} else {
						if err := os.Rename(slot, slot+".old"); err != nil {
							t.Fatal(err)
						}
						if err := os.Rename(root, slot); err != nil {
							t.Fatal(err)
						}
						root = slot
					}
				}
				publishLifetimeWindow(t, root, win)
				end := lifetimeChat(t, filepath.Join(home, fmt.Sprintf("sessions/owner-%d.jsonl", i)), root)
				items := live()
				if len(items) != 1 {
					t.Fatalf("project %d: got %d live tasks, want 1", i, len(items))
				}
				end()
				if len(live()) != 0 {
					t.Fatal("temporary project remained active", i)
				}
				if _, err := r.service.Read(t.Context(), scope, []byte(fmt.Sprintf(`{"route":"task","id":%q}`, items[0].ID))); err == nil {
					t.Fatal("accepted an expired ID", i)
				}
				if mode == "replace" && i == 2 {
					break
				}
			}
		})
	}
}

// A history-only project is never an input to live discovery. Its observer
// nevertheless survives a live refresh and ends when the directory is removed.
func TestReceiptRingHistoryLifetime(t *testing.T) {
	for _, mode := range []string{"refresh", "switch", "switch-scan", "switch-monitor", "switch-revoked", "denied", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			w := lifetimeWindow(t)
			initial := w.newRingReader()
			w.ring = &initial
			r := w.ring
			scope := r.scope(w.ws, w.ringRegistry(), t.TempDir())
			inventory := func(paths ...string) string {
				t.Helper()
				scope.Recent = paths
				var roots []struct{ ID string }
				lifetimeQuery(t, r, scope, `{"route":"roots"}`, &roots)
				if len(roots) != len(paths) {
					t.Fatal("unexpected history inventory", len(roots))
				}
				if len(roots) == 0 {
					return ""
				}
				return roots[0].ID
			}
			for i := 1; i <= 65; i++ {
				ws, win := receiptProject(t, "pi")
				publishLifetimeWindow(t, ws.path, win)
				id := inventory(ws.path)
				listed := func() bool {
					t.Helper()
					var cards []observedCard
					lifetimeQuery(t, r, scope, fmt.Sprintf(`{"route":"list","root":%q}`, id), &cards)
					if len(cards) != 1 {
						t.Fatal("missing task", i)
					}
					return slices.Contains(cards[0].Hosts, "pi")
				}
				if !listed() {
					t.Fatal("history lost its own source", i)
				}
				if mode == "revoke" {
					inventory()
					continue
				}
				stopped := win
				stopReceipt(&stopped)
				publishLifetimeWindow(t, ws.path, stopped)
				if listed() {
					t.Fatal("stopped host still selected")
				}
				if mode == "denied" {
					scope.Recent = nil
					if _, err := r.service.Read(t.Context(), scope, []byte(fmt.Sprintf(`{"route":"list","root":%q}`, id))); err == nil {
						t.Fatal("revoked listing retained access")
					}
					inventory(ws.path)
				}
				if strings.HasPrefix(mode, "switch") {
					if mode == "switch-scan" {
						if _, err := projects.New(w.data).Scan(t.Context(), ws.path, false); err != nil {
							t.Fatal(err)
						}
						scope.Recent = nil
					}
					recent, _ := json.Marshal(scope.Recent)
					for i := range 2 {
						saved := string(recent)
						if mode == "switch-revoked" && i == 0 {
							saved = "[]"
						}
						if err := w.cx.Storage().SetItem(recentKey, saved); err != nil {
							t.Fatal(err)
						}
						next, err := openWorkspace(t.TempDir())
						if err != nil {
							t.Fatal(err)
						}
						w.useWorkspace(next)
						if mode == "switch-monitor" {
							if w.monitor == nil {
								w.monitor = &monitorWindow{cx: w.cx, changes: make(chan launcherRegistry, 1), state: core.NewSignalFunc(w.cx, launcher.State{}, func(a, b launcher.State) bool { return false })}
							}
							w.monitor.prefs.Roots = []string{next.path}
							w.monitor.syncRoots(w)
							if w.ring == nil {
								initial = w.newRingReader()
								w.ring = &initial
							}
						}
					}
					r = w.ring
					r.activity = w.ringActivity()
					scope = r.scope(w.ws, w.ringRegistry(), t.TempDir())
					scope.Recent = w.recentProjects()
				}
				publishLifetimeWindow(t, ws.path, win)
				if len(lifetimeLive(t, r, scope)) != 0 {
					t.Fatal("history granted automatic discovery")
				}
				if mode == "switch-monitor" || mode == "switch-revoked" || mode == "denied" {
					var roots []struct{ ID string }
					lifetimeQuery(t, r, scope, `{"route":"roots"}`, &roots)
				}
				if mode == "switch-revoked" || mode == "denied" {
					if !listed() {
						t.Fatal("revoked history retained the old protective cursor")
					}
				} else if listed() {
					t.Fatal("live refresh reset the history watermark")
				}
				break
			}
		})
	}
}
