//go:build windows || (darwin && !ios) || (linux && !android)

package follow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projection"
)

func TestNativeCommandProvenance(t *testing.T) {
	input := evidence.Evidence{Steps: []evidence.Step{
		{ID: "1.4", Via: "main", At: 10, Signal: true},
		{ID: "1.4", Via: "main", At: 20},
	}}
	data, err := externalReport("gen", "ref", input)
	var report struct{ Steps []struct{ Signal *bool } }
	if err != nil || json.Unmarshal(data, &report) != nil || len(report.Steps) != 2 ||
		report.Steps[0].Signal == nil || !*report.Steps[0].Signal || report.Steps[1].Signal != nil {
		t.Errorf("task command and explicit phase in report: %s, %v", data, err)
	}
	m := New()
	m.reader = calls{"session": input}
	s := Snapshot{Current: &Task{Key: "gen"}}
	s.Sessions = []Binding{{Host: "pi", Session: "session", Task: "gen"}}
	var in projection.Input
	m.collect(&s, &in)
	if len(in.Fresh) != 2 || !in.Fresh[0].Signal || in.Fresh[1].Signal {
		t.Errorf("task command and explicit phase in monitor: %+v", in.Fresh)
	}
}

func TestScopedReportOrdersOnlyOneSuccessfulShellInvocation(t *testing.T) {
	root, _ := fixture(t)
	const ref = ".specrune/tasks/12-21-monitor-orbit"
	const phase = "specrune context --mode phase --step "
	const start = "specrune task start " + ref
	command := func(ms int, cmd string) string {
		return fmt.Sprintf(`{"timestamp":"1970-01-01T00:00:01.%03dZ","type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","status":"completed","exit_code":0,"cwd":%q,"command":["/bin/zsh","-lc",%q]}}}`+"\n", ms, root, cmd)
	}
	log := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"demo","cwd":%q}}`+"\n", root) +
		command(0, "specrune task start private; "+phase+"3.4") +
		command(0, "specrune task create 'private title' --slug monitor-orbit\n"+start+" && "+phase+"2.1") +
		command(1, phase+"2.2") +
		// Only one segment in each of these calls survives scoping or redaction.
		command(2, phase+"2.3; specrune task start private") +
		command(2, start+"; echo text > private.md") +
		command(2, phase+"2.1; echo text > private.go") +
		command(2, phase+"2.2; "+phase+"2.3") +
		command(2, phase+"2.4 | tee private.ts")
	file := filepath.Join(os.Getenv("CODEX_HOME"), "sessions", "demo.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	input := evidence.New().Read(evidence.Query{Host: "codex", Session: "demo", Root: root, Dir: filepath.Join(root, ref), Ref: ref})
	data, err := externalReport("gen", ref, input)
	var report observation
	if err != nil || json.Unmarshal(data, &report) != nil || strings.Contains(string(data), "private") || strings.Contains(string(data), `"batch":0`) {
		t.Fatal(err, string(data))
	}
	want := []externalCall{
		{At: 1000, Batch: 1, Tool: "exec", Command: "specrune task create"},
		{At: 1000, Batch: 1, Tool: "exec", Command: "specrune task start"},
		{At: 1000, Batch: 1, Tool: "exec", Command: phase + "2.1"},
		{At: 1001, Tool: "exec", Command: phase + "2.2"},
		{At: 1002, Tool: "exec", Command: phase + "2.3"},
		{At: 1002, Tool: "exec", Command: "specrune task start"},
		{At: 1002, Batch: 2, Tool: "exec", Command: phase + "2.1"},
		{At: 1002, Batch: 2, Tool: "write", Path: "change.go"},
		{At: 1002, Batch: 3, Tool: "exec", Command: phase + "2.2"},
		{At: 1002, Batch: 3, Tool: "exec", Command: phase + "2.3"},
		{At: 1002, Tool: "exec", Command: phase + "2.4"},
		{At: 1002, Tool: "write", Path: "change.ts"},
	}
	if !slices.Equal(report.Calls, want) {
		t.Fatalf("got %#v, want %#v", report.Calls, want)
	}
}

func TestScopedReportKeepsSignalsWithoutSensitiveArguments(t *testing.T) {
	const ref = ".specrune/tasks/12-20-canvas"
	data, err := externalReport("gen", ref, evidence.Evidence{Events: []evidence.Event{
		{At: 1000, Tool: "exec", Command: `specrune task create "private title" --slug canvas; specrune task add-context canvas implement private.md
