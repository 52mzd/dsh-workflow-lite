//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"path/filepath"
	"reflect"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
)

// Project rows carry display facts only. The task's private feed can start
// preparing messages as soon as its binding is known, before projection.
type launcherSource struct {
	ref, generation string
	feed            ring.MonitorFeed
}

type launcherSnapshot struct {
	rows    []launcher.Project
	sources map[string]*launcherSource
}

func (r *launcherReader) monitorSource(e follow.Entry) *launcherSource {
	return &launcherSource{ref: e.Ref, generation: e.Generation, feed: ring.MonitorFeed{Root: r.root, Identity: r.ws.identity, Events: &r.feed}}
}

// The registry, not a WebView's active tab or visibility, owns the readers.
// Only this goroutine publishes complete, ordered, immutable snapshots.
func watchLauncher(ctx context.Context, p paths, host service, changes <-chan []launcherTarget, publish func(launcherSnapshot)) {
	type subscription struct {
		target  launcherTarget
		project launcher.Project
		bound   *launcherSource
		stop    context.CancelFunc
	}
	type result struct {
		source  *subscription
		project launcher.Project
		bound   *launcherSource
	}
	active := map[string]*subscription{}
	defer func() {
		for _, sub := range active {
			sub.stop()
		}
	}()
	// A disconnected volume must not stall all other projects. Also avoid
	// queueing an entire large registry ahead of an interactive host request.
	slots := make(chan struct{}, 3)
	results := make(chan result)
	var order []*subscription
	for {
		select {
		case <-ctx.Done():
			return
		case roots, ok := <-changes:
			if !ok {
				return
			}
			next := make(map[string]*subscription, len(roots))
			order = nil
			for _, target := range roots {
				root := target.root
				sub := active[root]
				if sub == nil || !sub.target.same(target) {
					life, stop := context.WithCancel(ctx)
					sub = &subscription{target: target, stop: stop, project: launcher.Project{
						Root: root, Name: filepath.Base(root), Status: "chat", Host: target.host, Temporary: target.temporary,
					}}
					if target.host == "" {
						sub.project.Status = "managed"
					}
					if !target.temporary || len(target.sessions) != 0 {
						go pollLauncher(life, target, p, host, slots, func(project launcher.Project, bound *launcherSource) {
							select {
							case results <- result{sub, project, bound}:
							case <-life.Done():
							}
						})
					}
				}
				next[root] = sub
				order = append(order, sub)
			}
			for root, sub := range active {
				if next[root] != sub {
					sub.stop()
				}
			}
			active = next
		case update := <-results:
			sub := active[update.project.Root]
			if sub != update.source || sub.bound == update.bound && reflect.DeepEqual(sub.project, update.project) {
				continue
			}
			sub.project = update.project
			sub.bound = update.bound
		}
		if ctx.Err() != nil {
			return
		}
		snapshot := make([]launcher.Project, len(order))
		sources := make(map[string]*launcherSource, len(order))
		for i, sub := range order {
			snapshot[i] = sub.project
			if sub.bound != nil {
				sources[sub.project.Root] = sub.bound
			}
		}
		publish(launcherSnapshot{snapshot, sources})
	}
}

func pollLauncher(ctx context.Context, target launcherTarget, p paths, host service, slots chan struct{}, send func(launcher.Project, *launcherSource)) {
	reader := launcherReader{root: target.root, generation: target.generation, sessions: target.sessions, runs: filepath.Join(p.data, "runs"), host: host}
	reader.onBound = func(bound *launcherSource) {
		send(launcher.Project{Root: target.root, Name: filepath.Base(target.root), Host: target.host, Temporary: target.temporary, Status: "chat"}, bound)
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		select {
		case <-ctx.Done():
			return
		case slots <- struct{}{}:
		}
		project := reader.read(ctx)
		<-slots
		if ctx.Err() != nil {
			return
		}
		// A historical graph can report a different host from today's conversation.
		project.Host = target.host
		project.Temporary = target.temporary
		if target.host == "" {
			project.Status = "managed"
		}
		if project.Status != "active" {
			reader.source = nil
		}
		send(project, reader.source)
		timer.Reset(launcherInterval)
	}
}
