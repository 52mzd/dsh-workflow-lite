//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func projectFixture(t *testing.T) (string, Window, Window) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".specrune", ".runtime"), 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	first, delta, at := contractWindows(t)
	offset := time.Now().UTC().Add(-time.Minute).Sub(at)
	for _, w := range []*Window{&first, &delta} {
		w.Worktree = evidence.WorkflowDirectoryID(dir)
		w.Repo = w.Worktree
		for i := range w.Events {
			e := &w.Events[i]
			e.At = e.At.Add(offset)
			if !e.ExpiresAt.IsZero() {
				e.ExpiresAt = e.ExpiresAt.Add(offset)
			}
		}
	}
	// A refresh asks the producer for all still-visible sequences.
	delta.Events = slices.Concat(first.Events, delta.Events)
	return root, first, delta
}

func simulateCLI(t *testing.T, root, frame string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "response"), []byte(frame), 0600); err != nil {
		t.Fatal(err)
	}
	// The signal isn't a valid store. Only the executable can return a window.
	path := filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")
	if err := os.WriteFile(path+".tmp", []byte("opaque"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}

func TestReaderCachesBySignalAndSerializes(t *testing.T) {
	t.Setenv("SPECRUNE_CONTEXT_ID", "pi_do_not_inherit")
	root, first, delta := projectFixture(t)
	var launches atomic.Int32
	r := New(func(context.Context) (string, error) { launches.Add(1); return os.Executable() })
	defer r.Close()
	if _, err := r.Read(t.Context(), root); !errors.Is(err, ErrMissing) || launches.Load() != 0 {
		t.Fatalf("missing signal: %v", err)
	}
	simulateCLI(t, root, frameFor(t, first))
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			got, err := r.Read(t.Context(), root)
			if err != nil || len(got.Events) != 5 || got.Events[0].Kind != "bind" {
				t.Errorf("concurrent read: %v", err)
				return
			}
			got.Events[0].Kind = "corrupted"
		})
	}
	wg.Wait()
	if launches.Load() != 1 {
		t.Fatal("repeated CLI starts", launches.Load())
	}
	simulateCLI(t, root, frameFor(t, delta))
	got, err := r.Read(t.Context(), root)
	if err != nil || len(got.Events) != 22 || got.Events[0].Kind != "bind" {
		t.Fatalf("delta: %v", err)
	}
	cursor, _ := os.ReadFile(filepath.Join(root, "cursor"))
	if string(cursor) != first.Epoch+" 0" {
		t.Fatal("cursor skipped the retained prefix")
	}
	for range 100 {
		if _, err := r.Read(t.Context(), root); err != nil {
			t.Fatal(err)
		}
	}
	if launches.Load() != 2 {
		t.Fatal("repeated CLI on idle project")
	}
	simulateCLI(t, root, "truncated private value")
	for range 2 {
		if w, err := r.Read(t.Context(), root); err != ErrInvalid || w.Seq != 0 {
			t.Fatal("bad tail returned a stale snapshot", err)
		}
	}
	if launches.Load() != 3 {
		t.Fatal("bad tail retried immediately")
	}
	simulateCLI(t, root, frameFor(t, first))
	if _, err := r.Read(t.Context(), root); err != ErrInvalid {
		t.Fatal("rollback after a corrupt tail", err)
	}
	r.Forget(root)
	if _, err := r.Read(t.Context(), root); err != nil {
		t.Fatal("new observation", err)
	}
	if cursor, _ := os.ReadFile(filepath.Join(root, "cursor")); string(cursor) != " 0" {
		t.Fatal("reused forgotten cursor")
	}
}

