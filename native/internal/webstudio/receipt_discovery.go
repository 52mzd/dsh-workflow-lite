//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

// A relay identifier alone is not an independently observed chat. Only the
// clients covered by ActivityReader can introduce roots before workflow.read.
func independentChat(chat evidence.Activity) bool {
	if !filepath.IsAbs(chat.Cwd) || !client.Lookup(chat.Host).Workflow && !chat.NativeRelay() {
		return false
	}
	_, err := follow.ObservedKey(chat.Host, chat.Session)
	return err == nil
}

// A receipt cannot grant access to its own project. Start with the explicit
// monitor list and the same live, locally identified chats as the monitor.
// No parent search on a saved shortcut and no scan of a new client home.
func (reg launcherRegistry) receiptRoots(chats []evidence.Activity) map[string]bool {
	if reg.receipts == nil {
		return nil
	}
	roots := make(map[string]bool, len(reg.roots))
	for _, root := range reg.roots {
		if filepath.IsAbs(root) && filepath.Clean(root) == root && filepath.Dir(root) != root {
			roots[root] = true
		}
	}
	if !reg.registeredOnly {
		for _, chat := range chats {
			if independentChat(chat) {
				root := launcherRoot(filepath.Clean(chat.Cwd), roots)
				roots[root] = true
			}
		}
	}
	return roots
}

// Refresh one subscription from the independently authorized roots, even if
// the last activity has gone away and there is nothing left to discover.
func selectReceipts(ctx context.Context, source receiptObserver, roots map[string]bool, history map[string]os.FileInfo) {
	if source == nil {
		return
	}
	selected := make(map[string]os.FileInfo, len(roots)+len(history))
	for path := range roots {
		selected[path] = nil
	}
	maps.Copy(selected, history)
	source.Select(ctx, selected)
}

// Bound simultaneous cold reads even on a large registry. Discovery never
// contributes to the next pass's input or writes to the shortcut list.
func (reg launcherRegistry) discover(ctx context.Context, chats []evidence.Activity, roots map[string]bool) []launcherTarget {
	if ctx.Err() != nil {
		return nil
	}
	if len(roots) == 0 {
		return activeTargets(reg, chats)
	}
	paths := make([]string, 0, len(roots))
	for root := range roots {
		paths = append(paths, root)
	}
	extra := make([][]evidence.Activity, len(paths))
	var group sync.WaitGroup
	workers := min(3, len(paths))
	for start := range workers {
		group.Go(func() {
			for i := start; i < len(paths) && ctx.Err() == nil; i += workers {
				extra[i] = follow.ReceiptActivity(ctx, reg.receipts, paths[i])
			}
		})
	}
	group.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return activeTargets(reg, chats, extra...)
}

// A change in permissions must be able to interrupt even the first CLI call.
// A canceled scan owns its result channel, so a late result is unreachable.
type receiptDiscovery struct {
	parent, source receiptObserver
	cancel         context.CancelFunc
	done           <-chan []launcherTarget
}

func (d *receiptDiscovery) start(ctx context.Context, reg launcherRegistry, chats []evidence.Activity, roots map[string]bool) {
	if d.parent != reg.receipts {
		d.release(nil)
		d.parent = reg.receipts
		if d.parent != nil {
			d.source = d.parent.Subscribe()
		}
	} else if d.cancel != nil {
		d.cancel()
	}
	reg.receipts = d.source
	scan, cancel := context.WithCancel(ctx)
	done := make(chan []launcherTarget, 1)
	d.cancel, d.done = cancel, done
	go func() {
		selectReceipts(scan, reg.receipts, roots, nil)
		done <- reg.discover(scan, chats, roots)
	}()
}

func (d *receiptDiscovery) release(retain map[string]bool) {
	if d.cancel != nil {
		d.cancel()
	}
	if d.source != nil {
		if retain != nil {
			selectReceipts(context.Background(), d.source, retain, nil)
			return
		}
		d.source.Close()
	}
	*d = receiptDiscovery{}
}
