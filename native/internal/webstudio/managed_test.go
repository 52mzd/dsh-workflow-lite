//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

func managedFixture(ws *workspace, e follow.Entry) runner.Run {
	return runner.Run{ID: "run-test", Workspace: ws.path, WorkspaceID: workspaceGeneration(ws), Task: e.ID, Generation: e.Generation, Status: "waiting", Started: 99, Updated: 110,
		Steps: []runner.Result{{ID: "stage-1", Host: "codex", Session: "thread", SessionAt: 100, Status: "waiting"}}}
}

func TestManagedTakeoverIsolatesUnconfirmedCalls(t *testing.T) {
	ws, e := bindingProject(t)
	ws.setHistoryDir(t.TempDir())
	r := managedFixture(ws, e)
	raw := fmt.Sprintf(`{"generation":%q,"ref":%q,"calls":[{"at":50,"tool":"exec","command":"specrune context --mode phase --step 1.1"},{"at":105,"tool":"exec","command":"specrune context --mode phase --step 2.1"},{"at":200,"tool":"exec","command":"specrune context --mode phase --step 3.3"}]}`, e.Generation, e.Ref)
	input := []upstream.Session{{ID: "external:codex_thread", Task: e.ID, Host: "codex", External: json.RawMessage(raw)}, {ID: "external:codex_other", Task: e.ID, Host: "codex", External: json.RawMessage(raw)}}
	observe := func(r runner.Run) []upstream.Session {
		t.Helper()
		ws.trackManaged(r)
		rows, err := ws.managedSessions([]follow.Entry{e}, input)
		if err != nil || len(rows) < 2 || string(input[0].External) != raw || string(rows[1].External) != raw {
			t.Fatalf("lost independent history: %+v %v", rows, err)
		}
		return rows
	}
	unbound := r
	unbound.Task = ""
	if got := observe(unbound); string(got[0].External) != raw {
		t.Fatal("non-task run affected external progress")
	}
	first := observe(r)
	if got := string(first[0].External); len(first) != 2 || !strings.Contains(got, "1.1") || strings.Contains(got, "2.1") || strings.Contains(got, "3.3") {
		t.Fatal("pending request leaked", got)
	}
	r.Status = "failed"
	r.Steps[0].EndedAt = 150
	r.Steps[0].Phases = []runner.Phase{{ID: "2.2", At: 120}}
	second := observe(r)
	if got := string(second[0].External); len(second) != 3 || !strings.Contains(got, "1.1") || strings.Contains(got, "2.1") || !strings.Contains(got, "3.3") {
		t.Fatal("wrong window", got)
	}
	var progress observation
	if err := json.Unmarshal(second[2].External, &progress); err != nil || progress.Cursor != "2.2" || len(progress.Steps) != 1 || progress.CursorAt != 120 || progress.Ref != e.Ref || progress.Generation != e.Generation {
		t.Fatal(progress, err)
	}
	// A replayed open checkpoint must not hide calls made after the takeover.
	replay := observe(managedFixture(ws, e))
	if len(replay) != len(second) || string(replay[0].External) != string(second[0].External) {
		t.Fatalf("reopened completed takeover: %s", replay[0].External)
	}
}

func TestManagedReviewsSurviveSnapshotsAndRestart(t *testing.T) {
	ws, e := bindingProject(t)
	dir := t.TempDir()
	ws.setHistoryDir(dir)
	r := managedFixture(ws, e)
	r.Status, r.Index, r.Updated = "finished", 1, 210
	r.Steps[0].EndedAt = 150
	r.Steps[0].Phases = []runner.Phase{
		{ID: "2.3", At: 120}, {ID: "2.1", At: 130}, {ID: "2.2", At: 140},
		{ID: "3.3", At: 99}, {ID: "3.4", At: 151},
	}
	r.Steps = append(r.Steps, runner.Result{
		Host: "dsh", Session: "session-abc", SessionAt: 151, EndedAt: 210,
		Phases: []runner.Phase{
			{ID: "2.1", At: 160}, {ID: "2.3", At: 170}, {ID: "2.1", At: 190},
			{ID: "2.2", At: 180}, {ID: "2.2", At: 180}, {ID: "2.2", At: 200},
		},
	})
	want := []runner.Phase{
		{ID: "2.3", At: 120}, {ID: "2.1", At: 130}, {ID: "2.2", At: 140},
		{ID: "2.1", At: 160}, {ID: "2.3", At: 170}, {ID: "2.2", At: 180},
		{ID: "2.1", At: 190}, {ID: "2.2", At: 200},
	}
	check := func() {
		t.Helper()
		rows, err := ws.managedSessions([]follow.Entry{e}, nil)
		if err != nil || len(rows) != 1 || rows[0].Host != "dsh" || rows[0].Updated != 200 {
			t.Fatalf("wrong latest client: %+v %v", rows, err)
		}
		var got observation
		if err := json.Unmarshal(rows[0].External, &got); err != nil || got.Cursor != "2.2" || got.CursorAt != 200 || len(got.Steps) != len(want) {
			t.Fatalf("wrong observation: %s %v", rows[0].External, err)
		}
		for i, raw := range got.Steps {
			var step struct {
				runner.Phase
				Via string
			}
			if err := json.Unmarshal(raw, &step); err != nil || step.Via != "main" || step.Phase != want[i] {
				t.Fatalf("step %d: got %s, want %+v", i, raw, want[i])
			}
		}
	}
	ws.trackManaged(r)
	ws.trackManaged(r)
	older := r
	older.Index = 0
	ws.trackManaged(older)
	check()

	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(dir, r.ID+".json"), string(data))
	ws.setHistoryDir(dir)
	check()
	ws.trackManaged(r)
	check()
}

