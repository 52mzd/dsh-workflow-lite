//go:build upstream && ((darwin && !ios) || (linux && !android))

package webstudio

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
	"github.com/nsgo-dev/nsgo/core"
)

// A's task is already selected when B finishes. Losing one native contributor
// must not hand the graph to B, even for just the first publication.
func TestLauncherWatchNativeWithdrawal(t *testing.T) {
	for _, change := range []string{"unbind", "retarget", "temporary", "revoked", "restart", "both", "late"} {
		t.Run(change, func(t *testing.T) {
			w := lifetimeWindow(t)
			script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
			if err != nil {
				t.Fatal(err)
			}
			w.host, err = upstream.Start("node", script, w.data)
			if err != nil {
				t.Fatal(err)
			}
			peer, native := "pi", "codex"
			if change == "retarget" || change == "temporary" {
				peer, native = "opencode", "dsh"
			}
			a, win := receiptProject(t, peer)
			b, item := bindingProject(t)
			bindingFile(t, filepath.Join(b.path, ".specrune/workflow.md"), launcherGuide)
			turn := ringNativeTurn(t, a.path, native)
			publishLifetimeWindow(t, a.path, win)
			source := w.receipts.Subscribe()
			t.Cleanup(source.Close)
			reg := launcherRegistry{receipts: source}
			if change == "temporary" {
				independentPi(t, a.path)
			} else if change != "revoked" {
				reg.roots = []string{a.path}
			}
			chats := evidence.NewActivityReader().ScanTurns(t.Context(), time.Now())
			roots := reg.receiptRoots(chats)
			selectReceipts(t.Context(), source, roots, nil)
			targets := reg.discover(t.Context(), chats, roots)
			if len(targets) != 1 || targets[0].root != a.path || targets[0].temporary != (len(reg.roots) == 0) {
				t.Fatal("missing initial project")
			}
			h := &publicationHost{waitFor: b.path, release: make(chan struct{}), projector: w.host}
			// A private binding can arrive before A's projection. In that
			// case let the withdrawn pointer return after B's publication,
			// but before the original projection gets back to the monitor.
			started := make(chan struct{})
			var resume func()
			if change == "late" {
				hold := make(chan struct{})
				resume = sync.OnceFunc(func() { close(hold) })
				defer resume()
				wait := sync.OnceFunc(func() { close(started); <-hold })
				h.projector = &delayedReceiptResponse{service: w.host, after: func(json.RawMessage) { wait() }}
			}
			changes, next := publicationWatcher(t, h)
			changes <- append(targets, launcherTarget{root: b.path, host: "codex", generation: item.Generation})
			s := next()
			for s.sources[a.path] == nil || change != "late" && publicationRow(s, a.path).Status != "active" {
				s = next()
			}
			first := s.sources[a.path]
			if len(first.owners) != 2 {
				t.Fatal("missing initial owners")
			}
			if change == "late" {
				select {
				case <-started:
				case <-time.After(2 * time.Second):
					t.Fatal("missing initial projection")
				}
			} else if row := publicationRow(s, a.path); row.Current != "2.3" || len(row.Recent) != 2 {
				t.Fatal("missing native and receipt visits")
			}
			l := &monitorWindow{cx: w.cx, selection: a.path, prefs: launcherPrefs{Roots: append([]string{b.path}, reg.roots...)},
				state: core.NewSignalFunc(w.cx, launcher.State{Page: "graph"}, func(x, y launcher.State) bool { return false })}
			l.publish(s.rows, "", nil)
			if l.selection != a.path || l.state.GetUntracked().Current().Root != a.path {
				t.Fatal("missing initial selection")
			}
			start := time.Now()
			pointer := filepath.Join(a.path, ".specrune/.runtime/sessions", native+"_worker.json")
			switch change {
			case "unbind", "late":
				bindingFile(t, pointer, "{}")
			case "retarget":
				bindingFile(t, filepath.Join(a.path, ".specrune/tasks/other/task.json"), bindingTask)
				bindingFile(t, pointer, `{"current_task":"other"}`)
			default:
				turn(false, 1)
			}
			if change == "restart" || change == "both" {
				stopReceipt(&win)
				if change == "restart" {
					win.Seq++
					beat := win.Events[1]
					beat.Seq, beat.Run, beat.At = win.Seq, evidence.WorkflowHash("replacement"), time.Now().UTC()
					win.Events = append(win.Events, beat)
				}
				publishLifetimeWindow(t, a.path, win)
			}
			close(h.release)
			for {
				s = next()
				if publicationRow(s, b.path).Current != "ready" || time.Since(start) >= launcherInterval {
					t.Fatal("expected B's response and A's refresh between polls")
				}
				if resume != nil {
					bindingFile(t, pointer, `{"current_task":"demo"}`)
					resume()
					resume = nil
				}
				l.publish(s.rows, "", nil)
				state := l.state.GetUntracked()
				row, bound := publicationRow(s, a.path), s.sources[a.path]
				if change == "revoked" {
					if row.Root != "" || bound != nil || l.selection == a.path || state.Page != "list" {
						t.Fatal("lost last independent grant but retained A")
					}
					return
				}
				if row.Current == "2.3" || slices.ContainsFunc(row.Recent, func(step launcher.Step) bool { return step.ID == "2.3" }) ||
					bound != nil && (len(bound.owners) != 1 || bound.owners[0].Host != peer || !slices.Contains(first.owners, bound.owners[0])) {
					t.Fatal("republished revoked visit or replacement owner")
				}
				if change == "restart" || change == "both" {
					if row.Status == "loading" {
						continue
					}
					if row.Status == "active" || bound != nil || len(row.Recent) > 0 {
						t.Fatal("accepted a replacement as an original peer")
					}
					return
				}
				if row.Root == "" || l.selection != a.path || state.Current().Root != a.path || state.Page != "graph" {
					t.Fatal("lost selected graph despite surviving peer")
				}
				if row.Status == "active" {
					if row.Current != "2.1" || len(row.Recent) != 1 || bound == nil {
						t.Fatal("lost original peer projection")
					}
					return
				}
			}
		})
	}
}
