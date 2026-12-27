//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
)

func TestReceiptFactsAcrossClients(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_main", "alpha")
	oc := p.bind(t, "opencode_alt", "alpha")
	p.visit(pi, "2.1", "succeeded", "", 0)
	p.visit(oc, "2.2", "succeeded", "red", 1)
	bindings := func(keys ...string) Entry {
		t.Helper()
		e, ok := p.feed.LiveBindings(p.root, keys)["opencode_alt"]
		if !ok || e.Receipt != "review-red" || e.ReceiptSource == "" {
			t.Fatal("missing latest observation", e)
		}
		return e
	}
	all := bindings("pi_main", "opencode_alt")
	only := bindings("opencode_alt")
	p.add(oc)
	if !p.feed.ReceiptsCurrent(t.Context(), p.root, all) {
		t.Fatal("ordinary heartbeat invalidated current visits")
	}
	p.visit(pi, "2.3", "failed", "", 0)
	p.add(oc)
	if next := bindings("pi_main", "opencode_alt"); next.ReceiptSource != all.ReceiptSource {
		t.Fatal("progress changed a stable run identifier")
	}
	if p.feed.ReceiptsCurrent(t.Context(), p.root, all) {
		t.Error("accepted stale status for an earlier source")
	}
	if !p.feed.ReceiptsCurrent(t.Context(), p.root, only, "opencode_alt") {
		t.Fatal("another client's result invalidated a scoped read")
	}
}

func TestReceiptBatchCurrent(t *testing.T) {
	p := newReceiptProject(t)
	pi := p.bind(t, "pi_main", "alpha")
	oc := p.bind(t, "opencode_alt", "beta")
	p.visit(pi, "2.1", "succeeded", "", 0)
	p.visit(oc, "2.2", "succeeded", "red", 1)
	entries, rows, err := p.feed.Read(p.root)
	if err != nil || len(entries) != 2 || len(rows) != 2 {
		t.Fatal("missing sources", err)
	}
	raw, _ := json.Marshal(entries)
	for _, e := range entries {
		if e.ReceiptVersion == "" || strings.Contains(string(raw), e.ReceiptVersion) {
			t.Fatal("missing or exposed private revision")
		}
	}
	reads := 0
	f := NewObservedFeed(receiptReaderFunc(func(ctx context.Context, root string) (receipts.Window, error) {
		reads++
		return p.read(ctx, root)
	}))
	if !f.ReceiptsCurrentBatch(t.Context(), p.root, []Entry{{ID: "ordinary"}}) || reads != 0 {
		t.Fatal("ordinary tasks opened a receipt source", reads)
	}
	p.add(pi)
	if !f.ReceiptsCurrentBatch(t.Context(), p.root, entries) || reads != 1 {
		t.Fatal("did not validate both tasks from one window", reads)
	}
	stop := oc
	stop.Kind = "stop"
	p.add(stop)
	if f.ReceiptsCurrentBatch(t.Context(), p.root, entries) || reads != 2 {
		t.Fatal("accepted stopped source or rescanned worktree", reads)
	}
}
