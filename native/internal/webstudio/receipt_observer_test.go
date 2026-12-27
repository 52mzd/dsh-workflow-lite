//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type receiptStub struct {
	mu        sync.Mutex
	read      func(context.Context, string) (receipts.Window, error)
	forgotten []string
	closed    bool
}

func (r *receiptStub) Read(ctx context.Context, root string) (receipts.Window, error) {
	return r.read(ctx, root)
}
func (r *receiptStub) Forget(root string) { r.forgotten = append(r.forgotten, root) }
func (r *receiptStub) Close()             { r.closed = true }

type stubSubscription struct {
	*receiptStub
	selected map[string]os.FileInfo
}

func (r *receiptStub) Subscribe() receipts.Observer                   { return &stubSubscription{receiptStub: r} }
func (r *receiptStub) Select(context.Context, map[string]os.FileInfo) {}
func (r *stubSubscription) Select(ctx context.Context, roots map[string]os.FileInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	for root := range r.selected {
		if _, ok := roots[root]; !ok {
			r.Forget(root)
		}
	}
	r.selected = roots
}
func (r *stubSubscription) Close() { r.Select(context.Background(), nil) }

func receiptProject(t *testing.T, hosts ...string) (*workspace, receipts.Window) {
	t.Helper()
	ws, entry := bindingProject(t)
	bindingFile(t, filepath.Join(ws.path, ".specrune/workflow.md"), launcherGuide)
	identity := func(path string) string {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		return evidence.WorkflowDirectoryID(f)
	}
	root, task := identity(ws.path), identity(filepath.Join(ws.path, entry.Ref))
	window := receipts.Window{Schema: 1, Repo: root, Worktree: root, First: 1, Reset: true, Epoch: "F7IHL6B2NDRJHUFLG2U3GR3MJM"}
	for _, host := range hosts {
		key := host + "_session-private"
		pointer, _ := json.Marshal(map[string]string{
			"platform": host, "current_task": entry.Ref, "context_key_hash": evidence.WorkflowHash(key),
			"workflow_task_hash": task, "workflow_binding_id": evidence.WorkflowHash("binding-" + key),
		})
		bindingFile(t, filepath.Join(ws.path, ".specrune/.runtime/sessions", key+".json"), string(pointer))
		at := time.Now().UTC()
		bind := receipts.Event{Source: "cli", Kind: "bind", At: at, Host: host, Session: evidence.WorkflowHash(key),
			TaskRef: entry.Ref, Run: evidence.WorkflowHash("run-" + key), Generation: evidence.WorkflowHash("task")}
		active, begin := bind, bind
		active.Source, active.Kind, active.ExpiresAt = "host", "active", at.Add(90*time.Second)
		begin.Source, begin.Kind, begin.ExpiresAt = "host", "begin", at.Add(30*time.Minute)
		begin.Step, begin.Action, begin.Attempt, begin.Operation = "2.1", "tool", 1, fmt.Sprintf("%032x", window.Seq+1)
		end := begin
		end.Kind, end.BeginSeq, end.Outcome, end.ExpiresAt = "end", window.Seq+3, "succeeded", time.Time{}
		for _, event := range []receipts.Event{bind, active, begin, end} {
			window.Seq++
			event.Seq = window.Seq
			window.Events = append(window.Events, event)
		}
	}
	return ws, window
}

type receiptProjection struct {
	capture
	onCall func()
}

func (h *receiptProjection) Call(ctx context.Context, req upstream.Request) (json.RawMessage, error) {
	if h.onCall != nil {
		h.onCall()
	}
	return h.capture.Call(ctx, req)
}