func TestReaderRejectsPartialOverlap(t *testing.T) {
	for _, mode := range []string{"missing", "duplicate", "reordered", "empty"} {
		t.Run(mode, func(t *testing.T) {
			root, first, next := projectFixture(t)
			r := New(func(context.Context) (string, error) { return os.Executable() })
			defer r.Close()
			simulateCLI(t, root, frameFor(t, first))
			if _, err := r.Read(t.Context(), root); err != nil {
				t.Fatal(err)
			}
			// Each response could be filled in from the cache, but none
			// confirms the complete overlap requested from the producer.
			switch mode {
			case "missing":
				next.Events = slices.Delete(next.Events, 2, 3)
			case "duplicate":
				next.Events[2] = next.Events[1]
			case "reordered":
				next.Events[2], next.Events[1] = next.Events[1], next.Events[2]
			case "empty":
				next.Seq, next.Events = first.Seq, []Event{}
			}
			simulateCLI(t, root, frameFor(t, next))
			if got, err := r.Read(t.Context(), root); err != ErrInvalid || got.Seq != 0 || len(got.Events) != 0 {
				t.Fatalf("unconfirmed overlap returned seq=%d events=%d err=%v", got.Seq, len(got.Events), err)
			}
		})
	}
}

func TestReaderDetectsPreservedModTime(t *testing.T) {
	root, first, _ := projectFixture(t)
	calls := 0
	r := New(func(context.Context) (string, error) { calls++; return os.Executable() })
	defer r.Close()
	valid := frameFor(t, first)
	simulateCLI(t, root, valid)
	if _, err := r.Read(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")
	old, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	rewrite := func(contents, reply string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "response"), []byte(reply), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old.ModTime(), old.ModTime()); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(path); err != nil || !os.SameFile(info, old) || info.Size() != old.Size() || !info.ModTime().Equal(old.ModTime()) {
			t.Fatal("fixture changed the file identity, size or modification time", err)
		}
	}
	rewrite("opaqu!", "damaged")
	for range 2 {
		if got, err := r.Read(t.Context(), root); err != ErrInvalid || got.Seq != 0 || len(got.Events) != 0 || calls != 2 {
			t.Fatalf("damaged signal returned seq=%d err=%v calls=%d", got.Seq, err, calls)
		}
	}
	rewrite("opaque", valid)
	for range 2 {
		if got, err := r.Read(t.Context(), root); err != nil || !slices.Equal(got.Events, first.Events) || calls != 3 {
			t.Fatal("matching recovery did not refresh exactly once", err, calls)
		}
	}
}

