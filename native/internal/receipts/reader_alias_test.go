//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The parent made by testing.T contains letters even when the leaf is 001.
func readerAlias(t *testing.T, root string) string {
	t.Helper()
	parent := filepath.Dir(root)
	alias := filepath.Join(filepath.Dir(parent), strings.ToUpper(filepath.Base(parent)), filepath.Base(root))
	a, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Stat(alias)
	if os.IsNotExist(err) {
		t.Skip("case-sensitive test volume")
	}
	if err != nil || !os.SameFile(a, b) || root == alias {
		t.Fatal("expected a spelling of the same physical root", err)
	}
	return alias
}

func TestReaderAliasWatermarks(t *testing.T) {
	for _, mode := range []string{"cold", "warm", "same epoch", "missing", "partial release"} {
		t.Run(mode, func(t *testing.T) {
			root, first, delta := projectFixture(t)
			alias := readerAlias(t, root)
			r := New(func(context.Context) (string, error) { return os.Executable() })
			defer r.Close()
			read := func(path string, want uint64) {
				t.Helper()
				w, err := r.Read(t.Context(), path)
				if err != nil || w.Seq != want {
					t.Fatalf("observation: got seq=%d err=%v, want %d", w.Seq, err, want)
				}
			}
			simulateCLI(t, root, frameFor(t, first))
			read(root, first.Seq)
			if mode != "cold" && mode != "missing" {
				read(alias, first.Seq)
			}
			simulateCLI(t, root, frameFor(t, delta))
			read(root, delta.Seq)
			if mode == "missing" {
				if err := os.Remove(filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")); err != nil {
					t.Fatal(err)
				}
				requireMissingSignal(t, r, alias, true)
			} else if mode != "same epoch" {
				fresh := first
				fresh.Epoch = strings.Repeat("B", 26)
				simulateCLI(t, root, frameFor(t, fresh))
				read(root, fresh.Seq)
			}
			if mode == "partial release" {
				r.Forget(root)
			}
			simulateCLI(t, root, frameFor(t, first))
			if w, err := r.Read(t.Context(), alias); err != ErrInvalid || w.Schema != 0 || len(w.Events) != 0 {
				t.Errorf("alias admitted a rollback: seq=%d events=%d err=%v", w.Seq, len(w.Events), err)
			}
			if mode == "partial release" {
				if w, err := r.Read(t.Context(), root); err != ErrInvalid || w.Seq != 0 {
					t.Errorf("rejoining lost a peer's watermark: seq=%d err=%v", w.Seq, err)
				}
			}
			r.Forget(root)
			r.Forget(alias)
			read(alias, first.Seq)
		})
	}
}

func TestReaderAliasSerializesAndCancelsSeparately(t *testing.T) {
	root, first, _ := projectFixture(t)
	alias := readerAlias(t, root)
	simulateCLI(t, root, frameFor(t, first))
	var calls atomic.Int32
	started := make(chan struct{})
	r := New(func(ctx context.Context) (string, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-ctx.Done()
			return "", ctx.Err()
		}
		return os.Executable()
	})
	defer r.Close()
	done := make(chan error, 1)
	go func() { _, err := r.Read(t.Context(), root); done <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first query did not start")
	}
	wait, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := r.Read(wait, alias); err != context.DeadlineExceeded || calls.Load() != 1 {
		t.Errorf("alias did not queue behind the first request: calls=%d err=%v", calls.Load(), err)
	}
	r.Forget(root)
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatal("revocation did not cancel this spelling", err)
		}
	case <-time.After(time.Second):
		t.Fatal("forgotten spelling remained active")
	}
	var wg sync.WaitGroup
	for range 6 {
		for _, name := range []string{root, alias} {
			wg.Go(func() {
				if w, err := r.Read(t.Context(), name); err != nil || w.Seq != first.Seq {
					t.Errorf("peer read failed: seq=%d err=%v", w.Seq, err)
				}
			})
		}
	}
	wg.Wait()
	if calls.Load() != 2 {
		t.Fatal("reconnected aliases started duplicate queries", calls.Load())
	}
}

