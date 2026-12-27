//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestSubscriptionRevokesJustOneCaller(t *testing.T) {
	for _, mode := range []string{"cold", "warm", "pending"} {
		t.Run(mode, func(t *testing.T) {
			root, first, delta := projectFixture(t)
			simulateCLI(t, root, frameFor(t, first))
			var blocked atomic.Bool
			started := make(chan struct{})
			r := New(func(ctx context.Context) (string, error) {
				if blocked.Swap(false) {
					close(started)
					<-ctx.Done()
					return "", ctx.Err()
				}
				return os.Executable()
			})
			defer r.Close()
			a, b := r.Subscribe().(*Reader), r.Subscribe().(*Reader)
			choose := map[string]os.FileInfo{root: nil}
			a.Select(t.Context(), choose)
			b.Select(t.Context(), choose)
			if mode != "cold" {
				if _, err := b.Read(t.Context(), root); err != nil {
					t.Fatal(err)
				}
				if mode == "warm" {
					simulateCLI(t, root, frameFor(t, delta))
				}
			}
			blocked.Store(true)
			done := make(chan error, 1)
			go func() {
				if mode == "pending" {
					if a.ConfirmSessions(t.Context(), root, first, map[string]string{"pi_main": "demo"}) != nil {
						done <- ErrInvalid
						return
					}
					done <- context.Canceled
					return
				}
				_, err := a.Read(t.Context(), root)
				done <- err
			}()
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("request did not start")
			}
			// Independent reads and cancellation cannot queue behind a
			// resolver holding the per-worktree gate.
			other, _, _ := projectFixture(t)
			requireMissingSignal(t, r, other, false)
			a.Select(t.Context(), nil)
			select {
			case err := <-done:
				if err != context.Canceled {
					t.Fatal("wrong revocation result", err)
				}
			case <-time.After(time.Second):
				t.Fatal("withdrawal waited for blocked resolver")
			}
			if r.roots[root] == nil || r.roots[root].life.Err() != nil || a.current(root) != nil || b.current(root) == nil {
				t.Fatal("wrong grant released")
			}
			if win, err := b.Read(t.Context(), root); err != nil || win.Seq == 0 {
				t.Fatal("remaining observer lost its window", err)
			}
			if err := os.Remove(filepath.Join(root, ".specrune/.runtime/workflow-v1.json")); err != nil {
				t.Fatal(err)
			}
			requireMissingSignal(t, b, root, true)
			if a.current(root) != nil {
				t.Fatal("missing signal reattached a revoked observer")
			}
			b.Close()
			if r.roots[root] != nil {
				t.Fatal("last release leaked a spelling")
			}
			if _, err := b.Read(t.Context(), root); err != context.Canceled {
				t.Fatal("closed view reconnected", err)
			}
			a.Close()
		})
	}
}

