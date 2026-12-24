//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	previewTimeout       = 12 * time.Second
	dialogueTimeoutIssue = "读取步骤对话超时，稍后自动重试。"
)

// Only parsed logs and the read slot follow the task. Each visit still
// goes through ReadStep's live binding and visit checks.
type monitorSession struct {
	ringReader
	task ring.StepRequest
	slot chan struct{}
	feed *ring.MonitorFeed
}

func monitorTask(p launcher.Project) ring.StepRequest {
	if p.Root == "" || p.Ref == "" || p.Generation == "" || p.Status == "offline" {
		return ring.StepRequest{}
	}
	return ring.StepRequest{Root: p.Root, Ref: p.Ref, Generation: p.Generation, Temporary: p.Temporary}
}

func (w *Window) newMonitorSession(task ring.StepRequest) *monitorSession {
	var feed *ring.MonitorFeed
	var discovery *evidence.ActivityReader
	if w.monitor != nil {
		discovery = w.monitor.activity
	}
	if l := w.monitor; l != nil && l.sources != nil {
		if s := l.sources.GetUntracked()[task.Root]; s != nil && s.generation == task.Generation && s.ref == task.Ref {
			feed = &s.feed
		}
	}
	return &monitorSession{
		ringReader: ringReader{service: ring.New(w.host, projects.New(w.data)), activity: discovery.Fork()},
		task:       task,
		slot:       make(chan struct{}, 1),
		feed:       feed,
	}
}

func (r *monitorSession) scope(ws *workspace, reg launcherRegistry, runs, host string) ring.Scope {
	scope := r.ringReader.scope(ws, reg, runs, host)
	scope.Monitor = r.feed
	return scope
}

// The service serializes its caches. Let superseded selections leave
// the queue immediately even while a cold file read is draining.
func (r *monitorSession) read(ctx context.Context, fn func()) {
	select {
	case r.slot <- struct{}{}:
		if ctx.Err() == nil {
			fn()
		}
		<-r.slot
	case <-ctx.Done():
	}
}

var previewKey = core.NewKey[*monitorSession]("launcher-preview", nil)

func (w *Window) previewSession(owner *core.Scope, task ring.StepRequest) *monitorSession {
	var session *monitorSession
	owner.Run(func() {
		session = previewKey.Use(owner)
		if session == nil || session.task != task {
			session = w.monitorDialogueReader(task)
			previewKey.Provide(owner, session)
			l := w.monitor
			l.preview = session
			owner.Cleanup(func() {
				// An explicit visit takes the reader before the menu unmounts.
				if l.preview == session {
					l.preview = nil
				}
			})
		}
	})
	return session
}

