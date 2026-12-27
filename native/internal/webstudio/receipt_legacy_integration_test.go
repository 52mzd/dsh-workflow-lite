//go:build upstream && ((darwin && !ios) || (linux && !android))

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
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/receipts"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Observe the actual pointer while the native CLI is paused between commands.
// The final pointer alone would also match a switch that never succeeded.
func externalPointer(t *testing.T, root, host, task string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, ".specrune/.runtime/sessions", host+"_*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one %s pointer, got %d: %v", host, len(files), err)
	}
	raw, err := os.ReadFile(files[0])
	var pointer struct {
		Ref string `json:"current_task"`
	}
	if err != nil || json.Unmarshal(raw, &pointer) != nil || pointer.Ref != ".specrune/tasks/"+task {
		t.Fatalf("expected %s to be bound to %s", host, task)
	}
	return string(raw)
}

func assertStaticWorkspace(t *testing.T, ws *workspace, tasks int) {
	t.Helper()
	entries, rows, err := ws.snapshot()
	if err != nil || len(entries) != tasks {
		t.Fatalf("expected %d static tasks, got %d: %v", tasks, len(entries), err)
	}
	if len(rows) != 0 || slices.ContainsFunc(entries, func(e follow.Entry) bool {
		return e.Active || e.Host != "" || e.ReceiptSource != "" || e.ReceiptStep != ""
	}) {
		t.Errorf("native-only workspace selected a task or reported execution (%d rows)", len(rows))
	}
}

func assertIdleMonitor(t *testing.T, reader *launcherReader) {
	t.Helper()
	g := reader.read(t.Context())
	if g.Status != "chat" || g.Task != "" || g.Ref != "" || len(g.Recent) != 0 || len(g.Steps) != 0 || g.Diagram != nil {
		t.Fatalf("unverified session borrowed a workflow: %q %q", g.Status, g.Task)
	}
}

// Use both the definition and instance routes. An empty instance list is
// only correct if the same task can still be opened as a read-only graph.
func assertStaticWorkflow(t *testing.T, ws *workspace, h service, entry follow.Entry) {
	t.Helper()
	rpc := func(target string, args map[string]string, out any) {
		t.Helper()
		name, _ := json.Marshal(target)
		data, _ := json.Marshal(args)
		raw, err := ws.request(t.Context(), h, upstream.Request{Method: "rpc", Target: name, Args: data})
		var result struct {
			OK    bool
			Value json.RawMessage
		}
		if err != nil || json.Unmarshal(raw, &result) != nil || !result.OK || json.Unmarshal(result.Value, out) != nil {
			t.Fatalf("workflow request %s failed: %v", target, err)
		}
	}
	var runs struct{ Instances []struct{ ID string } }
	rpc("run/list", map[string]string{}, &runs)
	if runs.Instances == nil {
		t.Fatal("missing run list")
	}
	for _, run := range runs.Instances {
		var loaded struct {
			State struct {
				Log []struct{ Event, Node string }
			}
		}
		rpc("run/load", map[string]string{"id": run.ID}, &loaded)
		var starts []string
		for _, item := range loaded.State.Log {
			if item.Event == "start" {
				starts = append(starts, item.Node)
			}
		}
		t.Errorf("native-only workflow published an instance with starts %v", starts)
	}
	var list struct {
		Workflows []struct{ Name, SourceKey, SourceRef string }
	}
	rpc("graph/list", map[string]string{}, &list)
	for _, row := range list.Workflows {
		if row.SourceRef != entry.Ref || row.SourceKey == "" {
			continue
		}
		var graph struct {
			Readonly bool
			Document struct{ Nodes []struct{ ID string } }
		}
		rpc("graph/load", map[string]string{"name": row.Name, "sourceKey": row.SourceKey, "view": "definition"}, &graph)
		if !graph.Readonly || !slices.ContainsFunc(graph.Document.Nodes, func(n struct{ ID string }) bool { return n.ID == "2.3" }) {
			t.Fatal("read-only workflow definition lost its repair node")
		}
		return
	}
	t.Fatal("static task missing from graph/list")
}

func assertStaticRing(t *testing.T, reader *ringReader, scope ring.Scope, tasks int) {
	t.Helper()
	var roots []observedCard
	lifetimeQuery(t, reader, scope, `{"route":"roots"}`, &roots)
	if len(roots) != 1 {
		t.Fatal("expected a single authorized root")
	}
	if len(lifetimeLive(t, reader, scope)) != 0 {
		t.Error("idle client selected a live ring task")
	}
	var cards []observedCard
	lifetimeQuery(t, reader, scope, fmt.Sprintf(`{"route":"list","root":%q}`, roots[0].ID), &cards)
	if len(cards) != tasks {
		t.Fatal("missing static ring tasks")
	}
	for _, card := range cards {
		var task struct {
			Live          bool
			Current       string
			Steps, Visits []json.RawMessage
		}
		lifetimeQuery(t, reader, scope, fmt.Sprintf(`{"route":"task","id":%q}`, card.ID), &task)
		if task.Live || task.Current != "" || len(task.Steps) == 0 || len(task.Visits) != 0 {
			t.Errorf("static ring task has live=%t current=%q steps=%d visits=%d", task.Live, task.Current, len(task.Steps), len(task.Visits))
		}
	}
}