func TestStudioAndMonitorObserveOnlyLiveReceipts(t *testing.T) {
	for _, host := range []string{"pi", "opencode"} {
		t.Run(host, func(t *testing.T) {
			ws, window := receiptProject(t, host)
			observer := &receiptStub{read: func(ctx context.Context, root string) (receipts.Window, error) {
				if root != ws.path {
					t.Errorf("opened unrelated root %q", root)
				}
				return window, nil
			}}
			w := clientHarness(t).window
			w.receipts = observer
			w.useWorkspace(ws)
			defer w.Close()
			entries, rows, err := ws.snapshot()
			if err != nil || len(entries) != 1 || !entries[0].Active || entries[0].Host != host || entries[0].Receipt != "succeeded" || len(rows) != 1 || rows[0].Host != host {
				t.Fatal("workspace missed live receipt", entries, rows, err)
			}
			raw, _ := json.Marshal([]any{entries, rows})
			if strings.Contains(string(raw), "session-private") || strings.Contains(string(raw), entries[0].ReceiptSource) {
				t.Fatal("workspace exposed pointer data")
			}
			reg := w.ringRegistry()
			live := reg.discover(t.Context(), nil, reg.receiptRoots(nil))
			if len(live) != 1 || live[0].host != host || live[0].temporary || !slices.Equal(live[0].sessions, []string{host + "_session-private"}) {
				t.Fatal("missing active registered client", live)
			}
			h := &receiptProjection{}
			h.result = []byte(`{"current":"2.1","steps":[{"id":"2.1"}]}`)
			r := launcherReader{root: ws.path, runs: t.TempDir(), host: h, sessions: live[0].sessions, feed: follow.NewObservedFeed(live[0].receipts)}
			if project := r.read(t.Context()); project.Status != "active" || project.Task != "Relay" || len(h.last.Sessions) != 1 {
				t.Fatal("monitor lost receipt", project)
			}
			// The host may complete after a stop, even for a cached task.
			h.onCall = func() {
				stop := window.Events[0]
				window.Seq++
				stop.Seq, stop.Source, stop.Kind = window.Seq, "host", "stop"
				window.Events = append(window.Events, stop)
			}
			r.refresh = time.Time{}
			if project := r.read(t.Context()); project.Status != "chat" || project.Task != "" || project.Current != "" {
				t.Fatal("returned a late receipt", project)
			}
			if rows := reg.discover(t.Context(), nil, reg.receiptRoots(nil)); len(rows) != 0 {
				t.Fatal("stopped session remained visible", rows)
			}
		})
	}
}

func TestReceiptTemporaryScopeRequiresIndependentActivity(t *testing.T) {
	ws, window := receiptProject(t, "pi", "opencode")
	w := clientHarness(t).window
	defer w.Close()
	observer := &receiptStub{read: func(ctx context.Context, root string) (receipts.Window, error) {
		if root != ws.path {
			t.Errorf("opened unrelated root %q", root)
		}
		return window, nil
	}}
	h := &capture{result: []byte(`{"steps":[],"visits":[],"owners":[],"canvas":{}}`)}
	w.receipts, w.host = observer, h
	reader := w.newRingReader()
	reg := w.ringRegistry()
	scope := reader.scope(w.ws, reg, t.TempDir())
	query := func(q string, want bool) []byte {
		t.Helper()
		v, err := reader.service.Read(t.Context(), scope, []byte(q))
		data, _ := json.Marshal(v)
		if (err == nil) != want || strings.Contains(string(data), ws.path) || strings.Contains(string(data), "session-private") {
			t.Fatalf("request %s returned %s, %v", q, data, err)
		}
		return data
	}
	live := func() string {
		t.Helper()
		var list struct {
			Items []struct {
				ID    string
				Hosts []string
			}
		}
		if json.Unmarshal(query(`{"route":"live"}`, true), &list) != nil || len(list.Items) != 1 || !slices.Equal(list.Items[0].Hosts, []string{"opencode", "pi"}) {
			t.Fatal("missing temporary sources", list)
		}
		return list.Items[0].ID
	}
	if targets := scope.Active(t.Context()); len(targets) != 0 {
		t.Fatal("receipt independently registered a project", targets)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	log := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/owner.jsonl")
	start := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"owner","cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"one"}}
`, ws.path, now)
	bindingFile(t, log, start)
	id := live()
	task := fmt.Sprintf(`{"route":"task","id":%q}`, id)
	query(task, true)
	if len(h.last.Sessions) != 2 || len(w.grants) != 0 || len(w.recentProjects()) != 0 || w.ws.path != "" {
		t.Fatal("wrong scope or temporary preview persisted a grant")
	}
	// Only currently requested keys can contribute observations.
	r := launcherReader{root: ws.path, temporary: true, runs: filepath.Join(t.TempDir(), "runs"), host: h,
		sessions: []string{"pi_session-private"}, feed: follow.NewObservedFeed(observer)}
	bindingFile(t, r.runs, "must not read managed history")
	if p := r.read(t.Context()); p.Status != "active" || len(h.last.Sessions) != 1 || h.last.Sessions[0].Host != "pi" {
		t.Fatal("monitor widened live preview", p, h.last.Sessions)
	}
	// Same task and session keys, different run. The old ID must not
	// start referring to a new client after a rebind.
	for i := range window.Events {
		if window.Events[i].Host == "pi" {
			window.Events[i].Run = evidence.WorkflowHash("new-run")
		}
	}
	query(task, false)
	if current := live(); current == id {
		t.Fatal("rebound task retained temporary selection")
	} else {
		task = fmt.Sprintf(`{"route":"task","id":%q}`, current)
	}
	reg.registeredOnly = true
	scope = reader.scope(w.ws, reg, t.TempDir())
	query(task, false)
	reg.registeredOnly = false
	scope = reader.scope(w.ws, reg, t.TempDir())
	bindingFile(t, log, start+fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"task_complete","turn_id":"one"}}`+"\n", now))
	query(task, false)
	if targets := scope.Active(t.Context()); len(targets) != 0 {
		t.Fatal("receipts kept their own temporary grant alive")
	}
	if files, err := os.ReadDir(w.data); err != nil || len(files) != 0 {
		t.Fatal("preview wrote local state", files, err)
	}
}

