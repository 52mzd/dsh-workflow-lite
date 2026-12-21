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
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func TestExternalProjectionKeepsHistoricalCardsOutOfLiveSteps(t *testing.T) {
	steps := []evidence.Step{
		{ID: "1.1", Title: "private"},
		{ID: "1.3"},
		{ID: "1.5", Inferred: true},
		{ID: "2.2", Via: "subagent", At: 51},
		{ID: "3.4"},
	}
	data, err := externalReport("gen", "ref", evidence.Evidence{
		Steps: steps, Projection: &evidence.ProjectionHistory{Steps: steps, SavedAt: 123},
	})
	var report observation
	if err != nil || json.Unmarshal(data, &report) != nil || strings.Contains(string(data), "private") ||
		report.Projection == nil || report.Projection.SavedAt != 123 || report.Cursor != "" {
		t.Fatal(string(data), err)
	}
	want := []externalStep{
		{ID: "1.1"}, {ID: "1.3"}, {ID: "1.5", Inferred: true},
		{ID: "2.2", Via: "subagent", At: 51}, {ID: "3.4"},
	}
	if !slices.Equal(report.Projection.Steps, want) || !slices.Equal(report.Steps, want[3:4]) {
		t.Fatal(string(data))
	}
	plain, err := externalReport("gen", "ref", evidence.Evidence{Steps: steps})
	if err != nil || strings.Contains(string(plain), "projection") {
		t.Fatal(string(plain), err)
	}
}

func TestFeedDetectsChangesOnlyInProjectionHistory(t *testing.T) {
	root, _ := feedProject(t)
	file := filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite", "projections", "beta.json")
	feed := NewFeed()
	saved := time.Now().UTC().Add(time.Minute)
	read := func(nodes string, at time.Time) *externalProjection {
		t.Helper()
		body := fmt.Sprintf(`{"task":{"repoRoot":%q,"taskRef":".specrune/tasks/beta","title":"Beta"},"savedAt":%q,"session":"session-example","steps":[],"cursor":{"seq":2,"time":1000},"document":{"nodes":[%s],"edges":[]}}`, root, at.Format(time.RFC3339Nano), nodes)
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		_, sessions, err := feed.Read(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, session := range sessions {
			if session.Host != "dsh" {
				continue
			}
			var report observation
			if err := json.Unmarshal(session.External, &report); err != nil || len(report.Steps) != 0 ||
				len(report.Calls) != 0 || report.Projection == nil || strings.Contains(string(session.External), "private") {
				t.Fatal(string(session.External), err)
			}
			return report.Projection
		}
		t.Fatal("missing diagram-only DSH projection")
		return nil
	}
	const first = `{"type":"wfNode","id":"1.0","data":{"label":"private"}}`
	const both = first + `,{"id":"2.2","data":{"via":"subagent"}}`
	initial := read(first, saved)
	afterEdit := read(both, saved)
	afterSave := read(both+" ", saved.Add(time.Second))
	if len(initial.Steps) != 1 || len(afterEdit.Steps) != 2 || afterEdit.Steps[1].Via != "subagent" ||
		afterSave.SavedAt != saved.Add(time.Second).UnixMilli() {
		t.Fatal(initial, afterEdit, afterSave)
	}
}