// A stale spelling must not borrow the replacement's new authorization.
// The original directory also keeps its watermark when reached by a new name.
func TestReaderAliasReplacement(t *testing.T) {
	root, first, delta := projectFixture(t)
	alias := readerAlias(t, root)
	other, different, _ := projectFixture(t)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	check := func(name string, want Window, wantErr error) {
		t.Helper()
		w, err := r.Read(t.Context(), name)
		if err != wantErr || w.Worktree != want.Worktree || w.Seq != want.Seq {
			t.Fatalf("unexpected worktree: seq=%d err=%v, want %d/%v", w.Seq, err, want.Seq, wantErr)
		}
	}
	simulateCLI(t, root, frameFor(t, first))
	check(root, first, nil)
	check(alias, first, nil)
	simulateCLI(t, root, frameFor(t, delta))
	check(root, delta, nil)
	moved := root + "-moved"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, root); err != nil {
		t.Fatal(err)
	}
	simulateCLI(t, root, frameFor(t, different))
	r.Forget(root)
	check(root, different, nil)
	check(alias, Window{}, ErrInvalid)
	simulateCLI(t, moved, frameFor(t, first))
	check(moved, Window{}, ErrInvalid)
	r.Forget(alias)
	check(alias, different, nil)
	check(moved, Window{}, ErrInvalid)
	r.Forget(moved)
	check(moved, first, nil)
}

func TestReaderDistinctCaseWorktrees(t *testing.T) {
	root, first, delta := projectFixture(t)
	other, different, _ := projectFixture(t)
	upper, lower := root+"-Project", root+"-project"
	if err := os.Rename(root, upper); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lower); err == nil {
		t.Skip("case-insensitive test volume")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Rename(other, lower); err != nil {
		t.Fatal(err)
	}
	if first.Worktree == different.Worktree {
		t.Fatal("fixture worktrees must differ")
	}
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	simulateCLI(t, upper, frameFor(t, first))
	simulateCLI(t, lower, frameFor(t, different))
	if _, err := r.Read(t.Context(), upper); err != nil {
		t.Fatal(err)
	}
	simulateCLI(t, upper, frameFor(t, delta))
	if w, err := r.Read(t.Context(), upper); err != nil || w.Seq != delta.Seq {
		t.Fatal("first project did not advance", err)
	}
	for range 2 {
		if w, err := r.Read(t.Context(), lower); err != nil || w.Worktree != different.Worktree || w.Seq != different.Seq {
			t.Fatal("case folding confused independent roots", err)
		}
		r.Forget(upper)
	}
}

func TestReaderAliasCapacity(t *testing.T) {
	root, first, delta := projectFixture(t)
	readerAlias(t, root)
	base := root + "-capacity"
	if err := os.Rename(root, base); err != nil {
		t.Fatal(err)
	}
	name := func(i int) string {
		word := []byte("capacity")
		for j := range word {
			if i&(1<<j) != 0 {
				word[j] -= 'a' - 'A'
			}
		}
		return root + "-" + string(word)
	}
	var starts atomic.Int32
	r := New(func(context.Context) (string, error) { starts.Add(1); return os.Executable() })
	defer r.Close()
	simulateCLI(t, base, frameFor(t, first))
	for i := range maxProjects {
		if _, err := r.Read(t.Context(), name(i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Read(t.Context(), name(maxProjects)); err != ErrUnavailable || len(r.roots) != maxProjects || starts.Load() != 1 {
		t.Fatal("unbounded aliases or redundant refresh", err, len(r.roots), starts.Load())
	}
	simulateCLI(t, base, frameFor(t, delta))
	if _, err := r.Read(t.Context(), base); err != nil {
		t.Fatal(err)
	}
	r.Forget(base)
	simulateCLI(t, base, frameFor(t, first))
	if _, err := r.Read(t.Context(), name(maxProjects)); err != ErrInvalid || len(r.roots) != maxProjects {
		t.Fatal("released spelling reset a live peer", err)
	}
}
