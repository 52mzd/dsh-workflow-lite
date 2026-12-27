//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"maps"
	"slices"
	"time"
)

// Cached is a read-only view of an existing grant. A monitor assembling a
// list must not wait behind another view's CLI, open a grant or advance its
// window. An unavailable observation needs a fresh poll on its own worker.
type Cached struct{ reader *Reader }

func (r *Reader) Cached() Cached { return Cached{r} }

func (c Cached) acquire(ctx context.Context, root string) *grant {
	r := c.reader
	if r == nil || ctx.Err() != nil {
		return nil
	}
	r.mu.Lock()
	p := r.current(root)
	attached := p != nil && p.observation != nil
	r.mu.Unlock()
	if attached && p.life.Err() == nil {
		select {
		case p.gate <- struct{}{}:
			return p
		default:
		}
	}
	return nil
}

// Read supplies a candidate only. CheckBindings must validate the signal
// and these exact events before any matching pointer is used.
func (c Cached) Read(ctx context.Context, root string) (Window, error) {
	p := c.acquire(ctx, root)
	if p == nil {
		return Window{}, ErrUnavailable
	}
	defer func() { <-p.gate }()
	if p.window.Schema != 1 || p.failure != nil || p.life.Err() != nil {
		return Window{}, ErrUnavailable
	}
	w := p.window.visible(time.Now())
	w.Events = slices.Clone(w.Events)
	return w, nil
}

// Check the signal last, after reopening the selected pointers. Reuse the
// binding rules on a private copy so a probe can neither clear a denial nor
// invalidate a peer's accepted window.
func (c Cached) CheckBindings(ctx context.Context, root string, w Window, pointers map[string]Binding) map[string]bool {
	p := c.acquire(ctx, root)
	if p == nil {
		return nil
	}
	defer func() { <-p.gate }()
	now := time.Now()
	if p.failure != nil || !sameWindow(p.window.visible(now), w) {
		return nil
	}
	s, err := p.watchSignal(root)
	if err != nil || !s.sameFile(p.last) || ctx.Err() != nil || p.life.Err() != nil {
		return nil
	}
	h := p.bindings
	h.seen = maps.Clone(h.seen)
	return h.check(w, pointers, now)
}
