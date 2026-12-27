//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package webstudio

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/launcher"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

func TestLauncherManagedClientsThroughWorkflowHost(t *testing.T) {
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	c, log, _, at := dialogueHarness(t)
	p := c.window.monitor.state.GetUntracked().Current()
	ws, err := openWorkspace(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := ws.entries()
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	h, err := upstream.Start("node", script, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	r := launcherReader{root: ws.path, runs: t.TempDir(), generation: p.Generation, host: h}
	run := managedFixture(ws, entries[0])
	run.Status, run.Index, run.Updated = "finished", 1, at+90
	run.Steps[0].EndedAt = at + 20
	run.Steps[0].Phases = []runner.Phase{{ID: "2.2", At: at}, {ID: "2.1", At: at + 20}}
	run.Steps = append(run.Steps, runner.Result{
		Host: "dsh", Session: "session-private", SessionAt: at + 20, EndedAt: at + 90,
		Phases: []runner.Phase{{ID: "2.1", At: at + 20}, {ID: "2.3", At: at + 40}, {ID: "2.2", At: at + 80}},
	})
	data, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	bindingFile(t, filepath.Join(r.runs, run.ID+".json"), string(data))
	// An independent DSH log and a Codex receipt describe the same review.
	// Both clients also claim the same completion at the handoff.
	want := []launcher.VisitMeta{{Review: 1}, {}, {Host: "dsh"}, {Host: "dsh", Review: 2}}
	check := func() {
		t.Helper()
		got := r.read(t.Context())
		if !slices.Equal(got.RecentMeta, want) || !slices.Equal(got.RecentAt, []int64{at, at + 20, at + 40, at + 80}) {
			t.Fatalf("got %+v at %v, want %+v (%s)", got.RecentMeta, got.RecentAt, want, got.Issue)
		}
	}
	check()
	bindingFile(t, log, "")
	want[0].Host = "codex"
	check()
}
