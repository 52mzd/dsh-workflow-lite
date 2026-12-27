//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// B can finish a projection at any point between A's polls. Mirror only
// actual visits supplied by A, including the empty graph of a new run.
type publicationHost struct {
	capture
	waitFor   string
	release   chan struct{}
	projector service
}

func (h *publicationHost) Call(ctx context.Context, req upstream.Request) (json.RawMessage, error) {
	if req.Root == h.waitFor {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-h.release:
			return json.RawMessage(`{"steps":[],"current":"ready"}`), nil
		}
	}
	if h.projector != nil {
		return h.projector.Call(ctx, req)
	}
	steps := []launcher.Step{}
	for _, session := range req.Sessions {
		var report struct{ Steps []launcher.Step }
		if err := json.Unmarshal(session.External, &report); err != nil {
			return nil, err
		}
		steps = append(steps, report.Steps...)
	}
	project := launcher.Project{Steps: steps, Recent: steps}
	if len(steps) > 0 {
		project.Current = steps[0].ID
	}
	return json.Marshal(project)
}

func publicationWatcher(t *testing.T, host *publicationHost) (chan<- []launcherTarget, func() launcherSnapshot) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	changes := make(chan []launcherTarget, 1)
	snapshots := make(chan launcherSnapshot, 8)
	done := make(chan struct{})
	p := paths{data: t.TempDir()}
	go func() {
		defer close(done)
		watchLauncher(ctx, p, host, changes, func(s launcherSnapshot) {
			select {
			case snapshots <- s:
			case <-ctx.Done():
			}
		})
	}()
	t.Cleanup(func() { cancel(); <-done })
	return changes, func() launcherSnapshot {
		t.Helper()
		select {
		case s := <-snapshots:
			return s
		case <-ctx.Done():
			t.Fatal("missing launcher publication")
			return launcherSnapshot{}
		}
	}
}

func publicationRow(s launcherSnapshot, root string) launcher.Project {
	for _, row := range s.rows {
		if row.Root == root {
			return row
		}
	}
	return launcher.Project{}
}

// Discovery sees the same key and task, but the run may have changed.
// Removing B forces a publication even when A's next poll has not started.
func TestLauncherWatchReceiptRediscovery(t *testing.T) {
	for _, change := range []string{"restart", "heartbeat", "clip"} {
		t.Run(change, func(t *testing.T) {
			w := lifetimeWindow(t)
			a, first := receiptProject(t, "pi")
			b, second := receiptProject(t, "opencode")
			publishLifetimeWindow(t, a.path, first)
			publishLifetimeWindow(t, b.path, second)
			source := w.receipts.Subscribe()
			t.Cleanup(source.Close)
			reg := launcherRegistry{roots: []string{a.path, b.path}, receipts: source}
			roots := reg.receiptRoots(nil)
			selectReceipts(t.Context(), source, roots, nil)
			initial := reg.discover(t.Context(), nil, roots)
			if len(initial) != 2 {
				t.Fatal("expected both conversations")
			}
			changes, next := publicationWatcher(t, &publicationHost{})
			changes <- initial
			var previous *launcherSource
			for {
				s := next()
				if publicationRow(s, a.path).Current == "2.1" && publicationRow(s, b.path).Current == "2.1" {
					previous = s.sources[a.path]
					break
				}
			}
			if previous == nil {
				t.Fatal("missing initial private source")
			}
			start := time.Now()
			beat := first.Events[1]
			if change == "restart" {
				stopReceipt(&first)
				beat.Run = evidence.WorkflowHash("next")
			}
			first.Seq++
			beat.Seq, beat.At = first.Seq, time.Now().UTC()
			beat.ExpiresAt = beat.At.Add(90 * time.Second)
			first.Events = append(first.Events, beat)
			if change == "clip" {
				first.First, first.Events = beat.Seq, first.Events[len(first.Events)-1:]
			}
			publishLifetimeWindow(t, a.path, first)
			stopReceipt(&second)
			publishLifetimeWindow(t, b.path, second)
			current := reg.discover(t.Context(), nil, roots)
			if len(current) != 1 || current[0].root != a.path || !slices.Equal(current[0].sessions, initial[0].sessions) {
				t.Fatal("expected A's session key alone")
			}
			changes <- current
			s := next()
			row := publicationRow(s, a.path)
			if publicationRow(s, b.path).Root != "" || time.Since(start) >= launcherInterval {
				t.Fatal("discovery must precede the next poll")
			}
			if change == "heartbeat" {
				if row.Current != "2.1" || s.sources[a.path] != previous {
					t.Fatal("a heartbeat replaced a valid projection")
				}
				return
			}
			if row.Current != "" || len(row.Recent) != 0 || s.sources[a.path] == previous {
				t.Fatal("discovery republished a superseded projection")
			}
			for {
				s = next()
				row = publicationRow(s, a.path)
				if row.Current != "" || len(row.Recent) != 0 {
					t.Fatal("a late update restored the old step")
				}
				if row.Status == "active" && s.sources[a.path] != nil {
					if time.Since(start) >= launcherInterval {
						t.Fatal("changed root waited for its periodic poll")
					}
					break
				}
			}
		})
	}
}

