//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
)

// A native turn ends independently of both the task pointer and its peer's
// receipt stream. The native step remains available in registered history.
func TestReceiptRingNativeTurn(t *testing.T) {
	for _, peer := range []string{"pi", "opencode"} {
		for _, native := range []string{"codex", "dsh"} {
			for _, first := range []string{"task", "list"} {
				t.Run(peer+"/"+native+"/"+first, func(t *testing.T) {
					ws, win := receiptProject(t, peer)
					turn := ringNativeTurn(t, ws.path, native)
					w := receiptHostWindow(t, ws, &receiptStub{read: func(context.Context, string) (receipts.Window, error) { return win, nil }})
					r := w.newRingReader()
					defer r.receipts.Close()
					runs := t.TempDir()
					read := func(q string, dest any) {
						t.Helper()
						scope := r.scope(ws, w.ringRegistry(), runs)
						if q != `{"route":"live"}` {
							scope.Active = func(context.Context) []ring.Target { t.Fatal("history triggered discovery"); return nil }
						}
						reply, err := r.service.Read(t.Context(), scope, []byte(q))
						raw, _ := json.Marshal(reply)
						if err != nil || json.Unmarshal(raw, dest) != nil {
							t.Fatalf("read %s: %v", q, err)
						}
					}
					type card struct {
						ID, Root string
						Live     bool
						Hosts    []string
					}
					var live struct{ Items []card }
					read(`{"route":"live"}`, &live)
					if len(live.Items) != 1 || len(live.Items[0].Hosts) != 2 {
						t.Fatal("missing pair", live)
					}
					item := live.Items[0]
					task := func(want bool, visits int) {
						t.Helper()
						var detail struct {
							card
							Current string
							Visits  []struct{ Host, ID string }
						}
						read(fmt.Sprintf(`{"route":"task","id":%q}`, item.ID), &detail)
						if len(detail.Visits) != visits || detail.Visits[visits-1].Host != native || detail.Visits[visits-1].ID != "2.3" {
							t.Fatal("lost history", detail)
						}
						if detail.Live != want || want && detail.Current != "2.3" || !want && detail.Current != "" {
							t.Errorf("task want live=%t, got %+v", want, detail)
						}
					}
					list := func(want bool) {
						t.Helper()
						var rows []card
						read(fmt.Sprintf(`{"route":"list","root":%q}`, item.Root), &rows)
						if len(rows) != 1 || rows[0].ID != item.ID || rows[0].Live != want {
							t.Errorf("list want live=%t, got %+v", want, rows)
						}
					}
					task(true, 2)
					turn(false, 2) // another turn ended
					stopPeer := func() {
						stop := win.Events[0]
						win.Seq++
						stop.Seq, stop.At, stop.Source, stop.Kind = win.Seq, time.Now().UTC(), "host", "stop"
						win.Events = append(win.Events, stop)
					}
					if first == "task" {
						stopPeer()
						task(true, 1)
						turn(false, 1)
						task(false, 1)
					} else {
						turn(false, 1)
						list(true)
						task(true, 2)
						stopPeer()
						list(false)
					}
					// A later turn needs its own discovery, even on the same session.
					turn(true, 3)
					task(false, 1)
					list(false)
					read(`{"route":"live"}`, &live)
					task(true, 1)
				})
			}
		}
	}
}

