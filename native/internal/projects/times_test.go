//go:build windows || (darwin && !ios) || (linux && !android)

package projects

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

func TestTimesUsesDirectoryBirthAndSkipsUnavailableProjects(t *testing.T) {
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
	recentPaths := []string{recent, filepath.Join(root, "offline"), store.file}
	got := store.Times(t.Context(), recentPaths, Created)
	if _, ok := got[recent]; !ok || len(got) != 2 || got[path] != (DirectoryTimes{Created: birth}) {
		t.Fatalf("unexpected directory times %v, want birth %d", got, birth)
	}
	got = store.Times(t.Context(), recentPaths, Modified)
	if len(got) != 2 || got[recent] != (DirectoryTimes{}) || got[path].Modified == 0 || got[path].Created != 0 {
		t.Fatal("missing marker time or unexpected timestamp for empty project", got)
	}
	if err := store.Remove(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	got = store.Times(t.Context(), recentPaths, Modified)
	if _, ok := got[recent]; !ok || len(got) != 1 {
		t.Fatal("removed folder affected recent projects or retained stale times", got)
	}
}

func TestTimesTracksEditsAndDeletionBelowUnchangedProjectRoot(t *testing.T) {
	store, root := New(temp(t)), temp(t)
	top := filepath.Join(root, "README.md")
	deep := filepath.Join(root, "src", "nested", "main.go")
	hidden := filepath.Join(root, ".cache", ".settings")
	write := func(path string, stamp int64) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("update"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, time.Unix(stamp, 0), time.Unix(stamp, 0)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int64) {
		t.Helper()
		got := store.Times(t.Context(), []string{root}, Modified)
		if got[root] != (DirectoryTimes{Modified: want * 1000}) {
			t.Fatalf("got %v, want latest file at %d", got, want)
		}
	}
	write(top, 300)
	write(deep, 100)
	write(hidden, 200)
	pinned := time.Unix(1000, 0)
	if err := os.Chtimes(root, pinned, pinned); err != nil {
		t.Fatal(err)
	}
	check(300)
	write(deep, 400)
	check(400)
	if err := os.Remove(deep); err != nil {
		t.Fatal(err)
	}
	check(300)
	write(hidden, 500)
	check(500)
	if dir, err := os.Stat(root); err != nil || !dir.ModTime().Equal(pinned) {
		t.Fatal("test changed the root timestamp", dir, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := store.Times(ctx, []string{root}, Modified); len(got) != 0 {
		t.Fatal("project read after cancellation", got)
	}
}

func TestTimesIgnoresFileAndDirectoryLinks(t *testing.T) {
	store, root, other := New(temp(t)), temp(t), temp(t)
	file := filepath.Join(other, "outside")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"dir": other, "file": file, "loop": "."} {
		link := filepath.Join(root, name)
		if err := os.Symlink(target, link); err != nil {
			t.Skip("symlink unavailable", err)
		}
		defer removeTestLink(t, link)
	}
	got := store.Times(t.Context(), []string{root}, Modified)
	if stamp, ok := got[root]; !ok || stamp.Modified != 0 {
		t.Fatal("skipped the root, followed a link or used a link timestamp", got)
	}
}

func TestTimesKeepsIndependentResultsForOverlappingGroups(t *testing.T) {
	store, root := New(temp(t)), temp(t)
	group := filepath.Join(root, "group")
	want := make(map[string]DirectoryTimes)
	var recent []string
	for i, name := range []string{"one", "two", "three", "four", "five", "six"} {
		path := project(t, group, name)
		stamp := time.Unix(1_700_000_000+int64(i)*60, 0)
		if err := os.Chtimes(filepath.Join(path, ".specrune", "workflow.md"), stamp, stamp); err != nil {
			t.Fatal(err)
		}
		want[path] = DirectoryTimes{Modified: stamp.UnixMilli()}
		if i%2 == 0 {
			recent = append(recent, path)
		}
	}
	for _, path := range []string{root, group} {
		if _, err := store.Scan(t.Context(), path, false); err != nil {
			t.Fatal(err)
		}
	}
	if got := store.Times(t.Context(), recent, Modified); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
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
	defer removeTestLink(t, owner)
	for _, field := range []TimeField{Created, Modified} {
		if got := store.Times(t.Context(), []string{owner, app}, field); len(got) != 0 {
			t.Fatal("followed a replaced link or accepted an out-of-scope shortcut", got)
		}
	}
}
