//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type host interface {
	Call(context.Context, upstream.Request) (json.RawMessage, error)
}

// The studio owns the host and its lifetime. This service performs no writes,
// starts no watcher, and has no API for switching the active workspace.
type Service struct {
	mu       sync.Mutex
	registry projects.Store
	host     host
	receipts follow.ReceiptSource
	projects map[string]*project
	known    map[string]source
	cache    map[string]*cached
	logs     *evidence.Reader
	chats    evidence.DialogueReader
}

func New(h host, registry projects.Store) *Service {
	return NewObserved(h, registry, nil)
}

func NewObserved(h host, registry projects.Store, receipts follow.ReceiptSource) *Service {
	return &Service{host: h, registry: registry, receipts: receipts, projects: map[string]*project{}, known: map[string]source{}, cache: map[string]*cached{}, logs: evidence.New()}
}

// History starts a fresh reader with just the identities of previously
// issued, non-temporary tasks. Opening one still requires the new scope's
// authorization, the same physical directory and the same task generation.
func (db *Service) History(scope Scope) *Service {
	next := NewObserved(db.host, db.registry, db.receipts)
	// A canceled host call can still hold mu. Let the first reader wait for
	// the handoff, never the window's event loop.
	next.mu.Lock()
	go func() {
		defer next.mu.Unlock()
		db.mu.Lock()
		defer db.mu.Unlock()
		checked := make(map[*project]*project)
		for id, s := range db.known {
			if s.temporary || db.projects[s.Root] != s.project {
				continue
			}
			p, seen := checked[s.project]
			if !seen {
				if db.authorized(scope, s.project) {
					p = &project{directory: s.project.directory, identity: s.project.identity, listed: true, feed: follow.NewObservedFeed(next.receipts)}
					next.projects[s.Root] = p
				}
				checked[s.project] = p
			}
			if p != nil {
				next.known[id] = makeSource(p, follow.Entry{Generation: s.entry.Generation})
			}
		}
		// Each handoff completes before the next service can be used. Even a
		// rapid sequence of switches must account for intermediate revocation.
		next.refreshHistory(context.Background(), scope, false)
	}()
	return next
}

var (
	invalid         = errors.New("无效的星环读取请求。")
	missing         = errors.New("项目或任务已变化，请刷新列表后重试。")
	unavailable     = errors.New("暂时无法读取工作流，请稍后重试。")
	changedSnapshot = errors.New("读取期间任务内容已变化。")
)

type request struct{ Route, Root, ID, Visit string }

// TaskRefresh reports a selected task's authorization separately from
// transport errors. Only a successful recheck carries a snapshot.
type TaskRefresh struct {
	State string    `json:"state"`
	Task  *snapshot `json:"task,omitempty"`
}

func taskResult(req request, value any, err error) (any, error) {
	if req.Route != "task-refresh" {
		return value, err
	}
	if errors.Is(err, unavailable) {
		return TaskRefresh{State: "unavailable"}, nil
	}
	if task, ok := value.(snapshot); ok && err == nil {
		return TaskRefresh{State: "ready", Task: &task}, nil
	}
	return TaskRefresh{State: "missing"}, nil
}

// Read serializes refreshes of the per-window evidence caches. Only opaque
// IDs observed in this window are accepted, never a session, timestamp or path.
func (db *Service) Read(ctx context.Context, scope Scope, raw json.RawMessage) (any, error) {
	var req request
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, invalid
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	if ctx.Err() != nil {
		return taskResult(req, nil, missing)
	}
	switch req.Route {
	case "roots":
		roots, err := db.roots(ctx, scope)
		if err != nil {
			return nil, err
		}
		return roots, nil
	case "live":
		db.refreshHistory(ctx, scope, true)
		return db.live(ctx, scope), nil
	case "list":
		db.refreshHistory(ctx, scope, false)
		items, err := db.list(ctx, scope, req.Root)
		if err != nil {
			return nil, err
		}
		return items, nil
	case "task", "task-refresh", "workflow", "chat", "task-docs":
		if req.ID == "" || req.Route == "task-docs" && req.Root == "" || req.Route == "chat" && req.Visit == "" {
			return nil, invalid
		}
		db.refreshHistory(ctx, scope, false)
		value, err := db.task(ctx, scope, req)
		return taskResult(req, value, err)
	default:
		return nil, invalid
	}
}

