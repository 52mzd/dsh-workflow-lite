//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

func stateWindow(t *testing.T) (Window, time.Time) {
	t.Helper()
	w, delta, now := contractWindows(t)
	w.Seq = delta.Seq
	w.Events = append(w.Events, delta.Events...)
	return w, now
}

func streamFor(t *testing.T, w Window, now time.Time, host string) Stream {
	t.Helper()
	for _, s := range Streams(w, now) {
		if s.Host == host {
			return s
		}
	}
	t.Fatal("missing stream", host)
	return Stream{}
}

func TestStreamsContract(t *testing.T) {
	w, now := stateWindow(t)
	all := w.Events
	for _, tc := range []struct {
		n            int
		host, status string
		visits       int
	}{
		{5, "pi", "active", 0}, // guide alone
		{6, "opencode", "pending", 0},
		{7, "opencode", "failed", 0},
		{9, "opencode", "canceled", 0},
		{11, "opencode", "unknown", 0},
		{13, "opencode", "stopped", 0},
		{14, "pi", "pending", 0},
		{15, "pi", "unknown", 0}, // tool exited, no verdict yet
		{16, "pi", "review", 1},
		{19, "pi", "review", 2},
		{21, "pi", "stopped", 0},
		{22, "pi", "stopped", 0},
	} {
		w.Events, w.Seq = all[:tc.n], uint64(tc.n)
		s := streamFor(t, w, now, tc.host)
		if s.Status != tc.status || s.Active != (tc.status != "stopped") || len(s.Visits) != tc.visits {
			t.Fatalf("at %d: status %q active %v visits %d", tc.n, s.Status, s.Active, len(s.Visits))
		}
		if tc.visits > 0 {
			want := []string{"red", "green"}[tc.visits-1]
			v := s.Visits[tc.visits-1]
			if s.Verdict != want || s.Round != tc.visits || v.Verdict != want || v.Round != tc.visits || v.Seq != w.Seq || s.Seq != w.Seq {
				t.Fatalf("incorrect verdict at %d: %+v", tc.n, s)
			}
		}
	}
}

func TestStreamsReviewNeedsSameAttempt(t *testing.T) {
	w, now := stateWindow(t)
	w.Seq, w.Events = 16, w.Events[:16]
	for name, alter := range map[string]func(*Event){
		"host":       func(e *Event) { e.Host = "opencode" },
		"session":    func(e *Event) { e.Session = w.Events[2].Session },
		"run":        func(e *Event) { e.Run = w.Events[2].Run },
		"task":       func(e *Event) { e.TaskRef = w.Events[2].TaskRef },
		"generation": func(e *Event) { e.Generation = w.Events[2].Generation },
		"attempt":    func(e *Event) { e.Attempt++ },
		"begin":      func(e *Event) { e.BeginSeq-- },
		"operation":  func(e *Event) { e.Operation = w.Events[6].Operation },
		"step":       func(e *Event) { e.Step = "2.1" },
		"action":     func(e *Event) { e.Action = "tool" },
		"timestamp":  func(e *Event) { e.At = e.At.Add(time.Nanosecond) },
	} {
		t.Run(name, func(t *testing.T) {
			for _, i := range []int{14, 15} {
				bad := w
				bad.Events = slices.Clone(w.Events)
				alter(&bad.Events[i])
				for _, s := range Streams(bad, now) {
					if len(s.Visits) != 0 || s.Verdict != "" || s.Round != 0 {
						t.Fatalf("trusted mismatched event %d", i+1)
					}
				}
			}
		})
	}
}

