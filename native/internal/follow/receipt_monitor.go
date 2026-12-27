//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

// MonitorReceipts limits a publication check to the pointers contributing
// to one projection. Registered jobs can include receipts from clients that
// did not select the task, even when there is no live navigation owner.
type MonitorReceipts struct {
	keys      []string
	confirmed map[string]pointerVersion
}

func (m *MonitorReceipts) add(b *receiptMatch) {
	m.keys = append(m.keys, b.key)
	if b.version.pending.info != nil {
		if m.confirmed == nil {
			m.confirmed = make(map[string]pointerVersion)
		}
		m.confirmed[b.key] = b.version
	}
}

// Current reuses only a shared, already verified window. The worker owns
// all CLI calls. Replaying the selected facts also checks clock expiry,
// clipped visits and new runs on otherwise identical session keys.
func (m MonitorReceipts) Current(ctx context.Context, source ReceiptSource, root string, e Entry, owners []ObservedBinding) bool {
	if e.ReceiptSource == "" {
		return ctx.Err() == nil && !slices.ContainsFunc(owners, func(b ObservedBinding) bool { return b.run != "" })
	}
	cache, ok := source.(interface{ Cached() receipts.Cached })
	if !ok || len(m.keys) == 0 {
		return false
	}
	query := receiptQuery{only: m.keys, live: true, recheck: true, monitor: &m}
	matches := query.read(ctx, cache.Cached(), root)
	now := []Entry{{Ref: e.Ref, Status: e.Status}}
	bindings := mergeReceipts(now, map[string]int{e.Generation: 0}, nil, matches)
	if ctx.Err() != nil || e.ReceiptSource != now[0].ReceiptSource || e.ReceiptVersion != now[0].ReceiptVersion {
		return false
	}
	// The post-log read may have narrowed the projection after the early
	// binding notification. Never keep a withdrawn private owner alongside it.
	if len(bindings) != len(m.keys) {
		for _, owner := range owners {
			if owner.run != "" && !slices.ContainsFunc(bindings, func(b taskBinding) bool { return b.observedBinding() == owner }) {
				return false
			}
		}
	}
	return true
}

// A pending update already confirmed by the CLI may be reused only while
// both that exact marker and the confirmed pointer are unchanged.
func (m MonitorReceipts) unconfirmed(b receiptMatch) bool {
	v, ok := m.confirmed[b.key]
	return !ok || !v.pending.same(b.version.pending) || !v.receiptStamp.same(b.version.receiptStamp) ||
		v.digest != b.version.digest
}
