//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Leave one slot for the observed worktree. Only the unrelated, already
// verified projects are simulated. Exercise real grants and CLI responses
// for the worktree whose authorization changes.
func occupyOtherSlots(t *testing.T, r *Reader) map[string]os.FileInfo {
	t.Helper()
	roots := make(map[string]os.FileInfo)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := range maxProjects - 1 {
		root := filepath.Join(parent, strconv.Itoa(i))
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatal(err)
		}
		g, err := r.observer(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		g.pinned = true
		roots[root] = nil
	}
	return roots
}

func TestSubscriptionSpellingLimit(t *testing.T) {
	root, first, _ := projectFixture(t)
	readerAlias(t, root)
	name := func(i int) string {
		suffix := []byte("aliases")
		for bit := range suffix {
			if i&(1<<bit) != 0 {
				suffix[bit] -= 'a' - 'A'
			}
		}
		return root + "-" + string(suffix)
	}
	if err := os.Rename(root, name(0)); err != nil {
		t.Fatal(err)
	}
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	a, b := r.Subscribe().(*Reader), r.Subscribe().(*Reader)
	simulateCLI(t, name(0), frameFor(t, first))
	if _, err := a.Read(t.Context(), name(0)); err != nil {
		t.Fatal(err)
	}
	names := make(map[string]os.FileInfo)
	for i := range maxProjects {
		names[name(i)] = nil
	}
	a.Select(t.Context(), names)
	extra := name(maxProjects)
	b.Select(t.Context(), map[string]os.FileInfo{extra: nil})
	if _, err := a.Read(t.Context(), extra); err != ErrUnavailable || a.current(extra) != nil || len(a.Observed()) != maxProjects {
		t.Fatal("another subscriber bypassed the spelling limit", err)
	}
	for path := range names {
		a.Forget(path)
	}
	if len(r.roots) != 1 || r.roots[extra] == nil || len(a.Observed()) != 0 || len(b.Observed()) != 1 {
		t.Fatal("detached the wrong alias")
	}
	b.Close()
	if len(r.roots) != 0 {
		t.Fatal("an unused spelling outlived its last observer")
	}
}

func TestSubscriptionCancelsSharedAlias(t *testing.T) {
	root, first, delta := projectFixture(t)
	alias := readerAlias(t, root)
	var block atomic.Bool
	started := make(chan struct{})
	r := New(func(ctx context.Context) (string, error) {
		if block.Swap(false) {
			close(started)
			<-ctx.Done()
			return "", ctx.Err()
		}
		return os.Executable()
	})
	defer r.Close()
	view, peer := r.Subscribe(), r.Subscribe()
	simulateCLI(t, root, frameFor(t, first))
	if _, err := peer.Read(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	occupyOtherSlots(t, r)
	view.Select(t.Context(), map[string]os.FileInfo{alias: nil})
	simulateCLI(t, root, frameFor(t, delta))
	block.Store(true)
	done := make(chan error, 1)
	go func() { _, err := view.Read(t.Context(), alias); done <- err }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("selected alias could not read at capacity")
	}
	wait, cancel := context.WithCancel(t.Context())
	cancel()
	view.Select(wait, nil)
	view.Forget(alias)
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatal("wrong alias cancellation", err)
		}
	case <-time.After(time.Second):
		t.Fatal("alias revocation did not interrupt the resolver")
	}
	if w, err := peer.Read(t.Context(), root); err != nil || w.Seq != delta.Seq {
		t.Fatal("peer could not resume the shared observation", w.Seq, err)
	}
}

