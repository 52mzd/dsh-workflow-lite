//go:build windows || (darwin && !ios) || (linux && !android)

package projection

import (
	"reflect"
	"slices"
	"testing"
)

func project(t *testing.T, e *Engine, in Input) Result {
	t.Helper()
	out, err := e.Project(in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func engine(t *testing.T) *Engine {
	t.Helper()
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func ids(steps []Step) []string {
	ids := make([]string, 0, len(steps))
	for _, s := range steps {
		ids = append(ids, s.ID)
	}
	return ids
}

func fixture() Input {
	return Input{
		Root: "/repo", Dir: "/repo/.specrune/tasks/12-03-bridge",
		Ref: ".specrune/tasks/12-03-bridge", Title: "工作流", Status: "in_progress", Phase: "execute",
	}
}

func command(id string, at int64) Event {
	return Event{Command: "specrune context --mode phase --step " + id, At: at}
}

func TestOriginalProjection(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.Previous = []Step{{ID: "1.0", Title: "创建任务"}}
	in.Events = []Event{command("2.2", 34), command("2.3", 57), command("2.1", 83)}
	in.Sizes = map[string]int64{"prd.md": 801, "review.md": 5, "check.jsonl": 1, "design.md": 0}
	got := project(t, e, in)
	want := []string{"1.0", "1.1", "1.3", "2.1", "2.2", "2.3"}
	if !slices.Equal(ids(got.Steps), want) || !reflect.DeepEqual(got.Steps, got.Recorded) || !reflect.DeepEqual(got.Steps, got.Evidence) || got.Cursor != "2.1" || got.CursorAt != 83 {
		t.Fatalf("unexpected graph: %+v", got)
	}
	for _, edge := range []Edge{{"2.2", "2.3", "fail"}, {"2.3", "2.1", "pass"}, {"task-prd", "2.1", ""}, {"2.2", "task-review", ""}} {
		if !slices.Contains(got.Edges, edge) {
			t.Fatal("missing edge", edge, got.Edges)
		}
	}
	if len(got.Nodes) != 9 || got.Nodes[0].X != 80 || got.Nodes[1].Y != 212 || got.Nodes[6].X != 520 || got.Nodes[7].File != "design.md" {
		t.Fatal(got.Nodes)
	}
}

func TestPhaseAndArtifactsAreRecomputed(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.Markdown = "# Missing step headings"
	in.Full = true
	got := project(t, e, in)
	if len(got.Steps) != 14 || !slices.Equal(ids(got.Recorded), []string{"2.1"}) || got.Cursor != "" || len(got.Evidence)+len(got.History) != 0 {
		t.Fatalf("unexpected phase fallback: %+v, %+v", got.Recorded, got.Evidence)
	}
	in.Sizes = map[string]int64{"prd.md": 801, "review.md": 0}
	got = project(t, e, in)
	if !slices.Equal(ids(got.Recorded), []string{"1.1", "2.1"}) || !slices.Equal(ids(got.Evidence), []string{"1.1"}) || len(got.History) != 0 {
		t.Fatalf("artifact evidence: %+v, history: %+v", got.Evidence, got.History)
	}
	in.Previous = got.History
	if !reflect.DeepEqual(got, project(t, e, in)) {
		t.Fatal("progress changed on idle refresh")
	}
	in.Full = false
	in.Sizes["prd.md"] = 800
	in.Phase = "finish"
	got = project(t, e, in)
	if len(got.Evidence) != 0 || !slices.Equal(ids(got.Steps), []string{"3.4"}) || got.Cursor != "" {
		t.Fatalf("phase or stale artifact became progress: %+v", got)
	}
}

func TestScopedCommands(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.Events = []Event{
		command("1.0", 1),
		{Command: "specrune task start 12-03-bridge", At: 2},
		command("2.1", 3),
		{Tool: "message", Command: command("3.1", 0).Command, At: 4},
		{Command: "echo 'specrune context --mode phase --step 2.3'", At: 5},
		{Command: "cat <<'END'\nspecrune context --mode phase --step 2.4\nEND", At: 6},
		{Command: "specrune task start 12-04-other", At: 7},
		command("3.4", 8),
	}
	got := project(t, e, in)
	if !slices.Equal(ids(got.History), []string{"1.4", "2.1"}) || got.Cursor != "2.1" || got.CursorAt != 3 {
		t.Fatalf("unrelated calls treated as progress: %+v", got)
	}
	in.Events = nil
	in.Fresh = got.History
	got = project(t, e, in)
	if got.Cursor != "" || !reflect.DeepEqual(got.History, in.Fresh) {
		t.Fatalf("cached progress became a live cursor: %+v", got)
	}
}

func TestDelegationAndSkills(t *testing.T) {
	in := fixture()
	in.Events = []Event{
		{Tool: "write", Path: ".specrune/tasks/12-03-bridge/prd.md", At: 2},
		{Tool: "specrune_implement", At: 3},
		{Tool: "specrune_check", At: 4},
		{Tool: "specrune_implement", At: 5},
		{Tool: "skill", Skill: "specrune-finish-work", At: 6},
	}
	got := project(t, engine(t), in)
	want := []string{"1.1", "2.1", "2.2", "2.3", "3.4"}
	if !slices.Equal(ids(got.History), want) || got.Cursor != "" {
		t.Fatalf("unexpected delegated work: %+v", got)
	}
	for _, s := range got.History[1:4] {
		if s.Via != "subagent" {
			t.Fatalf("missing subagent marker on %+v", s)
		}
	}
}

func TestDefinitionAndMultipleSessions(t *testing.T) {
	in := fixture()
	in.Full = true
	in.Markdown = "#### 1.1 需求\r\n#### 2.7 特殊步骤 [optional]\n#### 2.7 后来的重复定义\n#### 2.2 审查\n#### 3.4 汇总"
	codex := command("2.7", 120)
	codex.Session = "codex"
	dsh := command("2.2", 100)
	dsh.Session, dsh.Via = "dsh", "subagent"
	in.Events = []Event{codex, dsh}
	in.Fresh = []Step{{ID: "1.1", Title: "历史标题"}}
	got := project(t, engine(t), in)
	if !slices.Equal(ids(got.Steps), []string{"1.1", "2.7", "2.2", "3.4"}) || !slices.Equal(ids(got.Recorded), []string{"1.1", "2.7", "2.2"}) {
		t.Fatalf("full and recorded steps: %+v, %+v", got.Steps, got.Recorded)
	}
	if got.Cursor != "2.7" || got.CursorAt != 120 || got.Nodes[1].Label != "2.7 特殊步骤" || got.Steps[0].Title != "需求" || got.Steps[2].Via != "subagent" {
		t.Fatalf("unexpected definition/metadata: %+v", got)
	}
}

func TestWindowsArtifacts(t *testing.T) {
	in := fixture()
	in.Root = "C:\\work"
	in.Dir = in.Root + "\\.specrune\\tasks\\12-03-bridge"
	in.Events = []Event{{Tool: "write", Path: in.Dir + "\\review.md", At: 42}}
	in.Sizes = map[string]int64{"prd.md": 2, "../review.md": 123, "other\\design.md": 456}
	got := project(t, engine(t), in)
	if !slices.Equal(ids(got.History), []string{"2.2"}) || len(got.Nodes) != 2 || got.Nodes[1].File != "prd.md" {
		t.Fatalf("unexpected artifacts: %+v", got)
	}
}

func TestEngineDoesNotShareFacts(t *testing.T) {
	e := engine(t)
	for _, name := range []string{"prd.md", "design.md", "implement.md", "review.md"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := fixture()
			in.Sizes = map[string]int64{name: 0}
			for range 5 {
				got := project(t, e, in)
				if len(got.Nodes) != 2 || got.Nodes[1].File != name {
					t.Fatalf("task-local files leaked: %+v", got.Nodes)
				}
			}
		})
	}
}

func TestCriteriaInference(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.PRD = "## 验收标准\n- [X] 展示任务画布\n"
	in.Sizes = map[string]int64{"prd.md": int64(len(in.PRD)), "implement.jsonl": 9, "check.jsonl": 8}
	in.HasImplement, in.HasCheck = true, true
	in.Events = []Event{{Command: "specrune task start 12-03-bridge", At: 10}}
	got := project(t, e, in)
	if !slices.Equal(ids(got.History), []string{"1.4"}) || !slices.ContainsFunc(got.Evidence, func(s Step) bool { return s.ID == "1.5" && s.Inferred }) || got.Cursor != "" {
		t.Fatalf("criteria inference: %+v", got)
	}
	for name, change := range map[string]func(*Input){
		"not yet started": func(v *Input) { v.Events = []Event{{Command: "specrune task create --slug bridge", At: 10}} },
		"blank check":     func(v *Input) { v.HasCheck = false },
		"blank implement": func(v *Input) { v.HasImplement = false },
		"placeholder":     func(v *Input) { v.PRD = "## 验收标准\n- [ ] TBD\n" },
		"unrelated list":  func(v *Input) { v.PRD = "## 验收标准\n## 交付物\n- [x] other\n" },
		"outside preview": func(v *Input) { v.PRD = "" },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := in
			change(&candidate)
			if actual := project(t, e, candidate); slices.Contains(ids(actual.Evidence), "1.5") {
				t.Fatalf("false positive: %+v", actual.Evidence)
			}
		})
	}
}

