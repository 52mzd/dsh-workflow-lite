//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

type sessionConfirmer interface {
	ConfirmSessions(context.Context, string, receipts.Window, map[string]string) map[string]bool
}

type pointerVersion struct {
	receiptStamp
	pending     receiptStamp
	ref, digest string
}

// The marker is a signal only. SpecRune owns its format and recovery.
func pendingSignal(spec *os.Root) (receiptStamp, bool) {
	const name = receiptSessions + ".pending.json"
	if _, err := spec.Lstat(name); os.IsNotExist(err) {
		return receiptStamp{}, true
	}
	f, info := evidence.OpenRegular(spec, name)
	if f == nil {
		return receiptStamp{}, false
	}
	defer f.Close()
	return receiptStamp{info, evidence.WorkflowFileChangeTime(f, info)}, info.Size() <= 512<<10
}

func (a receiptStamp) same(b receiptStamp) bool {
	return a.changed == b.changed && sameVersion(a.info, b.info)
}

func sameVersion(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (s receiptScope) confirmed(ctx context.Context, source ReceiptSource, root string, w receipts.Window, matches []receiptMatch) []receiptMatch {
	refs := map[string]string{}
	for _, m := range matches {
		if m.stream.Active {
			refs[m.key] = m.version.ref
		}
	}
	if len(refs) == 0 {
		return matches
	}
	reader, ok := source.(sessionConfirmer)
	if !ok || !s.valid() {
		return nil
	}
	confirmed := reader.ConfirmSessions(ctx, root, w, refs)
	if ctx.Err() != nil || !s.valid() {
		return nil
	}
	live := map[string]bool{}
	for _, stream := range receipts.Streams(w, time.Now()) {
		live[stream.Session] = stream.Active
	}
	// The first session may have changed while the CLI was checking
	// another. Pin the same pointer bytes, file and task generation.
	return slices.DeleteFunc(matches, func(m receiptMatch) bool {
		if !m.stream.Active {
			return false
		}
		if !confirmed[m.key] || !live[m.stream.Session] {
			return true
		}
		data, stamp := readPrivateFile(s.spec, filepath.Join(receiptSessions, m.key+".json"), 64<<10)
		return !sameVersion(stamp.info, m.version.info) || stamp.changed != m.version.changed || evidence.WorkflowHash(string(data)) != m.version.digest ||
			pointerTask(s.spec, m.pointer, true) != m.generation
	})
}
