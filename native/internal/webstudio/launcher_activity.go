//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

const launcherInterval = 1200 * time.Millisecond

// Discovery may read the active task. Only explicit additions grant access
// through the main window or persist a project in the registry.
type launcherRegistry struct {
	roots                        []string
	registeredOnly               bool
	runRoot, generation, runHost string
	receipts                     receiptObserver
}

type launcherTarget struct {
	root, host, generation string
	sessions               []string
	turns                  evidence.NativeTurns
	temporary              bool
	activity               string
	activityAt             int64
	receipts               follow.ReceiptSource
}

func (t launcherTarget) same(other launcherTarget) bool {
	return t.activity == other.activity && t.sameSource(other)
}

func (t launcherTarget) sameSource(other launcherTarget) bool {
	return t.root == other.root && t.host == other.host && t.generation == other.generation &&
		t.temporary == other.temporary && slices.Equal(t.sessions, other.sessions) &&
		maps.EqualFunc(t.turns, other.turns, (*evidence.NativeTurn).Same)
}

func combinedHost(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" || a == b {
		return a
	}
	if (a == "both" || a == "codex" || a == "dsh") && (b == "both" || b == "codex" || b == "dsh") {
		return "both"
	}
	return "multiple"
}

// SpecRune hosts look up the nearest .specrune, including across
// nested Git checkouts. ReadLive still requires this exact session key.
func launcherRoot(cwd string, registered map[string]bool) string {
	fallback := ""
	for dir := cwd; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		if registered[dir] && fallback == "" {
			fallback = dir
		}
		if _, err := os.Lstat(filepath.Join(dir, ".specrune")); !os.IsNotExist(err) {
			return dir
		}
	}
	if fallback != "" {
		return fallback
	}
	return cwd
}

// Native Pi and OpenCode turns may introduce a root in receiptRoots.
// Only the per-root results of ReceiptActivity can select their sessions.
func activeTargets(reg launcherRegistry, chats []evidence.Activity, verified ...[]evidence.Activity) []launcherTarget {
	registered := make(map[string]bool, len(reg.roots))
	var order, extra []string
	for _, path := range reg.roots {
		root := filepath.Clean(path)
		if filepath.IsAbs(root) && !registered[root] {
			registered[root] = true
			order = append(order, root)
		}
	}
	targets := make(map[string]*launcherTarget)
	if registered[reg.runRoot] && reg.generation != "" {
		targets[reg.runRoot] = &launcherTarget{root: reg.runRoot, generation: reg.generation}
	}
	add := func(root string, a evidence.Activity) {
		key, err := follow.ObservedKey(a.Host, a.Session)
		if err != nil || !filepath.IsAbs(root) || reg.registeredOnly && !registered[root] {
			return
		}
		t := targets[root]
		if t == nil {
			t = &launcherTarget{root: root, temporary: !registered[root]}
			targets[root] = t
			if t.temporary {
				extra = append(extra, root)
			}
		}
		t.host = combinedHost(t.host, a.Host)
		t.sessions = append(t.sessions, key)
		// Other conversation events must not change the displayed
		// operation or claim a binding in this folder.
		if a.SpecRune != "" && (a.SpecRuneAt > t.activityAt || a.SpecRuneAt == t.activityAt && a.SpecRune > t.activity) {
			t.activity, t.activityAt = a.SpecRune, a.SpecRuneAt
		}
	}
	turns := make(map[string]evidence.NativeTurns)
	for _, chat := range chats {
		if !independentChat(chat) {
			continue
		}
		root := launcherRoot(filepath.Clean(chat.Cwd), registered)
		if chat.Turn != nil {
			if turns[root] == nil {
				turns[root] = make(evidence.NativeTurns)
			}
			key, _ := follow.ObservedKey(chat.Host, chat.Session)
			turns[root][key] = chat.Turn
		}
		if client.Lookup(chat.Host).Workflow {
			add(root, chat)
		}
	}
	for _, rows := range verified {
		for _, a := range rows {
			add(a.Cwd, a)
		}
	}
	// File writes don't move the selected row or restart existing readers.
	slices.Sort(extra)
	out := make([]launcherTarget, 0, len(targets))
	for _, root := range append(order, extra...) {
		if t := targets[root]; t != nil {
			slices.Sort(t.sessions)
			t.sessions = slices.Compact(t.sessions)
			t.receipts = reg.receipts
			t.turns = turns[root]
			out = append(out, *t)
		}
	}
	return out
}

func watchActiveLauncher(ctx context.Context, p paths, host service, changes <-chan launcherRegistry, reader *evidence.ActivityReader, publish func(launcherSnapshot)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	targets := make(chan []launcherTarget)
	go func() {
		defer close(targets)
		var reg launcherRegistry
		select {
		case <-ctx.Done():
			return
		case next, ok := <-changes:
			if !ok {
				return
			}
			reg = next
		}
		timer := time.NewTimer(0)
		defer timer.Stop()
		var chats []evidence.Activity
		var last []launcherTarget
		var discovery receiptDiscovery
		defer discovery.release(nil)
		send := func(current []launcherTarget) {
			if last != nil && slices.EqualFunc(last, current, launcherTarget.same) {
				return
			}
			select {
			case <-ctx.Done():
			case targets <- current:
				last = current
			}
		}
		start := func() {
			roots := reg.receiptRoots(chats)
			// Release temporary readers as soon as their independent
			// activity ends, before waiting for other projects' CLIs.
			if len(last) != 0 {
				send(slices.DeleteFunc(slices.Clone(last), func(t launcherTarget) bool {
					return t.temporary == slices.Contains(reg.roots, t.root) ||
						t.temporary && (reg.registeredOnly || reg.receipts != nil && !roots[t.root])
				}))
			}
			discovery.start(ctx, reg, chats, roots)
		}
		for {
			select {
			case <-ctx.Done():
				return
			case next, ok := <-changes:
				if !ok {
					return
				}
				timer.Stop()
				reg = next
				start()
			case <-timer.C:
				chats = reader.ScanTurns(ctx, time.Now())
				start()
			case current := <-discovery.done:
				send(current)
				timer.Reset(launcherInterval)
			}
		}
	}()
	watchLauncher(ctx, p, host, targets, publish)
}