// A real client switches away from demo, reads the repair guide in other,
// repeats the binding or starts a third task, then returns to demo. Changing
// a link after the client exits cannot create an execution in any view.
func TestLegacyTaskSwitchRemainsStatic(t *testing.T) {
	for _, host := range []string{"pi", "opencode"} {
		for _, mode := range []string{"repeat", "third", "direct", "independent"} {
			t.Run(host+"/"+mode, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
				defer cancel()
				ws, demo, clients := externalWorkspace(t, ctx, host)
				tasks := 2
				next := shellOther
				if mode == "third" {
					dir := filepath.Join(ws.path, ".specrune/tasks")
					if err := os.CopyFS(filepath.Join(dir, "third"), os.DirFS(filepath.Join(dir, "other"))); err != nil {
						t.Fatal(err)
					}
					next, tasks = "specrune task start .specrune/tasks/third", 3
				}
				child := filepath.Join(ws.path, "child")
				if err := os.CopyFS(filepath.Join(child, ".specrune"), os.DirFS(filepath.Join(ws.path, ".specrune"))); err != nil {
					t.Fatal(err)
				}
				link, project, repo := filepath.Join(ws.path, "here"), ws.path, "./here"
				switch mode {
				case "direct":
					repo = "."
				case "independent":
					project = child
				}
				if err := os.Symlink(project, link); err != nil {
					t.Fatal(err)
				}
				commands := []string{shellStart, shellPhase + "2.1", shellOther + " --repo " + repo + " --json", shellPhase + "2.3", next, shellStart, shellPhase + "2.2"}
				finish := clients[host].startChecked(t, ctx, "fixture", commands, 3, func() {
					externalPointer(t, project, host, "other")
					if project != ws.path {
						externalPointer(t, ws.path, host, "demo")
					}
				})
				// Confirm the tool returned the actual guide after the switch.
				requests := clients[host].model.Requests()
				type message struct {
					Role    string
					Content json.RawMessage
				}
				var messages []message
				if len(requests) != len(commands)+1 || json.Unmarshal([]byte(requests[4]), &messages) != nil ||
					!slices.ContainsFunc(messages, func(m message) bool { return m.Role == "tool" && strings.Contains(string(m.Content), "Fix.") }) {
					t.Fatal("missing repair guide from the native tool")
				}
				chats := evidence.NewActivityReader().Scan(ctx, time.Now())
				if len(chats) != 1 || chats[0].Host != host || chats[0].Cwd != ws.path {
					t.Fatal("expected one live native session")
				}
				key, err := follow.ObservedKey(host, chats[0].Session)
				if err != nil {
					t.Fatal(err)
				}
				finish()
				pointer := externalPointer(t, ws.path, host, "demo")
				w := clientHarness(t).window
				defer w.Close()
				cli := os.Getenv("SPECRUNE_BIN")
				w.receipts = receipts.New(func(context.Context) (string, error) { return cli, nil })
				w.useWorkspace(ws)
				script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
				if err != nil {
					t.Fatal(err)
				}
				w.host, err = upstream.Start("node", script, w.data)
				if err != nil {
					t.Fatal(err)
				}
				monitor := launcherReader{root: ws.path, host: w.host, runs: t.TempDir(), sessions: []string{key}, feed: follow.NewObservedFeed(ws.receipts)}
				r := w.newRingReader()
				defer r.receipts.Close()
				scope := r.scope(ws, w.ringRegistry(), t.TempDir())
				check := func(stage string) {
					t.Helper()
					t.Log(stage)
					if externalPointer(t, ws.path, host, "demo") != pointer {
						t.Fatal("final binding changed")
					}
					assertStaticWorkspace(t, ws, tasks)
					cold, err := openWorkspace(ws.path)
					if err != nil {
						t.Fatal(err)
					}
					cold.feed = follow.NewObservedFeed(ws.receipts)
					assertStaticWorkspace(t, cold, tasks)
					assertIdleMonitor(t, &monitor)
					assertStaticWorkflow(t, ws, w.host, demo)
					assertStaticRing(t, &r, scope, tasks)
				}
				check("original")
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				check("removed")
				foreign := child
				if project == child {
					foreign = ws.path
				}
				if err := os.Symlink(foreign, link); err != nil {
					t.Fatal(err)
				}
				check("retargeted")
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(project, link); err != nil {
					t.Fatal(err)
				}
				check("recreated")
			})
		}
	}
}