func TestReceiptRevocationCancelsInFlightReaders(t *testing.T) {
	for _, operation := range []string{"switch", "close", "unregister", "registered-only"} {
		t.Run(operation, func(t *testing.T) {
			ws, window := receiptProject(t, "pi")
			w := clientHarness(t).window
			started, stopped := make(chan struct{}), make(chan struct{})
			obs := &receiptStub{read: func(ctx context.Context, root string) (receipts.Window, error) {
				close(started)
				<-ctx.Done()
				close(stopped)
				// A CLI can finish late despite cancellation.
				return window, nil
			}}
			w.receipts = obs
			await := func(ch <-chan struct{}) {
				t.Helper()
				select {
				case <-ch:
				case <-time.After(3 * time.Second):
					t.Fatal("receipt operation did not start or cancel")
				}
			}
			switch operation {
			case "switch", "close":
				w.useWorkspace(ws)
				done := make(chan struct{})
				go func() {
					defer close(done)
					if entries, err := ws.entries(); err == nil || len(entries) != 0 {
						t.Error("published a canceled workspace read", entries, err)
					}
				}()
				await(started)
				if operation == "switch" {
					next, err := openWorkspace(t.TempDir())
					if err != nil {
						t.Fatal(err)
					}
					w.useWorkspace(next)
				}
				w.Close()
				await(stopped)
				await(done)
			default:
				reg := launcherRegistry{receipts: obs, roots: []string{ws.path}}
				var chats []evidence.Activity
				if operation == "registered-only" {
					reg.roots = nil
					chats = []evidence.Activity{{Host: "dsh", Session: "live", Cwd: ws.path}}
				}
				var d receiptDiscovery
				d.start(t.Context(), reg, chats, reg.receiptRoots(chats))
				await(started)
				previous := d.done
				reg.roots, reg.registeredOnly = nil, true
				d.start(t.Context(), reg, chats, reg.receiptRoots(chats))
				await(stopped)
				if len(<-previous) != 0 || len(<-d.done) != 0 {
					t.Fatal("revoked scope reused a canceled result")
				}
				d.release(nil)
				w.Close()
			}
			if !obs.closed || operation != "close" && !slices.Equal(obs.forgotten, []string{ws.path}) {
				t.Fatal("reader not released", obs.closed, obs.forgotten)
			}
		})
	}
}

func TestReceiptDiscoveryCannotBroadenShortcut(t *testing.T) {
	ws, _ := receiptProject(t, "pi")
	child := filepath.Join(ws.path, "src")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	stub := &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
		t.Error("read from the parent of a shortcut")
		return receipts.Window{}, receipts.ErrMissing
	}}
	reg := launcherRegistry{roots: []string{child}, receipts: stub}
	chats := []evidence.Activity{{Host: "pi", Session: "unverified", Cwd: ws.path}, {Host: "dsh", Session: "invalid/key", Cwd: ws.path}}
	roots := reg.receiptRoots(chats)
	if len(roots) != 1 || !roots[child] {
		t.Fatal("unverified activity made a project readable", roots)
	}
	if live := reg.discover(t.Context(), chats, roots); len(live) != 0 {
		t.Fatal("shortcut expanded to parent", live)
	}
}

func TestReceiptRingDropsLateScopeResponse(t *testing.T) {
	ws, window := receiptProject(t, "pi")
	screen := clientHarness(t)
	w := screen.window
	defer w.Close()
	started := make(chan struct{})
	w.receipts = &receiptStub{read: func(ctx context.Context, root string) (receipts.Window, error) {
		close(started)
		<-ctx.Done()
		return window, nil
	}}
	w.useWorkspace(ws)
	var answered bool
	w.readRing([]byte(`{"route":"live"}`), func(v any, err error) {
		answered = true
		if v != nil || err == nil {
			t.Error("returned revoked ring response", v, err)
		}
	})
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("ring failed to start")
	}
	next, err := openWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.useWorkspace(next)
	screen.WaitUntil(3*time.Second, func() bool { return answered })
}

func TestReceiptLocalCLIOnly(t *testing.T) {
	ws, _ := receiptProject(t, "pi")
	p := paths{ui: filepath.Join(t.TempDir(), "studio"), data: t.TempDir()}
	observer := localReceipts(p)
	defer observer.Close()
	bindingFile(t, filepath.Join(ws.path, ".specrune/.runtime/workflow-v1.json"), "{}")
	t.Setenv("PATH", t.TempDir())
	if _, err := observer.Read(t.Context(), ws.path); err != receipts.ErrUnavailable {
		t.Fatal("missing app kit was not handled locally", err)
	}
}