func TestStreamsSequenceAndExpiry(t *testing.T) {
	w, now := stateWindow(t)
	// Two completions share a clock tick. Keep their protocol order even
	// when an input batch repeats and arrives in reverse.
	w.Events = []Event{w.Events[3], w.Events[5], w.Events[6], w.Events[7], w.Events[8]}
	w.First, w.Seq = 1, 5
	for i := range w.Events {
		e := &w.Events[i]
		e.Seq = uint64(i + 1)
		e.At = now
		if i == 0 {
			e.ExpiresAt = now.Add(90 * time.Second)
			continue
		}
		e.Step = []string{"2.1", "2.3"}[(i-1)/2]
		e.Attempt = 1
		if e.Kind == "begin" {
			e.ExpiresAt = now.Add(30 * time.Minute)
		} else {
			e.BeginSeq = e.Seq - 1
			e.Outcome = "succeeded"
		}
	}
	s := streamFor(t, w, now, "opencode")
	if !s.Active || s.Status != "succeeded" || len(s.Visits) != 2 || s.Seq != 5 ||
		s.Visits[0].At != now.UnixMilli() || s.Visits[1].At != now.UnixMilli() ||
		s.Visits[0].Seq != 3 || s.Visits[1].Seq != 5 {
		t.Fatalf("bad sequence: %+v", s)
	}
	replay := w
	replay.Events = append(slices.Clone(w.Events), w.Events...)
	slices.Reverse(replay.Events)
	if again := streamFor(t, replay, now, "opencode"); !reflect.DeepEqual(again, s) {
		t.Fatal("duplicate or shuffled replay changed the stream")
	}
	replay.Events[0].Outcome = "failed"
	if len(Streams(replay, now)) != 0 {
		t.Fatal("conflicting sequence accepted")
	}
	expired := streamFor(t, w, w.Events[0].ExpiresAt, "opencode")
	if expired.Active || expired.Status != "expired" || len(expired.Visits) > 0 {
		t.Fatal("expired heartbeat remained live")
	}
}

// Reuse the identities in the versioned fixture, keeping every transition
// within one clock tick so the tests can only pass by using sequence IDs.
func stateBatch(now time.Time, events ...Event) Window {
	for i := range events {
		e := &events[i]
		e.Seq, e.At = uint64(i+1), now
		switch e.Kind {
		case "active":
			e.ExpiresAt = now.Add(90 * time.Second)
		case "begin":
			e.ExpiresAt = now.Add(30 * time.Minute)
		}
	}
	return Window{Schema: 1, First: 1, Seq: uint64(len(events)), Events: events}
}

func TestStreamsTerminalAndRebind(t *testing.T) {
	w, now := stateWindow(t)
	pi, other := w.Events[1], w.Events[3]
	begin, end, ledger := w.Events[13], w.Events[14], w.Events[15]
	end.BeginSeq, ledger.BeginSeq = 2, 2
	reconnected := pi
	reconnected.Run = other.Run
	switched := reconnected
	switched.TaskRef, switched.Generation = other.TaskRef, other.Generation
	for _, kind := range []string{"stop", "finish", "archive", "cancel"} {
		terminal := Event{Kind: kind, Source: "cli", TaskRef: pi.TaskRef, Generation: pi.Generation}
		if kind == "finish" || kind == "stop" {
			terminal.Host, terminal.Session, terminal.Run = pi.Host, pi.Session, pi.Run
			if kind == "stop" {
				terminal.Source = "host"
			}
		}
		// The terminal must retire the original run even if the same
		// operation's matching exit and verdict arrive afterwards.
		rows := stateBatch(now, pi, begin, terminal, end, ledger, pi)
		s := streamFor(t, rows, now, "pi")
		if s.Active || s.Status != "stopped" || len(s.Visits) != 0 {
			t.Fatalf("%s resurrected the old run: %+v", kind, s)
		}
		rows = stateBatch(now, pi, begin, end, ledger, terminal, reconnected)
		s = streamFor(t, rows, now, "pi")
		if s.Active != (kind != "archive") || len(s.Visits) != 0 {
			t.Fatalf("%s leaked on reconnect: %+v", kind, s)
		}
	}
	rows := stateBatch(now, pi, begin, switched, end, ledger, pi)
	s := streamFor(t, rows, now, "pi")
	if !s.Active || s.Run != switched.Run || s.TaskRef != other.TaskRef || s.Seq != 3 || len(s.Visits) != 0 {
		t.Fatalf("late result changed binding: %+v", s)
	}
	back := pi
	back.Run = w.Events[19].Run
	rows = stateBatch(now, pi, begin, end, ledger, switched, back)
	s = streamFor(t, rows, now, "pi")
	if !s.Active || s.Run != back.Run || len(s.Visits) != 0 {
		t.Fatal("A to B to A reused the previous A run")
	}
}

