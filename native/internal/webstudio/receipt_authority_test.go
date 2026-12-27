//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
)

// The Pi session has no binding. Only an unrelated OpenCode receipt
// selects the task. Neither source may stand in for the other.
func independentPi(t *testing.T, root string) (string, func()) {
	t.Helper()
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	child := filepath.Join(root, "src")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	const id = "12345678-1234-1234-1234-123456789abc"
	at := time.Now().UTC().Format(time.RFC3339Nano)
	folder := "--" + strings.NewReplacer("/", "-", ":", "-").Replace(strings.TrimPrefix(filepath.ToSlash(child), "/")) + "--"
	file := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", folder, "turn_"+id+".jsonl")
	log := fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}
{"type":"message","id":"1","timestamp":%q,"message":{"role":"user"}}
`, id, child, at, at)
	bindingFile(t, file, log)
	return child, func() {
		bindingFile(t, file, log+fmt.Sprintf(`{"type":"message","id":"2","parentId":"1","timestamp":%q,"message":{"role":"assistant","stopReason":"stop"}}`+"\n", at))
	}
}

func independentCodex(t *testing.T, root string) {
	t.Helper()
	ringNativeTurn(t, root, "codex")
	if err := os.Remove(filepath.Join(root, ".specrune/.runtime/sessions/codex_worker.json")); err != nil {
		t.Fatal(err)
	}
}

func TestRingActivityGrant(t *testing.T) {
	for _, change := range []string{"stop", "nested", "last-read", "explicit", "peer", "history", "list", "unpin"} {
		t.Run(change, func(t *testing.T) {
			ws, win := receiptProject(t, "opencode")
			var stop func()
			reads, stopAt := 0, 0
			obs := &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				reads++
				if reads == stopAt {
					stop()
				}
				return win, nil
			}}
			w := receiptHostWindow(t, &workspace{}, obs)
			reader := w.newRingReader()
			defer reader.receipts.Close()
			reg := w.ringRegistry()
			child, stop := independentPi(t, ws.path)
			if change == "explicit" || change == "unpin" {
				reg.roots = []string{ws.path}
			}
			if change == "peer" {
				independentCodex(t, ws.path)
			}
			current := w.ws
			history := change == "history" || change == "list" || change == "unpin"
			if history {
				current = ws
			}
			runs := t.TempDir()
			scope := reader.scope(current, reg, runs)
			type card struct {
				ID, Root, Current string
				Live              bool
			}
			var live struct{ Items []card }
			read := func(query string, dest any) {
				t.Helper()
				value, err := reader.service.Read(t.Context(), scope, []byte(query))
				raw, _ := json.Marshal(value)
				if err != nil || json.Unmarshal(raw, dest) != nil {
					t.Fatal(query, err)
				}
			}
			if !history && change != "last-read" {
				discover := scope.Active
				scope.Active = func(ctx context.Context) []ring.Target {
					targets := discover(ctx)
					if len(targets) != 1 {
						t.Fatal("missing original selection")
					}
					if change == "nested" {
						bindingFile(t, filepath.Join(child, ".specrune/workflow.md"), launcherGuide)
					} else {
						stop()
					}
					return targets
				}
				read(`{"route":"live"}`, &live)
				want := 0
				if change == "explicit" || change == "peer" {
					want = 1
				}
				if len(live.Items) != want {
					t.Errorf("unexpected live tasks after change: %v", live.Items)
				}
				return
			}
			read(`{"route":"live"}`, &live)
			if len(live.Items) != 1 || !live.Items[0].Live {
				t.Fatal("no initial live selection", live)
			}
			item := live.Items[0]
			task := fmt.Sprintf(`{"route":"task","id":%q}`, item.ID)
			if change == "last-read" {
				// Calibrate on the same task. The final receipt confirmation
				// follows the last discovery and the completed projection.
				before := reads
				var warm card
				read(task, &warm)
				if reads == before || !warm.Live {
					t.Fatal("missing initial projection")
				}
				stopAt = reads + (reads - before)
				if got, err := reader.service.Read(t.Context(), scope, []byte(task)); err == nil || got != nil {
					t.Error("returned temporary content after the last independent activity ended")
				}
				if reads != stopAt {
					t.Fatal("missed overlapping confirmation")
				}
				return
			}
			stop()
			reg.roots = nil
			scope = reader.scope(current, reg, runs)
			scope.Active = func(context.Context) []ring.Target { t.Fatal("history triggered discovery"); return nil }
			if change == "list" {
				var rows []card
				read(fmt.Sprintf(`{"route":"list","root":%q}`, item.Root), &rows)
				if len(rows) != 1 || rows[0].Live || rows[0].ID != item.ID {
					t.Error("wrong historical row", rows)
				}
			}
			var detail card
			read(task, &detail)
			if detail.Live || detail.Current != "" || detail.ID != item.ID {
				t.Error("history sustained the live selection", detail)
			}
		})
	}
}

func TestLauncherActivityGrant(t *testing.T) {
	for _, change := range []string{"binding", "projection", "cache", "peer"} {
		t.Run(change, func(t *testing.T) {
			ws, win := receiptProject(t, "opencode")
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			_, stop := independentPi(t, ws.path)
			if change == "peer" {
				independentCodex(t, ws.path)
			}
			armed, ended := false, false
			reg := launcherRegistry{receipts: &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				if armed && !ended {
					stop()
					ended = true
				}
				return win, nil
			}}}
			chats := evidence.NewActivityReader().ScanTurns(t.Context(), time.Now())
			targets := reg.discover(t.Context(), chats, reg.receiptRoots(chats))
			if len(targets) != 1 || !targets[0].temporary {
				t.Fatal("no temporary target")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			calls := 0
			h := &receiptProjection{onCall: func() {
				calls++
				armed = change != "cache"
			}}
			h.result = []byte(`{"current":"2.1","steps":[{"id":"2.1"}]}`)
			armed = change == "binding"
			pollLauncher(ctx, targets[0], paths{data: t.TempDir()}, h, make(chan struct{}, 1), func(p launcher.Project, bound *launcherSource) {
				if !ended {
					if p.Status == "active" && change == "cache" {
						armed = true
					}
					return
				}
				if change == "peer" {
					if p.Status != "active" || bound == nil || p.Current != "2.1" {
						t.Error("lost independent peer", p)
					}
				} else if bound != nil || p.Status == "active" || p.Ref != "" || p.Current != "" {
					t.Errorf("published revoked task or private feed: status=%s source=%t", p.Status, bound != nil)
				}
				cancel()
			})
			if !ended || ctx.Err() != context.Canceled || change == "cache" && calls != 1 || change == "binding" && calls != 0 {
				t.Fatal("did not reach expected publication", calls, ctx.Err())
			}
		})
	}
}

// The second Codex session is bound to the same task. Its turn can
// sustain the preview, but cannot keep the first session's contribution.
func TestLauncherActivityGrantSameHost(t *testing.T) {
	ws, _ := receiptProject(t)
	w := receiptHostWindow(t, &workspace{}, nil)
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	end := ringNativeTurn(t, ws.path, "codex")
	at := time.Now().UTC().Format(time.RFC3339Nano)
	bindingFile(t, filepath.Join(os.Getenv("CODEX_HOME"), "sessions/peer.jsonl"), fmt.Sprintf(`{"type":"session_meta","payload":{"id":"peer","cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"second"}}
`, ws.path, at))
	bindingFile(t, filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_peer.json"), `{"current_task":"demo"}`)
	chats := evidence.NewActivityReader().ScanTurns(t.Context(), time.Now())
	targets := activeTargets(launcherRegistry{}, chats)
	if len(targets) != 1 || len(targets[0].sessions) != 2 {
		t.Fatal("missing simultaneous Codex sessions")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	calls := 0
	h := &delayedReceiptResponse{service: w.host, after: func(raw json.RawMessage) {
		calls++
		if calls == 1 {
			if !strings.Contains(string(raw), "2.3") {
				t.Fatal("missing original visit")
			}
			end(false, 1)
		}
	}}
	pollLauncher(ctx, targets[0], paths{data: t.TempDir()}, h, make(chan struct{}, 1), func(p launcher.Project, source *launcherSource) {
		if p.Status == "active" {
			if p.Current == "2.3" || len(p.Recent) != 0 || source == nil {
				t.Errorf("surviving session retained stale visit: current=%q visits=%d", p.Current, len(p.Recent))
			}
			cancel()
		}
	})
	if ctx.Err() != context.Canceled {
		t.Fatal("surviving session not shown")
	}
}

func TestLauncherActivityGrantRecreatedTask(t *testing.T) {
	ws, _ := receiptProject(t)
	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ringNativeTurn(t, ws.path, "codex")
	chats := evidence.NewActivityReader().ScanTurns(t.Context(), time.Now())
	targets := activeTargets(launcherRegistry{}, chats)
	if len(targets) != 1 || !targets[0].temporary {
		t.Fatal("missing native target")
	}
	calls := 0
	h := &receiptProjection{onCall: func() {
		calls++
		dir := filepath.Join(ws.path, ".specrune/tasks/demo")
		if err := os.Rename(dir, dir+"-old"); err != nil {
			t.Fatal(err)
		}
		bindingFile(t, filepath.Join(dir, "task.json"), bindingTask)
	}}
	h.result = []byte(`{"current":"2.3","steps":[{"id":"2.3"}]}`)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	pollLauncher(ctx, targets[0], paths{data: t.TempDir()}, h, make(chan struct{}, 1), func(p launcher.Project, source *launcherSource) {
		if calls > 0 {
			if p.Status == "active" || p.Current != "" || source != nil {
				t.Error("recreated task inherited a previous generation", p.Status, p.Current)
			}
			cancel()
		}
	})
	if calls != 1 || ctx.Err() != context.Canceled {
		t.Fatal("missing projection")
	}
}

// Withdraw one contributor after the host has already projected both.
// The first complete result must retain only the other client's steps.
func TestLauncherActivityGrantReceiptPeers(t *testing.T) {
	for _, change := range []string{"stop", "restart", "native", "both"} {
		t.Run(change, func(t *testing.T) {
			hosts := []string{"pi", "opencode"}
			if change == "native" {
				hosts = hosts[:1]
			}
			ws, win := receiptProject(t, hosts...)
			w := receiptHostWindow(t, ws, &receiptStub{read: func(context.Context, string) (receipts.Window, error) { return win, nil }})
			reg := w.ringRegistry()
			var chats []evidence.Activity
			if change == "native" {
				reg.roots = nil
				ringNativeTurn(t, ws.path, "codex")
				chats = evidence.NewActivityReader().ScanTurns(t.Context(), time.Now())
			} else {
				win.Events[6].Step, win.Events[7].Step = "2.3", "2.3"
			}
			targets := reg.discover(t.Context(), chats, reg.receiptRoots(chats))
			if len(targets) != 1 || len(targets[0].sessions) != 2 {
				t.Fatal("missing initial pair")
			}
			calls := 0
			h := &delayedReceiptResponse{service: w.host, after: func(raw json.RawMessage) {
				calls++
				if calls != 1 {
					return
				}
				var result launcher.Project
				if json.Unmarshal(raw, &result) != nil || result.Current != "2.3" || len(result.Recent) != 2 {
					t.Fatal("missing original steps")
				}
				if change == "restart" {
					for i := range win.Events[:4] {
						win.Events[i].Run = evidence.WorkflowHash("replacement")
					}
					return
				}
				for i := range hosts {
					stop := win.Events[i*4]
					win.Seq++
					stop.Seq, stop.At, stop.Source, stop.Kind = win.Seq, time.Now().UTC(), "host", "stop"
					win.Events = append(win.Events, stop)
					if change != "both" {
						break
					}
				}
			}}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			pollLauncher(ctx, targets[0], paths{data: t.TempDir()}, h, make(chan struct{}, 1), func(p launcher.Project, source *launcherSource) {
				if p.Status == "chat" && source != nil {
					return // binding notification before a complete projection
				}
				if change == "both" {
					if calls != 1 || p.Status != "chat" || source != nil || len(p.Recent) != 0 {
						t.Error("revoked selection retained", p.Status, calls)
					}
				} else if calls != 2 || p.Status != "active" || source == nil || p.Current != "2.3" || len(p.Recent) != 1 || p.Recent[0].ID != "2.3" {
					t.Errorf("wrong surviving projection: status=%q calls=%d current=%q visits=%d", p.Status, calls, p.Current, len(p.Recent))
				}
				cancel()
			})
			if ctx.Err() != context.Canceled {
				t.Fatal("no complete projection")
			}
		})
	}
}
