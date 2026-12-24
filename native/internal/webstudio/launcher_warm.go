//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"maps"
	"path/filepath"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	warmTaskLimit = 4
	warmWorkers   = 2
)

// The window owns readers and timers. Only the worker holding reader.slot
// touches its activity, event and dialogue cursors. Never store a visit here.
type warmTask struct {
	reader *monitorSession
	cancel context.CancelFunc
	stop   func() bool
	ready  bool
}

func (l *monitorWindow) forgetWarm(q ring.StepRequest) {
	e := l.warm[q]
	e.cancel()
	if e.stop != nil {
		e.stop()
	}
	delete(l.warm, q)
}

func (w *Window) monitorDialogueReader(task ring.StepRequest) *monitorSession {
	l := w.monitor
	// Selection can promote a project into the bounded set while its
	// preview is already reading. Adopt that cursor in either direction.
	if r := l.dialogue.reader; r != nil && r.task == task {
		return r
	}
	if r := l.preview; r != nil && r.task == task {
		return r
	}
	if e := l.warm[task]; e != nil {
		// An early visit queues on this reader with its own cancellation
		// and timeout, independent of the background operation.
		if e.reader == nil {
			e.reader = w.newMonitorSession(task)
		}
		return e.reader
	}
	return w.newMonitorSession(task)
}

func warmCandidates(s launcher.State, sources map[string]*launcherSource) map[ring.StepRequest]bool {
	wanted := make(map[ring.StepRequest]bool, warmTaskLimit)
	include := func(p launcher.Project) {
		if len(wanted) == warmTaskLimit || p.Temporary && s.RegisteredOnly {
			return
		}
		if source := sources[p.Root]; source != nil && p.Status == "chat" {
			// There is a real binding but the watcher is still reading events.
			// The UI remains a chat row until its projection is ready.
			p.Ref, p.Generation = source.ref, source.generation
		} else if p.Status != "active" && p.Status != "running" && p.Status != "waiting" {
			return
		}
		if q := monitorTask(p); q.Root != "" {
			wanted[q] = true
		}
	}
	include(s.Current())
	for _, p := range s.Projects {
		if len(wanted) == warmTaskLimit {
			break
		}
		include(p)
	}
	return wanted
}

// Observe the filtered rows and the actual window visibility. Folding to the
// moon, switching menus or updating the trail doesn't end the subscription.
func (w *Window) bindLauncherWarm() {
	l, cx := w.monitor, w.cx
	if l.window != nil {
		cx = l.window.Scope()
	}
	cx.Run(func() {
		life := cx.Context()
		slots := make(chan struct{}, warmWorkers)
		l.warm = make(map[ring.StepRequest]*warmTask)
		l.sources = core.NewSignalFunc[map[string]*launcherSource](cx, nil, maps.Equal)
		stop := cx.Effect(func() {
			s := l.state.Get()
			var wanted map[ring.StepRequest]bool
			if s.LivePreviewEnabled() && (l.window == nil || l.window.Visible()) {
				wanted = warmCandidates(s, l.sources.Get())
			}
			for q := range l.warm {
				if !wanted[q] {
					l.forgetWarm(q)
				}
			}
			for q := range wanted {
				if l.warm[q] != nil {
					continue
				}
				ctx, cancel := context.WithCancel(life)
				e := &warmTask{reader: w.monitorDialogueReader(q), cancel: cancel}
				l.warm[q] = e
				w.pollLauncherWarm(cx, ctx, slots, q, e)
			}
		})
		l.stopWarm = func() {
			stop()
			for q := range l.warm {
				l.forgetWarm(q)
			}
			l.stopWarm = nil
		}
		cx.Cleanup(l.stopWarm)
	})
}

func (w *Window) pollLauncherWarm(cx *core.Scope, ctx context.Context, slots chan struct{}, q ring.StepRequest, e *warmTask) {
	if ctx.Err() != nil || w.monitor.warm[q] != e {
		return
	}
	if e.reader == nil {
		e.reader = w.newMonitorSession(q)
	}
	r, l := e.reader, w.monitor
	scope := r.scope(w.ws, w.ringRegistry(), filepath.Join(w.data, "runs"), w.engine)
	go func() {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			return
		}
		var ready bool
		var err error
		r.read(ctx, func() {
			ready, err = r.service.WarmMonitor(ctx, scope, q)
		})
		if ctx.Err() != nil {
			return
		}
		cx.Post(func() {
			if ctx.Err() != nil || l.warm[q] != e {
				return
			}
			e.ready = ready
			if err != nil {
				// A transient rejection may fall between identical watcher
				// snapshots. Drop the cursor now, retry only while still wanted.
				e.reader = nil
			}
			e.stop = cx.AfterFunc(launcherInterval, func() { w.pollLauncherWarm(cx, ctx, slots, q, e) })
		})
	}()
}
