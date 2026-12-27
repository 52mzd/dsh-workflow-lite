//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
)

// Observer owns a set of read-only project lifetimes. The application owns
// the original reader. Each independent consumer closes only its subscription.
type Observer interface {
	Read(context.Context, string) (Window, error)
	Subscribe() Observer
	Select(context.Context, map[string]os.FileInfo)
	Forget(string)
	Close()
}

func (r *Reader) Subscribe() Observer {
	r.mu.Lock()
	defer r.mu.Unlock()
	return &Reader{store: r.store, scoped: true, closed: r.closed}
}

// Observed snapshots only attached observations owned by this subscription.
// Unopened shortcuts have no cursor to retain. The result grants no access.
func (r *Reader) Observed() map[string]os.FileInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]os.FileInfo)
	for root, p := range r.held {
		if p.observation != nil {
			out[root] = p.info
		}
	}
	return out
}

// The caller holds store.mu for all changes to grants and attachments.
func (p *project) attach(o *observation) {
	p.observation = o
	for _, g := range p.owners {
		g.observation = o
	}
}

func (r *Reader) current(root string) *grant {
	p := r.held[root]
	if p == nil {
		return nil
	}
	return p.owners[owner{r, root}]
}

func (r *Reader) claim(p *project) *grant {
	return r.claimRoot(p.root, p)
}

func (r *Reader) claimRoot(root string, p *project) *grant {
	name := owner{r, root}
	if g := p.owners[name]; g != nil {
		return g
	}
	if r.held == nil {
		r.held = make(map[string]*project)
	}
	if p.owners == nil {
		p.owners = make(map[owner]*grant)
	}
	life, cancel := context.WithCancel(p.life)
	g := &grant{life: life, cancel: cancel, observation: p.observation}
	p.owners[name] = g
	r.held[root] = p
	return g
}

func (r *Reader) release(root string, p *project) {
	name := owner{r, root}
	p.owners[name].cancel()
	delete(p.owners, name)
	delete(r.held, root)
	if len(p.owners) == 0 {
		r.drop(p)
		return
	}
	// A slot must never be addressable through a withdrawn spelling.
	if p.root == root {
		var next string
		for remaining := range p.owners {
			if remaining.root == root {
				return
			}
			next = remaining.root
		}
		delete(r.roots, root)
		p.root = next
		r.roots[next] = p
	}
}

func (r *Reader) Forget(root string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.held[root]; p != nil {
		r.release(root, p)
	}
}

func (r *Reader) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.scoped {
		for root, p := range r.held {
			r.release(root, p)
		}
		return
	}
	for _, p := range r.roots {
		r.drop(p)
	}
	r.roots = nil
}

// Snapshot at most maxProjects entries under store.mu. Never enumerate
// an unbounded registry or resolve an alias in the shared critical section.
func matchingRoots(roots map[string]os.FileInfo, slots map[string]*project) (map[string]os.FileInfo, map[string][]os.FileInfo) {
	if len(roots) == 0 {
		return nil, nil
	}
	exact := make(map[string]os.FileInfo)
	missing := make(map[string][]os.FileInfo)
	for path, p := range slots {
		if info, ok := roots[path]; ok {
			if info == nil {
				info = p.info
			}
			exact[path] = info
		} else if p.observation != nil {
			key := projects.AliasKey(path)
			missing[key] = append(missing[key], p.info)
		}
	}
	return exact, missing
}

// If the inventory exceeds the limit, prioritize a confirmed alias
// of each observed directory before offering slots to new shortcuts.
func selectAliases(ctx context.Context, roots, selected map[string]os.FileInfo, pending map[string][]os.FileInfo) {
	if len(pending) == 0 || len(roots) <= maxProjects {
		return
	}
	for path, info := range roots {
		if ctx.Err() != nil || len(selected) == maxProjects || len(pending) == 0 {
			return
		}
		if _, ok := selected[path]; ok {
			continue
		}
		key := projects.AliasKey(path)
		old := pending[key]
		if len(old) == 0 {
			continue
		}
		if info == nil {
			info, _ = projects.DirectoryInfo(path)
		}
		if i := slices.IndexFunc(old, func(o os.FileInfo) bool { return os.SameFile(o, info) }); i >= 0 {
			selected[path] = info
			if len(old) == 1 {
				delete(pending, key)
			} else {
				pending[key] = slices.Delete(old, i, i+1)
			}
		}
	}
}

// Select reconciles one consumer's grants. Directory information only links
// aliases. Each read still verifies the physical root and its full generation.
// The picker passes its existing identity. Discovery can resolve new names on
// its worker before entering the shared critical section.
func (r *Reader) Select(ctx context.Context, roots map[string]os.FileInfo) {
	if !r.scoped || ctx.Err() != nil {
		return
	}
	r.mu.Lock()
	if r.closed || r.roots == nil {
		r.mu.Unlock()
		return
	}
	selected, pending := matchingRoots(roots, r.held)
	peers, shared := matchingRoots(roots, r.roots)
	r.mu.Unlock()

	// Retain this reader's grants first. A new subscriber can also take
	// over an already observed directory before its last peer departs.
	selectAliases(ctx, roots, selected, pending)
	for path, info := range peers {
		if len(selected) == maxProjects {
			break
		}
		if _, ok := selected[path]; !ok {
			selected[path] = info
		}
	}
	selectAliases(ctx, roots, selected, shared)
	for path, info := range selected {
		// A peer may have reserved the target without opening it yet.
		if info == nil && ctx.Err() == nil {
			key := projects.AliasKey(path)
			if len(pending[key]) > 0 || len(shared[key]) > 0 {
				selected[path], _ = projects.DirectoryInfo(path)
			}
		}
	}
	for path, info := range roots {
		if ctx.Err() != nil {
			return
		}
		if len(selected) == maxProjects {
			break
		}
		if _, ok := selected[path]; ok {
			continue
		}
		if info == nil {
			info, _ = projects.DirectoryInfo(path)
		}
		selected[path] = info
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.roots == nil || ctx.Err() != nil {
		return
	}
	var previous []*project
	for root, p := range r.held {
		info, keep := roots[root]
		if keep && (info == nil || p.info == nil || os.SameFile(p.info, info)) {
			continue
		}
		if p.observation != nil {
			previous = append(previous, p)
		}
		r.release(root, p)
	}
	for root, info := range selected {
		p, err := r.reserveRoot(root, info)
		if err != nil {
			continue
		}
		r.claimRoot(root, p)
		if p.observation != nil || info == nil {
			continue
		}
		// Even a new subscriber may be taking over a cursor. An existing
		// reservation can have a verified directory but no observation yet.
		if p.info == nil {
			p.info = info
		} else if !os.SameFile(p.info, info) {
			continue
		}
		for _, old := range previous {
			if os.SameFile(old.info, info) {
				p.attach(old.observation)
				break
			}
		}
		if p.observation == nil {
			for _, peer := range r.roots {
				if peer.observation != nil && os.SameFile(peer.info, info) {
					p.attach(peer.observation)
					break
				}
			}
		}
	}
}
