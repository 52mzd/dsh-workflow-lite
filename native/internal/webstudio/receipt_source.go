//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"os"
	"path/filepath"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

type receiptObserver = receipts.Observer

// A window shares one verified kit across task commands and observation.
// Neither an installer nor a CLI is needed just to open a project.
type studioTools struct {
	kit  *hostkit.Store
	node string
}

func newStudioTools(p paths) *studioTools {
	return &studioTools{kit: hostkit.New(filepath.Join(filepath.Dir(p.ui), "panel"), p.data), node: p.node}
}

func localReceipts(p paths) *receipts.Reader {
	return newStudioTools(p).receiptReader()
}

func (t *studioTools) receiptReader() *receipts.Reader {
	return receipts.New(func(ctx context.Context) (string, error) {
		cli, err := t.kit.ReceiptCLI(ctx)
		if err != nil || !filepath.IsAbs(cli) {
			return "", receipts.ErrUnavailable
		}
		return cli, nil
	})
}

// Only the selected workspace observes receipts. Opening a folder to check
// its identity, install clients or launch a managed job grants no access.
func (w *Window) useWorkspace(next *workspace) {
	if w.ws != nil {
		w.ws.goals.reset()
	}
	next.tools = w.tools
	var observer receiptObserver
	if w.ws != nil && w.ws.stop != nil {
		w.ws.stop()
		observer = w.ws.receipts
	}
	if w.receipts != nil && next.path != "" {
		if observer == nil {
			observer = w.receipts.Subscribe()
		}
		next.life, next.stop = context.WithCancel(w.cx.Context())
		observer.Select(next.life, map[string]os.FileInfo{next.path: next.identity})
		next.receipts = observer
		next.feed = follow.NewObservedFeed(observer)
	} else if observer != nil {
		observer.Close()
	}
	// Adopt the new spelling before retiring any overlapping ring grant.
	w.switchRingWorkspace(next)
	w.ws = next
}
