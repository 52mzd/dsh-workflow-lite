//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
)

// A live scan can observe a stop before roots, a task ID, or even a card
// exists. Reconcile the actual subscription before retiring any live paths.
// History can keep an observation, never add a discovery target.
func (db *Service) refreshHistory(ctx context.Context, scope Scope, live bool) {
	reader, ok := db.receipts.(interface{ Observed() map[string]os.FileInfo })
	if !ok || scope.History == nil || ctx.Err() != nil {
		return
	}
	observed := reader.Observed()
	keep := db.retainedRoots(ctx, scope, observed)
	if ctx.Err() != nil {
		return
	}
	active := scope.History(ctx, observed, keep, live)
	if ctx.Err() != nil {
		return
	}
	removed := false
	for id, s := range db.known {
		p := s.project
		if observed[p.Path] == nil {
			continue
		}
		if s.temporary {
			// A live poll replaces its own temporary IDs. A direct poll
			// must also retire them when the last independent grant ends.
			if live || os.SameFile(active[p.Path], p.identity) {
				continue
			}
		} else {
			if os.SameFile(keep[p.Path], p.identity) {
				continue
			}
			p.listed = false
		}
		delete(db.known, id)
		delete(db.cache, id)
		removed = true
	}
	if removed && !live {
		db.pruneProjects()
	}
}

func (db *Service) retainedRoots(ctx context.Context, scope Scope, observed map[string]os.FileInfo) map[string]os.FileInfo {
	keep := make(map[string]os.FileInfo)
	byName := make(map[string][]os.FileInfo)
	for path, info := range observed {
		// A fresh directory inventory can have registered a replacement
		// at the same path. Its first read needs its own observation.
		if p := db.projects[opaque(path)]; p != nil && !os.SameFile(p.identity, info) {
			continue
		}
		if path == scope.Current && os.SameFile(info, scope.Identity) ||
			path != scope.Current && slices.Contains(scope.Recent, path) {
			keep[path] = info
			continue
		}
		key := projects.AliasKey(path)
		byName[key] = append(byName[key], info)
	}
	if len(byName) == 0 {
		return keep
	}

	// Only check matching spellings, never visit all registered volumes.
	// A spelling change keeps the receipt cursor, not the old path's IDs.
	consider := func(path string) {
		possible := byName[projects.AliasKey(path)]
		if len(possible) == 0 || keep[path] != nil || ctx.Err() != nil {
			return
		}
		info := observed[path]
		if info == nil {
			info = MatchObservedRoot(path, possible)
		}
		if info != nil && db.pathAuthorized(scope, path, info) {
			keep[path] = info
		}
	}
	consider(scope.Current)
	for _, path := range scope.Recent {
		consider(path)
	}
	folders, _ := db.registry.List()
	for _, folder := range folders {
		for _, path := range folder.Projects {
			consider(path)
		}
	}
	return keep
}

// MatchObservedRoot verifies a candidate spelling for a live or historical
// handoff. A shortcut cannot redirect the observation through a symlink.
func MatchObservedRoot(path string, possible []os.FileInfo) os.FileInfo {
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return nil
	}
	info, err := projects.DirectoryInfo(path)
	if err != nil || !slices.ContainsFunc(possible, func(old os.FileInfo) bool { return os.SameFile(old, info) }) {
		return nil
	}
	return info
}
