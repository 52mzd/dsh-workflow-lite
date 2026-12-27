//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// Keep the same sample as the CLI's docs/workflow-receipts/v1.json.
func contractWindows(t *testing.T) (Window, Window, time.Time) {
	t.Helper()
	raw, err := os.ReadFile("testdata/v1.json")
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != "0b9c02b29fc27a407a7a8120eb806602319112f2d9d1df3f5ea881c9ffbc186f" {
		t.Fatal("workflow receipt fixture differs from core")
	}
	var v struct {
		Snapshot Window `json:"snapshot"`
		Delta    Window `json:"delta"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v.Snapshot, v.Delta, v.Delta.Events[len(v.Delta.Events)-1].At
}

func TestReceiptWindowMerge(t *testing.T) {
	first, delta, now := contractWindows(t)
	a, err := merge(Window{}, first, now)
	if err != nil || len(a.Events) != 5 {
		t.Fatalf("snapshot %d %v", len(a.Events), err)
	}
	full, err := merge(a, delta, now)
	if err != nil || len(full.Events) != 22 || full.Events[15].Verdict != "red" || full.Events[18].Verdict != "green" {
		t.Fatalf("merge %d %v", len(full.Events), err)
	}
	replay, err := merge(full, delta, now)
	if err != nil || !slices.Equal(full.Events, replay.Events) {
		t.Fatal("replayed delta changed history", err)
	}
	clipped := delta
	clipped.First = 20
	clipped.Events = []Event{}
	suffix, err := merge(full, clipped, now)
	if err != nil || len(suffix.Events) != 3 || suffix.Events[0].Seq != 20 {
		t.Fatal("empty delta did not truncate", err)
	}
	if _, err := merge(suffix, delta, now); !errors.Is(err, ErrInvalid) {
		t.Fatal("resurrected clipped events")
	}
	first.Epoch = strings.Repeat("X", 26)
	replaced, err := merge(full, first, now)
	if err != nil || !slices.Equal(replaced.Events, first.Events) {
		t.Fatal("new epoch retained old records", err)
	}
}

func TestReceiptWindowRejectsBadDelta(t *testing.T) {
	first, delta, now := contractWindows(t)
	for name, change := range map[string]func(*Window){
		"worktree":          func(w *Window) { w.Worktree = w.Repo },
		"repo":              func(w *Window) { w.Repo = w.Worktree },
		"epoch":             func(w *Window) { w.Epoch = strings.Repeat("Z", 26) },
		"unknown":           func(w *Window) { w.Schema = 2 },
		"gap":               func(w *Window) { w.Events = w.Events[1:] },
		"reverse":           func(w *Window) { slices.Reverse(w.Events) },
		"rollback":          func(w *Window) { w.First = 1; w.Seq = 4; w.Reset = true; w.Events = first.Events[:4] },
		"reused seq":        func(w *Window) { w.Events[0].Seq = 5 },
		"overflow":          func(w *Window) { w.Seq = ^uint64(0) },
		"future":            func(w *Window) { w.Events[len(w.Events)-1].At = now.Add(time.Minute) },
		"out-of-order time": func(w *Window) { w.Events[1].At = w.Events[0].At.Add(-time.Nanosecond) },
		"unknown event":     func(w *Window) { w.Events[0].Kind = "success" },
		"invalid source":    func(w *Window) { w.Events[0].Source = "ledger" },
		"raw session":       func(w *Window) { w.Events[0].Session = "history" },
		"ref":               func(w *Window) { w.Events[0].TaskRef = ".specrune/tasks/../other" },
		"ttl":               func(w *Window) { w.Events[0].ExpiresAt = now.Add(48 * time.Hour) },
		"action":            func(w *Window) { w.Events[0].Action = "approve" },
		"step":              func(w *Window) { w.Events[0].Step = "forged" },
		"verdict":           func(w *Window) { w.Events[10].Verdict = "done" },
		"long":              func(w *Window) { w.Events = make([]Event, 257) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := delta
			bad.Events = slices.Clone(delta.Events)
			change(&bad)
			win, err := merge(first, bad, now)
			if !errors.Is(err, ErrInvalid) || len(win.Events) != 0 {
				t.Fatal("unexpected acceptance", err)
			}
		})
	}
}

func TestFullWindowExpiryAndClipping(t *testing.T) {
	first, _, now := contractWindows(t)
	// 256 events fit. The next notification drops precisely the oldest one.
	first.Seq = maxEvents
	sample := first.Events[0]
	first.Events = nil
	for i := range maxEvents {
		e := sample
		e.Seq = uint64(i + 1)
		e.At = now.Add(-retention + time.Duration(i)*time.Second)
		first.Events = append(first.Events, e)
	}
	win, err := merge(Window{}, first, now.Add(-time.Second))
	if err != nil || len(win.Events) != 256 {
		t.Fatal("bounded snapshot", err)
	}
	suffix := first
	suffix.Reset = false
	suffix.First = 2
	suffix.Seq++
	sample.Seq, sample.At = suffix.Seq, now
	suffix.Events = []Event{sample}
	win, err = merge(win, suffix, now)
	if err != nil || len(win.Events) != 256 || win.Events[0].Seq != 2 || win.Events[255].Seq != 257 {
		t.Fatal("bounded increment", err)
	}
	trimmed := win.visible(now.Add(2 * time.Second))
	if trimmed.First != 4 || len(trimmed.Events) != 254 {
		t.Fatal("clock trim", trimmed.First)
	}
	expired := trimmed.visible(now.Add(retention))
	if expired.First != expired.Seq+1 || len(expired.Events) != 0 {
		t.Fatal("expired without notifications")
	}
}

func TestEmptyReceiptWindow(t *testing.T) {
	first, _, now := contractWindows(t)
	first.Epoch, first.Seq, first.Events = "", 0, []Event{}
	if w, err := merge(Window{}, first, now); err != nil || w.First != 1 {
		t.Fatal("empty initial window", err)
	}
}
