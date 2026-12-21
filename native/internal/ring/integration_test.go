//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package ring

import (
	"encoding/json"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Run against desktop/runtime/workflow.mjs, using a fresh data directory,
// client homes and project. Neither task projections nor documents may persist.
func TestRingThroughWorkflowHost(t *testing.T) {
	db, scope := fixture(t, nil)
	dir, item := documentFixture(t, db, &scope)
	script, err := filepath.Abs("../../../desktop/runtime/workflow.mjs")
	if err != nil {
		t.Fatal(err)
	}
	data := tempDir(t)
	h, err := upstream.Start("node", script, data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	db.host = h
	task := request{Route: "task", ID: item.ID}
	workflow := request{Route: "workflow", ID: item.ID}
	putDocument(t, dir, docTask+"/prd.md", "private body")
	initial := read[snapshot](t, db, scope, task)
	if len(initial.Steps) == 0 || len(initial.Visits) != 0 || initial.Live {
		t.Fatal(initial)
	}
	canvas := string(read[json.RawMessage](t, db, scope, workflow))
	if !strings.Contains(canvas, "definition") || !strings.Contains(canvas, "task-prd") || strings.Contains(canvas, "private body") || strings.Contains(canvas, scope.Current) {
		t.Fatal("invalid or unredacted canvas")
	}
	putDocument(t, dir, ".runtime/sessions/codex_s.json", `{"current_task":"12-22-data"}`)
	codexLog(t, scope.Current, "s", 20)
	observed := read[snapshot](t, db, scope, task)
	if len(observed.Visits) != 4 || observed.Visits[0].ID != "1.4" || observed.Visits[1].ID != "2.2" || observed.Visits[2].ID != "2.3" || observed.Visits[3].ID != "2.2" || observed.Visits[3].Round != 2 || observed.Visits[1].Token == observed.Visits[3].Token {
		t.Fatalf("visit order: %+v", observed.Visits)
	}
	chat := read[messageSet](t, db, scope, request{Route: "chat", ID: item.ID, Visit: observed.Visits[3].Token})
	if len(chat.Messages) != 1 || chat.Messages[0].Text != "visible" {
		t.Fatal(chat)
	}
	archive := filepath.Join(dir, "tasks/archive/2026-12/12-22-data")
	if err := os.MkdirAll(filepath.Dir(archive), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, docTask), archive); err != nil {
		t.Fatal(err)
	}
	after := read[snapshot](t, db, scope, task)
	if !after.Archived || after.Revision == observed.Revision {
		t.Fatal("stale archive")
	}
	if text := string(read[json.RawMessage](t, db, scope, workflow)); !strings.Contains(text, "archive/2026-12/") {
		t.Fatal("stale document reference")
	}
	if files, err := os.ReadDir(filepath.Join(data, "projections")); len(files) != 0 || err != nil && !os.IsNotExist(err) {
		t.Fatal("persisted projection", files, err)
	}
}