func (db *Service) allowed(ctx context.Context, scope Scope, s source) bool {
	if ctx.Err() != nil {
		return false
	}
	if !s.temporary {
		return db.historyAllowed(ctx, scope, s.project)
	}
	// A temporary project is never added to the registry. Re-check the exact
	// active session set even for cached results and after a slow host call.
	now, ok := db.active(ctx, scope, s.project.Path).tasks[s.ID]
	return ok && now.project == s.project && now.temporary && len(s.sessions) > 0 && slices.Equal(now.sessions, s.sessions)
}

// Losing a live grant does not revoke registered history. Release only
// this subscription's observation when the root had no other permission.
func (db *Service) releaseLive(ctx context.Context, scope Scope, p *project) {
	if reader, ok := db.receipts.(interface{ Forget(string) }); ok && ctx.Err() == nil && !db.authorized(scope, p) {
		reader.Forget(p.Path)
	}
}

func (s source) liveAllowed(ctx context.Context, scope Scope) bool {
	if scope.LiveAllowed == nil || scope.LiveAllowed(s.project.Path, false) {
		return true
	}
	return scope.LiveAllowed(s.project.Path, true) && s.turns.Current(ctx, s.project.Path)
}

// A surviving unrelated chat may authorize the root, but cannot keep a
// stopped native session in the temporary projection.
func (s source) nativeCurrent(ctx context.Context) bool {
	for _, owner := range s.owners {
		if owner.turn != nil && !owner.current(ctx, s.project, s.entry.Generation) {
			return false
		}
	}
	return true
}

// A canceled dialogue does not revoke an otherwise valid history selection.
// A projection awaiting receipt validation still needs to be discarded.
func (db *Service) discardInvalid(ctx context.Context, s source) {
	if ctx.Err() == nil {
		delete(db.known, s.ID)
		delete(db.cache, s.ID)
	} else if s.entry.ReceiptVersion != "" {
		delete(db.cache, s.ID)
	}
}

func (db *Service) task(ctx context.Context, scope Scope, req request) (any, error) {
	s, ok := db.known[req.ID]
	if !ok || req.Root != "" && req.Root != s.Root {
		return nil, missing
	}
	if !db.allowed(ctx, scope, s) {
		db.discardInvalid(ctx, s)
		return nil, missing
	}
	view := snapshotView
	switch req.Route {
	case "task-docs":
		view = documentsView
	case "task-refresh":
		view = refreshView
	}
	return db.readSource(ctx, scope, s, view, func(current snapshot) any {
		switch req.Route {
		case "workflow":
			return current.canvas
		case "chat":
			return current.conversation(ctx, &db.chats, req.Visit)
		default:
			return current
		}
	})
}

type sourceView uint8

const (
	snapshotView sourceView = iota
	refreshView
	documentsView
	monitorFilesView
	monitorWarmView
)

// A changed projection grants no access. Recheck the original authority,
// including the exact session set for a temporary selection. Only registered
// history can follow a directory moved to the archive within this worktree.
func (db *Service) canRetry(ctx context.Context, scope Scope, s source, base *os.Root, e follow.Entry) bool {
	p := s.project
	if !db.allowed(ctx, scope, s) || !p.same(base) {
		return false
	}
	if s.temporary {
		return s.liveAllowed(ctx, scope) && s.nativeCurrent(ctx) && sameTask(base, e)
	}
	if sameTask(base, e) {
		return true
	}
	entries, err := p.feed.EntriesContext(ctx, p.Path)
	return err == nil && db.allowed(ctx, scope, s) && p.same(base) && slices.ContainsFunc(entries, func(now follow.Entry) bool {
		return now.Generation == e.Generation && sameTask(base, now)
	})
}

// A direct read can retire owners just like a list refresh. Do not let a
// separate monitor lookup create or replace a registered selection.
func (db *Service) recheckLive(ctx context.Context, scope Scope, prev source, e follow.Entry, bindings []follow.ObservedBinding) source {
	s := makeSource(prev.project, e)
	if prev.liveAllowed(ctx, scope) {
		s.retainLive(prev, func(owner liveOwner) bool {
			return owner.Key == "" || slices.Contains(bindings, owner.ObservedBinding) && owner.current(ctx, s.project, e.Generation)
		})
	}
	if len(s.owners) == len(prev.owners) {
		if prev.entry.ReceiptSource == e.ReceiptSource {
			s.Hosts = prev.Hosts // includes historical host labels from the list
		}
	} else if known := db.known[s.ID]; ctx.Err() == nil && known.project == s.project && slices.Equal(known.owners, prev.owners) {
		db.known[s.ID] = s
	}
	return s
}

