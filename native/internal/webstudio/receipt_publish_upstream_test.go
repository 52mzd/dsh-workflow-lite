//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type delayedReceiptResponse struct {
	service
	after func(json.RawMessage)
}

func (h *delayedReceiptResponse) Call(ctx context.Context, req upstream.Request) (json.RawMessage, error) {
	raw, err := h.service.Call(ctx, req)
	if err == nil {
		h.after(raw)
	}
	return raw, err
}

func TestStudioReceiptRealLateStop(t *testing.T) {
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	ws, win := receiptProject(t, "pi")
	ws.feed = follow.NewObservedFeed(&receiptStub{read: func(context.Context, string) (receipts.Window, error) { return win, nil }})
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	host, err := upstream.Start("node", script, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	count := func(raw json.RawMessage) int {
		var response struct {
			OK    bool
			Value struct{ Instances []struct{ ID string } }
		}
		if json.Unmarshal(raw, &response) != nil || !response.OK {
			t.Fatal("invalid run/list response")
		}
		return len(response.Value.Instances)
	}
	calls := 0
	h := &delayedReceiptResponse{service: host, after: func(raw json.RawMessage) {
		calls++
		if count(raw) != 1 {
			t.Fatal("expected one projected run")
		}
		stopReceipt(&win)
	}}
	req := upstream.Request{Method: "rpc", Target: []byte(`{"channel":"/api","endpoint":"workflow-lite/run/list"}`), Args: []byte(`{}`)}
	if raw, err := ws.request(t.Context(), h, req); calls != 1 || err == nil || len(raw) != 0 {
		t.Error("run/list published a stopped instance or replayed the request", calls, err)
	}
	if raw, err := ws.request(t.Context(), host, req); err != nil || count(raw) != 0 {
		t.Fatal("stale instance persisted on refresh", err)
	}
}
