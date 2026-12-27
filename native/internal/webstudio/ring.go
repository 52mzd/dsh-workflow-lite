//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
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
// activity reader discovers new projects only on live requests.
type ringReader struct {
	service  *ring.Service
	receipts receiptObserver
	activity *evidence.ActivityReader
	life     context.Context
	cancel   context.CancelFunc
}

// Start both the main ring and monitor previews from the last completed
// discovery pass. Each reader still validates changes and owns its next scan.
func (w *Window) newRingReader() ringReader {
	var source receiptObserver
	if w.receipts != nil {
		source = w.receipts.Subscribe()
	}
	return ringReader{service: ring.NewObserved(w.host, projects.New(w.data), source), receipts: source, activity: w.ringActivity()}
}

func (w *Window) ringActivity() *evidence.ActivityReader {
	var discovery *evidence.ActivityReader
	if w.monitor != nil {
		discovery = w.monitor.activity
	}
	return discovery.Fork()
}

func (w *Window) ringRegistry() launcherRegistry {
	return w.ringRegistryFor(w.ws)
}

func (w *Window) ringRegistryFor(ws *workspace) launcherRegistry {
	reg := launcherRegistry{receipts: w.receipts}
	if l := w.monitor; l != nil {
		reg.roots = slices.Clone(l.prefs.Roots)
		reg.registeredOnly = l.prefs.RegisteredOnly
	} else if ws != nil && ws.path != "" {
		reg.roots = []string{ws.path}
	}
	if ws == w.ws && liveRun(w.run) {
		reg.runRoot, reg.generation = ws.path, w.run.Generation
		// The canvas default need not appear in this relay at all.
		if i := w.run.Index; i >= 0 && i < len(w.run.Steps) {
			reg.runHost = w.run.Steps[i].Host
		}
		if !slices.Contains(reg.roots, ws.path) {
			reg.roots = append(reg.roots, ws.path)
		}
	}
	return reg
}

// A workspace handoff or direct history request may precede the first
// live poll. Recheck only observed directories losing their history grant.
// A spelling match limits filesystem probes; only identity preserves a cursor.
func (r ringReader) recheckActive(ctx context.Context, reg launcherRegistry, observed, history map[string]os.FileInfo) map[string]os.FileInfo {
	pending := make(map[string][]os.FileInfo)
	var roots map[string]bool
	var scan bool
	for path, info := range observed {
		if os.SameFile(info, history[path]) {
			continue
		}
		if roots == nil {
			roots = reg.receiptRoots(nil)
		}
		key := projects.AliasKey(path)
		pending[key] = append(pending[key], info)
		scan = scan || !roots[path]
	}
	if len(pending) == 0 {
		return nil
	}
	if scan && !reg.registeredOnly && ctx.Err() == nil {
		roots = reg.receiptRoots(r.activity.Scan(ctx, time.Now()))
	}
	active := make(map[string]os.FileInfo)
	for path := range roots {
		possible := pending[projects.AliasKey(path)]
		if len(possible) == 0 || ctx.Err() != nil {
			continue
		}
		if info := ring.MatchObservedRoot(path, possible); info != nil {
			active[path] = info
		}
	}
	return active
}

// Capture the activity reader and registry on the window thread. History is
// local to this scope and never included in discovery's candidate paths.
func (r ringReader) scope(ws *workspace, reg launcherRegistry, runs string) ring.Scope {
	reg.receipts = r.receipts
	var history map[string]os.FileInfo
	return ring.Scope{
		Current: ws.path, Identity: ws.identity,
		LiveAllowed: func(path string, local bool) bool {
			return slices.Contains(reg.roots, path) || !reg.registeredOnly && local
		},
		History: func(ctx context.Context, observed, roots map[string]os.FileInfo, live bool) map[string]os.FileInfo {
			history = roots
			if live {
				// Apply both inventories together in Active below.
				return nil
			}
			active := r.recheckActive(ctx, reg, observed, history)
			selected := maps.Clone(history)
			maps.Copy(selected, active)
			r.receipts.Select(ctx, selected)
			return active
		},
		Active: func(ctx context.Context) []ring.Target {
			var out []ring.Target
			chats := r.activity.ScanTurns(ctx, time.Now())
			if ctx.Err() != nil {
				return nil
			}
			roots := reg.receiptRoots(chats)
			selectReceipts(ctx, r.receipts, roots, history)
			if ctx.Err() != nil {
				return nil
			}
			for _, target := range reg.discover(ctx, chats, roots) {
				out = append(out, ring.Target{
					Path: target.root, Generation: target.generation, Host: reg.runHost,
					Sessions: target.sessions, Activity: target.activity, Turns: target.turns,
				})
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

func (w *Window) stopRing() {
	if w.ring != nil {
		if w.ring.cancel != nil {
			w.ring.cancel()
		}
		if w.ring.receipts != nil {
			w.ring.receipts.Close()
		}
		w.ring = nil
	}
}

// The handoff transfers only authorized historical IDs. Its worker checks
// independent grants before releasing any of the shared receipt cursors.
func (w *Window) switchRingWorkspace(next *workspace) {
	previous := w.ring
	if previous == nil || previous.service == nil {
		return
	}
	if previous.cancel != nil {
		previous.cancel()
	}
	// Keep the subscription until the background history handoff has
	// established which directory identities are still authorized.
	current := &ringReader{receipts: previous.receipts, activity: w.ringActivity()}
	scope := current.scope(next, w.ringRegistryFor(next), "")
	scope.Recent = w.recentProjects()
	current.service = previous.service.History(scope)
	w.ring = current
}

func (w *Window) readRing(raw json.RawMessage, respond answer) {
	if w.ring == nil {
		reader := w.newRingReader()
		w.ring = &reader
	}
	if w.ring.life == nil {
		w.ring.life, w.ring.cancel = context.WithCancel(w.cx.Context())
	}
	reader, cx, ws, reg := w.ring, w.cx, w.ws, w.ringRegistry()
	ctx := reader.life
	scope := reader.scope(ws, reg, filepath.Join(w.data, "runs"))
	scope.Recent = w.recentProjects()
	go func() {
		result, err := reader.service.Read(ctx, scope, raw)
		cx.Post(func() {
			current := w.ringRegistry()
			if reader != w.ring || ws != w.ws || reg.registeredOnly != current.registeredOnly ||
				!slices.Equal(reg.roots, current.roots) || !slices.Equal(scope.Recent, w.recentProjects()) {
				if _, ok := result.(ring.TaskRefresh); ok {
					respond(ring.TaskRefresh{State: "missing"}, nil)
					return
				}
				respond(nil, errors.New("项目或监控范围已切换，请刷新列表。"))
				return
			}
			respond(result, err)
		})
	}()
}