func TestSubscriptionSharedAliasReplacement(t *testing.T) {
	root, first, delta := projectFixture(t)
	alias := readerAlias(t, root)
	next, other, _ := projectFixture(t)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	a, b := r.Subscribe(), r.Subscribe()
	for _, w := range []Window{first, delta} {
		simulateCLI(t, root, frameFor(t, w))
		if _, err := a.Read(t.Context(), root); err != nil {
			t.Fatal(err)
		}
	}
	b.Select(t.Context(), map[string]os.FileInfo{alias: nil})
	moved := root + "-moved"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, root); err != nil {
		t.Fatal(err)
	}
	simulateCLI(t, root, frameFor(t, other))
	simulateCLI(t, moved, frameFor(t, first))
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	a.Select(t.Context(), map[string]os.FileInfo{root: info, moved: nil})
	if w, err := b.Read(t.Context(), alias); err != ErrInvalid || w.Seq != 0 {
		t.Fatal("stale spelling gained access to the replacement", err)
	}
	if w, err := a.Read(t.Context(), root); err != nil || w.Worktree != other.Worktree {
		t.Fatal("replacement inherited the old observation", err)
	}
	b.Select(t.Context(), map[string]os.FileInfo{alias: info})
	if w, err := b.Read(t.Context(), alias); err != nil || w.Worktree != other.Worktree {
		t.Fatal("fresh alias could not join the replacement", err)
	}
	if w, err := a.Read(t.Context(), moved); err != ErrInvalid || w.Seq != 0 {
		t.Fatal("moved worktree lost its own cursor", err)
	}
}

func TestSubscriptionSharedLastSlot(t *testing.T) {
	for _, mode := range []string{"handoff", "new", "oversized", "third", "both", "epoch", "forget", "withdraw", "close"} {
		t.Run(mode, func(t *testing.T) {
			root, first, delta := projectFixture(t)
			alias := readerAlias(t, root)
			r := New(func(context.Context) (string, error) { return os.Executable() })
			defer r.Close()
			a, peer := r.Subscribe().(*Reader), r.Subscribe().(*Reader)
			for _, w := range []Window{first, delta} {
				simulateCLI(t, root, frameFor(t, w))
				if got, err := peer.Read(t.Context(), root); err != nil || got.Seq != w.Seq {
					t.Fatal("failed to establish the cursor", got.Seq, err)
				}
			}
			if mode != "new" && mode != "oversized" {
				if _, err := a.Read(t.Context(), root); err != nil {
					t.Fatal(err)
				}
			}
			others := occupyOtherSlots(t, r)
			old := a.current(root)
			choices := map[string]os.FileInfo{alias: nil}
			if mode == "both" {
				choices[root] = nil
			}
			if mode == "oversized" {
				choices = others
				choices[alias] = nil
				for i := range 2 * maxProjects {
					choices[filepath.Join(root, "shortcut-"+strconv.Itoa(i))] = nil
				}
			}
			a.Select(t.Context(), choices)
			if len(r.roots) != maxProjects || len(a.Observed()) != min(len(choices), maxProjects) || peer.current(alias) != nil {
				t.Fatal("the authorized spellings did not fit the final slot")
			}
			if mode == "both" {
				a.Forget(root)
			}
			if a.current(root) != nil || old != nil && old.life.Err() == nil || peer.current(root).life.Err() != nil {
				t.Fatal("original spelling retained or wrong subscriber canceled")
			}
			if w, err := a.Read(t.Context(), alias); err != nil || w.Seq != delta.Seq {
				t.Fatal("alias inaccessible during overlap", w.Seq, err)
			}
			if mode == "third" {
				next := r.Subscribe().(*Reader)
				next.Select(t.Context(), map[string]os.FileInfo{alias: nil})
				a.Close()
				a = next
			}
			if mode == "epoch" {
				newEpoch := first
				newEpoch.Epoch = strings.Repeat("B", 26)
				simulateCLI(t, root, frameFor(t, newEpoch))
				if _, err := peer.Read(t.Context(), root); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "forget":
				a.Forget(alias)
			case "withdraw":
				a.Select(t.Context(), nil)
			case "close":
				a.Close()
			}
			peer.Close()
			simulateCLI(t, root, frameFor(t, first))
			if mode != "forget" && mode != "withdraw" && mode != "close" {
				if r.roots[root] != nil || r.roots[alias] == nil {
					t.Fatal("slot still names the withdrawn spelling")
				}
				if w, err := a.Read(t.Context(), alias); err != ErrInvalid || w.Seq != 0 {
					t.Fatal("last peer reset an authorized cursor", w.Seq, err)
				}
				a.Close()
			}
			if len(a.Observed()) != 0 || len(r.roots) != maxProjects-1 {
				t.Fatal("last release kept a grant or evicted another worktree")
			}
			if w, err := r.Read(t.Context(), alias); err != nil || w.Seq != first.Seq {
				t.Fatal("fresh observation inherited a released cursor", w.Seq, err)
			}
		})
	}
}
