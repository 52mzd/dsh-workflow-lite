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

// A hover never selects a project, opens a workspace or replaces the user's
// current dialogue. Each read lives only as long as the native pane showing it.
func readPreview[T any](w *Window, cx *core.Scope, p launcher.Project, initial T, read func(context.Context, *ring.Service, ring.Scope, ring.StepRequest) T) func() T {
	value := core.NewSignalFunc(cx, initial, func(a, b T) bool { return reflect.DeepEqual(a, b) })
	q := ring.StepRequest{Root: p.Root, Ref: p.Ref, Generation: p.Generation, Temporary: p.Temporary}
	if q.Root == "" || q.Ref == "" || q.Generation == "" || p.Status == "offline" {
		return func() (empty T) { return }
	}
	ctx := cx.Context()
	reader := ringReader{service: ring.New(w.host, projects.New(w.data)), activity: evidence.NewActivityReader()}
	var poll func()
	poll = func() {
		if ctx.Err() != nil {
			return
		}
		ws, reg := w.ws, w.ringRegistry()
		scope := reader.scope(ws, reg, filepath.Join(w.data, "runs"), w.engine)
		scope.Recent = w.recentProjects()
		go func() {
			next := read(ctx, reader.service, scope, q)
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
				value.Set(next)
				cx.AfterFunc(3*time.Second, poll)
			})
		}()
	}
	poll()
	return func() (empty T) {
		s := w.monitor.state.Get()
		if s.Page == "compact" || s.Skin != launcher.SkinDesktop || !s.CanDesktop || (s.RegisteredOnly && q.Temporary) {
			return
		}
		for _, row := range s.Projects {
			if row.Root == q.Root && row.Ref == q.Ref && row.Generation == q.Generation && row.Temporary == q.Temporary && row.Status != "offline" {
				return value.Get()
			}
		}
		return
	}
}

func (w *Window) monitorDocuments(cx *core.Scope, p launcher.Project) func() []launcher.TaskDocument {
	return readPreview(w, cx, p, []launcher.TaskDocument(nil), func(ctx context.Context, db *ring.Service, scope ring.Scope, q ring.StepRequest) []launcher.TaskDocument {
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
	return readPreview(w, cx, p, launcher.Dialogue{Loading: true}, func(ctx context.Context, db *ring.Service, scope ring.Scope, q ring.StepRequest) launcher.Dialogue {
		q.StepID, q.At, q.Token = step, at, token
		result, err := db.ReadStep(ctx, scope, q)
		if err != nil {
			return launcher.Dialogue{Issue: "暂时无法读取这轮对话。"}
		}
		if result.Token != "" {
			token = result.Token
		}
		return launcher.Dialogue{StepID: step, At: result.At, Round: result.Round, Host: result.Host, Issue: result.Note, Messages: monitorMessages(result.Messages)}
	})
}
