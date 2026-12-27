//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"os"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

func (s receiptScope) sessionStamp() receiptStamp {
	dir, err := s.spec.OpenRoot(receiptSessions)
	if err != nil {
		return receiptStamp{}
	}
	defer dir.Close()
	f, err := dir.Open(".")
	if err != nil {
		return receiptStamp{}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(info, s.sessions) {
		return receiptStamp{}
	}
	return receiptStamp{info, evidence.WorkflowFileChangeTime(f, info)}
}

// File times can disprove continuity, never establish it. A pointer older
// than a previous run's bound observation predates the new explicit bind.
// A newer change needs fresh evidence even if the writer restored the mtime.
func consistentBinding(stamp, folder receiptStamp, stream receipts.Stream) bool {
	last := stream.Updated
	if stream.BoundAt.After(last) {
		last = stream.BoundAt
	}
	modified := stamp.info.ModTime()
	if modified.Before(stream.PriorBoundAt) || modified.After(last) || stamp.changed == 0 || stamp.changed > last.UnixNano() {
		return false
	}
	// Moving a whole sessions directory changes its metadata but leaves
	// its entries untouched. Normal writes by a peer also update mtime.
	return folder.changed != 0 && (folder.changed <= last.UnixNano() || folder.info.ModTime().After(last))
}

type bindingObserver interface {
	CheckBindings(context.Context, string, receipts.Window, map[string]receipts.Binding) map[string]bool
}

func (s receiptScope) checkBindings(ctx context.Context, source ReceiptSource, root string, w receipts.Window, matches []receiptMatch) {
	if !slices.ContainsFunc(matches, func(m receiptMatch) bool { return m.stream.Active }) {
		return
	}
	folder := s.sessionStamp()
	observer, tracked := source.(bindingObserver)
	pointers := make(map[string]receipts.Binding)
	for i := range matches {
		m := &matches[i]
		if !m.stream.Active {
			continue
		}
		id := m.pointer.Binding
		if !consistentBinding(m.version.receiptStamp, folder, m.stream) {
			id = ""
		}
		if tracked {
			pointers[m.stream.Session] = receipts.Binding{Run: m.stream.Run, ID: id}
		}
		if id == "" {
			m.stream = receipts.Stream{Status: "changed"}
		}
	}
	if !tracked {
		return
	}
	accepted := observer.CheckBindings(ctx, root, w, pointers)
	for i := range matches {
		m := &matches[i]
		if m.stream.Active && !accepted[m.stream.Session] {
			m.stream = receipts.Stream{Status: "changed"}
		}
	}
}
