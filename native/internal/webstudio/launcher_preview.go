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

const previewTimeout = 12 * time.Second

// Only a task's mounted preview may reuse parsed logs between visits. All
// reads still go through ReadStep's live binding and visit checks.
type previewSession struct {
	ringReader
	task ring.StepRequest
	slot chan struct{}
}

var previewKey = core.NewKey[*previewSession]("launcher-preview", nil)

func (w *Window) previewSession(owner *core.Scope, task ring.StepRequest) *previewSession {
	var session *previewSession
	owner.Run(func() {
		session = previewKey.Use(owner)
		if session == nil || session.task != task {
			session = &previewSession{
				ringReader: ringReader{service: ring.New(w.host, projects.New(w.data)), activity: evidence.NewActivityReader()},
				task:       task,
				slot:       make(chan struct{}, 1),
			}
			previewKey.Provide(owner, session)
		}
	})
	return session
}

// A hover never selects a project, opens a workspace or replaces the user's
// current dialogue. Each read lives only as long as the native pane showing it.
func readPreview[T any](w *Window, owner *core.Scope, p launcher.Project, initial T, timedOut *T, read func(context.Context, *ring.Service, ring.Scope, ring.StepRequest) T) func() T {
	q := ring.StepRequest{Root: p.Root, Ref: p.Ref, Generation: p.Generation, Temporary: p.Temporary}
	if q.Root == "" || q.Ref == "" || q.Generation == "" || p.Status == "offline" {
		return func() (empty T) { return }
	}
	// Child follows the running visit, whereas Post targets its explicit
	// receiver. Never post a finished visit to the longer-lived task scope.
	cx := owner.Child()
	ctx := cx.Context()
	value := core.NewSignalFunc(cx, initial, func(a, b T) bool { return reflect.DeepEqual(a, b) })
	reader := w.previewSession(owner, q)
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
			// The service serializes its caches. Let superseded hovers leave
			// the queue immediately even while a cold file read is draining.
			var next T
			select {
			case reader.slot <- struct{}{}:
				next = read(request, reader.service, scope, q)
				<-reader.slot
			case <-request.Done():
			}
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
				cx.AfterFunc(3*time.Second, poll)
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
			return row.Root == q.Root && row.Ref == q.Ref && row.Generation == q.Generation && row.Temporary == q.Temporary && row.Status != "offline"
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
	return readPreview(w, cx, p, []launcher.TaskDocument(nil), nil, func(ctx context.Context, db *ring.Service, scope ring.Scope, q ring.StepRequest) []launcher.TaskDocument {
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
	timedOut := launcher.Dialogue{Issue: "读取步骤对话超时，稍后自动重试。"}
	return readPreview(w, cx, p, launcher.Dialogue{Loading: true}, &timedOut, func(ctx context.Context, db *ring.Service, scope ring.Scope, q ring.StepRequest) launcher.Dialogue {
		q.StepID, q.At, q.Token = step, at, token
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