// A sibling subscription can be the only observer to see a stop. There is
// no new target list here. B's response must not revive A's cached source.
func TestLauncherWatchReceiptSibling(t *testing.T) {
	for _, change := range []string{"stop", "same", "managed", "peer", "refresh"} {
		t.Run(change, func(t *testing.T) {
			w := lifetimeWindow(t)
			hosts := []string{"opencode"}
			if change == "peer" {
				hosts = append(hosts, "pi")
			}
			a, win := receiptProject(t, hosts...)
			if change == "peer" {
				win.Events[6].Step, win.Events[7].Step = "2.3", "2.3"
			}
			b, item := bindingProject(t)
			bindingFile(t, filepath.Join(b.path, ".specrune/workflow.md"), launcherGuide)
			publishLifetimeWindow(t, a.path, win)
			source, sibling := w.receipts.Subscribe(), w.receipts.Subscribe()
			for _, observer := range []receiptObserver{source, sibling} {
				t.Cleanup(observer.Close)
				observer.Select(t.Context(), map[string]os.FileInfo{a.path: a.identity})
			}
			reg := launcherRegistry{roots: []string{a.path}, receipts: source}
			targets := reg.discover(t.Context(), nil, reg.receiptRoots(nil))
			if len(targets) != 1 || len(targets[0].sessions) != len(hosts) {
				t.Fatal("missing initial binding")
			}
			if change == "managed" {
				entries, err := a.entries()
				if err != nil || len(entries) != 1 {
					t.Fatal("missing managed task")
				}
				targets[0].generation, targets[0].sessions, targets[0].host = entries[0].Generation, nil, "codex"
			}
			h := &publicationHost{waitFor: b.path, release: make(chan struct{})}
			changes, next := publicationWatcher(t, h)
			changes <- append(targets, launcherTarget{root: b.path, host: "codex", generation: item.Generation})
			for {
				s := next()
				if row := publicationRow(s, a.path); len(row.Recent) == len(hosts) {
					if (s.sources[a.path] == nil) != (change == "managed") {
						t.Fatal("unexpected initial private source")
					}
					break
				}
			}
			start := time.Now()
			want := len(hosts)
			if change == "refresh" {
				// Only the signal changes. The worker will recover the exact
				// projection and source that were previously deduplicated.
				publishLifetimeWindow(t, a.path, win)
			} else if change != "same" {
				stopReceipt(&win)
				win.Events[len(win.Events)-1].At = time.Now().UTC()
				publishLifetimeWindow(t, a.path, win)
				want--
			}
			if change != "refresh" && len(follow.ReceiptActivity(t.Context(), sibling, a.path)) != want {
				t.Fatal("sibling did not verify the current activity")
			}
			close(h.release)
			s := next()
			row := publicationRow(s, a.path)
			if publicationRow(s, b.path).Current != "ready" || time.Since(start) >= launcherInterval {
				t.Fatal("B did not complete between A's polls")
			}
			if change == "same" {
				if row.Current != "2.1" || s.sources[a.path] == nil {
					t.Fatal("lost unchanged A")
				}
				return
			}
			if change == "refresh" {
				if row.Status != "loading" || row.Current != "" || s.sources[a.path] != nil {
					t.Fatal("unverified projection was not withdrawn")
				}
				s = next()
				if publicationRow(s, a.path).Current != "2.1" || s.sources[a.path] == nil || time.Since(start) >= launcherInterval {
					t.Fatal("identical verified projection was suppressed")
				}
				return
			}
			if change != "peer" {
				if row.Current != "" || len(row.Recent) != 0 || s.sources[a.path] != nil || row.Status == "active" {
					t.Fatal("B republished A's withdrawn step or source")
				}
				return
			}
			for {
				bound := s.sources[a.path]
				if row.Current == "2.1" || slices.ContainsFunc(row.Recent, func(step launcher.Step) bool { return step.ID == "2.1" }) ||
					bound != nil && (len(bound.owners) != 1 || bound.owners[0].Host != "pi") {
					t.Fatal("stopped source survived through its peer")
				}
				if row.Status == "active" {
					if row.Current != "2.3" || len(row.Recent) != 1 || bound == nil || time.Since(start) >= launcherInterval {
						t.Fatal("surviving Pi visit was lost or delayed")
					}
					break
				}
				s = next()
				row = publicationRow(s, a.path)
			}
		})
	}
}
