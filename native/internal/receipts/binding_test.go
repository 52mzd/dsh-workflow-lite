//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"
)

func TestStreamsSameTaskRebind(t *testing.T) {
	w, now := stateWindow(t)
	first, pulse := w.Events[0], w.Events[1]
	next := first
	next.Run = w.Events[19].Run
	pulse.Run = next.Run
	stop := first
	stop.Source, stop.Kind = "host", "stop"
	for _, events := range [][]Event{{first, next}, {first, stop, next}} {
		// A repeated start in the new run must preserve its original boundary.
		rows := stateBatch(now, append(events, pulse, next)...)
		cut := len(events) - 1
		for i := range cut {
			rows.Events[i].At = now.Add(-time.Second)
		}
		s := streamFor(t, rows, now, first.Host)
		if !s.Active || s.Run != next.Run || s.PriorBoundAt != rows.Events[0].At || s.BoundAt != now {
			t.Errorf("explicit rebind lost the prior bind with %d events", len(rows.Events))
		}
		rows.First, rows.Events = rows.Events[cut].Seq, rows.Events[cut:]
		if s := streamFor(t, rows, now, first.Host); !s.Active || !s.PriorBoundAt.IsZero() {
			t.Fatal("clipped bind supplied a pointer boundary")
		}
		rows.First = 1
		if len(Streams(rows, now)) != 0 {
			t.Fatal("accepted a window with a gap")
		}
	}
	if s := streamFor(t, stateBatch(now, first, stop, pulse), now, first.Host); !s.Active || !s.PriorBoundAt.IsZero() || !s.BoundAt.IsZero() {
		t.Fatal("heartbeat without a bind imposed a pointer boundary")
	}
}

func TestStreamsRetainedBindingEvidence(t *testing.T) {
	w, now := stateWindow(t)
	bind, pulse := w.Events[0], w.Events[1]
	bind.Run, pulse.Run = w.Events[19].Run, w.Events[19].Run
	stop := w.Events[0]
	stop.Kind, stop.Source, stop.Seq = "stop", "host", 2
	unbound := w.Events[6]
	unbound.Host, unbound.Session, unbound.TaskRef, unbound.Generation = bind.Host, bind.Session, "", ""
	// Keep one event after clipping the earlier bind. Even a bound end can
	// rule out a pointer, but it cannot supply progress without its begin.
	for _, old := range []Event{w.Events[1], w.Events[4], w.Events[13], w.Events[14], w.Events[15], w.Events[20], stop, unbound} {
		t.Run(old.Kind, func(t *testing.T) {
			rows := stateBatch(now, old, bind, pulse)
			rows.First, rows.Seq = old.Seq, old.Seq+2
			rows.Events[0] = old
			rows.Events[1].Seq, rows.Events[2].Seq = old.Seq+1, old.Seq+2
			s := streamFor(t, rows, now, bind.Host)
			want := old.At
			if old.TaskRef == "" {
				want = time.Time{}
			}
			if !s.Active || s.PriorBoundAt != want || s.Run != bind.Run || len(s.Visits) != 0 {
				t.Errorf("wrong retained evidence: prior=%v, want %v", s.PriorBoundAt, want)
			}
			rows.Events, rows.Seq = rows.Events[:1], old.Seq
			if (old.Kind == "end" || old.Kind == "review") && len(Streams(rows, now)) != 0 {
				t.Fatal("a clipped result created a stream")
			}
		})
	}
}

func TestReaderBindingContinuity(t *testing.T) {
	root, snapshot, _ := projectFixture(t)
	ctx := t.Context()
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	peer := r.Subscribe().(*Reader)
	defer peer.Close()
	load := func(reader *Reader) Window {
		t.Helper()
		w, err := reader.Read(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	pulse := func(e Event) {
		snapshot.Seq++
		e.Seq = snapshot.Seq
		e.At = snapshot.Events[len(snapshot.Events)-1].At // order by seq alone
		e.ExpiresAt = e.At.Add(90 * time.Second)
		snapshot.Events = append(snapshot.Events, e)
		simulateCLI(t, root, frameFor(t, snapshot))
	}
	pi, oc := snapshot.Events[1], snapshot.Events[3]
	simulateCLI(t, root, frameFor(t, snapshot))
	w := load(r)
	load(peer)
	check := func(reader *Reader, window Window, id string, want bool) {
		t.Helper()
		got := reader.CheckBindings(ctx, root, window, map[string]Binding{
			pi.Session: {Run: pi.Run, ID: id},
			oc.Session: {Run: oc.Run, ID: "peer"},
		})
		if got[pi.Session] != want || !got[oc.Session] {
			t.Fatalf("Pi accepted=%v want=%v, peer accepted=%v", got[pi.Session], want, got[oc.Session])
		}
	}
	// A restored directory is first observed before either subscriber has
	// seen Pi's actual binding. A peer then updates the directory itself.
	check(r, w, "", false)
	check(peer, w, "original", false)
	pulse(oc)
	check(peer, load(peer), "original", false)
	pulse(pi)
	now := load(r)
	check(r, now, "original", true)
	check(peer, now, "different", false)
	check(r, now, "original", false)
	pulse(pi)
	now = load(peer)
	check(peer, now, "original", true)
	// Neither an old read nor a same-head conflicting batch may poison
	// the most recently checked binding.
	altered := now
	altered.Events = slices.Clone(now.Events)
	altered.Events[0].Run = oc.Run
	for _, bad := range []Window{w, altered} {
		if len(r.CheckBindings(ctx, root, bad, map[string]Binding{pi.Session: {Run: pi.Run}})) != 0 {
			t.Fatal("accepted obsolete window")
		}
	}
	check(r, now, "original", true)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	r.CheckBindings(cancelled, root, now, map[string]Binding{pi.Session: {Run: pi.Run}})
	check(peer, now, "original", true)
	r.Forget(root)
	if len(r.CheckBindings(ctx, root, now, map[string]Binding{pi.Session: {Run: pi.Run, ID: "original"}})) != 0 {
		t.Fatal("resurrected a released observation")
	}
	check(peer, now, "different", false)
	peer.Forget(root)
	check(r, load(r), "different", true)
}

func TestReaderBindingsCheckSignal(t *testing.T) {
	root, snapshot, _ := projectFixture(t)
	simulateCLI(t, root, frameFor(t, snapshot))
	r := New(func(context.Context) (string, error) { return os.Executable() })
	defer r.Close()
	w, err := r.Read(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	pi := w.Events[1]
	pointers := map[string]Binding{pi.Session: {Run: pi.Run, ID: "current"}}
	simulateCLI(t, root, "changed")
	if len(r.CheckBindings(t.Context(), root, w, pointers)) != 0 {
		t.Fatal("accepted a binding after its verified signal was replaced")
	}
}

func TestBindingHistoryWindowScope(t *testing.T) {
	w, now := stateWindow(t)
	pi := w.Events[1]
	id := map[string]Binding{pi.Session: {Run: pi.Run, ID: "binding"}}
	var history bindingHistory
	w.Seq, w.Events = 2, w.Events[:2]
	if !history.check(w, id, now)[pi.Session] {
		t.Fatal("rejected initial pointer")
	}
	history.check(w, map[string]Binding{pi.Session: {Run: pi.Run}}, now)
	w.Epoch = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if !history.check(w, id, now)[pi.Session] {
		t.Fatal("a previous epoch's denial crossed into the new window")
	}
	w.First, w.Events = w.Seq+1, nil
	if len(history.check(w, id, now)) != 0 || len(history.seen) != 0 {
		t.Fatal("binding survived a clipped heartbeat")
	}
}
