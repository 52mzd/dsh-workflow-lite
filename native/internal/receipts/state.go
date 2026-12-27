//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"cmp"
	"slices"
	"time"
)

// Stream exposes the latest observed run of one client. Only live streams
// may select a task, and the caller still needs to verify its current pointer.
type Stream struct {
	Host, Session, Run, TaskRef, Generation string
	Active                                  bool
	ActiveAt, Updated, BoundAt              time.Time
	PriorBoundAt                            time.Time
	Seq                                     uint64
	Status, Step, Verdict                   string
	Round                                   int
	Visits                                  []Visit
}

// Visit keeps the real millisecond timestamp of a confirmed result.
// Only events from the same window can also be compared by Seq.
type Visit struct {
	Step    string
	At      int64
	Seq     uint64
	Verdict string
	Round   int
}

// Workflow describes the project's numbered steps. A nil definition set
// is for readers checking activity only, without loading a project guide.
type Workflow struct {
	Defined map[string]bool
	Review  string
}

func Streams(w Window, now time.Time) []Stream {
	return Workflow{}.Streams(w, now)
}

// Streams reduces one verified, merged window. A result may complete its own
// request, but may never select a new binding. In particular the command that
// starts a task can return in the previous, unbound run.
func (workflow Workflow) Streams(w Window, now time.Time) []Stream {
	if workflow.Review == "" {
		// Without an explicit role, keep the native review protected.
		workflow.Review = "2.2"
	}
	events := bySequence(w, now)
	clients := map[[2]string]*clientStream{}
	archived := map[string]bool{}
	// All clients reviewing one generation share one append-only ledger.
	reviewIDs := map[[2]string]bool{}
	rounds := map[string]int{}
	for i, e := range events {
		if e.Kind == "archive" || e.Kind == "cancel" {
			for _, c := range clients {
				if c.Generation == e.Generation {
					c.stop(e)
				}
			}
			if e.Kind == "archive" {
				archived[e.Generation] = true
			}
			continue
		}
		if (e.Host != "pi" && e.Host != "opencode") || archived[e.Generation] {
			continue
		}
		key := [2]string{e.Host, e.Session}
		c := clients[key]
		if c == nil {
			c = &clientStream{workflow: workflow, retired: map[string]bool{}, requests: map[string]*Event{}}
			clients[key] = c
		}
		c.noteBinding(e)
		switch {
		case e.Outcome == "revoked":
			// Revocation closes the session even for a pre-bind request.
			c.retired[e.Run] = true
			c.stop(e)
		case c.retired[e.Run] || e.Kind == "review":
			continue
		case e.Kind == "end":
			result := c.complete(e, events[i+1:], rounds)
			if result != nil {
				c.Visits = append(c.Visits, Visit{Step: result.Step, At: result.At.UnixMilli(),
					Seq: result.Seq, Round: result.Round, Verdict: result.Verdict})
			}
		default:
			c.observe(e, now, reviewIDs)
		}
	}
	var out []Stream
	for _, c := range clients {
		if c.TaskRef == "" {
			continue
		}
		out = append(out, c.snapshot(now))
	}
	slices.SortFunc(out, func(a, b Stream) int {
		return cmp.Or(cmp.Compare(b.Seq, a.Seq), cmp.Compare(a.Host, b.Host), cmp.Compare(a.Session, b.Session))
	})
	return out
}

// Index into the bounded window without changing a shared reader's slice.
// Conflicts and holes could conceal a terminal event, so reject the batch.
func bySequence(w Window, now time.Time) []*Event {
	if w.Schema != 1 || w.First == 0 || w.Seq < w.First || w.Seq-w.First >= maxEvents {
		return nil
	}
	events := make([]*Event, w.Seq-w.First+1)
	for i := range w.Events {
		e := &w.Events[i]
		if e.Seq < w.First || e.Seq > w.Seq {
			return nil
		}
		index := e.Seq - w.First
		if old := events[index]; old != nil && *old != *e {
			return nil
		}
		events[index] = e
	}
	for i, e := range events {
		if e == nil || e.At.After(now) || i > 0 && e.At.Before(events[i-1].At) || !e.valid() {
			return nil
		}
	}
	return events
}

type clientStream struct {
	Stream
	workflow   Workflow
	retired    map[string]bool
	expires    time.Time
	requests   map[string]*Event
	lastBound  *Event
	priorRunAt time.Time
}

// A clipped window may retain only a result from the previous run. The
// core rechecks the binding for a task-scoped end (and its review), while
// an unbound result can arrive across runs. Neither selects a run here.
func (c *clientStream) noteBinding(e *Event) {
	if e.TaskRef == "" || c.retired[e.Run] {
		return
	}
	if last := c.lastBound; last != nil && last.Run != e.Run {
		c.priorRunAt = last.At
	}
	c.lastBound = e
}

