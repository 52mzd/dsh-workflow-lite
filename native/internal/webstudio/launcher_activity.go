//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
)

const launcherInterval = 1200 * time.Millisecond

// Discovery may read the active task. Only explicit additions grant access
// through the main window or persist a project in the registry.
type launcherRegistry struct {
	roots               []string
	registeredOnly      bool
	runRoot, generation string
}

type launcherTarget struct {
	root, host, generation string
	sessions               []string
	temporary              bool
}

func (t launcherTarget) same(other launcherTarget) bool {
	return t.root == other.root && t.host == other.host && t.generation == other.generation &&
		t.temporary == other.temporary && slices.Equal(t.sessions, other.sessions)
}

func combinedHost(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" || a == b {
		return a
	}
	return "both"
}

// Both SpecRune hosts look up the nearest .specrune, including across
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

func activeTargets(reg launcherRegistry, activity []evidence.Activity) []launcherTarget {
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
	for _, a := range activity {
		if !filepath.IsAbs(a.Cwd) || (a.Host != "dsh" && a.Host != "codex") {
			continue
		}
		root := launcherRoot(filepath.Clean(a.Cwd), registered)
		if reg.registeredOnly && !registered[root] {
			continue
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
		if key, err := follow.SessionKey(a.Host, a.Session); err == nil {
			t.sessions = append(t.sessions, key)
		}
	}
	// File writes don't move the selected row or restart existing readers.
	slices.Sort(extra)
	out := make([]launcherTarget, 0, len(targets))
	for _, root := range append(order, extra...) {
		if t := targets[root]; t != nil {
			slices.Sort(t.sessions)
			t.sessions = slices.Compact(t.sessions)
			out = append(out, *t)
		}
	}
	return out
}

func watchActiveLauncher(ctx context.Context, p paths, host service, changes <-chan launcherRegistry, publish func([]launcher.Project)) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	targets := make(chan []launcherTarget)
	go func() {
		defer close(targets)
		reader := evidence.NewActivityReader()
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
		for {
			select {
			case <-ctx.Done():
				return
			case next, ok := <-changes:
				if !ok {
					return
				}
				reg = next
			case <-timer.C:
				chats = reader.Scan(ctx, time.Now())
				timer.Reset(launcherInterval)
			}
			current := activeTargets(reg, chats)
			if last != nil && slices.EqualFunc(last, current, launcherTarget.same) {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case targets <- current:
				last = current
			}
		}
	}()
	watchLauncher(ctx, p, host, targets, publish)
}