func TestSubscriptionAliasTransferAtCapacity(t *testing.T) {
	root, first, delta := projectFixture(t)
	alias := readerAlias(t, root)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	view := r.Subscribe()
	view.Select(t.Context(), map[string]os.FileInfo{root: nil})
	for _, window := range []Window{first, delta} {
		simulateCLI(t, root, frameFor(t, window))
		if _, err := view.Read(t.Context(), root); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i < maxProjects; i++ {
		path := filepath.Join(root, strconv.Itoa(i))
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		grant, err := r.observer(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		grant.pinned = true
	}
	before := r.roots[root]
	view.Select(t.Context(), map[string]os.FileInfo{alias: nil})
	if r.roots[root] != nil || r.roots[alias] == nil || r.roots[alias].observation != before.observation || len(r.roots) != maxProjects {
		t.Fatal("alias transfer lost protection at capacity")
	}
	// Move the cursor back and forth while the registry also offers more
	// unopened shortcuts than there are slots. The alias has priority.
	choices := make(map[string]os.FileInfo)
	for i := range 4 * maxProjects {
		choices[filepath.Join(root, "unopened-"+strconv.Itoa(i))] = nil
	}
	for _, path := range []string{root, alias} {
		choices[path] = nil
		view.Select(t.Context(), choices)
		delete(choices, path)
		if p := r.roots[path]; p == nil || p.observation != before.observation || len(r.roots) != maxProjects {
			t.Fatal("new shortcuts displaced a continuously observed worktree")
		}
	}
	simulateCLI(t, root, frameFor(t, first))
	if win, err := view.Read(t.Context(), alias); err != ErrInvalid || win.Seq != 0 {
		t.Fatal("alias restored a stopped run", err)
	}
	view.Close()
	if len(r.roots) != maxProjects-1 {
		t.Fatal("last alias did not release its slot")
	}
	if win, err := r.Read(t.Context(), root); err != nil || win.Seq != first.Seq {
		t.Fatal("fresh selection inherited a released watermark", err)
	}
}

func TestSubscriptionIgnoresLateResult(t *testing.T) {
	root, first, _ := projectFixture(t)
	simulateCLI(t, root, frameFor(t, first))
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	r := New(func(context.Context) (string, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return os.Executable()
	})
	defer r.Close()
	old := r.Subscribe()
	old.Select(t.Context(), map[string]os.FileInfo{root: nil})
	done := make(chan error, 1)
	go func() { _, err := old.Read(t.Context(), root); done <- err }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("resolver did not start")
	}
	old.Close()
	current := r.Subscribe()
	current.Select(t.Context(), map[string]os.FileInfo{root: nil})
	got, err := current.Read(t.Context(), root)
	close(release)
	if err != nil || got.Seq != first.Seq {
		t.Fatal("new subscription stalled", err)
	}
	if err := <-done; err != context.Canceled {
		t.Fatal("revoked reader published a late result", err)
	}
	if _, err := current.Read(t.Context(), root); err != nil || calls.Load() != 2 {
		t.Fatal("old result disturbed the new cache", err)
	}
}

func TestSubscriptionColdAliasPeer(t *testing.T) {
	root, first, delta := projectFixture(t)
	alias := readerAlias(t, root)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	a, b := r.Subscribe(), r.Subscribe()
	a.Select(t.Context(), map[string]os.FileInfo{root: nil})
	for _, win := range []Window{first, delta} {
		simulateCLI(t, root, frameFor(t, win))
		if _, err := a.Read(t.Context(), root); err != nil {
			t.Fatal(err)
		}
	}
	b.Select(t.Context(), map[string]os.FileInfo{alias: nil})
	a.Close()
	simulateCLI(t, root, frameFor(t, first))
	if w, err := b.Read(t.Context(), alias); err != ErrInvalid || w.Seq != 0 {
		t.Fatal("unread peer lost the watermark", w.Seq, err)
	}
}

func TestSubscriptionReservedAliasHandoff(t *testing.T) {
	for _, mode := range []string{"pending", "identified"} {
		t.Run(mode, func(t *testing.T) {
			reservedAliasHandoff(t, mode == "identified")
		})
	}
}

func reservedAliasHandoff(t *testing.T, identified bool) {
	root, first, delta := projectFixture(t)
	alias := readerAlias(t, root)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	view, peer := r.Subscribe().(*Reader), r.Subscribe().(*Reader)
	for _, win := range []Window{first, delta} {
		simulateCLI(t, root, frameFor(t, win))
		if _, err := view.Read(t.Context(), root); err != nil {
			t.Fatal(err)
		}
	}
	// Another subscriber has reserved a slot. It may have established
	// the directory identity but has not attached a cursor yet.
	p, err := r.reserve(alias)
	if err != nil {
		t.Fatal(err)
	}
	if identified {
		if p.info, err = os.Stat(alias); err != nil {
			t.Fatal(err)
		}
	}
	peer.claim(p)
	if len(peer.Observed()) != 0 {
		t.Fatal("a reservation alone counted as a cursor")
	}
	view.Select(t.Context(), map[string]os.FileInfo{alias: nil})
	peer.Close()
	simulateCLI(t, root, frameFor(t, first))
	if w, err := view.Read(t.Context(), alias); err != ErrInvalid || w.Seq != 0 {
		t.Fatal("a reserved alias reset the transferred cursor", w.Seq, err)
	}
	view.Close()
	if len(r.roots) != 0 {
		t.Fatal("released alias retained a cursor")
	}
}
