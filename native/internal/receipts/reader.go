//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

var (
	ErrMissing     = errors.New("项目尚无工作流回执")
	ErrUnavailable = errors.New("当前 SpecRune CLI 无法读取工作流回执")
	ErrInvalid     = errors.New("无法核实工作流回执")
)

// ResolveCLI supplies an absolute executable already verified by the app.
type ResolveCLI func(context.Context) (string, error)

// Reader shares the cost of a CLI call across views, never across worktrees.
type Reader struct {
	*store
	scoped bool
	closed bool                // protected by store.mu
	held   map[string]*project // this reader's exact spellings, under store.mu
}

type store struct {
	resolve ResolveCLI
	mu      sync.Mutex
	clock   uint64
	roots   map[string]*project
}

const maxProjects = 64

// A slot has one representative spelling. Several independently revocable
// grants may share it after Select verifies their directory identity.
type project struct {
	*grant
	root   string
	info   os.FileInfo
	used   uint64
	owners map[owner]*grant
}

type owner struct {
	reader *Reader
	root   string
}

// A grant belongs to one observer and one spelling. Only the immutable
// observation pointer is shared, never the cancellation of a peer.
type grant struct {
	life   context.Context
	cancel context.CancelFunc
	*observation
}

type observation struct {
	identity worktreeIdentity
	// A verified epoch pins the observation until explicit release. Written
	// under both Reader.mu and gate, read under either lock.
	pinned bool
	gate   chan struct{}

	// Owned by the reader holding gate. The last release detaches the entire
	// observation, so a late child cannot populate a new observer's cache.
	repository worktreeIdentity // Pin only a verified repository, including across outages.
	last       signal
	window     Window
	guard      watermark
	epochs     epochHistory
	bindings   bindingHistory
	failure    error
	retry      time.Time
}

func New(resolve ResolveCLI) *Reader {
	return &Reader{store: &store{resolve: resolve, roots: make(map[string]*project)}}
}

// Reserve before opening the directory so revocation cancels cold lookups.
// No filesystem operation runs under the store mutex.
func (r *Reader) observer(ctx context.Context, root string) (*grant, error) {
	r.mu.Lock()
	if ctx.Err() != nil {
		r.mu.Unlock()
		return nil, ctx.Err()
	}
	p, err := r.reserve(root)
	if err != nil {
		r.mu.Unlock()
		return nil, err
	}
	g := r.claimRoot(root, p)
	attached := g.observation != nil
	r.mu.Unlock()
	if attached {
		return g, nil
	}
	dir, id, err := openWorktree(root)
	if err != nil {
		return nil, err
	}
	info, err := dir.Stat(".")
	dir.Close()
	r.mu.Lock()
	defer r.mu.Unlock()
	if g.life.Err() != nil || ctx.Err() != nil {
		return nil, context.Canceled
	}
	if err != nil || p.info != nil && !os.SameFile(info, p.info) {
		return nil, ErrInvalid
	}
	if g.observation != nil {
		if g.identity != id {
			return nil, ErrInvalid
		}
		return g, nil
	}
	p.info = info
	var obs *observation
	for _, peer := range r.roots {
		if peer.observation != nil && peer.identity == id {
			obs = peer.observation
			break
		}
	}
	if obs == nil {
		obs = &observation{identity: id, gate: make(chan struct{}, 1)}
	}
	for _, peer := range r.roots {
		if peer.observation == nil && peer.info != nil && os.SameFile(info, peer.info) {
			peer.attach(obs)
		}
	}
	return g, nil
}

