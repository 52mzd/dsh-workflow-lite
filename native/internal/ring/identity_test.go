//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
)

func TestRingHistoryTransfersOnlyRegisteredIdentities(t *testing.T) {
	h := &mockHost{result: []byte(graph)}
	db, scope := fixture(t, h)
	_, item := documentFixture(t, db, &scope)
	temporary := tempDir(t)
	putDocument(t, temporary, ".specrune/workflow.md", "guide")
	putDocument(t, temporary, ".specrune/"+docTask+"/task.json", "{}")
	putDocument(t, temporary, ".specrune/.runtime/sessions/codex_client.json", `{"current_task":"12-22-data"}`)
	generation := db.known[item.ID].entry.Generation
	scope.Active = func(context.Context) []Target {
		return []Target{
			{Path: scope.Current, Generation: generation, Host: "codex"},
			{Path: temporary, Sessions: []string{"codex_client"}},
		}
	}
	items := read[liveList](t, db, scope, request{Route: "live"}).Items
	if len(items) != 2 {
		t.Fatal("missing temporary or registered item", items)
	}
	var preview string
	for _, row := range items {
		if row.ID != item.ID {
			preview = row.ID
		}
	}
	req := request{Route: "task", ID: item.ID}
	if !read[snapshot](t, db, scope, req).Live || preview == "" {
		t.Fatal("missing initial live selection")
	}
	next := db.History(scope)
	// Even a still active temporary client needs a new discovery pass.
	reject(t, next, scope, request{Route: "task", ID: preview}, missing)
	if len(next.known) != 1 || len(next.projects) != 1 || len(next.cache) != 0 ||
		next.known[item.ID].project.feed == db.known[item.ID].project.feed {
		t.Fatal("scope change retained live data or a previous reader")
	}
	got := read[snapshot](t, next, scope, req)
	if got.Live || got.Current != "" || len(got.Hosts) != 0 || got.ID != item.ID || len(h.requests) != 2 {
		t.Fatalf("expected a freshly read historical selection: %+v", got.card)
	}
}

func TestRingDirectoryReplacedBeforeFirstRead(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "项目 A")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	db := New(nil, projects.New(t.TempDir()))
	old := db.register(path)
	if old == nil {
		t.Fatal("registration failed")
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, ".specrune"), 0700); err != nil {
		t.Fatal(err)
	}
	if f := old.open(); f != nil {
		f.Close()
		t.Error("replaced directory accessible under previous registration")
	}
	if next := db.register(path); next == nil || next == old || next.feed == old.feed {
		t.Error("replacement inherited session cursor")
	} else if f := next.open(); f == nil {
		t.Error("fresh registration could not open the new workspace")
	} else {
		f.Close()
	}
}
