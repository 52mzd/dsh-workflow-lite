//go:build windows || (darwin && !ios) || (linux && !android)

package projects

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func TestTimesUsesLiveDirectoryMetadataAndSkipsUnavailableProjects(t *testing.T) {
	store, recent, root := New(temp(t)), temp(t), temp(t)
	path := project(t, root, "app")
	stale := project(t, root, "old")
	if _, err := store.Scan(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(stale, ".specrune", "workflow.md")); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, birth := evidence.DirectoryIdentity(dir)
	dir.Close()
	stamp := time.Now().Add(time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	recentPaths := []string{recent, filepath.Join(root, "offline"), store.file}
	got := store.Times(t.Context(), recentPaths)
	if len(got) != 2 || got[recent].Modified == 0 || got[path] != (DirectoryTimes{Created: birth, Modified: stamp.UnixMilli()}) {
		t.Fatalf("unexpected directory times %v, want birth %d and modification %d", got, birth, stamp.UnixMilli())
	}
	if err := store.Remove(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if got := store.Times(t.Context(), recentPaths); len(got) != 1 || got[recent].Modified == 0 {
		t.Fatal("removed folder affected recent projects or retained stale times", got)
	}
}

func TestTimesRejectsReplacedAncestorsAndForgedMembership(t *testing.T) {
	store, root, other := New(temp(t)), temp(t), temp(t)
	owner := filepath.Join(root, "owner")
	app := project(t, owner, "app")
	outside := project(t, other, "app")
	if err := store.save(t.Context(), Folder{Root: root, Projects: []string{app, outside}}, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(owner, owner+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, owner); err != nil {
		t.Skip("symlink unavailable", err)
	}
	if got := store.Times(t.Context(), []string{owner, app}); len(got) != 0 {
		t.Fatal("followed a replaced link or accepted an out-of-scope shortcut", got)
	}
}