func TestReaderRejectsRollbackAfterSignalLoss(t *testing.T) {
	root, active, _ := projectFixture(t)
	active.Seq, active.Events = 2, active.Events[:2]
	stop := active.Events[1]
	stop.Seq, stop.Kind, stop.ExpiresAt = 3, "stop", time.Time{}
	stopped := active
	stopped.Seq, stopped.Events = 3, append(slices.Clone(active.Events), stop)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	read := func(label string, want error, seq uint64) {
		t.Helper()
		got, err := r.Read(t.Context(), root)
		if err != want || got.Seq != seq || want != nil && len(got.Events) != 0 {
			t.Errorf("%s: got seq=%d events=%d err=%v, want seq=%d err=%v", label, got.Seq, len(got.Events), err, seq, want)
		}
	}
	publish := func(w Window) { simulateCLI(t, root, frameFor(t, w)) }
	remove := func(path string) {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	signal := filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")
	disabled := filepath.Join(root, ".specrune-disabled")
	publish(active)
	read("active", nil, 2)
	publish(stopped)
	read("stop", nil, 3)
	remove(signal)
	read("missing", ErrMissing, 0)
	if p := r.roots[root]; p.window.Schema != 0 || p.window.Events != nil {
		t.Fatal("outage retained visible events")
	}
	publish(active)
	read("rollback after missing signal", ErrInvalid, 0)

	remove(signal)
	if err := os.Mkdir(signal, 0700); err != nil {
		t.Fatal(err)
	}
	read("not a regular file", ErrInvalid, 0)
	remove(signal)
	conflict := stopped
	conflict.First, conflict.Events = 2, slices.Clone(stopped.Events[1:])
	conflict.Events[1] = active.Events[1]
	conflict.Events[1].Seq = 3
	publish(conflict)
	read("stop replaced by active in clipped snapshot", ErrInvalid, 0)

	if err := os.WriteFile(disabled, nil, 0600); err != nil {
		t.Fatal(err)
	}
	read("disabled", ErrInvalid, 0)
	remove(disabled)
	publish(active)
	read("rollback after re-enabling", ErrInvalid, 0)
	clipped := stopped
	clipped.First, clipped.Events = 2, stopped.Events[1:]
	publish(clipped)
	read("matching suffix", nil, 3)
	if cursor, _ := os.ReadFile(filepath.Join(root, "cursor")); string(cursor) != " 0" {
		t.Error("resumed with a stale cursor")
	}
	remove(signal)
	read("missing again", ErrMissing, 0)
	empty := stopped
	empty.Epoch, empty.Seq, empty.Events = "", 0, []Event{}
	publish(empty)
	read("empty response cannot start a new epoch", ErrInvalid, 0)
	publish(stopped)
	read("reappearing clipped record", ErrInvalid, 0)
	active.Epoch = strings.Repeat("Z", 26)
	publish(active)
	read("new epoch", nil, 2)
	remove(signal)
	read("before explicit release", ErrMissing, 0)
	r.Forget(root)
	active.Seq, active.Events = 1, active.Events[:1]
	publish(active)
	read("fresh observer", nil, 1)
}

func TestReaderRetainsScopeAcrossSignalLoss(t *testing.T) {
	root, first, _ := projectFixture(t)
	other, second, _ := projectFixture(t)
	var launches atomic.Int32
	r := New(func(context.Context) (string, error) { launches.Add(1); return os.Executable() })
	defer r.Close()
	simulateCLI(t, root, frameFor(t, first))
	if _, err := r.Read(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(t.Context(), root); err != ErrMissing {
		t.Fatal(err)
	}
	changed := first
	changed.Repo, changed.Epoch = second.Repo, strings.Repeat("Y", 26)
	simulateCLI(t, root, frameFor(t, changed))
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if w, err := r.Read(t.Context(), root); err != ErrInvalid || w.Seq != 0 {
				t.Errorf("accepted another repository: seq=%d err=%v", w.Seq, err)
			}
		})
	}
	wg.Wait()
	simulateCLI(t, other, frameFor(t, second))
	if err := os.Rename(root, filepath.Join(t.TempDir(), "original")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(other, root); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := r.Read(t.Context(), root); err != ErrInvalid || launches.Load() != 2 {
			t.Fatalf("queried a replaced worktree: calls=%d err=%v", launches.Load(), err)
		}
	}
	r.Forget(root)
	if w, err := r.Read(t.Context(), root); err != nil || w.Worktree != second.Worktree {
		t.Fatal("fresh observer could not select the replacement", err)
	}
}

func TestReaderScopeAndCancellation(t *testing.T) {
	root, first, _ := projectFixture(t)
	other, second, _ := projectFixture(t)
	simulateCLI(t, root, frameFor(t, first))
	simulateCLI(t, other, frameFor(t, second))
	var calls atomic.Int32
	busy := make(chan struct{})
	start := make(chan struct{})
	r := New(func(ctx context.Context) (string, error) {
		if calls.Add(1) == 1 {
			close(busy)
			select {
			case <-ctx.Done():
			case <-start:
			}
		}
		return os.Executable()
	})
	defer r.Close()
	done := make(chan error, 1)
	go func() { _, err := r.Read(t.Context(), root); done <- err }()
	select {
	case <-busy:
	case <-time.After(2 * time.Second):
		t.Fatal("not started")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := r.Read(ctx, root); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("queued request", err)
	}
	if _, err := r.Read(t.Context(), other); err != nil {
		t.Fatal("independent root", err)
	}
	r.Forget(root)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("forgotten request", err)
		}
	case <-time.After(time.Second):
		close(start)
		t.Fatal("pending read survived revocation")
	}
	if _, err := r.Read(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatal("forgotten request repopulated cache")
	}
	r.Close()
	if _, err := r.Read(t.Context(), root); !errors.Is(err, context.Canceled) {
		t.Fatal("read after close", err)
	}
}

