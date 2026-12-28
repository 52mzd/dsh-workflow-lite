//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

// Exercise the serialized response. The visible header belongs to a second
// client with a heartbeat but no steps throughout this sequence.
func TestStudioReceiptRevision(t *testing.T) {
	for _, pair := range [][2]string{{"pi", "opencode"}, {"opencode", "pi"}} {
		contributor, live := pair[0], pair[1]
		t.Run(contributor, func(t *testing.T) {
			ws, frame := receiptProject(t, contributor, live)
			frame.Events, frame.Seq = frame.Events[:6:6], 6
			c := clientHarness(t)
			w := c.window
			w.receipts = &receiptStub{read: func(context.Context, string) (receipts.Window, error) { return frame, nil }}
			w.useWorkspace(ws)
			defer w.Close()
			sample := func() uint64 {
				t.Helper()
				var raw []byte
				var failure error
				w.handle(web.Request{Cmd: "studio_state"}, func(value any, err error) {
					if err != nil {
						failure = err
						return
					}
					raw, failure = json.Marshal(value)
				})
				c.WaitUntil(3*time.Second, func() bool { return raw != nil || failure != nil })
				var response struct {
					Tasks []struct{ ReceiptRevision uint64 }
				}
				if failure != nil || json.Unmarshal(raw, &response) != nil || len(response.Tasks) != 1 || len(w.tasks) != 1 {
					t.Fatal("unexpected studio_state response", failure)
				}
				e := w.tasks[0]
				if !e.Active || e.Host != live || e.ReceiptHost != live || e.ReceiptStep != "" || e.ReceiptVersion == "" {
					t.Fatal("expected the surviving client with no steps")
				}
				for _, private := range []string{"session-private", e.ReceiptVersion, e.ReceiptSource, frame.Epoch, frame.Events[2].Operation, frame.Events[0].Session, frame.Events[0].Run} {
					if private != "" && bytes.Contains(raw, []byte(private)) {
						t.Fatal("exposed private receipt identity")
					}
				}
				return response.Tasks[0].ReceiptRevision
			}
			heartbeat := func() {
				event := frame.Events[5]
				frame.Seq++
				event.Seq, event.At = frame.Seq, time.Now().UTC()
				event.ExpiresAt = event.At.Add(90 * time.Second)
				frame.Events = append(frame.Events, event)
			}
			initial := sample()
			heartbeat()
			if sample() != initial {
				t.Fatal("heartbeat invalidated a stable graph")
			}

			// Another result in the same run changes only the secondary source.
			begin, end := frame.Events[2], frame.Events[3]
			begin.Seq, begin.At = frame.Seq+1, time.Now().UTC()
			begin.Step, begin.Operation, begin.ExpiresAt = "2.3", "00000000000000000000000000000009", begin.At.Add(30*time.Minute)
			end.Seq, end.At, end.BeginSeq, end.Step, end.Operation = begin.Seq+1, begin.At, begin.Seq, begin.Step, begin.Operation
			frame.Events, frame.Seq = append(frame.Events, begin, end), end.Seq
			heartbeat()
			changed := sample()
			if changed == initial {
				t.Error("studio_state ignored a new result from the secondary client")
			}
			before := w.tasks[0].ReceiptVersion
			stopReceipt(&frame)
			frame.Events[len(frame.Events)-1].At = time.Now().UTC()
			surviving := sample()
			if w.tasks[0].ReceiptVersion == before {
				t.Fatal("fixture did not withdraw the contributor")
			}
			if surviving == changed || surviving == initial || surviving == 0 {
				t.Fatal("studio_state reused the old revision after the only step contributor stopped")
			}
			heartbeat()
			if sample() != surviving {
				t.Fatal("unstable surviving source")
			}
		})
	}
}