func TestStreamsUnboundResult(t *testing.T) {
	w, now := stateWindow(t)
	begin, end, active := w.Events[5], w.Events[6], w.Events[3]
	begin.TaskRef, begin.Generation, end.TaskRef, end.Generation = "", "", "", ""
	end.BeginSeq = 1
	active.Run = w.Events[19].Run
	for _, outcome := range []string{"failed", "unknown", "succeeded", "revoked"} {
		end.Outcome = outcome
		s := streamFor(t, stateBatch(now, begin, active, end), now, active.Host)
		if s.Run != active.Run || s.Active != (outcome != "revoked") || len(s.Visits) != 0 || outcome != "revoked" && s.Seq != 2 {
			t.Errorf("unbound result %s moved the active stream: %+v", outcome, s)
		}
	}
}

func TestStreamsRequireBoundResults(t *testing.T) {
	w, now := stateWindow(t)
	active, begin, end := w.Events[3], w.Events[5], w.Events[6]
	begin.Step, end.Step, end.BeginSeq = "2.1", "2.1", 2
	late := end
	late.Outcome = "succeeded"
	rows := stateBatch(now, active, begin, end, late)
	if s := streamFor(t, rows, now, active.Host); s.Status != "failed" || len(s.Visits) != 0 {
		t.Fatal("a failed invocation became a success")
	}
	rows.First, rows.Events = 3, rows.Events[2:]
	rows.Events[1] = active
	rows.Events[1].Seq, rows.Events[1].At, rows.Events[1].ExpiresAt = 4, now, now.Add(90*time.Second)
	rows.Events[0].Outcome = "succeeded"
	if s := streamFor(t, rows, now, active.Host); !s.Active || len(s.Visits) != 0 {
		t.Fatal("clipped request was inferred from a result")
	}
	rows = stateBatch(now, begin, late)
	rows.Events[1].BeginSeq = 1
	if s := streamFor(t, rows, now, active.Host); s.Active || len(s.Visits) != 0 {
		t.Fatal("tool events substituted for a heartbeat")
	}
	rows = stateBatch(now, active, begin, late, active)
	after := now.Add(30 * time.Minute)
	rows.Events[2].At, rows.Events[3].At, rows.Events[3].ExpiresAt = after, after, after.Add(90*time.Second)
	if s := streamFor(t, rows, after, active.Host); !s.Active || s.Status != "unknown" || len(s.Visits) != 0 {
		t.Fatal("expired request accepted")
	}
	begin.Step, late.Step = "2.2", "2.2"
	rows = stateBatch(now, active, begin, late)
	if s := streamFor(t, rows, now, active.Host); s.Status != "active" || len(s.Visits) != 0 {
		t.Fatal("regular command promoted to review")
	}
}

func TestStreamsReusedOperationOrVerdict(t *testing.T) {
	w, now := stateWindow(t)
	active := w.Events[1]
	a, b, c := w.Events[13], w.Events[14], w.Events[15]
	d, e, f := w.Events[16], w.Events[17], w.Events[18]
	b.BeginSeq, c.BeginSeq, e.BeginSeq, f.BeginSeq = 2, 2, 5, 5
	f.Round = c.Round
	rows := stateBatch(now, active, a, b, c, d, e, f)
	if s := streamFor(t, rows, now, "pi"); len(s.Visits) != 1 || s.Verdict == "green" {
		t.Error("duplicate review round presented twice")
	}
	d.Operation, e.Operation, f.Operation = a.Operation, a.Operation, a.Operation
	f.Round = 2
	rows = stateBatch(now, active, a, b, c, d, e, f)
	if s := streamFor(t, rows, now, "pi"); len(s.Visits) != 1 || s.Verdict == "green" {
		t.Error("reused operation ID presented twice")
	}
}

func TestStreamsCrossSessionTerminal(t *testing.T) {
	w, now := stateWindow(t)
	pi, other, terminal := w.Events[1], w.Events[3], w.Events[21]
	other.TaskRef = pi.TaskRef
	for _, same := range []bool{false, true} {
		if same {
			other.Generation = pi.Generation
		}
		rows := stateBatch(now, pi, other, terminal)
		if streamFor(t, rows, now, "pi").Active || streamFor(t, rows, now, "opencode").Active == same {
			t.Fatalf("archive did not isolate task generation: same=%v", same)
		}
	}
}