func TestManagedHistoryRestartAndReusedTask(t *testing.T) {
	ws, e := bindingProject(t)
	dir := t.TempDir()
	r := managedFixture(ws, e)
	r.Status = "finished"
	r.Steps[0] = runner.Result{Host: "dsh", Session: "session-abc", SessionAt: 100, EndedAt: 150, Phases: []runner.Phase{{ID: "2.2", At: 130}}}
	write := func(r runner.Run) {
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		bindingFile(t, filepath.Join(dir, r.ID+".json"), string(data))
	}
	write(r)
	r.ID = "run-foreign"
	r.WorkspaceID = "changed"
	r.Steps[0].Phases[0] = runner.Phase{ID: "3.3", At: 140}
	write(r)
	ws.setHistoryDir(dir)
	raw := fmt.Sprintf(`{"generation":%q,"ref":%q,"steps":[{"at":105,"via":"main","id":"2.1"}],"cursor":"2.1","cursorAt":105}`, e.Generation, e.Ref)
	for _, key := range []string{"dsh_abc", "dsh_session-abc", e.Generation} {
		rows, err := ws.managedSessions([]follow.Entry{e}, []upstream.Session{{ID: "external:" + key, Host: "dsh", Task: e.ID, External: json.RawMessage(raw)}})
		if err != nil || len(rows) != 1 || !strings.Contains(string(rows[0].External), `"cursor":"2.2"`) || strings.Contains(string(rows[0].External), `"3.3"`) {
			t.Fatalf("restored progress %s: %+v %v", key, rows, err)
		}
	}
	// A later RPC uses the in-memory index, not another disk scan.
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir + "-moved") })
	archived := e
	archived.ID = "archive/2026-12/" + e.ID
	archived.Ref = ".specrune/tasks/" + archived.ID
	e.Generation = "new-generation"
	rows, err := ws.managedSessions([]follow.Entry{e, archived}, nil)
	if err != nil || len(rows) != 1 || !strings.Contains(string(rows[0].External), archived.Ref) {
		t.Fatalf("wrong physical task: %+v %v", rows, err)
	}
}

func TestManagedTurnRetainsOlderDSHArchive(t *testing.T) {
	windows := turnWindows{{start: 100, end: 150}}
	for _, tt := range []struct {
		saved int64
		ids   []string
	}{
		{90, []string{"1.0", "1.5", "2.1"}},
		{160, []string{"2.1", "3.3"}},
	} {
		steps := `{"id":"1.0"},{"id":"1.5","inferred":true},{"id":"2.1","via":"subagent","at":80}`
		if tt.saved > 100 {
			steps += `,{"id":"2.2","at":110},{"id":"3.3","at":155}`
		}
		raw := fmt.Sprintf(`{"generation":"g","ref":"task","scoped":true,"projection":{"savedAt":%d,"steps":[%s]}}`, tt.saved, steps)
		var report observation
		if err := json.Unmarshal(windows.filter(json.RawMessage(raw)), &report); err != nil || !report.Scoped || report.Projection == nil || len(report.Projection.Steps) != len(tt.ids) {
			t.Fatal(err, report)
		}
		for i, id := range tt.ids {
			if !strings.Contains(string(report.Projection.Steps[i]), id) {
				t.Fatal(report.Projection.Steps)
			}
		}
	}
}
