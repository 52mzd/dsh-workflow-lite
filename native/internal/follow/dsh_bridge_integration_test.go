//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package follow

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// Only the desktop's own workflow service runs. No DSH plugin, Cordis
// subscription or saved projection is available when it sees the first steps.
func TestDSHFeedWithoutPanel(t *testing.T) {
	root, write := fixture(t)
	const ref = ".specrune/tasks/example"
	write("tasks/example/task.json", `{"title":"Example","status":"in_progress"}`)
	write("workflow.md", "#### 1.1 Plan\n#### 2.1 Work\n#### 2.2 Check\n")
	base := time.Now().UTC().Add(-time.Minute)
	write(pointer+"dsh_live.json", fmt.Sprintf(`{"current_task":%q,"last_seen_at":%q}`, ref, base.Format(time.RFC3339Nano)))

	dsh := os.Getenv("DSH_HOME")
	dir := filepath.Join(dsh, "sessions", evidence.DSHProjectKey(root), "session-live")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(dir, "session.v4.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	record := func(line string, args ...any) {
		t.Helper()
		if _, err := fmt.Fprintf(log, line+"\n", args...); err != nil {
			t.Fatal(err)
		}
	}
	record(`{"type":"session","version":4,"id":"session-live","cwd":%q}`, root)
	call := func(id, step string, ms int64) {
		record(`{"type":"tool/call","time":%d,"data":{"name":"exec","callId":%q,"arguments":{"command":"specrune context --mode phase --step %s"}}}`, base.UnixMilli()+ms, id, step)
	}
	result := func(id string, failed bool) {
		record(`{"type":"tool/result","data":{"message":{"role":"tool","toolCallId":%q,"isError":%t}}}`, id, failed)
	}

	rpc := feedRPC(t, root)
	type run struct {
		ID, SourceKey, Session string
		Restored               bool
	}
	list := func() []run {
		t.Helper()
		var reply struct{ Instances []run }
		rpc("run/list", nil, &reply)
		return reply.Instances
	}
	call("work", "2.1", 1)
	if runs := list(); len(runs) != 0 {
		t.Fatal("unconfirmed call created a run", runs)
	}
	result("work", false)
	var graphs struct {
		Workflows []struct{ Workspace, SourceRef, SourceKey string }
	}
	rpc("graph/list", nil, &graphs)
	runs := list()
	if len(graphs.Workflows) != 1 || graphs.Workflows[0].Workspace != root || graphs.Workflows[0].SourceRef != ref ||
		len(runs) != 1 || runs[0].ID == "" || runs[0].Session != "" || runs[0].Restored ||
		runs[0].SourceKey == "" || runs[0].SourceKey != graphs.Workflows[0].SourceKey {
		t.Fatal("expected a read-only instance of the bound graph", graphs, runs)
	}
	load := func() map[string]string {
		t.Helper()
		var reply struct {
			State struct {
				Nodes map[string]struct{ Status string }
			}
		}
		rpc("run/load", map[string]string{"id": runs[0].ID}, &reply)
		status := map[string]string{}
		for id, node := range reply.State.Nodes {
			status[id] = node.Status
		}
		return status
	}
	if got := load(); len(got) != 1 || got["2.1"] != "running" {
		t.Fatal("expected live implementation", got)
	}
	call("failed", "2.2", 2)
	result("failed", true)
	call("review", "2.2", 3)
	if got := load(); len(got) != 1 || got["2.1"] != "running" {
		t.Fatal("failed or pending call moved the cursor", got)
	}
	result("review", false)
	if got := load(); len(got) != 2 || got["2.1"] != "done" || got["2.2"] != "running" {
		t.Fatal("expected live review on the original instance", got)
	}
	for _, owner := range []string{"session-old", ""} {
		lateDSHHistory(t, root, "example", owner, base.UnixMilli()+10)
		if got := load(); got["1.1"] != "done" || got["2.1"] != "done" || got["2.2"] != "running" {
			t.Fatalf("history from %q lost or superseded the live DSH cursor: %v", owner, got)
		}
		if after := list(); len(after) != 1 || after[0] != runs[0] {
			t.Fatal("DSH observation replaced the run or gained control", runs, after)
		}
	}

	// With the previous binding released and no new log, the old card
	// remains available as history but can no longer claim a live cursor.
	write(pointer+"dsh_live.json", `{"current_task":null}`)
	for _, key := range []string{"", "dsh_waiting"} {
		if key != "" {
			write(pointer+key+".json", `{"current_task":"example"}`)
		}
		if after := list(); len(after) != 1 || after[0].ID != runs[0].ID || !after[0].Restored || after[0].Session != "" {
			t.Fatal("an old projection claimed a session", key, after)
		}
		if got := load(); got["1.1"] != "done" {
			t.Fatal("previous session's cursor reactivated", key, got)
		}
	}
}

func TestDSHHistoryCannotReplaceCodexCursor(t *testing.T) {
	root, _ := feedProject(t)
	lateDSHHistory(t, root, "alpha", "session-old", time.Now().UnixMilli())
	rpc := feedRPC(t, root)
	var graph struct {
		Progress struct {
			Nodes map[string]struct{ Status string }
		}
	}
	rpc("graph/load", map[string]string{"name": "Alpha"}, &graph)
	nodes := graph.Progress.Nodes
	if nodes["1.1"].Status != "done" || nodes["2.1"].Status != "running" {
		t.Fatal("history lost or superseded live Codex progress", nodes)
	}
}

// Another session's late snapshot supplies a historical card, never the
// current cursor, even when its tool time follows the last live event.
func lateDSHHistory(t *testing.T, root, task, owner string, at int64) {
	t.Helper()
	projections := filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite", "projections")
	if err := os.MkdirAll(projections, 0700); err != nil {
		t.Fatal(err)
	}
	session := ""
	if owner != "" {
		session = fmt.Sprintf(`"session":%q,`, owner)
	}
	snapshot := fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":%q},%s"savedAt":%q,"currentStep":"1.1","steps":[{"id":"1.1","at":%d}],"cursor":{"seq":4,"time":%d},"document":{"nodes":[],"edges":[]}}`,
		root, ".specrune/tasks/"+task, session, time.Now().UTC().Add(time.Second).Format(time.RFC3339Nano), at, at)
	if err := os.WriteFile(filepath.Join(projections, task+".json"), []byte(snapshot), 0600); err != nil {
		t.Fatal(err)
	}
}