func TestResearchIsNotHistory(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.HasResearch = true
	in.Markdown = "#### 1.2 Research\n#### 2.1\n#### 2.1 ignored"
	got := project(t, e, in)
	if !slices.Equal(ids(got.Evidence), []string{"1.2"}) || !got.Evidence[0].Inferred || len(got.History) != 0 || got.Cursor != "" || got.LatestAt != 0 {
		t.Fatalf("research became progress: %+v", got)
	}
	if got.Nodes[1].Label != "2.1" {
		t.Fatalf("untitled definition changed: %+v", got.Nodes)
	}
	in.Markdown = "#### 1.2部署\n#### 2.1 Implement"
	if custom := project(t, e, in); len(custom.Evidence) != 0 {
		t.Fatalf("custom step inherited research: %+v", custom)
	}
	in.Markdown = "#### 1.2 Research\n#### 2.1 Implement"
	in.HasResearch = false
	if next := project(t, e, in); len(next.Evidence) != 0 {
		t.Fatalf("research from previous request leaked: %+v", next)
	}
}

func TestSupersededCursor(t *testing.T) {
	e := engine(t)
	child := command("2.2", 20)
	child.Session, child.Via = "child", "subagent"
	for name, later := range map[string]Event{
		"dispatch":   {Tool: "specrune_check", At: 20},
		"child step": child,
		"child file": {Tool: "write", Path: fixture().Dir + "/review.md", Session: "child", Via: "subagent", At: 20},
	} {
		t.Run(name, func(t *testing.T) {
			in := fixture()
			in.Events = []Event{command("2.1", 10), later}
			got := project(t, e, in)
			if !slices.Equal(ids(got.Evidence), []string{"2.1", "2.2"}) || got.Cursor != "" || got.CursorAt != 0 || got.LatestID != "2.2" || got.LatestAt != 20 {
				t.Fatalf("review does not supersede implementation: %+v", got)
			}
			// readTriggeredSteps deduplicates by first occurrence. The
			// explicit cursor must still return to a step on a later loop.
			in.Events = append(in.Events, command("2.1", 30))
			got = project(t, e, in)
			if got.Cursor != "2.1" || got.CursorAt != 30 {
				t.Fatalf("loop to implementation lost: %+v", got)
			}
		})
	}
}

