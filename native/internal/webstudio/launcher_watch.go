//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
)

// Project rows carry display facts only. The task's private feed can start
// preparing messages as soon as its binding is known, before projection.
type launcherSource struct {
	ref, generation, host string
	owners                []follow.ObservedBinding
	feed                  ring.MonitorFeed
}

type launcherSnapshot struct {
	rows    []launcher.Project
	sources map[string]*launcherSource
}

// An independent turn can locate a receipt-only project. A native task
// still needs its own live turn and binding, even on an explicit root.
// Return the exact withdrawn key so a poll can retry with its peers.
func (t launcherTarget) check(ctx context.Context, bound *launcherSource) (string, bool) {
	if ctx.Err() != nil {
		return "", false
	}
	if bound == nil || t.generation != "" {
		return "", !t.temporary || t.turns.Current(ctx, t.root)
	}
	local := false
	dropped := ""
	for _, owner := range bound.owners {
		if !client.Lookup(owner.Host).Workflow {
			continue
		}
		turn := t.turns[owner.Key]
		if turn == nil || !turn.Current(ctx, t.root, time.Now()) ||
			!bound.feed.Events.NativeBindingCurrent(t.root, bound.generation, owner) {
			dropped = owner.Key
			break
		}
		local = true
	}
	// A peer can outlive one binding, never the root grant or task itself.
	if t.temporary && !local && !t.turns.Current(ctx, t.root) || !bound.feed.SameTask(bound.ref, bound.generation) {
		return "", false
	}
	return dropped, dropped == ""
}

// A changed projection may still have a surviving peer. Recheck only its
// original runs. Distinguish an unchanged selection from losing every
// peer: only the former can proceed with a normal refresh.
func (s *launcherSource) survivors(ctx context.Context, dropped string, changed follow.Entry) (keys []string, reduced bool) {
	if s == nil || len(s.owners) < 2 {
		return nil, dropped != ""
	}
	owners := slices.Clone(s.owners)
	if dropped != "" {
		owners = slices.DeleteFunc(owners, func(b follow.ObservedBinding) bool { return b.Key == dropped })
	}
	if changed.ReceiptSource != "" {
		byTask := map[string][]follow.ObservedBinding{s.generation: owners}
		s.feed.Events.RecheckReceiptBindings(ctx, s.feed.Root, []follow.Entry{changed}, byTask)
		owners = byTask[s.generation]
	}
	if len(owners) >= len(s.owners) {
		return nil, false
	}
	keys = make([]string, len(owners))
	for i, b := range owners {
		keys[i] = b.Key
	}
	return keys, true
}

// A managed projection may have no live binding of its own. The receipt
// contributors belong to the projection, never to the public row.
type launcherProjection struct {
	project  launcher.Project
	bound    *launcherSource
	entry    follow.Entry
	receipts follow.MonitorReceipts
}

// A refresh carries only the original contributors. A queued poll must
// not replace a withdrawn native turn with a new task or receipt run.
type launcherRefresh struct {
	bound   *launcherSource
	entry   follow.Entry
	dropped string
}

// Publication can keep the projection, retain only the root while it is
// refreshed, or withdraw the root entirely. Never start a CLI here.
func (p launcherProjection) publication(ctx context.Context, target launcherTarget) (*launcherRefresh, bool) {
	dropped, ok := target.check(ctx, p.bound)
	if !ok && dropped == "" {
		return nil, false
	}
	var owners []follow.ObservedBinding
	if p.bound != nil {
		owners = p.bound.owners
	}
	current := ok && p.receipts.Current(ctx, target.receipts, target.root, p.entry, owners)
	if p.entry.ReceiptSource != "" && target.temporary && !target.turns.Current(ctx, target.root) {
		return nil, false
	}
	if !current {
		return &launcherRefresh{p.bound, p.entry, dropped}, true
	}
	return nil, true
}