func TestReaderUnsafePath(t *testing.T) {
	var calls int
	r := New(func(context.Context) (string, error) { calls++; return "", errors.New("do not expose me") })
	defer r.Close()
	if _, err := r.Read(t.Context(), "relative"); err != ErrInvalid {
		t.Fatal("relative root", err)
	}
	root, _, _ := projectFixture(t)
	simulateCLI(t, root, "")
	name := filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")
	disabled := filepath.Join(root, ".specrune-disabled")
	if err := os.WriteFile(disabled, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(t.Context(), root); err == nil || calls != 0 {
		t.Fatal("disabled", err)
	}
	if err := os.Remove(disabled); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(t.Context(), root); err != ErrUnavailable || calls != 1 {
		t.Fatal("resolver error", err)
	}
	if err := os.Link(name, name+".alias"); err != nil {
		t.Skip("hardlinks unavailable")
	}
	if _, err := r.Read(t.Context(), root); err != ErrInvalid || calls != 1 {
		t.Fatal("hard link", err)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(name+".alias", name); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := r.Read(t.Context(), root); err != ErrInvalid || calls != 1 {
		t.Fatal("symlink", err)
	}
	if err := os.Rename(filepath.Dir(name), filepath.Dir(name)+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(name)+"-moved", filepath.Dir(name)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(t.Context(), root); err != ErrInvalid || calls != 1 {
		t.Fatal("directory link", err)
	}
}

func TestReaderRequiresPhysicalRootAndRechecksBeforeLaunch(t *testing.T) {
	root, first, _ := projectFixture(t)
	simulateCLI(t, root, frameFor(t, first))
	calls := 0
	r := New(func(context.Context) (string, error) {
		calls++
		return os.Executable()
	})
	defer r.Close()
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(filepath.Dir(root), link); err != nil {
		t.Skip("symlinks unavailable")
	}
	alias := filepath.Join(link, filepath.Base(root))
	if _, err := r.Read(t.Context(), alias); err != ErrInvalid || calls != 0 {
		t.Errorf("aliased ancestor called resolver %d times, err=%v", calls, err)
	}

	replacement := New(func(context.Context) (string, error) {
		spec := filepath.Join(root, ".specrune")
		if err := os.Rename(spec, spec+"-old"); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(spec, ".runtime"), 0700); err != nil {
			t.Fatal(err)
		}
		simulateCLI(t, root, frameFor(t, first))
		return os.Executable()
	})
	defer replacement.Close()
	if _, err := replacement.Read(t.Context(), root); err != ErrInvalid {
		t.Fatal("root replaced during resolution", err)
	}
	if _, err := os.Stat(filepath.Join(root, "cursor")); !os.IsNotExist(err) {
		t.Fatal("started a child in a replaced project")
	}
}

func TestReaderResyncsAfterGap(t *testing.T) {
	root, first, delta := projectFixture(t)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	simulateCLI(t, root, frameFor(t, first))
	if _, err := r.Read(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	full := delta
	full.Reset = true
	delta.Events = delta.Events[len(first.Events)+1:]
	if err := os.WriteFile(filepath.Join(root, "delta"), []byte(frameFor(t, delta)), 0600); err != nil {
		t.Fatal(err)
	}
	simulateCLI(t, root, frameFor(t, full))
	got, err := r.Read(t.Context(), root)
	cursor, _ := os.ReadFile(filepath.Join(root, "cursor"))
	if err != nil || len(got.Events) != 22 || string(cursor) != " 0" {
		t.Fatal("did not recover by snapshot", err)
	}
}

func TestReaderRevokesRunningChild(t *testing.T) {
	root, _, _ := projectFixture(t)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	simulateCLI(t, root, "wait")
	done := make(chan error, 1)
	go func() { _, err := r.Read(t.Context(), root); done <- err }()
	for {
		if _, err := os.Stat(filepath.Join(root, "cursor")); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatal("read never started", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	r.Forget(root)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("child survived revocation", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("reader did not finish")
	}
}

func TestReaderBoundsProjectCache(t *testing.T) {
	r := New(nil)
	defer r.Close()
	root := t.TempDir()
	for i := range maxProjects + 1 {
		if _, err := r.Read(t.Context(), filepath.Join(root, strconv.Itoa(i))); err != ErrInvalid {
			t.Fatal("missing project", err)
		}
	}
	if len(r.roots) != maxProjects || r.roots[filepath.Join(root, "0")] != nil {
		t.Fatal("unbounded workspace cache")
	}
}