// Read accepts a physical project root selected by the desktop host. A
// canceled waiter must not affect another view reading the same workspace.
func (r *Reader) Read(ctx context.Context, root string) (Window, error) {
	if err := ctx.Err(); err != nil {
		return Window{}, err
	}
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || filepath.Dir(root) == root {
		return Window{}, ErrInvalid
	}
	p, err := r.observer(ctx, root)
	if err != nil {
		return Window{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	select {
	case p.gate <- struct{}{}:
		defer func() { <-p.gate }()
	case <-ctx.Done():
		return Window{}, ctx.Err()
	case <-p.life.Done():
		return Window{}, context.Canceled
	}
	if p.life.Err() != nil {
		return Window{}, context.Canceled
	}
	stop := context.AfterFunc(p.life, cancel)
	defer stop()
	w, err := p.read(ctx, root, r.resolve)
	if !p.pinned && w.Epoch != "" {
		r.mu.Lock()
		p.pinned = true
		r.mu.Unlock()
	}
	if p.life.Err() != nil {
		return Window{}, context.Canceled
	}
	if ctx.Err() != nil {
		return Window{}, ctx.Err()
	}
	w.Events = slices.Clone(w.Events)
	return w, err
}

// Under gate, discard all publishable data without ending this observation.
// Repeated outages must not overwrite the last accepted watermark.
func (p *grant) invalidate() {
	if p.window.Schema != 0 {
		p.guard = p.window.watermark()
	}
	p.last, p.window, p.failure = signal{}, Window{}, nil
}

func (p *grant) read(ctx context.Context, root string, resolve ResolveCLI) (Window, error) {
	before, err := p.watchSignal(root)
	if err == nil && p.window.Schema != 0 && !before.sameProject(p.last) {
		err = ErrInvalid
	}
	if err != nil {
		p.invalidate()
		return Window{}, err
	}
	now := time.Now()
	p.window = p.window.visible(now)
	if before.sameFile(p.last) {
		if p.failure == nil {
			return p.window, nil
		}
		if now.Before(p.retry) {
			return Window{}, p.failure
		}
	}
	var w Window
	token := before
	if resolve == nil {
		err = ErrUnavailable
	} else if cli, resolveErr := resolve(ctx); resolveErr != nil {
		err = ErrUnavailable
	} else {
		w, token, err = p.refresh(ctx, cli, root, before)
	}
	// Cancellation ends this request only. A peer may still need the
	// last verified cursor to join the next delta.
	if p.life.Err() != nil {
		return Window{}, context.Canceled
	}
	if ctx.Err() != nil {
		return Window{}, ctx.Err()
	}
	if err == nil && !p.epochs.accept(w.Epoch) {
		err = ErrInvalid
	}
	if err != nil {
		p.invalidate()
		// Repeated polls of the same broken signal must not keep spawning
		// the CLI. A new signal bypasses the backoff.
		p.last, p.failure = token, err
		p.retry = time.Now().Add(30 * time.Second)
		return Window{}, err
	}
	p.repository = token.repo
	p.last, p.window, p.guard, p.failure = token, w, watermark{}, nil
	return w, nil
}

func (p *grant) refresh(ctx context.Context, cli, root string, before signal) (Window, signal, error) {
	// A replaced store can reuse an earlier sequence even when the head
	// advances. Ask for the entire retained overlap, bounded by maxEvents.
	var cursor Window
	if p.window.Epoch != "" {
		cursor = Window{Epoch: p.window.Epoch, Seq: p.window.First - 1}
	}
	for range 2 {
		current, err := p.watchSignal(root)
		if err != nil || !before.sameProject(current) {
			// Neither side of an identity change is a stable failed signal.
			return Window{}, signal{}, ErrInvalid
		}
		delta, fetchErr := fetch(ctx, cli, root, cursor)
		after, err := p.watchSignal(root)
		if err != nil || !after.sameProject(current) {
			return Window{}, signal{}, ErrInvalid
		}
		if fetchErr != nil {
			return Window{}, current, fetchErr
		}
		if delta.Worktree != current.worktree || delta.Repo != current.repo.worktree {
			return Window{}, current, ErrInvalid
		}
		if !current.sameFile(after) {
			continue
		}
		if !delta.coversWindow(cursor) {
			if cursor.Epoch != "" && !delta.Reset && delta.Schema == 1 {
				// A gap can be recovered with one complete snapshot.
				cursor = Window{}
				continue
			}
			return Window{}, current, ErrInvalid
		}
		w, err := merge(p.window, delta, time.Now())
		if err == nil && !p.guard.accepts(delta) {
			return Window{}, current, ErrInvalid
		}
		return w, current, err
	}
	return Window{}, before, ErrInvalid
}