specrune context --mode=phase --step=1.3 && specrune context --step "1.4" --mode phase
specrune task start canvas`},
		{At: 1100, Tool: "apply_patch", Path: "private/service.go"},
		{At: 1200, Tool: "exec", Command: "cat > " + ref + "/review.md <<EOF\nprivate\nspecrune task finish\nEOF"},
		{At: 1300, Tool: "edit", Path: "private/code.tsx"},
		{At: 1400, Tool: "exec", Command: "git reset --hard private"},
		{At: 1500, Tool: "write", Path: ".specrune/spec/private/index.md"},
		{At: 1600, Tool: "skill", Skill: "specrune-finish-work"},
		{At: 1700, Tool: "skill", Skill: "specrune-private"},
		{At: 1800, Tool: "write", Path: ".specrune/tasks/private/implement.jsonl"},
		{At: 1900, Tool: "apply_patch", Path: "../private/main.go"},
		{At: 2000, Tool: "exec", Command: "git commit -m private"},
		{At: 2100, Tool: "exec", Command: "specrune task add-context other check private.md; specrune task archive other"},
		{At: 2200, Tool: "exec", Command: "specrune task archive .specrune/tasks/12-20-canvas"},
	}})
	var report observation
	if err != nil || json.Unmarshal(data, &report) != nil || !report.Scoped || strings.Contains(string(data), "private") {
		t.Fatal(err, string(data))
	}
	want := []externalCall{
		{At: 1000, Tool: "exec", Command: "specrune task create"},
		{At: 1000, Tool: "exec", Command: "specrune task add-context ."},
		{At: 1000, Tool: "exec", Command: "specrune context --mode phase --step 1.3"},
		{At: 1000, Tool: "exec", Command: "specrune context --mode phase --step 1.4"},
		{At: 1000, Tool: "exec", Command: "specrune task start"},
		{At: 1100, Tool: "apply_patch", Path: "change.go"},
		{At: 1200, Tool: "write", Path: ref + "/review.md"},
		{At: 1300, Tool: "edit", Path: "change.tsx"},
		{At: 1400, Tool: "exec", Command: "git reset --hard"},
		{At: 1500, Tool: "write", Path: ".specrune/spec/change"},
		{At: 1600, Tool: "skill", Skill: "specrune-finish-work"},
		{At: 2000, Tool: "exec", Command: "git commit"},
		{At: 2200, Tool: "exec", Command: "specrune task archive"},
	}
	if !slices.Equal(report.Calls, want) {
		t.Fatalf("got %#v, want %#v", report.Calls, want)
	}
}

func TestScopedReportMarksOnlyUnconfirmedDispatches(t *testing.T) {
	const phase = "specrune context --mode phase --step 2.2"
	data, err := externalReport("gen", ".specrune/tasks/demo", evidence.Evidence{Events: []evidence.Event{
		{At: 1000, Tool: "specrune_implement", Unconfirmed: true},
		{At: 2000, Tool: "specrune_check"},
		{At: 3000, Tool: "exec", Command: phase, Unconfirmed: true},
		{At: 4000, Tool: "skill", Skill: "specrune-review", Unconfirmed: true},
	}})
	var report observation
	want := []externalCall{
		{At: 1000, Tool: "specrune_implement", Unconfirmed: true},
		{At: 2000, Tool: "specrune_check"},
		{At: 3000, Tool: "exec", Command: phase},
		{At: 4000, Tool: "skill", Skill: "specrune-review"},
	}
	if err != nil || json.Unmarshal(data, &report) != nil || !report.Scoped ||
		!slices.Equal(report.Calls, want) || strings.Count(string(data), `"unconfirmed"`) != 1 {
		t.Fatal(err, string(data))
	}
}

func TestPreviousDSHOwnerKeepsHistoryWithoutTakingCursor(t *testing.T) {
	root, _ := feedProject(t)
	file := filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite", "projections", "beta.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.ReplaceAll(string(raw), "session-example", "session-before"))
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	f := NewFeed()
	for range 2 {
		_, sessions, err := f.Read(root)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, row := range sessions {
			if row.Task != "beta" {
				continue
			}
			var report observation
			if json.Unmarshal(row.External, &report) != nil || report.Projection == nil || len(report.Projection.Steps) != 2 || report.Cursor != "" || row.Running || strings.Contains(row.ID, "example") {
				t.Fatal(row.ID, report)
			}
			found = true
		}
		if !found {
			t.Fatal("previous owner lost the task projection")
		}
	}
}