// The registry, not a WebView's active tab or visibility, owns the readers.
// Only this goroutine publishes complete, ordered, immutable snapshots.
func watchLauncher(ctx context.Context, p paths, host service, changes <-chan []launcherTarget, publish func(launcherSnapshot)) {
	type subscription struct {
		launcherProjection
		target     launcherTarget
		stop       context.CancelFunc
		refresh    chan *launcherRefresh
		refreshing bool
		hidden     bool
	}
	type result struct {
		source *subscription
		launcherProjection
		refreshed bool
		checked   chan struct{}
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
	send := func(life context.Context, update result) {
		// Only the early binding notice precedes another receipt read in
		// this poll. Let the publisher check its cache before we take the gate.
		if update.bound != nil && update.project.Status == "chat" && update.entry.ReceiptSource != "" {
			update.checked = make(chan struct{})
		}
		select {
		case results <- update:
		case <-life.Done():
			return
		}
		if update.checked != nil {
			select {
			case <-update.checked:
			case <-life.Done():
			}
		}
	}
	var order []*subscription
	var checked chan struct{}
	for {
		// Release the worker even when the previous notice was discarded.
		if checked != nil {
			close(checked)
			checked = nil
		}
		var refreshed *subscription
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
				if sub == nil || !sub.target.sameSource(target) {
					life, stop := context.WithCancel(ctx)
					sub = &subscription{target: target, stop: stop, refresh: make(chan *launcherRefresh, 1)}
					sub.project = launcher.Project{
						Root: root, Name: filepath.Base(root), Status: "chat", Host: target.host, Temporary: target.temporary,
					}
					if target.host == "" {
						sub.project.Status = "managed"
					}
					if !target.temporary || len(target.sessions) != 0 {
						go pollLauncherUpdates(life, target, p, host, slots, sub.refresh, func(update launcherProjection, retried bool) {
							send(life, result{source: sub, launcherProjection: update, refreshed: retried})
						})
					}
				} else {
					// A new operation is display metadata. Keep the existing
					// reader and its incremental session cursor.
					sub.target = target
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
			checked = update.checked
			sub := active[update.project.Root]
			// One worker per root. Until it consumes the wake-up, its
			// queued notices and periodic result predate the withdrawal.
			if sub != update.source || sub.refreshing && !update.refreshed {
				continue
			}
			if update.refreshed {
				sub.refreshing = false
				refreshed = sub
			}
			same := sub.bound == update.bound && sub.entry == update.entry && reflect.DeepEqual(sub.project, update.project)
			sub.launcherProjection = update.launcherProjection
			if same && !sub.hidden {
				continue
			}
		}
		if ctx.Err() != nil {
			return
		}
		snapshot := make([]launcher.Project, 0, len(order))
		sources := make(map[string]*launcherSource, len(order))
		for _, sub := range order {
			// A slow response can republish another project's previous row.
			stale, allowed := sub.publication(ctx, sub.target)
			sub.hidden = !allowed
			if sub.hidden {
				continue
			}
			if stale != nil {
				// A still unavailable receipt cache must not wake itself in a
				// tight loop. The next periodic read can retry normally.
				if !sub.refreshing && (sub != refreshed || stale.dropped != "") {
					sub.refreshing = true
					sub.refresh <- stale
				}
				// Forget the old facts, private source and deduplication key.
				sub.launcherProjection = launcherProjection{project: launcher.Project{
					Root: sub.target.root, Name: filepath.Base(sub.target.root), Host: sub.target.host,
					Temporary: sub.target.temporary, Status: "loading",
				}}
			}
			project := sub.project
			if sub.bound != nil {
				sources[sub.project.Root] = sub.bound
			}
			if sub.project.Status == "chat" {
				project.SpecRune = sub.target.activity
			}
			snapshot = append(snapshot, project)
		}
		publish(launcherSnapshot{snapshot, sources})
	}
}

func pollLauncher(ctx context.Context, target launcherTarget, p paths, host service, slots chan struct{}, send func(launcher.Project, *launcherSource)) {
	pollLauncherUpdates(ctx, target, p, host, slots, nil, func(update launcherProjection, _ bool) {
		send(update.project, update.bound)
	})
}

func pollLauncherUpdates(ctx context.Context, target launcherTarget, p paths, host service, slots chan struct{}, refresh <-chan *launcherRefresh, send func(launcherProjection, bool)) {
	reader := launcherReader{root: target.root, generation: target.generation,
		runs: filepath.Join(p.data, "runs"), host: host, temporary: target.temporary, feed: follow.NewObservedFeed(target.receipts)}
	reader.onBound = func(bound *launcherSource, entry follow.Entry) bool {
		key, ok := target.check(ctx, bound)
		if ok {
			notice := launcher.Project{Root: target.root, Name: filepath.Base(target.root), Host: target.host, Temporary: target.temporary, Status: "chat"}
			send(launcherProjection{notice, bound, entry, reader.receipts}, false)
		}
		// Without permission to inspect the root, stop before client logs.
		return ok || key != ""
	}
	read := func(stale *launcherRefresh) launcher.Project {
		reader.sessions = target.sessions
		var prior *launcherSource
		if stale != nil && target.generation == "" {
			// A queued request can outlive its grant or task. Preserve the
			// original exclusion even if that key has since been rebound.
			key, ok := target.check(ctx, stale.bound)
			if !ok && key == "" {
				return reader.empty("chat")
			}
			if keys, reduced := stale.bound.survivors(ctx, cmp.Or(stale.dropped, key), stale.entry); reduced {
				prior, reader.sessions = stale.bound, keys
			}
		}
		for {
			if _, ok := target.check(ctx, nil); !ok {
				break
			}
			if prior != nil {
				// A failed retry cannot use the previous graph as an offline
				// fallback. An empty peer set cannot start a new selection.
				if len(reader.sessions) == 0 {
					break
				}
				reader.empty("chat")
			}
			project := reader.readSelection(ctx, prior)
			key, ok := target.check(ctx, reader.source)
			if ok && reader.changed.ReceiptSource == "" {
				return project
			}
			if !ok && key == "" || target.generation != "" {
				break
			}
			keys, reduced := reader.source.survivors(ctx, key, reader.changed)
			if !reduced {
				break
			}
			prior, reader.sessions = reader.source, keys
		}
		return reader.empty("chat")
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		var stale *launcherRefresh
		select {
		case <-ctx.Done():
			return
		case stale = <-refresh:
		case <-timer.C:
		}
		select {
		case <-ctx.Done():
			return
		case slots <- struct{}{}:
		}
		// A timer may have won the select or waited for a slot while a
		// refresh was queued. Prefer the narrowed read in either case.
		if stale == nil {
			select {
			case stale = <-refresh:
			default:
			}
		}
		project := read(stale)
		<-slots
		if ctx.Err() != nil {
			return
		}
		// A historical graph can report a different host from today's conversation.
		project.Host = target.host
		if reader.entry.Host == "pi" || reader.entry.Host == "opencode" {
			project.Host = reader.entry.Host
		}
		project.Temporary = target.temporary
		if target.host == "" {
			project.Status = "managed"
		}
		if project.Status != "active" {
			reader.source = nil
		}
		send(launcherProjection{project, reader.source, reader.entry, reader.receipts}, stale != nil)
		timer.Reset(launcherInterval)
	}
}
