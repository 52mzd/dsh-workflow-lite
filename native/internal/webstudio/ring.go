//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// The ring shares the window's host, registry and managed-turn filters. Its
// activity reader runs only while the renderer requests live observations.
type ringReader struct {
	service  *ring.Service
	activity *evidence.ActivityReader
}

func (w *Window) ringRegistry() launcherRegistry {
	var reg launcherRegistry
	if l := w.monitor; l != nil {
		reg.roots = slices.Clone(l.prefs.Roots)
		reg.registeredOnly = l.prefs.RegisteredOnly
	}
	if liveRun(w.run) {
		reg.runRoot, reg.generation = w.ws.path, w.run.Generation
		if !slices.Contains(reg.roots, w.ws.path) {
			reg.roots = append(reg.roots, w.ws.path)
		}
	}
	return reg
}

func (r *ringReader) scope(ws *workspace, reg launcherRegistry, runs, host string) ring.Scope {
	return ring.Scope{
		Current: ws.path, Identity: ws.identity,
		Active: func(ctx context.Context) []ring.Target {
			var out []ring.Target
			for _, target := range activeTargets(reg, r.activity.Scan(ctx, time.Now())) {
				out = append(out, ring.Target{Path: target.root, Generation: target.generation, Host: host, Sessions: target.sessions})
			}
			return out
		},
		Managed: func(root string, entry follow.Entry, rows []upstream.Session) ([]upstream.Session, error) {
			current := ws
			if root != ws.path {
				other, err := openWorkspace(root)
				if err != nil || other.path != root {
					return nil, errors.New("无法读取项目。")
				}
				other.setHistoryDir(runs)
				current = other
			}
			return current.managedSessions([]follow.Entry{entry}, rows)
		},
	}
}

func (w *Window) readRing(raw json.RawMessage, respond answer) {
	if w.ring == nil {
		w.ring = &ringReader{service: ring.New(w.host, projects.New(w.data)), activity: evidence.NewActivityReader()}
	}
	reader, cx, ws, reg := w.ring, w.cx, w.ws, w.ringRegistry()
	ctx := cx.Context()
	scope := reader.scope(ws, reg, filepath.Join(w.data, "runs"), w.engine)
	scope.Recent = w.recentProjects()
	go func() {
		result, err := reader.service.Read(ctx, scope, raw)
		cx.Post(func() {
			current := w.ringRegistry()
			if ws != w.ws || reg.registeredOnly != current.registeredOnly ||
				!slices.Equal(reg.roots, current.roots) || !slices.Equal(scope.Recent, w.recentProjects()) {
				respond(nil, errors.New("项目或监控范围已切换，请刷新列表。"))
				return
			}
			respond(result, err)
		})
	}()
}
