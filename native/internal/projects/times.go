//go:build windows || (darwin && !ios) || (linux && !android)

package projects

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

type TimeField string

const (
	Created  TimeField = "created"
	Modified TimeField = "modified"
)

type DirectoryTimes struct {
	Created  int64 `json:"created,omitempty"`
	Modified int64 `json:"modified,omitempty"`
}

// Times is separate from List so offline volumes cannot delay the project list.
// Only the host supplies recent paths. A scanned shortcut still needs verification.
func (s Store) Times(ctx context.Context, recent []string, field TimeField) map[string]DirectoryTimes {
	result := make(map[string]DirectoryTimes)
	var mu sync.Mutex
	read := func(path string) {
		if stamp, ok := directoryTimes(ctx, path, field); ok {
			mu.Lock()
			result[path] = stamp
			mu.Unlock()
		}
	}
	if field == Created {
		s.visitProjects(ctx, recent, read)
		return result
	}

	// Overlap a few independent walks without starting one per project.
	var workers sync.WaitGroup
	paths := make(chan string)
	for range 3 {
		workers.Go(func() {
			for path := range paths {
				read(path)
			}
		})
	}
	s.visitProjects(ctx, recent, func(path string) {
		select {
		case paths <- path:
		case <-ctx.Done():
		}
	})
	close(paths)
	workers.Wait()
	return result
}

func (s Store) visitProjects(ctx context.Context, recent []string, visit func(string)) {
	seen := make(map[string]bool)
	for _, path := range recent {
		if ctx.Err() != nil {
			return
		}
		if !seen[path] {
			seen[path] = true
			visit(path)
		}
	}
	// A damaged scan index does not invalidate the independent recent list.
	folders, _ := s.List()
	for _, folder := range folders {
		for _, path := range folder.Projects {
			if ctx.Err() != nil {
				return
			}
			if seen[path] || verify(folder.Root, path) != nil {
				continue
			}
			seen[path] = true
			visit(path)
		}
	}
}

func directoryTimes(ctx context.Context, path string, field TimeField) (DirectoryTimes, bool) {
	if ctx.Err() != nil || !filepath.IsAbs(path) {
		return DirectoryTimes{}, false
	}
	before, err := os.Lstat(path)
	if err != nil || !before.IsDir() || !plain(before) {
		return DirectoryTimes{}, false
	}
	if canonical, err := filepath.EvalSymlinks(path); err != nil || canonical != path {
		return DirectoryTimes{}, false
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return DirectoryTimes{}, false
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(before, info) {
		return DirectoryTimes{}, false
	}
	if field == Modified {
		latest := latestFileTime(ctx, root)
		end, err := os.Lstat(path)
		if ctx.Err() != nil || err != nil || !plain(end) || !os.SameFile(before, end) {
			return DirectoryTimes{}, false
		}
		return DirectoryTimes{Modified: latest}, true
	}
	dir, err := root.Open(".")
	if err != nil {
		return DirectoryTimes{}, false
	}
	defer dir.Close()
	_, created := evidence.DirectoryIdentity(dir)
	return DirectoryTimes{Created: created}, true
}

// Discovery exclusions don't apply here. Even a hidden file can be the latest
// edit. Keep the root pinned and only one directory open, regardless of depth.
func latestFileTime(ctx context.Context, root *os.Root) int64 {
	var latest time.Time
	pending := []string{"."}
	for len(pending) > 0 && ctx.Err() == nil {
		last := len(pending) - 1
		rel := pending[last]
		pending = pending[:last]
		// The entry may have been replaced by a link since its parent was read.
		info, err := root.Lstat(rel)
		if err != nil || !info.IsDir() || !plain(info) {
			continue
		}
		dir, err := root.Open(rel)
		if err != nil {
			continue
		}
		for ctx.Err() == nil {
			// Readdir supplies Lstat metadata relative to the open directory.
			entries, err := dir.Readdir(128)
			for _, entry := range entries {
				if !plain(entry) {
					continue
				}
				if entry.IsDir() {
					pending = append(pending, filepath.Join(rel, entry.Name()))
				} else if entry.Mode().IsRegular() && entry.ModTime().After(latest) {
					latest = entry.ModTime()
				}
			}
			if err != nil {
				break
			}
		}
		dir.Close()
	}
	if latest.IsZero() {
		return 0
	}
	return latest.UnixMilli()
}
