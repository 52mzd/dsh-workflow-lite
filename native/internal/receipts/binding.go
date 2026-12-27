//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"slices"
	"time"
)

// Binding pairs a public run with its observed pointer ID. An empty ID
// reports a contradiction, including one seen before any accepted pointer.
type Binding struct {
	Run, ID string
}

type bindingState struct {
	id     string
	denied uint64
}

type bindingHistory struct {
	epoch string
	seen  map[[2]string]bindingState
}

// CheckBindings shares contradictions across views of the same observation.
// A delayed query must not change which pointers a newer window accepts.
func (r *Reader) CheckBindings(ctx context.Context, root string, w Window, pointers map[string]Binding) map[string]bool {
	if ctx.Err() != nil || len(pointers) == 0 || len(pointers) > maxEvents {
		return nil
	}
	r.mu.Lock()
	p := r.current(root)
	attached := p != nil && p.observation != nil
	r.mu.Unlock()
	if !attached {
		return nil
	}
	select {
	case p.gate <- struct{}{}:
		defer func() { <-p.gate }()
	case <-ctx.Done():
		return nil
	case <-p.life.Done():
		return nil
	}
	if ctx.Err() != nil || p.life.Err() != nil || p.failure != nil || !sameWindow(p.window, w) {
		return nil
	}
	if !p.signalCurrent(root) || ctx.Err() != nil || p.life.Err() != nil {
		return nil
	}
	return p.bindings.check(p.window, pointers, time.Now())
}

func sameWindow(current, w Window) bool {
	return current.Schema == 1 && current.Schema == w.Schema &&
		current.Epoch == w.Epoch && current.Repo == w.Repo && current.Worktree == w.Worktree &&
		current.First == w.First && current.Seq == w.Seq && slices.Equal(current.Events, w.Events)
}

func (h *bindingHistory) check(w Window, pointers map[string]Binding, now time.Time) map[string]bool {
	if h.epoch != w.Epoch {
		h.epoch, h.seen = w.Epoch, make(map[[2]string]bindingState)
	}
	// Retain at most one pair per visible heartbeat. Only that run's own
	// heartbeat or repeated bind may lift a denial, never a peer's event.
	latest := make(map[[2]string]uint64)
	for _, e := range w.Events {
		key := [2]string{e.Session, e.Run}
		if e.Kind == "active" && e.ExpiresAt.After(now) || e.Kind == "bind" && latest[key] != 0 {
			latest[key] = e.Seq
		}
	}
	for key := range h.seen {
		if latest[key] == 0 {
			delete(h.seen, key)
		}
	}
	accepted := make(map[string]bool)
	for session, pointer := range pointers {
		key := [2]string{session, pointer.Run}
		seq := latest[key]
		if seq == 0 {
			continue
		}
		old := h.seen[key]
		switch {
		case pointer.ID == "" || old.id != "" && old.id != pointer.ID:
			old.denied = w.Seq
		case seq > old.denied:
			old.id = pointer.ID
			accepted[session] = true
		}
		h.seen[key] = old
	}
	return accepted
}
