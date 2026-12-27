//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func TestConfirmSessionsRequiresSameObservation(t *testing.T) {
	for _, change := range []string{"revoked", "signal"} {
		t.Run(change, func(t *testing.T) {
			root, first, _ := projectFixture(t)
			for i := range first.Events {
				if first.Events[i].Host == "pi" {
					first.Events[i].Session = evidence.WorkflowHash("pi_main")
				}
			}
			simulateCLI(t, root, frameFor(t, first))
			var calls atomic.Int32
			started := make(chan struct{})
			r := New(func(ctx context.Context) (string, error) {
				if calls.Add(1) == 1 {
					return os.Executable()
				}
				close(started)
				<-ctx.Done()
				return "", ctx.Err()
			})
			defer r.Close()
			w, err := r.Read(t.Context(), root)
			if err != nil {
				t.Fatal(err)
			}
			refs := map[string]string{"pi_main": w.Events[0].TaskRef}
			older := w
			older.Seq--
			if len(r.ConfirmSessions(t.Context(), root, older, refs)) != 0 || calls.Load() != 1 {
				t.Fatal("queried an obsolete window")
			}
			if change == "signal" {
				simulateCLI(t, root, "changed")
				if len(r.ConfirmSessions(t.Context(), root, w, refs)) != 0 || calls.Load() != 1 {
					t.Fatal("queried a replaced signal")
				}
				return
			}
			done := make(chan map[string]bool, 1)
			go func() { done <- r.ConfirmSessions(t.Context(), root, w, refs) }()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("confirmation did not start")
			}
			r.Forget(root)
			select {
			case confirmed := <-done:
				if len(confirmed) != 0 || len(r.ConfirmSessions(t.Context(), root, w, refs)) != 0 || calls.Load() != 2 {
					t.Fatal("forgotten project resumed confirmation")
				}
			case <-time.After(time.Second):
				t.Fatal("confirmation outlived its observation")
			}
		})
	}
}

func TestCurrentRequiresExactSession(t *testing.T) {
	const reply = `{"taskRef":".specrune/tasks/a","source":"session:pi_session-main","contextKey":"pi_session-main","stale":false}`
	matches := func(raw string) bool {
		return matchesCurrent([]byte(raw), "pi_session-main", ".specrune/tasks/a")
	}
	if !matches(reply) {
		t.Fatal("rejected exact current session")
	}
	for _, invalid := range []string{
		strings.Replace(reply, "session:", "other:", 1),
		strings.ReplaceAll(reply, "pi_session-main", "pi_main"),
		strings.Replace(reply, "tasks/a", "tasks/A", 1),
		strings.Replace(reply, "false", "true", 1),
		strings.Replace(reply, `"stale":false`, `"stale":true,"stale":false`, 1),
		reply + "{}",
	} {
		if matches(invalid) {
			t.Fatal("accepted a stale, ambiguous or mismatched CLI response")
		}
	}
}