func TestCursorRequiresLaterDifferentStep(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.Events = []Event{command("2.1", 10), {Tool: "write", Path: in.Dir + "/review.md", At: 40}}
	got := project(t, e, in)
	if got.Cursor != "2.1" || got.LatestID != "2.1" || got.LatestAt != 10 {
		t.Fatalf("main-session file write superseded explicit step: %+v", got)
	}
	in.Events = in.Events[:1]
	in.Previous = []Step{{ID: "1.4", At: 50}}
	in.Fresh = []Step{{ID: "2.2", At: 10}, {ID: "2.1", At: 20}, {ID: "9.9", At: 30}}
	got = project(t, e, in)
	if got.Cursor != "2.1" || got.CursorAt != 10 || got.LatestID != "2.1" || got.LatestAt != 20 {
		t.Fatalf("historic or out-of-definition signals ignored the cursor: %+v", got)
	}
	in.Fresh = []Step{{ID: "2.2", At: 10}}
	got = project(t, e, in)
	if got.Cursor != "2.1" {
		t.Fatalf("equal timestamp invalidated cursor: %+v", got)
	}
	in.Fresh = []Step{{ID: "2.2", At: 25}}
	got = project(t, e, in)
	if got.Cursor != "" || got.LatestID != "2.2" || got.LatestAt != 25 {
		t.Fatalf("newer DSH evidence failed to invalidate cursor: %+v", got)
	}
	in.Events = nil
	got = project(t, e, in)
	if got.Cursor != "" || got.LatestID != "2.2" || got.LatestAt != 25 {
		t.Fatalf("DSH evidence became an explicit step: %+v", got)
	}
}

