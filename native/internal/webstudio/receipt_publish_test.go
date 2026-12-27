//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

func stopReceipt(window *receipts.Window) {
	stop := window.Events[0]
	window.Seq++
	stop.Seq, stop.Source, stop.Kind = window.Seq, "host", "stop"
	window.Events = append(window.Events, stop)
}

func TestStudioReceiptPublication(t *testing.T) {
	for _, test := range []struct {
		name, target string
		write        bool
	}{
		{"stop", `"run/list"`, false},
		{"rebind", `{"channel":"/api","endpoint":"workflow-lite/graph/load"}`, false},
		{"disabled", `"workflow-lite/run/latest"`, false},
		{"revoke", `{"channel":"/api","endpoint":"run/load"}`, false},
		{"write", `{"channel":"/api","endpoint":"workflow-lite/run/bind"}`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ws, win := receiptProject(t, "pi")
			ws.life, ws.stop = context.WithCancel(t.Context())
			defer ws.stop()
			ws.feed = follow.NewObservedFeed(&receiptStub{read: func(context.Context, string) (receipts.Window, error) { return win, nil }})
			calls := 0
			h := &receiptProjection{onCall: func() {
				calls++
				switch test.name {
				case "rebind":
					for i := range win.Events {
						win.Events[i].Run = evidence.WorkflowHash("new-run")
					}
				case "disabled":
					bindingFile(t, filepath.Join(ws.path, ".specrune-disabled"), "")
				case "revoke":
					ws.stop()
				default:
					stopReceipt(&win)
				}
			}}
			h.result = []byte(`{"ok":true,"value":{"id":"before"}}`)
			raw, err := ws.request(t.Context(), h, upstream.Request{Method: "rpc", Target: []byte(test.target)})
			if calls != 1 || len(h.last.Sessions) != 1 {
				t.Fatal("unexpected request count or missing source", calls, len(h.last.Sessions))
			}
			if test.write {
				if err != nil || string(raw) != string(h.result) {
					t.Fatal("lost acknowledgement of completed action", err)
				}
			} else if err == nil || len(raw) != 0 {
				t.Fatal("published a revoked workspace projection", string(raw), err)
			}
		})
	}
}

// The latest visit and binding survive when the first attempt is clipped.
func clipFirstVisit(window *receipts.Window) func() {
	begin, end, active := window.Events[2], window.Events[3], window.Events[1]
	begin.Seq, end.Seq, end.BeginSeq, active.Seq = 5, 6, 5, 7
	begin.Operation = strings.Repeat("9", 32)
	end.Operation = begin.Operation
	begin.Step, end.Step = "2.3", "2.3"
	window.Events = append(window.Events, begin, end, active)
	window.Seq = active.Seq
	return func() {
		window.First, window.Events = 5, window.Events[4:]
	}
}

func TestReceiptClippedBeforePublication(t *testing.T) {
	for _, view := range []string{"studio", "monitor", "monitor-cache", "ring", "ring-cache"} {
		t.Run(view, func(t *testing.T) {
			ws, win := receiptProject(t, "pi")
			clip := clipFirstVisit(&win)
			reads, clipAfter := 0, 0
			obs := &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				got := win
				reads++
				if reads == clipAfter {
					clip()
				}
				return got, nil
			}}
			h := &receiptProjection{}
			h.result = []byte(`{"current":"2.3","steps":[{"id":"2.1"},{"id":"2.3"}],"visits":[],"owners":[],"canvas":{}}`)
			w := clientHarness(t).window
			w.host, w.receipts = h, obs
			w.useWorkspace(ws)
			defer w.Close()
			feed := follow.NewObservedFeed(obs)
			switch view {
			case "studio":
				h.onCall = clip
				raw, err := ws.request(t.Context(), h, upstream.Request{Method: "rpc", Target: []byte(`"graph/list"`)})
				if err == nil || len(raw) != 0 {
					t.Error("studio published clipped history")
				}
			case "monitor", "monitor-cache":
				r := launcherReader{root: ws.path, feed: feed, runs: t.TempDir(), host: h, sessions: []string{"pi_session-private"}}
				if view == "monitor-cache" {
					if p := r.read(t.Context()); p.Status != "active" || len(p.Steps) != 2 {
						t.Fatal("failed to prime monitor")
					}
					// Change after obtaining the final feed snapshot, before the cache hit.
					clipAfter = reads + 2
				} else {
					h.onCall = clip
				}
				if p := r.read(t.Context()); p.Status == "active" || len(p.Steps) != 0 {
					t.Error("monitor published clipped history")
				}
			case "ring", "ring-cache":
				reader := w.newRingReader()
				scope := reader.scope(ws, w.ringRegistry(), t.TempDir())
				data, err := reader.service.Read(t.Context(), scope, []byte(`{"route":"live"}`))
				var list struct{ Items []struct{ ID string } }
				raw, _ := json.Marshal(data)
				if err != nil || json.Unmarshal(raw, &list) != nil || len(list.Items) != 1 {
					t.Fatal("missing active task", err)
				}
				q := []byte(fmt.Sprintf(`{"route":"task","id":%q}`, list.Items[0].ID))
				if view == "ring-cache" {
					if _, err := reader.service.Read(t.Context(), scope, q); err != nil {
						t.Fatal(err)
					}
					// Entry lookup, navigation and final feed snapshot.
					clipAfter = reads + 3
				} else {
					h.onCall = clip
				}
				if value, err := reader.service.Read(t.Context(), scope, q); err == nil || value != nil {
					t.Error("ring published clipped history")
				}
			}
			if win.First != 5 || len(h.last.Sessions) != 1 || !strings.Contains(string(h.last.Sessions[0].External), "2.1") {
				t.Fatal("fixture did not overlap projection with clipping")
			}
			_, rows, err := feed.Read(ws.path)
			if err != nil || len(rows) != 1 || strings.Contains(string(rows[0].External), "2.1") || !strings.Contains(string(rows[0].External), "2.3") {
				t.Fatal("clipping lost the surviving visit", err)
			}
		})
	}
}

func TestMonitorReceiptOffline(t *testing.T) {
	ws, win := receiptProject(t, "opencode")
	obs := &receiptStub{read: func(context.Context, string) (receipts.Window, error) { return win, nil }}
	h := &receiptProjection{}
	h.result = []byte(`{"steps":[{"id":"2.1"}],"current":"2.1"}`)
	r := launcherReader{root: ws.path, runs: t.TempDir(), host: h, sessions: []string{"opencode_session-private"}, feed: follow.NewObservedFeed(obs)}
	if p := r.read(t.Context()); p.Status != "active" || p.Current != "2.1" {
		t.Fatal("failed to prime monitor", p.Status)
	}
	h.result = nil
	h.onCall = func() { stopReceipt(&win) }
	r.refresh = time.Time{}
	if p := r.read(t.Context()); p.Status != "offline" || len(p.Steps) != 0 || p.Current != "" || p.Ref != "" {
		t.Fatal("offline fallback retained revoked observations", p)
	}
}
