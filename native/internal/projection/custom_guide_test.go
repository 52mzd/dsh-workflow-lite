//go:build windows || (darwin && !ios) || (linux && !android)

package projection

import (
	"slices"
	"strings"
	"testing"
)

func TestCustomGuideArtifactEvidence(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.Markdown = `#### 1.1 Publish changes
#### 1.2
#### 1.3 Run deploy
#### 1.4 Activate task
#### 1.5 Backup database
#### 2.1 Implement
#### 2.2 Update readme
#### 3.4 Finish`
	in.PRD = "## Acceptance Criteria\n- [X] Done\n" + strings.Repeat("a", 801)
	in.Sizes = map[string]int64{"prd.md": int64(len(in.PRD)), "implement.jsonl": 2, "check.jsonl": 2, "review.md": 12}
	in.HasImplement, in.HasCheck, in.HasResearch = true, true, true
	for _, source := range []string{"call", "receipt", "previous"} {
		t.Run(source, func(t *testing.T) {
			input := in
			record := []Step{{ID: "1.4", At: 10}}
			switch source {
			case "call":
				input.Events = []Event{{Command: "specrune task start 12-03-bridge", At: 10}}
			case "receipt":
				input.Fresh = record
			case "previous":
				input.Previous = record
			}
			got := project(t, e, input)
			if !slices.Equal(ids(got.Steps), []string{"1.4"}) || !slices.Equal(ids(got.History), []string{"1.4"}) {
				t.Fatalf("custom guide inherited unrelated hints: %+v", got.Steps)
			}
			input.Markdown = strings.Replace(input.Markdown, "Backup database", "Completion criteria", 1)
			got = project(t, e, input)
			if !slices.Equal(ids(got.Evidence), []string{"1.4", "1.5"}) || !got.Evidence[1].Inferred || !slices.Equal(ids(got.History), []string{"1.4"}) {
				t.Fatalf("expected only a criteria hint: %+v, history %+v", got.Evidence, got.History)
			}
		})
	}
	in.Events = []Event{command("1.5", 20)}
	got := project(t, e, in)
	if len(got.History) != 1 || got.History[0].Title != "Backup database" || got.Cursor != "1.5" {
		t.Fatalf("explicit custom step lost: %+v", got.History)
	}
}

func TestCustomGuideImplicitSignals(t *testing.T) {
	e := engine(t)
	in := fixture()
	in.Markdown = "#### 1.0上线\n#### 1.1发布页面\n#### 1.3推送生产\n#### 1.4备份数据库\n#### 2.2更新说明\n#### 3.4 Finish"
	in.Events = []Event{
		{Command: "specrune task start 12-03-bridge", At: 10},
		{Tool: "write", Path: in.Ref + "/prd.md", At: 11},
		{Command: "specrune task add-context 12-03-bridge implement guide.md", At: 12},
		{Tool: "write", Path: in.Ref + "/review.md", At: 13},
	}
	in.Fresh = []Step{{ID: "1.0", Via: "main", Signal: true}, {ID: "1.4", Via: "main", At: 14, Signal: true}}
	got := project(t, e, in)
	if len(got.History)+len(got.Evidence) != 0 || got.Cursor != "" || got.LatestID != "" {
		t.Fatalf("a command executed a custom action: %+v", got.History)
	}
	in.Events = append(in.Events, command("1.4", 20))
	got = project(t, e, in)
	if !slices.Equal(ids(got.History), []string{"1.4"}) || got.History[0].At != 20 || got.Cursor != "1.4" || got.CursorAt != 20 {
		t.Fatalf("wrong explicit history %+v at %d", got.History, got.CursorAt)
	}
	in.Markdown = strings.Replace(in.Markdown, "备份数据库", "激活任务", 1)
	in.Events = nil
	got = project(t, e, in)
	if !slices.Equal(ids(got.History), []string{"1.4"}) || got.History[0].At != 14 {
		t.Fatalf("lost standard activation %+v", got.History)
	}
}