func TestStreamsTwoClientsOneTask(t *testing.T) {
	w, now := stateWindow(t)
	pi, other := w.Events[1], w.Events[3]
	other.TaskRef, other.Generation = pi.TaskRef, pi.Generation
	// Ordinary operation IDs are session-local. Both completions have a
	// distinct sequence even on the same tick. The last one selects its client.
	b1, e1 := w.Events[5], w.Events[6]
	b1.TaskRef, b1.Generation, b1.Step = pi.TaskRef, pi.Generation, "2.1"
	e1.TaskRef, e1.Generation, e1.Step, e1.Outcome, e1.BeginSeq = pi.TaskRef, pi.Generation, "2.1", "succeeded", 3
	b2, e2 := b1, e1
	b2.Host, b2.Session, b2.Run, b2.Step = pi.Host, pi.Session, pi.Run, "2.3"
	e2.Host, e2.Session, e2.Run, e2.Step, e2.BeginSeq = pi.Host, pi.Session, pi.Run, "2.3", 4
	rows := stateBatch(now, pi, other, b1, b2, e1, e2)
	streams := Streams(rows, now)
	if len(streams) != 2 || streams[0].Host != "pi" || streams[0].Seq != 6 || streams[1].Seq != 5 ||
		len(streams[0].Visits) != 1 || len(streams[1].Visits) != 1 || streams[0].Visits[0].Seq != 6 || streams[1].Visits[0].Seq != 5 ||
		streams[0].Visits[0].At != now.UnixMilli() || streams[1].Visits[0].At != now.UnixMilli() {
		t.Fatalf("crossed streams: %+v", streams)
	}

	// Review operation IDs also belong to the task ledger. They cannot
	// prove a different session's verdict in the same generation.
	a, b, c := w.Events[13], w.Events[14], w.Events[15]
	b.BeginSeq, c.BeginSeq = 3, 3
	d, e, f := a, b, c
	for _, event := range []*Event{&d, &e, &f} {
		event.Host, event.Session, event.Run = other.Host, other.Session, other.Run
	}
	e.BeginSeq, f.BeginSeq = 6, 6
	f.Round, f.Verdict = 2, "green"
	rows = stateBatch(now, pi, other, a, b, c, d, e, f)
	if s := streamFor(t, rows, now, other.Host); len(s.Visits) != 0 || s.Verdict != "" {
		t.Fatal("accepted another session's ledger operation")
	}
}

func TestStreamsRejectBrokenWindow(t *testing.T) {
	w, now := stateWindow(t)
	w.Seq, w.Events = 2, w.Events[:2]
	for _, alter := range []func(*Window){
		func(w *Window) { w.Schema++ },
		func(w *Window) { w.First = 2 },
		func(w *Window) { w.Events = w.Events[1:] },
		func(w *Window) { w.Events[1].At = now.Add(time.Minute) },
		func(w *Window) { w.Events[1].Source = "ledger" },
	} {
		bad := w
		bad.Events = slices.Clone(w.Events)
		alter(&bad)
		if len(Streams(bad, now)) != 0 {
			t.Fatal("accepted invalid input")
		}
	}
	moved := w.Events[1]
	moved.Generation = w.Events[0].Session
	if s := streamFor(t, stateBatch(now, w.Events[1], moved), now, "pi"); s.Active {
		t.Fatal("same run crossed task generations")
	}
}

func TestStreamsRepeatBindOnlyRefreshesBinding(t *testing.T) {
	w, now := stateWindow(t)
	w.Seq, w.Events = 19, w.Events[:19]
	previous := streamFor(t, w, now, "pi")
	bind := w.Events[0]
	bind.Seq, bind.At = w.Seq+1, now
	w.Seq, w.Events = bind.Seq, append(w.Events, bind)
	current := streamFor(t, w, now, "pi")
	previous.BoundAt = now
	if !reflect.DeepEqual(current, previous) {
		t.Fatal("repeat bind changed activity, order or confirmed review", current)
	}
	expired := streamFor(t, w, w.Events[1].ExpiresAt, "pi")
	if expired.Active || expired.Status != "expired" || len(expired.Visits) > 0 {
		t.Fatal("bind extended the heartbeat")
	}
	w.Events[19].Run = w.Events[2].Run
	switched := streamFor(t, w, now, "pi")
	if switched.Active || switched.Status != "unknown" || len(switched.Visits) > 0 {
		t.Fatal("inherited former heartbeat or visits on run change")
	}
	bind.Seq++
	w.Seq, w.Events = bind.Seq, append(w.Events, bind)
	if again := streamFor(t, w, now, "pi"); !reflect.DeepEqual(again, switched) {
		t.Fatal("late rebind revived the retired run")
	}
}

