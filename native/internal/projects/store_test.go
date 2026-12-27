//go:build windows || (darwin && !ios) || (linux && !android)

package projects

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
)

func temp(t *testing.T) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// Unlink fixtures before TempDir recursively removes their parent directories.
func removeTestLink(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Error(err)
	}
}

func project(t *testing.T, root string, dirs ...string) string {
	t.Helper()
	path := filepath.Join(root, filepath.Join(dirs...))
	spec := filepath.Join(path, ".specrune")
	if err := os.MkdirAll(spec, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spec, "workflow.md"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDiscoveryAndOverlappingGroups(t *testing.T) {
	dir := temp(t)
	root := project(t, temp(t))
	group := filepath.Join(root, "a")
	a, b := project(t, group, "同名"), project(t, root, "b", "inner", "同名")
	vendor := project(t, root, "vendor")
	for _, skip := range []string{".git", ".svn", ".HG", ".cache", ".specrune", ".workflow-lite", "node_modules", "target", "vendor"} {
		project(t, root, skip, "ignored")
	}
	if err := os.MkdirAll(filepath.Join(root, "old", ".specrune", "tasks"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "wrong", ".specrune", "workflow.md"), 0700); err != nil {
		t.Fatal(err)
	}
	store := New(dir)
	for _, path := range []string{root, root, group} {
		if _, err := store.Scan(t.Context(), path, false); err != nil {
			t.Fatal(err)
		}
	}
	want := []Folder{{Root: root, Projects: []string{root, a, b, vendor}}, {Root: group, Projects: []string{a}}}
	if got, err := New(dir).List(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	for _, path := range []string{root, a, b, vendor} {
		if err := store.CheckListed(path); err != nil {
			t.Fatal(path, err)
		}
	}
	if err := store.Remove(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if store.CheckListed(a) != nil || store.CheckListed(b) == nil {
		t.Fatal("removing an overlapping group lost its surviving member or retained a removed one")
	}
	if _, err := os.Stat(filepath.Join(b, ".specrune", "workflow.md")); err != nil {
		t.Fatal("removing a shortcut changed the project", err)
	}
	for _, path := range []string{group, a + string(filepath.Separator) + ".", project(t, group, "new")} {
		if store.CheckListed(path) == nil {
			t.Fatal("opened an unlisted path", path)
		}
	}
}

func TestCancelledOfflineAndLateRefresh(t *testing.T) {
	store, root := New(temp(t)), temp(t)
	old, err := store.Scan(t.Context(), root, false)
	if err != nil || old.Projects == nil || len(old.Projects) != 0 {
		t.Fatal(old, err)
	}
	added := project(t, root, "new")
	if _, err := store.Scan(t.Context(), added, true); !errors.Is(err, errUnknown) {
		t.Fatal("refreshed an unlisted directory", err)
	}
	pending, err := discover(t.Context(), root, true)
	if err != nil || !slices.Equal(pending.Projects, []string{added}) {
		t.Fatal(pending, err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := store.Scan(cancelled, root, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := store.save(cancelled, pending, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if tmp, err := filepath.Glob(filepath.Join(filepath.Dir(store.file), ".folders-*")); err != nil || len(tmp) != 0 {
		t.Fatal("pending files left after cancellation", tmp, err)
	}
	offline := root + ".offline"
	if err := os.Rename(root, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, root)
	if _, err := store.Scan(t.Context(), root, true); err == nil {
		t.Fatal("replaced an offline directory")
	}
	if got, err := store.List(); err != nil || !reflect.DeepEqual(got, []Folder{old}) {
		t.Fatal(got, err)
	}
	if err := store.Remove(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := store.save(t.Context(), pending, true); !errors.Is(err, errUnknown) {
		t.Fatal("a late refresh resurrected a removed directory", err)
	}
}

func TestIgnoresLinksAndChecksTheMarkerAgainBeforeOpening(t *testing.T) {
	store, root := New(temp(t)), temp(t)
	other := project(t, temp(t))
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(other, alias); err != nil {
		t.Skip("symlink unavailable", err)
	}
	defer removeTestLink(t, alias)
	if _, err := store.Scan(t.Context(), alias, false); err == nil {
		t.Fatal("followed symlink root")
	}
	owner := filepath.Join(root, "owner")
	real := project(t, owner, "app")
	marker := filepath.Join(owner, ".specrune")
	if err := os.Symlink(filepath.Join(other, ".specrune"), marker); err != nil {
		t.Fatal(err)
	}
	defer func() { removeTestLink(t, marker) }()
	snapshot, err := store.Scan(t.Context(), root, false)
	if err != nil || !slices.Equal(snapshot.Projects, []string{real}) {
		t.Fatal(snapshot, err)
	}
	file := filepath.Join(real, ".specrune", "workflow.md")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if store.CheckListed(real) == nil {
		t.Fatal("accepted vanished marker")
	}
	if err := os.Symlink(filepath.Join(other, ".specrune", "workflow.md"), file); err != nil {
		t.Fatal(err)
	}
	if store.CheckListed(real) == nil {
		t.Fatal("followed a replaced marker")
	}
	if err := os.Rename(owner, owner+".moved"); err != nil {
		t.Fatal(err)
	}
	marker = filepath.Join(owner+".moved", ".specrune")
	project(t, other, "app")
	if err := os.Symlink(other, owner); err != nil {
		t.Fatal(err)
	}
	defer removeTestLink(t, owner)
	if store.CheckListed(real) == nil {
		t.Fatal("followed a replaced ancestor")
	}
	if result, err := store.Scan(t.Context(), root, true); err != nil || len(result.Projects) != 0 {
		t.Fatal(result, err)
	}
}

func TestIndependentWindowsAndForgedMembership(t *testing.T) {
	dir, root, other := temp(t), temp(t), project(t, temp(t))
	var workers sync.WaitGroup
	for _, path := range []string{root, other} {
		workers.Go(func() {
			if _, err := New(dir).Scan(t.Context(), path, false); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	store := New(dir)
	if list, err := store.List(); err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	if err := store.Remove(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	forged := Folder{Root: root, Projects: []string{other, project(t, root, ".git", "app"), project(t, root, "vendor", "dep")}}
	if err := store.save(t.Context(), forged, true); err != nil {
		t.Fatal(err)
	}
	for _, path := range forged.Projects {
		if store.CheckListed(path) == nil {
			t.Fatal("accepted forged path", path)
		}
	}
}
