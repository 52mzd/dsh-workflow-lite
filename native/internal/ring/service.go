//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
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
	projects map[string]*project
	known    map[string]source
	cache    map[string]*cached
	logs     *evidence.Reader
	chats    evidence.DialogueReader
}

func New(h host, registry projects.Store) *Service {
	return &Service{host: h, registry: registry, projects: map[string]*project{}, known: map[string]source{}, cache: map[string]*cached{}, logs: evidence.New()}
}

var (
	invalid     = errors.New("无效的星环读取请求。")
	missing     = errors.New("项目或任务已变化，请刷新列表后重试。")
	unavailable = errors.New("暂时无法读取工作流，请稍后重试。")
)

type request struct{ Route, Root, ID, Visit string }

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
		return nil, missing
	}
	switch req.Route {
	case "roots":
		roots, err := db.roots(scope)
		if err != nil {
			return nil, err
		}
		return roots, nil
	case "live":
		return db.live(ctx, scope), nil
	case "list":
		items, err := db.list(ctx, scope, req.Root)
		if err != nil {
			return nil, err
		}
		return items, nil
	case "task", "workflow", "chat", "task-docs":
		if req.ID == "" || req.Route == "task-docs" && req.Root == "" || req.Route == "chat" && req.Visit == "" {
			return nil, invalid
		}
		return db.task(ctx, scope, req)
	default:
		return nil, invalid
	}
}

func (db *Service) allowed(ctx context.Context, scope Scope, s source) bool {
	if ctx.Err() != nil {
		return false
	}
	if !s.temporary {
		return db.authorized(scope, s.project)
	}
	// A temporary project is never added to the registry. Re-check the exact
	// active session set even for cached results and after a slow host call.
	now, ok := db.active(ctx, scope, s.project.Path)[s.ID]
	return ok && now.project == s.project && now.temporary && len(s.sessions) > 0 && slices.Equal(now.sessions, s.sessions)
}

func (db *Service) task(ctx context.Context, scope Scope, req request) (any, error) {
	s, ok := db.known[req.ID]
	if !ok || req.Root != "" && req.Root != s.Root || !db.allowed(ctx, scope, s) {
		return nil, missing
	}
	view := snapshotView
	if req.Route == "task-docs" {
		view = documentsView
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
	documentsView
	monitorFilesView
	monitorWarmView
)

// Callers supply a freshly authorized source. Check it again after reading
// documents, projecting the workflow and resolving any requested messages.
func (db *Service) readSource(ctx context.Context, scope Scope, s source, view sourceView, render func(snapshot) any) (any, error) {
	p := s.project
	base := p.open()
	if base == nil {
		return nil, missing
	}
	defer base.Close()
	entries, err := p.feed.Entries(p.Path)
	i := slices.IndexFunc(entries, func(e follow.Entry) bool { return e.Generation == s.entry.Generation })
	if err != nil || i < 0 {
		return nil, missing
	}
	e := entries[i]
	dir := documentTask(base, e.ID, e.Generation)
	if dir == nil {
		return nil, missing
	}
	defer dir.Close()
	var response any
	if view == monitorWarmView {
		response, err = db.warmBound(ctx, scope, s, e)
		if err != nil {
			return nil, err
		}
	} else if view != snapshotView {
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
			return nil, tooLarge
		}
	} else {
		s.entry = e
		current, err := db.snapshot(ctx, scope, s, base, dir, entries)
		if err != nil {
			return nil, err
		}
		response = render(current)
	}
	if !db.allowed(ctx, scope, s) || !p.same(base) {
		return nil, missing
	}
	current := documentTask(base, e.ID, e.Generation)
	if current == nil {
		return nil, missing
	}
	current.Close()
	return response, nil
}
