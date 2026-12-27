//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
)

// The store holds at most maxProjects slots. Each reader independently
// holds at most maxProjects spellings, including aliases of a shared slot.
// All changes to both indexes happen under store.mu.
func (r *Reader) reserve(root string) (*project, error) {
	return r.reserveRoot(root, nil)
}

func (r *Reader) reserveRoot(root string, info os.FileInfo) (*project, error) {
	if r.roots == nil || r.closed {
		return nil, context.Canceled
	}
	r.clock++
	if p := r.held[root]; p != nil {
		p.used = r.clock
		return p, nil
	}
	if len(r.held) == maxProjects {
		oldest := idleSlot(r.held)
		if oldest == "" {
			return nil, ErrUnavailable
		}
		r.release(oldest, r.held[oldest])
	}
	if p := r.slot(root, info); p != nil {
		if info != nil && p.info != nil && !os.SameFile(p.info, info) {
			return nil, ErrInvalid
		}
		p.used = r.clock
		return p, nil
	}
	if len(r.roots) == maxProjects {
		oldest := idleSlot(r.roots)
		if oldest == "" {
			return nil, ErrUnavailable
		}
		r.drop(r.roots[oldest])
	}
	life, cancel := context.WithCancel(context.Background())
	p := &project{root: root, grant: &grant{life: life, cancel: cancel}, used: r.clock}
	r.roots[root] = p
	return p, nil
}

// Respect an existing spelling even if another directory has taken its
// place. A fresh alias can join only by identity supplied by the selector.
func (s *store) slot(root string, info os.FileInfo) *project {
	if p := s.roots[root]; p != nil {
		return p
	}
	var same *project
	for _, p := range s.roots {
		if len(p.owners) > 1 {
			for name := range p.owners {
				if name.root == root {
					return p
				}
			}
		}
		if (same == nil || same.observation == nil) && info != nil && os.SameFile(p.info, info) {
			same = p
		}
	}
	return same
}

func idleSlot(slots map[string]*project) string {
	var oldest string
	for root, p := range slots {
		if p.observation != nil && (p.pinned || len(p.gate) != 0) {
			continue
		}
		if oldest == "" || p.used < slots[oldest].used {
			oldest = root
		}
	}
	return oldest
}

func (s *store) drop(p *project) {
	for name := range p.owners {
		delete(name.reader.held, name.root)
	}
	p.owners = nil
	delete(s.roots, p.root)
	p.cancel()
}