// A hover never selects a project, opens a workspace or replaces the user's
// current dialogue. Each read lives only as long as the native pane showing it.
func readPreview[T any](w *Window, owner *core.Scope, reader *monitorSession, interval time.Duration, initial T, timedOut *T, read func(context.Context, *ring.Service, ring.Scope, ring.StepRequest) T) func() T {
	q := reader.task
	if q.Root == "" {
		return func() (empty T) { return }
	}
	// Child follows the running visit, whereas Post targets its explicit
	// receiver. Never post a finished visit to the longer-lived task scope.
	cx := owner.Child()
	ctx := cx.Context()
	value := core.NewSignalFunc(cx, initial, func(a, b T) bool { return reflect.DeepEqual(a, b) })
	var poll func()
	poll = func() {
		if ctx.Err() != nil {
			return
		}
		ws, reg := w.ws, w.ringRegistry()
		scope := reader.scope(ws, reg, filepath.Join(w.data, "runs"), w.engine)
		scope.Recent = w.recentProjects()
		// The host has a timeout, but discovery and log I/O also take time.
		// End loading on the UI clock even if a filesystem call is blocked.
		request, cancel := context.WithCancel(ctx)
		var stop func() bool
		if timedOut != nil {
			stop = cx.AfterFunc(previewTimeout, func() {
				cancel()
				value.Set(*timedOut)
			})
		}
		go func() {
			defer cancel()
			var next T
			reader.read(request, func() {
				next = read(request, reader.service, scope, q)
			})
			if ctx.Err() != nil {
				return
			}
			cx.Post(func() {
				if ctx.Err() != nil {
					return
				}
				if ws != w.ws || !reflect.DeepEqual(reg, w.ringRegistry()) || !slices.Equal(scope.Recent, w.recentProjects()) {
					var empty T
					next = empty
				}
				if stop == nil || stop() {
					value.Set(next)
				}
				// Never overlap reads or let a late result replace a timeout.
				cx.AfterFunc(interval, poll)
			})
		}()
	}
	poll()
	visible := core.NewMemo(cx, func() bool {
		s := w.monitor.state.Get()
		if s.Page == "compact" || s.Skin != launcher.SkinDesktop || !s.CanDesktop || (s.RegisteredOnly && q.Temporary) {
			return false
		}
		return slices.ContainsFunc(s.Projects, func(row launcher.Project) bool {
			return monitorTask(row) == q
		})
	})
	return func() (empty T) {
		if ctx.Err() == nil && visible.Get() {
			return value.Get()
		}
		return
	}
}

func (w *Window) monitorDocuments(cx *core.Scope, p launcher.Project) func() []launcher.TaskDocument {
	reader := w.newMonitorSession(monitorTask(p))
	return readPreview(w, cx, reader, 3*time.Second, []launcher.TaskDocument(nil), nil, func(ctx context.Context, db *ring.Service, scope ring.Scope, q ring.StepRequest) []launcher.TaskDocument {
		docs, err := db.ReadMonitorDocs(ctx, scope, q)
		if err != nil {
			return nil
		}
		var out []launcher.TaskDocument
		for _, file := range [][2]string{{"prd", "PRD"}, {"design", "设计"}, {"implement", "计划"}, {"review", "审查"}, {"record", "记录"}} {
			body := strings.TrimSpace(docs[file[0]])
			if body == "" {
				continue
			}
			// Native text layout is not virtualised. Keep a bounded excerpt.
			const limit = 12000
			if len(body) > limit {
				if runes := []rune(body); len(runes) > limit {
					body = string(runes[:limit]) + "\n（仅显示前 12000 字）"
				}
			}
			out = append(out, launcher.TaskDocument{Label: file[1], Text: body})
		}
		return out
	})
}

func (w *Window) previewVisit(cx *core.Scope, p launcher.Project, i int) func() launcher.Dialogue {
	if i < 0 || i >= len(p.Recent) || len(p.RecentAt) != len(p.Recent) || p.RecentAt[i] <= 0 {
		return func() launcher.Dialogue { return launcher.Dialogue{Issue: "没有可确认的执行时间。"} }
	}
	step, at := p.Recent[i].ID, p.RecentAt[i]
	var token string
	reader := w.previewSession(cx, monitorTask(p))
	timedOut := launcher.Dialogue{Issue: dialogueTimeoutIssue}
	return readPreview(w, cx, reader, launcherInterval, launcher.Dialogue{Loading: true}, &timedOut, func(ctx context.Context, db *ring.Service, scope ring.Scope, q ring.StepRequest) launcher.Dialogue {
		q.StepID, q.At, q.Token, q.Automatic = step, at, token, true
		result, err := db.ReadStep(ctx, scope, q)
		if err != nil {
			return launcher.Dialogue{Issue: "暂时无法读取这轮对话，稍后自动重试。"}
		}
		if ctx.Err() == nil && result.Token != "" {
			token = result.Token
		}
		return launcher.Dialogue{StepID: step, At: result.At, Round: result.Round, Host: result.Host, Issue: result.Note, Messages: monitorMessages(result.Messages)}
	})
}
