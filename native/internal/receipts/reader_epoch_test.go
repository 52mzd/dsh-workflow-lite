//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A missing signal publishes no events. Only a previously verified
// observation must keep its slot and sequence history across that gap.
func requireMissingSignal(t *testing.T, r *Reader, root string, pinned bool) {
	t.Helper()
	w, err := r.Read(t.Context(), root)
	if err != ErrMissing || w.Schema != 0 || w.Seq != 0 || w.Epoch != "" || len(w.Events) != 0 {
		t.Fatalf("missing signal: seq=%d events=%d err=%v", w.Seq, len(w.Events), err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if g := r.current(root); g == nil || g.observation == nil || g.pinned != pinned {
		t.Fatalf("missing signal: expected retained observation with pinned=%t", pinned)
	}
}

func TestReaderRejectsRetiredEpochs(t *testing.T) {
	root, active, _ := projectFixture(t)
	active.Seq, active.Events = 2, active.Events[:2]
	stop := active.Events[1]
	stop.Kind, stop.Seq, stop.ExpiresAt = "stop", 3, time.Time{}
	stopped := active
	stopped.Seq, stopped.Events = 3, append(slices.Clone(active.Events), stop)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	read := func(label string, next Window, want error) {
		t.Helper()
		simulateCLI(t, root, frameFor(t, next))
		got, err := r.Read(t.Context(), root)
		if err != want || want == nil && (got.Epoch != next.Epoch || got.Seq != next.Seq) ||
			want != nil && (got.Schema != 0 || len(got.Events) != 0) {
			t.Errorf("%s: got seq=%d events=%d err=%v, want %v", label, got.Seq, len(got.Events), err, want)
		}
	}
	read("A active", active, nil)
	read("A stopped", stopped, nil)
	second := stopped
	second.Epoch = strings.Repeat("B", 26)
	read("B fresh", second, nil)
	read("A replayed after B", active, ErrInvalid)
	if err := os.Remove(filepath.Join(root, ".specrune", ".runtime", "workflow-v1.json")); err != nil {
		t.Fatal(err)
	}
	requireMissingSignal(t, r, root, true)
	third := active
	third.Epoch = strings.Repeat("C", 26)
	broken := third
	broken.Events = []Event{third.Events[1], third.Events[0]}
	read("invalid C", broken, ErrInvalid)
	read("B restored", second, nil)
	read("C fresh", third, nil)
	read("B replayed after C", second, ErrInvalid)
	read("A replayed after C", active, ErrInvalid)
	read("C restored", third, nil)
	r.Forget(root)
	read("A under new observation", active, nil)
}

func TestReaderDoesNotEvictVerifiedEpochs(t *testing.T) {
	root, first, _ := projectFixture(t)
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	simulateCLI(t, root, frameFor(t, first))
	if _, err := r.Read(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	before := r.roots[root]
	empty, initial, _ := projectFixture(t)
	requireMissingSignal(t, r, empty, false)
	initial.Epoch, initial.Seq, initial.Events = "", 0, []Event{}
	simulateCLI(t, empty, frameFor(t, initial))
	if _, err := r.Read(t.Context(), empty); err != nil || r.roots[empty].pinned {
		t.Fatal("initial empty snapshot pinned an observation", err)
	}
	for i := range maxProjects {
		if _, err := r.Read(t.Context(), filepath.Join(root, "missing-"+strconv.Itoa(i))); err != ErrInvalid {
			t.Fatal(err)
		}
	}
	if r.roots[root] != before || before.life.Err() != nil {
		t.Fatal("idle projects evicted a verified observation without release")
	}
	if r.roots[empty] != nil {
		t.Fatal("empty project consumed a protected slot")
	}
}

func TestReaderEpochCapacityFailsClosed(t *testing.T) {
	var epochs epochHistory
	if !epochs.accept("") || len(epochs.seen) != 0 {
		t.Fatal("empty snapshot consumed an epoch")
	}
	for i := range maxEpochs {
		id := strconv.Itoa(i)
		if !epochs.accept(id) || !epochs.accept(id) {
			t.Fatal("rejected a new or continuing epoch", i)
		}
	}
	last := epochs.current
	if epochs.accept("0") || !epochs.accept(last) {
		t.Fatal("old replay replaced the current epoch")
	}
	for _, id := range []string{"other", last, "0", "another", ""} {
		if epochs.accept(id) || len(epochs.seen) != maxEpochs {
			t.Fatal("accepted data or grew history after exhausting epoch bound")
		}
	}
}

func TestReaderCanReleaseVerifiedProjectsAtCapacity(t *testing.T) {
	r := New(nil)
	defer r.Close()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := range maxProjects {
		name := filepath.Join(root, strconv.Itoa(i))
		if err := os.Mkdir(name, 0700); err != nil {
			t.Fatal(err)
		}
		p, err := r.observer(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		p.pinned = true
	}
	if _, err := r.observer(t.Context(), root); err != ErrUnavailable || len(r.roots) != maxProjects {
		t.Fatal("evicted protection at capacity", err)
	}
	r.Forget(filepath.Join(root, "0"))
	if _, err := r.observer(t.Context(), root); err != nil || len(r.roots) != maxProjects {
		t.Fatal("explicit project release did not recover capacity", err)
	}
}
