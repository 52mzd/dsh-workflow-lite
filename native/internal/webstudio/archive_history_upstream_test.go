//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/ring"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// Exercise the workbench's graph/list -> graph/load pair and the ring's
// independently authorized selection against one offline workflow service.
func TestArchiveHistoryThroughWorkflowHost(t *testing.T) {
	ws, entry, req := archivedWorkspace(t)
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	host, err := upstream.Start("node", script, data)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	call := func(request upstream.Request, dest any) {
		t.Helper()
		raw, err := ws.request(t.Context(), host, request)
		var reply struct {
			OK    bool
			Value json.RawMessage
		}
		if err != nil || json.Unmarshal(raw, &reply) != nil || !reply.OK || json.Unmarshal(reply.Value, dest) != nil ||
			strings.Contains(string(raw), "codex_old") || strings.Contains(string(raw), "private body") {
			t.Fatalf("invalid workbench response for %s: %v", request.Target, err)
		}
	}
	type workflow struct{ Name, SourceRef, SourceKey, SourceGeneration string }
	var graphs struct{ Workflows []workflow }
	call(upstream.Request{Method: "rpc", Target: []byte(`"graph/list"`), Args: []byte(`{}`)}, &graphs)
	i := slices.IndexFunc(graphs.Workflows, func(row workflow) bool {
		return row.SourceRef == entry.Ref && row.SourceGeneration == entry.Generation
	})
	if i < 0 || graphs.Workflows[i].SourceKey != archiveSourceKey(ws.path, entry) {
		t.Fatal("archive source missing from the workbench")
	}
	graph := graphs.Workflows[i]
	req.Args, _ = json.Marshal(map[string]string{"name": graph.Name, "sourceKey": graph.SourceKey, "view": "progress"})
	db := ring.New(host, projects.New(t.TempDir()))
	scope := ring.Scope{Current: ws.path, Identity: ws.identity}
	read := func(query string, out any) {
		t.Helper()
		v, err := db.Read(t.Context(), scope, []byte(query))
		raw, _ := json.Marshal(v)
		if err != nil || json.Unmarshal(raw, out) != nil || strings.Contains(string(raw), "codex_old") {
			t.Fatalf("invalid ring response for %s: %v", query, err)
		}
	}
	var roots, cards []struct{ ID string }
	read(`{"route":"roots"}`, &roots)
	if len(roots) != 1 {
		t.Fatal("missing ring workspace", roots)
	}
	read(fmt.Sprintf(`{"route":"list","root":%q}`, roots[0].ID), &cards)
	if len(cards) != 1 {
		t.Fatal("missing ring archive", cards)
	}
	check := func(wantSteps, wantVisits []string) {
		t.Helper()
		var view struct {
			Readonly bool
			Document struct{ Nodes []struct{ ID string } }
		}
		call(req, &view)
		var steps []string
		for _, node := range view.Document.Nodes {
			steps = append(steps, node.ID)
		}
		if !view.Readonly || !slices.Equal(steps, wantSteps) {
			t.Errorf("workbench steps %v, read-only %t, want %v", steps, view.Readonly, wantSteps)
		}
		var task struct {
			Current string
			Live    bool
			Steps   []ring.Step
			Visits  []struct{ ID string }
		}
		read(fmt.Sprintf(`{"route":"task","id":%q}`, cards[0].ID), &task)
		steps = nil
		for _, step := range task.Steps {
			steps = append(steps, step.ID)
			if step.ID == "1.0" && (step.Inferred || !step.Recorded) {
				t.Errorf("lost the verified creation: %+v", step)
			}
			if step.ID == "1.2" && (!step.Inferred || step.Recorded || step.Status != "pending") {
				t.Errorf("report became an execution: %+v", step)
			}
			if step.ID == "3.4" && (step.Recorded || step.Status != "pending") {
				t.Errorf("archive preview became an execution: %+v", step)
			}
		}
		if !slices.Equal(steps, wantSteps) {
			t.Errorf("ring steps %v, want %v", steps, wantSteps)
		}
		var visits []string
		for _, visit := range task.Visits {
			visits = append(visits, visit.ID)
		}
		if task.Live || task.Current != "" || !slices.Equal(visits, wantVisits) {
			t.Errorf("ring visits %v, current %q, live %t, want %v", visits, task.Current, task.Live, wantVisits)
		}
	}
	check([]string{"1.0", "1.4", "2.1", "2.2"}, []string{"1.4", "2.1", "1.4", "2.2"})
	bindingFile(t, filepath.Join(ws.path, ".specrune/sessions/r.md"), archiveRecord("data", "old", 45))
	check([]string{"1.0", "1.4", "2.1"}, []string{"1.4", "2.1"})
	report := filepath.Join(ws.path, entry.Ref, "research/brief.md")
	bindingFile(t, report, "private body")
	check([]string{"1.0", "1.2", "1.4", "2.1"}, []string{"1.4", "2.1"})
	bindingFile(t, report, "")
	check([]string{"1.0", "1.4", "2.1"}, []string{"1.4", "2.1"})
	var run struct {
		Summary struct{ Session string }
		State   struct {
			Nodes map[string]struct{ Status string }
		}
	}
	call(upstream.Request{Method: "rpc", Target: []byte(`"run/load"`), Args: []byte(fmt.Sprintf(`{"id":"derived-%s"}`, graph.SourceKey))}, &run)
	if run.Summary.Session != "" || len(run.State.Nodes) != 3 || run.State.Nodes["2.1"].Status != "done" {
		t.Fatalf("archived run has a controller or incorrect state: %+v", run)
	}
	if err := os.Remove(filepath.Join(ws.path, ".specrune/sessions/r.md")); err != nil {
		t.Fatal(err)
	}
	check([]string{"3.4"}, nil)
	if files, err := os.ReadDir(filepath.Join(data, "projections")); len(files) != 0 || err != nil && !os.IsNotExist(err) {
		t.Fatal("history was written to disk", err)
	}
}