func ringNativeTurn(t *testing.T, root, host string) func(bool, int) {
	t.Helper()
	bindingFile(t, filepath.Join(root, ".specrune/.runtime/sessions", host+"_worker.json"), `{"current_task":"demo"}`)
	at := time.Now().UTC().Add(time.Millisecond)
	stamp := at.Format(time.RFC3339Nano)
	path := filepath.Join(os.Getenv("CODEX_HOME"), "sessions/rollout-2026-12-20T03-00-00-worker.jsonl")
	log := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"worker","cwd":%q}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"task_started","turn_id":"1"}}
{"type":"event_msg","timestamp":%q,"payload":{"type":"item_completed","item":{"type":"CommandExecution","status":"completed","exit_code":0,"cwd":%q,"command":["/bin/zsh","-lc","specrune context --mode phase --step 2.3"]}}}
`, root, stamp, stamp, "file://"+root)
	if host == "dsh" {
		path = filepath.Join(os.Getenv("DSH_HOME"), "sessions", evidence.DSHProjectKey(root), "session-worker/session.v4.jsonl")
		log = fmt.Sprintf(`{"type":"session","id":"session-worker","cwd":%q,"version":4}
{"type":"turn/start","time":%d,"data":{"turn":1}}
{"type":"tool/call","time":%d,"data":{"turn":1,"step":1,"callId":"a","name":"bash","arguments":{"command":"specrune context --mode phase --step 2.3"}}}
{"type":"tool/result","time":%d,"data":{"turn":1,"step":1,"message":{"role":"tool","toolCallId":"a"}}}
`, root, at.UnixMilli(), at.UnixMilli(), at.UnixMilli())
	}
	bindingFile(t, path, log)
	return func(start bool, turn int) {
		t.Helper()
		codex, dsh := "task_complete", "turn/end"
		if start {
			codex, dsh = "task_started", "turn/start"
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if host == "dsh" {
			_, err = fmt.Fprintf(f, `{"type":%q,"time":%d,"data":{"turn":%d}}`+"\n", dsh, time.Now().UnixMilli(), turn)
		} else {
			_, err = fmt.Fprintf(f, `{"type":"event_msg","timestamp":%q,"payload":{"type":%q,"turn_id":"%d"}}`+"\n", time.Now().UTC().Format(time.RFC3339Nano), codex, turn)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// A revision can change twice during the same poll. Keep the original
// registered history ID, but never publish the intermediate projection.
func TestRingTaskRefreshDuringProjection(t *testing.T) {
	for _, change := range []string{"completion", "before-projection", "stop", "surviving-peer", "native-end", "legacy-task"} {
		t.Run(change, func(t *testing.T) {
			hosts := []string{"pi"}
			if change == "surviving-peer" {
				hosts = append(hosts, "opencode")
			} else if change == "native-end" {
				hosts = nil
			}
			ws, full := receiptProject(t, hosts...)
			win := full
			completing := change == "completion" || change == "before-projection" || change == "legacy-task"
			if completing {
				win.Seq, win.Events = 2, full.Events[:2]
			}
			var turn func(bool, int)
			if change == "native-end" {
				turn = ringNativeTurn(t, ws.path, "codex")
			}
			w := clientHarness(t).window
			defer w.Close()
			h := &receiptProjection{}
			h.result = []byte(`{"steps":[{"id":"2.1","title":"before"}],"canvas":{}}`)
			reads := 0
			armed := false
			w.host, w.receipts = h, &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				if armed && change == "before-projection" {
					reads++
					if reads == 2 {
						win = full
					}
				}
				return win, nil
			}}
			w.useWorkspace(ws)
			r := w.newRingReader()
			defer r.receipts.Close()
			scope := r.scope(ws, w.ringRegistry(), t.TempDir())
			read := func(q string, dest any) {
				t.Helper()
				v, err := r.service.Read(t.Context(), scope, []byte(q))
				raw, _ := json.Marshal(v)
				if err != nil || json.Unmarshal(raw, dest) != nil {
					t.Fatal(q, err, string(raw))
				}
			}
			var live struct{ Items []struct{ ID string } }
			read(`{"route":"live"}`, &live)
			if len(live.Items) != 1 {
				t.Fatal("missing live selection", live)
			}
			scope.Active = func(context.Context) []ring.Target { t.Fatal("history triggered discovery"); return nil }
			id := live.Items[0].ID
			refresh := fmt.Sprintf(`{"route":"task-refresh","id":%q}`, id)
			task := fmt.Sprintf(`{"route":"task","id":%q}`, id)
			if completing {
				read(task, new(any))
				win.Seq, win.Events = 3, full.Events[:3]
			}
			armed = true
			projected := false
			h.onCall = func() {
				projected = true
				h.onCall = nil
				switch change {
				case "completion", "legacy-task":
					win = full
				case "stop", "surviving-peer":
					stopReceipt(&win)
					// The new stop follows both hosts' events. Reusing the
					// first binding's timestamp would invalidate the window.
					win.Events[len(win.Events)-1].At = time.Now().UTC()
					if change == "surviving-peer" {
						streams := receipts.Streams(win, time.Now())
						if len(streams) != 2 || !slices.ContainsFunc(streams, func(s receipts.Stream) bool {
							return s.Host == "opencode" && s.Active && len(s.Visits) == 1
						}) {
							t.Fatal("expected a valid OpenCode receipt after Pi stopped")
						}
					}
				case "native-end":
					turn(false, 1)
				}
			}
			if change == "legacy-task" {
				if v, err := r.service.Read(t.Context(), scope, []byte(task)); err == nil || v != nil || !projected {
					t.Fatalf("legacy task must reject a stale snapshot: %v, %v", v, err)
				}
			} else {
				var first ring.TaskRefresh
				read(refresh, &first)
				if change == "before-projection" && (reads < 2 || projected) || change != "before-projection" && !projected {
					t.Fatal("missed the in-flight change", reads, projected)
				}
				if first.State != "unavailable" || first.Task != nil {
					t.Fatalf("same authorized task changed during %s: want unavailable without data, got %+v", change, first)
				}
			}
			armed, h.onCall = false, nil
			h.result = []byte(`{"steps":[{"id":"2.1","title":"after"}],"canvas":{}}`)
			var next ring.TaskRefresh
			read(refresh, &next)
			if next.State != "ready" || next.Task == nil || next.Task.ID != id || len(next.Task.Steps) != 1 ||
				next.Task.Steps[0].Title != "after" || next.Task.Live != (completing || change == "surviving-peer") ||
				change == "surviving-peer" && strings.Join(next.Task.Hosts, ",") != "opencode" {
				data, _ := json.Marshal(next)
				t.Fatalf("same ID %s failed to recover with a fresh projection: %s", id, data)
			}
			if change == "surviving-peer" && (len(h.last.Sessions) != 1 || h.last.Sessions[0].Host != "opencode") ||
				completing && (len(h.last.Sessions) != 1 || h.last.Sessions[0].Host != "pi") ||
				change == "stop" && len(h.last.Sessions) != 0 {
				t.Fatal("recovered projection used obsolete receipt contributors")
			}
		})
	}
}

// A slow projection must not publish an expired selection or revoke the
// project's history. Restoring the pointer cannot rediscover the turn.
func TestRingNativeTurnDuringProjection(t *testing.T) {
	for _, change := range []string{"unbind", "switch", "restart", "unrelated"} {
		t.Run(change, func(t *testing.T) {
			ws, win := receiptProject(t)
			turn := ringNativeTurn(t, ws.path, "codex")
			pointer := filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_worker.json")
			w := clientHarness(t).window
			defer w.Close()
			h := &receiptProjection{}
			h.result = []byte(`{"current":"2.3","steps":[],"visits":[],"owners":[],"canvas":{}}`)
			w.host, w.receipts = h, &receiptStub{read: func(context.Context, string) (receipts.Window, error) { return win, nil }}
			w.useWorkspace(ws)
			reader := w.newRingReader()
			defer reader.receipts.Close()
			scope := reader.scope(ws, w.ringRegistry(), t.TempDir())
			result, err := reader.service.Read(t.Context(), scope, []byte(`{"route":"live"}`))
			data, _ := json.Marshal(result)
			var live struct{ Items []struct{ ID string } }
			if err != nil || json.Unmarshal(data, &live) != nil || len(live.Items) != 1 {
				t.Fatal("missing initial selection", err)
			}
			scope.Active = func(context.Context) []ring.Target { t.Fatal("history triggered discovery"); return nil }
			h.onCall = func() {
				h.onCall = nil
				switch change {
				case "unbind":
					bindingFile(t, pointer, "{}")
				case "switch":
					bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/other/task.json"), bindingTask)
					bindingFile(t, pointer, `{"current_task":"other"}`)
				case "restart":
					turn(false, 1)
					turn(true, 1)
				case "unrelated":
					turn(false, 2)
				}
			}
			task := []byte(fmt.Sprintf(`{"route":"task","id":%q}`, live.Items[0].ID))
			for i := range 2 {
				if i == 1 && (change == "unbind" || change == "switch") {
					bindingFile(t, pointer, `{"current_task":"demo"}`)
				}
				result, err := reader.service.Read(t.Context(), scope, task)
				if h.onCall != nil {
					t.Fatal("did not project")
				}
				kept := change == "unrelated"
				if i == 0 && !kept && err != nil {
					continue
				}
				data, _ := json.Marshal(result)
				var detail struct {
					Live    bool
					Current string
				}
				if err != nil || json.Unmarshal(data, &detail) != nil || detail.Live != kept || !kept && detail.Current != "" {
					t.Errorf("read %d want live=%t, got %+v, %v", i, kept, detail, err)
				}
			}
		})
	}
}

// The receipt for demo stays live while the native owner of a different
// task changes its binding between catalog lookup and list publication.
func TestRingNativeBindingDuringList(t *testing.T) {
	for name, target := range map[string]string{"switch": "demo", "unbind": "", "same": "other"} {
		t.Run(name, func(t *testing.T) {
			ws, win := receiptProject(t, "pi")
			bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/other/task.json"), `{"title":"Other","status":"in_progress"}`)
			ringNativeTurn(t, ws.path, "codex")
			pointer := filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_worker.json")
			bind := func(name string) {
				bindingFile(t, pointer, fmt.Sprintf(`{"current_task":%q}`, name))
			}
			bind("other")
			reads := 0
			listing := false
			w := receiptHostWindow(t, ws, &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				if listing {
					reads++
					if reads == 2 {
						bind(target)
					}
				}
				return win, nil
			}})
			reader := w.newRingReader()
			defer reader.receipts.Close()
			scope := reader.scope(ws, w.ringRegistry(), t.TempDir())
			read := func(query string, dest any) {
				t.Helper()
				reply, err := reader.service.Read(t.Context(), scope, []byte(query))
				raw, _ := json.Marshal(reply)
				if err != nil || json.Unmarshal(raw, dest) != nil {
					t.Fatalf("read %s: %v", query, err)
				}
			}
			type card struct {
				ID, Root, Title string
				Live            bool
			}
			var live struct{ Items []card }
			read(`{"route":"live"}`, &live)
			if len(live.Items) != 2 {
				t.Fatal("need two active tasks", live)
			}
			scope.Active = func(context.Context) []ring.Target { t.Fatal("history triggered discovery"); return nil }
			listing = true
			for i := range 2 {
				if i == 1 {
					bind("other") // a retired owner cannot return without discovery
				}
				var rows []card
				read(fmt.Sprintf(`{"route":"list","root":%q}`, live.Items[0].Root), &rows)
				if reads < 2 || len(rows) != 2 {
					t.Fatalf("receipt checks=%d, rows=%+v", reads, rows)
				}
				for _, row := range rows {
					if row.Live != (row.Title == "Relay" || target == "other") {
						t.Errorf("list %d after rebinding to %q: %+v", i, target, rows)
					}
				}
			}
		})
	}
}

// Discovery scans native turns before it loads the project catalog. A turn
// that ends in between cannot be attributed to a later task or ordinary chat.
func TestRingNativeTurnDuringLive(t *testing.T) {
	for _, change := range []string{"stop", "stop-switch", "switch", "chat", "temporary", "monitor", "peer", "relay"} {
		t.Run(change, func(t *testing.T) {
			ws, win := receiptProject(t, "pi")
			turn := ringNativeTurn(t, ws.path, "codex")
			pointer := filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_worker.json")
			bindingFile(t, filepath.Join(ws.path, ".specrune/tasks/other/task.json"), bindingTask)
			bindingFile(t, pointer, `{"current_task":"other"}`)
			if change == "chat" {
				bindingFile(t, pointer, "{}")
			}
			if change == "peer" {
				ringNativeTurn(t, ws.path, "dsh")
			}
			if change == "relay" {
				t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
				const id = "12345678-1234-1234-1234-123456789abc"
				at := time.Now().UTC().Format(time.RFC3339Nano)
				folder := "--" + strings.NewReplacer("/", "-", ":", "-").Replace(strings.TrimPrefix(filepath.ToSlash(ws.path), "/")) + "--"
				file := filepath.Join(os.Getenv("PI_CODING_AGENT_DIR"), "sessions", folder, "turn_"+id+".jsonl")
				bindingFile(t, file, fmt.Sprintf(`{"type":"session","version":3,"id":%q,"cwd":%q,"timestamp":%q}
{"type":"message","id":"1","timestamp":%q,"message":{"role":"user"}}
`, id, ws.path, at, at))
			}
			reads := 0
			w := receiptHostWindow(t, ws, &receiptStub{read: func(context.Context, string) (receipts.Window, error) {
				reads++
				if reads == 2 {
					if change != "switch" {
						turn(false, 1)
					}
					if change == "switch" || change == "stop-switch" {
						bindingFile(t, pointer, `{"current_task":"demo"}`)
					}
					if change == "chat" {
						stopReceipt(&win)
					}
				}
				return win, nil
			}})
			reader := w.newRingReader()
			defer reader.receipts.Close()
			reg := w.ringRegistry()
			if change == "temporary" || change == "peer" || change == "relay" {
				reg.roots = nil
				ws = &workspace{}
			} else if change == "monitor" {
				ws = &workspace{}
			}
			scope := reader.scope(ws, reg, t.TempDir())
			v, err := reader.service.Read(t.Context(), scope, []byte(`{"route":"live"}`))
			raw, _ := json.Marshal(v)
			var live struct {
				Items []struct{ Hosts []string }
				Chats []struct{ Hosts []string }
			}
			if err != nil || reads < 2 || json.Unmarshal(raw, &live) != nil {
				t.Fatalf("live receipt reads=%d, err=%v", reads, err)
			}
			if change == "chat" || change == "temporary" {
				if len(live.Items)+len(live.Chats) != 0 {
					t.Error("ended turn kept a chat or temporary preview alive", live)
				}
				return
			}
			want := "pi"
			if change == "switch" {
				want = "codex,pi"
			} else if change == "peer" {
				want = "dsh,pi"
			}
			if len(live.Items) != 1 || len(live.Chats) != 0 || strings.Join(live.Items[0].Hosts, ",") != want {
				t.Errorf("want only %s after discovery, got %+v", want, live)
			}
		})
	}
}

// Later worktrees can delay publication of the first project's selection.
// A retired contributor must not hide its peers or keep a stale task alive.
func TestRingLiveAcrossProjects(t *testing.T) {
	for change, want := range map[string]string{
		"same": "codex,opencode,pi", "stop": "codex,opencode", "unbind": "codex,opencode",
		"recreate": "opencode", "disable": "opencode",
	} {
		t.Run(change, func(t *testing.T) {
			first, a := receiptProject(t, "pi")
			second, b := receiptProject(t, "opencode")
			ringNativeTurn(t, first.path, "codex")
			reads := 0
			w := receiptHostWindow(t, first, &receiptStub{read: func(_ context.Context, path string) (receipts.Window, error) {
				if path == first.path {
					return a, nil
				}
				if path != second.path {
					panic("unselected project")
				}
				reads++
				if reads == 2 {
					switch change {
					case "stop":
						stopReceipt(&a)
					case "unbind":
						bindingFile(t, filepath.Join(first.path, ".specrune/.runtime/sessions/pi_session-private.json"), "{}")
					case "disable":
						bindingFile(t, filepath.Join(first.path, ".specrune-disabled"), "disabled")
					case "recreate":
						dir := filepath.Join(first.path, ".specrune/tasks/demo")
						if err := os.Rename(dir, dir+".old"); err != nil {
							t.Fatal(err)
						}
						bindingFile(t, filepath.Join(dir, "task.json"), bindingTask)
					}
				}
				return b, nil
			}})
			reader := w.newRingReader()
			defer reader.receipts.Close()
			reg := w.ringRegistry()
			reg.roots = []string{first.path, second.path}
			scope := reader.scope(first, reg, t.TempDir())
			reply, err := reader.service.Read(t.Context(), scope, []byte(`{"route":"live"}`))
			raw, _ := json.Marshal(reply)
			var live struct {
				Items []struct {
					Live  bool
					Hosts []string
				}
			}
			if err != nil || reads < 2 || json.Unmarshal(raw, &live) != nil {
				t.Fatalf("live receipt reads=%d, err=%v", reads, err)
			}
			var hosts []string
			for _, item := range live.Items {
				if !item.Live {
					t.Fatal("inactive task in live result")
				}
				hosts = append(hosts, item.Hosts...)
			}
			slices.Sort(hosts)
			if strings.Join(hosts, ",") != want {
				t.Errorf("want %s, got %v", want, hosts)
			}
		})
	}
}

// The last receipt read can outlive the grant on any of the scene's routes.
func TestRingTaskRefreshRevokedDuringFinalReceipt(t *testing.T) {
	for _, route := range []string{"task-refresh", "task", "workflow", "chat", "task-docs"} {
		t.Run(route, func(t *testing.T) { checkRingFinalReceipt(t, route, "remove") })
	}
	for _, change := range []string{"remove-and-stop", "replace-task", "replace-spec"} {
		t.Run(change, func(t *testing.T) { checkRingFinalReceipt(t, "task", change) })
	}
}

func checkRingFinalReceipt(t *testing.T, route, change string) {
	ws, win := receiptProject(t, "pi")
	registry := projects.New(t.TempDir())
	if _, err := registry.Scan(t.Context(), ws.path, false); err != nil {
		t.Fatal(err)
	}
	armed, projected, revoked := false, false, false
	reads := 0
	h := &receiptProjection{onCall: func() { projected = true }}
	h.result = []byte(`{"steps":[{"id":"2.1"}],"canvas":{}}`)
	if route == "chat" {
		ringNativeTurn(t, ws.path, "codex")
		h.result = []byte(fmt.Sprintf(`{"steps":[{"id":"2.3"}],"visits":[{"id":"2.3","at":%d}],"owners":["codex_worker"],"canvas":{}}`, time.Now().UnixMilli()))
	}
	spec := filepath.Join(ws.path, ".specrune")
	task := filepath.Join(spec, "tasks/demo")
	var restore func()
	source := &receiptStub{read: func(ctx context.Context, root string) (receipts.Window, error) {
		if armed && !revoked {
			reads++
			// Documents have no projection. Their second read follows
			// the initial catalog and the document lookup.
			if projected || route == "task-docs" && reads == 2 {
				revoked = true
				switch change {
				case "replace-task", "replace-spec":
					target := task
					if change == "replace-spec" {
						target = spec
					}
					rename := func(from, to string) {
						t.Helper()
						if err := os.Rename(from, to); err != nil {
							t.Fatal(err)
						}
					}
					saved := filepath.Join(root, "saved")
					rename(target, saved)
					bindingFile(t, filepath.Join(task, "task.json"), bindingTask)
					restore = func() {
						rename(target, filepath.Join(root, "replacement"))
						rename(saved, target)
					}
				default:
					if err := registry.Remove(ctx, root); err != nil {
						t.Fatal(err)
					}
					if change == "remove-and-stop" {
						stopReceipt(&win)
					}
					restore = func() {
						if _, err := registry.Scan(t.Context(), root, false); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
		return win, nil
	}}
	db := ring.NewObserved(h, registry, source)
	read := func(req string) []byte {
		t.Helper()
		v, err := db.Read(t.Context(), ring.Scope{}, []byte(req))
		if err != nil {
			t.Fatal(req, err)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	first := func(req string) string {
		t.Helper()
		var rows []struct{ ID string }
		if json.Unmarshal(read(req), &rows) != nil || len(rows) != 1 || rows[0].ID == "" {
			t.Fatal("missing registered identity", req)
		}
		return rows[0].ID
	}
	root := first(`{"route":"roots"}`)
	id := first(fmt.Sprintf(`{"route":"list","root":%q}`, root))
	var visit string
	if route == "chat" {
		var detail struct{ Visits []struct{ Token string } }
		if json.Unmarshal(read(fmt.Sprintf(`{"route":"task","id":%q}`, id)), &detail) != nil ||
			len(detail.Visits) != 1 || detail.Visits[0].Token == "" {
			t.Fatal("missing selected visit")
		}
		visit = detail.Visits[0].Token
		bindingFile(t, filepath.Join(task, "prd.md"), "force a fresh projection")
	}
	armed, projected = true, false
	req := fmt.Sprintf(`{"route":%q,"id":%q,"root":%q,"visit":%q}`, route, id, root, visit)
	got, err := db.Read(t.Context(), ring.Scope{}, []byte(req))
	if !revoked || route == "task-docs" && projected {
		t.Fatal("did not reach the last receipt check")
	}
	if route == "task-refresh" {
		raw, _ := json.Marshal(got)
		if err != nil || string(raw) != `{"state":"missing"}` {
			t.Errorf("published a revoked projection: %s, %v", raw, err)
		}
	} else if err == nil || got != nil {
		t.Errorf("published a revoked %s response: %T, %v", route, got, err)
	}
	restore()
	if string(read(fmt.Sprintf(`{"route":"task-refresh","id":%q}`, id))) != `{"state":"missing"}` {
		t.Fatal("restoring the project revived the old selection")
	}
}