// Callers supply a freshly authorized source. Check it again after reading
// documents, projecting the workflow and resolving any requested messages.
func (db *Service) readSource(ctx context.Context, scope Scope, s source, view sourceView, render func(snapshot) any) (any, error) {
	denied := func() (any, error) {
		db.discardInvalid(ctx, s)
		return nil, missing
	}
	p := s.project
	base := p.open()
	if base == nil {
		return denied()
	}
	defer base.Close()
	var only []string
	if s.temporary {
		only = s.sessions
	}
	entries, bindings, err := p.feed.EntriesWithBindings(ctx, p.Path, only...)
	i := slices.IndexFunc(entries, func(e follow.Entry) bool { return e.Generation == s.entry.Generation })
	if err != nil || i < 0 {
		return denied()
	}
	e := entries[i]
	// All readers reject stale results. Keep the ID only while its grant
	// and generation still hold, even when withdrawal changed the receipts.
	stale := func() (any, error) {
		delete(db.cache, s.ID)
		if !db.canRetry(ctx, scope, s, base, e) {
			return denied()
		}
		if view == refreshView {
			return nil, unavailable
		}
		return nil, missing
	}
	dir := documentTask(base, e.ID, e.Generation)
	if dir == nil {
		return stale()
	}
	defer dir.Close()
	var response any
	var recordsCurrent func() bool
	if view == monitorWarmView {
		response, err = db.warmBound(ctx, scope, s, e)
	} else if view == documentsView || view == monitorFilesView {
		reader := documentReader{ctx: ctx, project: p.Path, entriesLeft: 8192, bytesLeft: 16 << 20}
		if view == monitorFilesView {
			// Don't scan research, context or project session archives on each monitor poll.
			response = reader.primaryDocs(dir)
		} else {
			var aliases map[string]bool
			if !s.temporary && !e.Recreated {
				aliases = recordAliases(entries, e.ID)
			}
			response = reader.taskDocs(base, dir, s.ID, aliases)
		}
		if reader.entriesLeft < 0 || reader.bytesLeft < 0 {
			err = tooLarge
		}
	} else {
		if s.Live && !s.temporary {
			s = db.recheckLive(ctx, scope, s, e, bindings[e.Generation])
		} else if s.entry.ReceiptSource != e.ReceiptSource {
			s.Live = false
			s.Hosts = slices.DeleteFunc(slices.Clone(s.Hosts), receiptHost)
		}
		s.entry = e
		var current snapshot
		current, recordsCurrent, err = db.snapshot(ctx, scope, s, base, dir, entries)
		if err == changedSnapshot || view == refreshView && err == unavailable {
			return stale()
		}
		if err == nil {
			response = render(current)
		}
	}
	if err != nil {
		if err == missing || !db.canRetry(ctx, scope, s, base, e) {
			return denied()
		}
		return nil, err
	}
	if !db.allowed(ctx, scope, s) || !p.same(base) {
		s.entry = e
		return denied()
	}
	// A registered project remains readable after a stop. A slow projection
	// from the previous run must still be discarded before it can be shown.
	if !p.feed.ReceiptsCurrent(ctx, p.Path, e, only...) {
		return stale()
	}
	// A final receipt read can outlive an unchanged history grant's
	// directory or its registration. Temporary grants rely on the original
	// activity below, without running another discovery pass.
	if s.temporary {
		if !s.liveAllowed(ctx, scope) {
			db.releaseLive(ctx, scope, p)
			return denied()
		}
		if !s.nativeCurrent(ctx) {
			return denied()
		}
	} else if e.ReceiptSource != "" && (!db.allowed(ctx, scope, s) || !p.same(base)) {
		return denied()
	} else if (view == snapshotView || view == refreshView) && s.Live {
		// A native turn can end or change tasks during projection. Keep
		// the history ID, but discard a response based on a retired owner.
		if latest := db.recheckLive(ctx, scope, s, e, bindings[e.Generation]); ctx.Err() != nil || len(latest.owners) != len(s.owners) {
			return stale()
		}
	}
	// A chat read or a receipt check can outlive an archive record.
	if !sameTask(base, e) || recordsCurrent != nil && !recordsCurrent() {
		return stale()
	}
	return response, nil
}