func (c *clientStream) snapshot(now time.Time) Stream {
	switch {
	case c.Status == "stopped":
	case c.ActiveAt.IsZero():
		c.clear("unknown")
	case !c.expires.After(now):
		c.clear("expired")
	default:
		c.Active = true
	}
	return c.Stream
}

func (c *clientStream) clear(status string) {
	c.Status, c.Step, c.Verdict, c.Round = status, "", "", 0
	c.Visits = nil
}

func (c *clientStream) stop(e *Event) {
	c.retired[c.Run] = true
	c.clear("stopped")
	c.ActiveAt = time.Time{}
	c.Updated, c.Seq = e.At, e.Seq
}

func (c *clientStream) observe(e *Event, now time.Time, reviewIDs map[[2]string]bool) {
	if c.Run != e.Run {
		c.retired[c.Run] = true
		c.Stream = Stream{Host: e.Host, Session: e.Session, Run: e.Run,
			TaskRef: e.TaskRef, Generation: e.Generation, Status: "active", Updated: e.At}
	} else if c.TaskRef != e.TaskRef || c.Generation != e.Generation {
		c.stop(e)
		return
	}
	switch e.Kind {
	case "stop", "finish":
		c.stop(e)
	case "bind":
		// An explicit bind writes a pointer even for the same task and
		// generation. A new run started by a heartbeat alone need not.
		c.PriorBoundAt = c.priorRunAt
		// Repeating task start refreshes the pointer, not the heartbeat
		// or the ordering of activity between clients.
		c.BoundAt = e.At
	case "active":
		c.ActiveAt, c.expires = e.At, e.ExpiresAt
		c.Updated, c.Seq = e.At, e.Seq
	case "begin":
		if _, seen := c.requests[e.Operation]; seen {
			return
		}
		if e.Action == "review" {
			key := [2]string{e.Generation, e.Operation}
			if reviewIDs[key] {
				return
			}
			reviewIDs[key] = true
		}
		c.requests[e.Operation] = e
		status := "pending"
		if !e.ExpiresAt.After(now) {
			status = "unknown"
		}
		c.progress(e, status)
	}
}

// Both ends of the request must respect the same step definition. A plain
// tool in the review phase has no more authority over the current stage
// than a tool without a step. Keep pairing those operations for revocation.
func (c *clientStream) progress(e *Event, status string) bool {
	step := e.Step
	switch {
	case step != "" && c.workflow.Defined != nil && !c.workflow.Defined[step],
		e.Action == "review" && step != c.workflow.Review:
		step, status = "", "invalid"
		// The host accepts unknown for a settled report. Keep earlier
		// confirmed visits, but do not move the cursor to one of them.
		if len(c.Visits) != 0 {
			status = "unknown"
		}
	case step == "" || e.Action == "tool" && step == c.workflow.Review:
		if c.Step != "" || len(c.Visits) != 0 || c.Status == "invalid" {
			return false
		}
		step = ""
		if status == "succeeded" {
			status = "active"
		}
	}
	c.Status, c.Step, c.Verdict, c.Round = status, step, "", 0
	c.Updated, c.Seq = e.At, e.Seq
	return step != ""
}

func (c *clientStream) complete(e *Event, tail []*Event, rounds map[string]int) *Event {
	begin := c.requests[e.Operation]
	if begin == nil || begin.Seq != e.BeginSeq || !begin.ExpiresAt.After(e.At) || !sameAttempt(begin, e) {
		return nil
	}
	c.requests[e.Operation] = nil // first terminal wins, even on failure
	if !c.progress(e, e.Outcome) || e.Outcome != "succeeded" {
		return nil
	}
	if e.Action == "tool" {
		return e
	}
	// A review needs the adjacent final decision, checked by the CLI against
	// this attempt's ledger. Even a successful checker exit is insufficient.
	c.Status = "unknown"
	if len(tail) == 0 {
		return nil
	}
	review := tail[0]
	if review.Kind != "review" || review.BeginSeq != begin.Seq || !review.At.Equal(e.At) || !sameAttempt(begin, review) {
		return nil
	}
	if review.Round <= rounds[review.Generation] {
		return nil
	}
	rounds[review.Generation] = review.Round
	c.Status, c.Round, c.Verdict, c.Seq = "review", review.Round, review.Verdict, review.Seq
	return review
}

func sameAttempt(a, b *Event) bool {
	return a.Host == b.Host && a.Session == b.Session && a.Run == b.Run &&
		a.TaskRef == b.TaskRef && a.Generation == b.Generation && a.Action == b.Action &&
		a.Operation == b.Operation && a.Attempt == b.Attempt && a.Step == b.Step
}