func TestStreamsUnscopedResultsLeaveStageIntact(t *testing.T) {
	w, now := stateWindow(t)
	active, begin, end := w.Events[3], w.Events[5], w.Events[6]
	begin.Step, end.Step, end.BeginSeq, end.Outcome = "2.1", "2.1", 2, "succeeded"
	stage, result := w.Events[7], w.Events[8]
	stage.Step, result.Step = "2.3", "2.3"
	plain, plainEnd := w.Events[9], w.Events[10]
	for _, outcome := range []string{"failed", "unknown", "canceled", "succeeded"} {
		for _, arrival := range []string{"late", "new"} {
			t.Run(outcome+"/"+arrival, func(t *testing.T) {
				result.Outcome = outcome
				events := []Event{active, begin, end}
				if arrival == "late" {
					events = append(events, plain)
					plainEnd.BeginSeq = uint64(len(events))
				}
				result.BeginSeq = uint64(len(events) + 1)
				events = append(events, stage, result)
				want := streamFor(t, stateBatch(now, events...), now, active.Host)
				if want.Status != outcome || want.Step != stage.Step || len(want.Visits) == 0 {
					t.Fatal("missing independent stage", want)
				}
				if arrival == "new" {
					events = append(events, plain)
					plainEnd.BeginSeq = uint64(len(events))
				}
				if started := streamFor(t, stateBatch(now, events...), now, active.Host); !reflect.DeepEqual(started, want) {
					t.Fatal("unscoped begin masked the last stage")
				}
				for _, status := range []string{"succeeded", "failed", "canceled", "unknown"} {
					plainEnd.Outcome = status
					window := stateBatch(now, append(events, plainEnd)...)
					last := &window.Events[len(window.Events)-1]
					last.At = now.Add(10 * time.Second)
					got := streamFor(t, window, last.At, active.Host)
					if !reflect.DeepEqual(got, want) {
						t.Errorf("unscoped %s changed %s %s to %q %s", status, want.Step, want.Status, got.Step, got.Status)
					}
					if s := streamFor(t, window, now.Add(90*time.Second), active.Host); s.Active {
						t.Fatal("unscoped result extended the heartbeat")
					}
				}
			})
		}
	}
}

func TestStreamsPriorBindingBelongsToOneTransition(t *testing.T) {
	w, now := stateWindow(t)
	first, previous, peer := w.Events[0], w.Events[2], w.Events[2]
	previous.Host, previous.Session = first.Host, first.Session
	current := first
	current.Run = w.Events[19].Run
	rows := stateBatch(now, first, previous, peer, current, current)
	rows.Events[0].At = now.Add(-2 * time.Second)
	rows.Events[1].At = now.Add(-time.Second)
	s := streamFor(t, rows, now, "pi")
	if s.Active || s.PriorBoundAt != rows.Events[1].At || s.BoundAt != now {
		t.Fatal("repeat bind or peer changed the intervening task boundary")
	}
	// After a stop or a restored pointer the core may observe a new run
	// on the same physical task without writing another bind.
	for _, stop := range []bool{false, true} {
		events := slices.Clone(rows.Events)
		if stop {
			terminal := current
			terminal.Kind, terminal.Source = "stop", "host"
			events = append(events, terminal)
		}
		pulse := w.Events[1]
		pulse.Run = pulse.Session
		reconnected := stateBatch(now, append(events, pulse)...)
		s := streamFor(t, reconnected, now, "pi")
		if !s.Active || s.Run != pulse.Run || !s.PriorBoundAt.IsZero() || !s.BoundAt.IsZero() {
			t.Fatal("new heartbeat inherited the previous run's binding times")
		}
	}
	rows.First, rows.Events = 4, rows.Events[3:]
	if s := streamFor(t, rows, now, "pi"); !s.PriorBoundAt.IsZero() {
		t.Fatal("invented a boundary from the clipped prefix")
	}
}
