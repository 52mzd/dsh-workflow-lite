//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLegacyDSHArchiveOwnership(t *testing.T) {
	const archived = ".specrune/tasks/archive/2020-12/12-20-canvas"
	const active = ".specrune/tasks/12-20-canvas"
	for _, tt := range []struct {
		name   string
		ref    string
		change func(*testing.T, *Query, *projection)
		want   bool
	}{
		{"basename contains archived ref", archived, nil, true},
		{"basename contains pre-archive ref", active, nil, true},
		{"different task", archived, func(_ *testing.T, q *Query, _ *projection) { q.ArchiveTitle = "New" }, false},
		{"before task date", archived, func(_ *testing.T, q *Query, p *projection) {
			q.Created = time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		}, false},
		{"invalid save date", archived, func(_ *testing.T, _ *Query, p *projection) { p.SavedAt = "invalid" }, false},
		{"ambiguous alias", active, func(_ *testing.T, q *Query, _ *projection) { q.Reused = true }, false},
		{"known replacement", archived, func(_ *testing.T, q *Query, _ *projection) { q.Birth = time.Now().UnixMilli() }, false},
		{"wrong generation", archived, func(_ *testing.T, _ *Query, p *projection) { g := "old"; p.Generation = &g }, false},
		{"other project", archived, func(t *testing.T, _ *Query, p *projection) { p.Task.RepoRoot = t.TempDir() }, false},
		{"other task dir", archived, func(t *testing.T, _ *Query, p *projection) { p.Task.TaskDir = t.TempDir() }, false},
		{"different archive month", ".specrune/tasks/archive/2021-01/12-20-canvas", nil, false},
		{"active path still exists", active, func(t *testing.T, q *Query, _ *projection) {
			if err := os.MkdirAll(filepath.Join(q.Root, active), 0700); err != nil {
				t.Fatal(err)
			}
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			q := workspace(t, "dsh", "")
			q.Ref = archived
			q.Dir = filepath.Join(q.Root, archived)
			q.Created = time.Date(2020, 12, 20, 0, 0, 0, 0, time.UTC).UnixMilli()
			q.ArchiveTitle = "Archive"
			if err := os.MkdirAll(q.Dir, 0700); err != nil {
				t.Fatal(err)
			}
			var p projection
			p.Task.Title, p.Task.RepoRoot, p.Task.TaskRef, p.Task.TaskDir = q.ArchiveTitle, q.Root, tt.ref, filepath.Join(q.Root, tt.ref)
			p.SavedAt = "2020-12-21T01:02:03Z"
			p.Steps = []Step{{ID: "1.0"}, {ID: "1.5", Inferred: true}, {ID: "2.1", Via: "subagent"}}
			p.Document.Nodes, p.Document.Edges = []json.RawMessage{}, []json.RawMessage{}
			p.Cursor.Time, p.Cursor.Seq = new(int64), new(int64)
			if tt.change != nil {
				tt.change(t, &q, &p)
			}
			data, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			appendBytes(t, filepath.Join(os.Getenv("DSH_HOME"), "workflow-lite/projections/12-20-canvas.json"), data)
			r := New()
			for range 2 {
				history := r.Read(q).Projection
				if tt.want {
					if history == nil || len(history.Steps) != 3 || history.Steps[2].Via != "subagent" || !history.Steps[1].Inferred {
						t.Fatal(history)
					}
				} else if history != nil {
					t.Fatalf("unrelated history: %+v", history)
				}
			}
		})
	}
}
