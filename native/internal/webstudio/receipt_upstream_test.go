//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Exercise the actual helper both ways. The visit owner is a private handle,
// and the renderer has no authority to turn that handle into a chat lookup.
func TestReceiptVisitsThroughWorkflowHost(t *testing.T) {
	for _, host := range []string{"pi", "opencode"} {
		t.Run(host, func(t *testing.T) {
			ws, window := receiptProject(t, host)
			observer := &receiptStub{read: func(context.Context, string) (receipts.Window, error) { return window, nil }}
			checkReceiptVisit(t, ws, observer, host)
		})
	}
}

func receiptHostWindow(t *testing.T, ws *workspace, observer receiptObserver) *Window {
	t.Helper()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	w := clientHarness(t).window
	h, err := upstream.Start("node", script, w.data)
	if err != nil {
		t.Fatal(err)
	}
	w.host, w.receipts = h, observer
	w.useWorkspace(ws)
	t.Cleanup(w.Close)
	return w
}

func checkReceiptVisit(t *testing.T, ws *workspace, observer receiptObserver, host string) {
	t.Helper()
	w := receiptHostWindow(t, ws, observer)
	reg := w.ringRegistry()
	targets := reg.discover(t.Context(), nil, reg.receiptRoots(nil))
	if len(targets) != 1 || targets[0].host != host {
		t.Fatal("no active monitor target", targets)
	}
	r := launcherReader{root: ws.path, runs: t.TempDir(), host: w.host, sessions: targets[0].sessions,
		feed: follow.NewObservedFeed(targets[0].receipts)}
	p := r.read(t.Context())
	if p.Status != "active" || len(p.RecentMeta) == 0 || p.RecentMeta[0].Host != host || p.Recent[0].ID != "2.1" {
		t.Fatal("missing monitor visit or owner", p.Status, p.Issue, p.Recent, p.RecentMeta)
	}
	reader := w.newRingReader()
	scope := reader.scope(ws, reg, r.runs)
	read := func(query string, dest any) {
		t.Helper()
		v, err := reader.service.Read(t.Context(), scope, []byte(query))
		raw, _ := json.Marshal(v)
		if err != nil || strings.Contains(string(raw), ws.path) || strings.Contains(string(raw), host+"_") || json.Unmarshal(raw, dest) != nil {
			t.Fatalf("unexpected ring response %s: %v", raw, err)
		}
	}
	var live struct {
		Items []struct {
			ID    string
			Hosts []string
		}
	}
	read(`{"route":"live"}`, &live)
	if len(live.Items) != 1 || !slices.Equal(live.Items[0].Hosts, []string{host}) {
		t.Fatal("missing ring owner", live)
	}
	var task struct {
		Visits []struct{ ID, Host, Token string }
	}
	read(fmt.Sprintf(`{"route":"task","id":%q}`, live.Items[0].ID), &task)
	if len(task.Visits) == 0 || task.Visits[0].Host != host || task.Visits[0].ID != "2.1" || task.Visits[0].Token == "" {
		t.Fatal("missing ring visit", task)
	}
	var chat struct {
		Messages []any
		Note     string
	}
	read(fmt.Sprintf(`{"route":"chat","id":%q,"visit":%q}`, live.Items[0].ID, task.Visits[0].Token), &chat)
	if len(chat.Messages) != 0 || !strings.Contains(chat.Note, "只读") {
		t.Fatal("receipt requested a dialogue", chat)
	}
}

// Registered history can recheck the last live selection, never discover a
// new one. Exercise both request orders, including a warm projection.
func TestReceiptRingSurvivingPeer(t *testing.T) {
	for stopped, first := range []string{"task", "list"} {
		t.Run(first, func(t *testing.T) {
			ws, win := receiptProject(t, "pi", "opencode")
			win.Events[6].Step, win.Events[7].Step = "2.3", "2.3"
			w := receiptHostWindow(t, ws, &receiptStub{read: func(context.Context, string) (receipts.Window, error) { return win, nil }})
			reader := w.newRingReader()
			defer reader.receipts.Close()
			scope := reader.scope(ws, w.ringRegistry(), t.TempDir())
			read := func(query string, dest any) {
				t.Helper()
				v, err := reader.service.Read(t.Context(), scope, []byte(query))
				raw, _ := json.Marshal(v)
				if err != nil || json.Unmarshal(raw, dest) != nil || strings.Contains(string(raw), "session-private") {
					t.Fatalf("invalid ring response for %s: %v", query, err)
				}
			}
			type card struct {
				ID, Root string
				Live     bool
				Hosts    []string
			}
			var live struct{ Items []card }
			read(`{"route":"live"}`, &live)
			if len(live.Items) != 1 || !live.Items[0].Live || !slices.Equal(live.Items[0].Hosts, []string{"opencode", "pi"}) {
				t.Fatal("missing live pair", live)
			}
			scope.Active = func(context.Context) []ring.Target {
				t.Fatal("history triggered discovery")
				return nil
			}
			item := live.Items[0]
			type detail struct {
				card
				Current string
				Visits  []struct{ ID, Host string }
			}
			task := func() (d detail) {
				read(fmt.Sprintf(`{"route":"task","id":%q}`, item.ID), &d)
				return d
			}
			list := func() card {
				var rows []card
				read(fmt.Sprintf(`{"route":"list","root":%q}`, item.Root), &rows)
				if len(rows) != 1 || rows[0].ID != item.ID {
					t.Fatal("lost registered task", rows)
				}
				return rows[0]
			}
			if d := task(); !d.Live || d.Current != "2.3" || len(d.Visits) != 2 {
				t.Fatal("missing initial steps", d)
			}
			stop := win.Events[4*stopped]
			win.Seq++
			stop.Seq, stop.At, stop.Source, stop.Kind = win.Seq, time.Now().UTC(), "host", "stop"
			win.Events = append(win.Events, stop)
			peer := win.Events[4*(1-stopped)+3]
			checkTask := func() {
				t.Helper()
				d := task()
				if !d.Live || d.Current != peer.Step || !slices.Equal(d.Hosts, []string{peer.Host}) ||
					len(d.Visits) != 1 || d.Visits[0].Host != peer.Host || d.Visits[0].ID != peer.Step {
					t.Errorf("lost surviving %s step %s in detail: %+v", peer.Host, peer.Step, d)
				}
			}
			if first == "task" {
				checkTask()
			}
			if row := list(); !row.Live || !slices.Equal(row.Hosts, []string{peer.Host}) {
				t.Errorf("lost surviving %s in list: %+v", peer.Host, row)
			}
			checkTask()
			checkTask()

			// A new run on the same session cannot inherit the live grant.
			for i := range win.Events {
				if win.Events[i].Session == peer.Session {
					win.Events[i].Run = evidence.WorkflowHash("replacement")
				}
			}
			if d := task(); d.Live || d.Current != "" || len(d.Visits) != 1 || list().Live || task().Live {
				t.Error("replacement must remain history until discovered", d)
			}
		})
	}
}