func TestLegacyDSHLabelsDoNotBecomeReceipts(t *testing.T) {
	in := fixture()
	in.Phase, in.Status = "finish", "completed"
	in.Fresh = []Step{
		{ID: "1.1", Title: "需求探索"}, {ID: "1.3", Title: "配置上下文"},
		{ID: "2.2", Title: "审查"}, {ID: "3.4", Title: "汇总"},
	}
	e := engine(t)
	got := project(t, e, in)
	if !slices.Equal(ids(got.Steps), ids(in.Fresh)) || len(got.History)+len(got.Evidence) != 0 {
		t.Fatalf("old labels became receipts: steps=%v history=%v evidence=%v", ids(got.Steps), ids(got.History), ids(got.Evidence))
	}
	in.Fresh[2].At = 150
	in.Sizes = map[string]int64{"prd.md": 850}
	got = project(t, e, in)
	if !slices.Equal(ids(got.History), []string{"2.2"}) || !slices.Equal(ids(got.Evidence), []string{"1.1", "2.2"}) {
		t.Fatalf("mixed evidence: history=%v evidence=%v", ids(got.History), ids(got.Evidence))
	}
	in.PRD, in.HasImplement, in.HasCheck = "## 验收标准\n- [x] 可重新打开", true, true
	in.Sizes["implement.jsonl"], in.Sizes["check.jsonl"] = 2, 2
	for _, marker := range []Step{{ID: "1.4", Title: "激活任务"}, {ID: "1.4", Inferred: true}} {
		in.Fresh = []Step{marker}
		if got = project(t, e, in); slices.Contains(ids(got.Steps), "1.5") {
			t.Fatalf("activation label treated as confirmed: %+v", marker)
		}
	}
	in.Fresh = []Step{{ID: "1.4", Via: "main"}}
	got = project(t, e, in)
	if !slices.Equal(ids(got.History), []string{"1.4"}) || !slices.ContainsFunc(got.Evidence, func(s Step) bool { return s.ID == "1.5" && s.Inferred }) {
		t.Fatalf("confirmed activation: history=%v evidence=%v", ids(got.History), ids(got.Evidence))
	}
}

func TestIsolatedDSHPhasePlaceholder(t *testing.T) {
	e := engine(t)
	for phase, id := range map[string]string{"plan": "1.1", "execute": "2.1", "finish": "3.4"} {
		t.Run(phase, func(t *testing.T) {
			in := fixture()
			in.Phase = phase
			in.Fresh = []Step{{ID: id, Title: "占位"}}
			got := project(t, e, in)
			if !slices.Equal(ids(got.Recorded), []string{id}) || len(got.History)+len(got.Evidence) != 0 || got.Cursor != "" || got.LatestID != "" {
				t.Fatalf("placeholder became progress: %+v", got)
			}
			in.Events = []Event{command("2.2", 20)}
			in.Previous = got.History
			got = project(t, e, in)
			if !slices.Equal(ids(got.History), []string{"2.2"}) || !slices.Equal(ids(got.Recorded), []string{"2.2"}) {
				t.Fatalf("placeholder survived evidence: %+v", got)
			}
		})
	}
	in := fixture()
	in.Markdown = "#### 2.7 自定义步骤"
	in.Fresh = []Step{{ID: "2.7"}}
	if got := project(t, e, in); len(got.History)+len(got.Evidence) != 0 {
		t.Fatalf("custom phase fallback: %+v", got)
	}
	for _, proof := range []Step{{ID: "2.7", Via: "main"}, {ID: "2.7", At: 55}, {ID: "2.7", Inferred: true}, {ID: "2.7", Signal: true}} {
		in.Fresh = []Step{proof}
		if got := project(t, e, in); !slices.Equal(ids(got.History), []string{"2.7"}) {
			t.Fatalf("excluded supported phase step %+v", proof)
		}
	}
}
