//go:build windows || (darwin && !ios) || (linux && !android)

package projects

import (
	"context"
	"os"
	"path/filepath"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

type DirectoryTimes struct {
	Created  int64 `json:"created,omitempty"`
	Modified int64 `json:"modified,omitempty"`
}

// Times is separate from List so offline volumes cannot delay the project list.
// Only the host supplies recent paths. A scanned shortcut still needs verification.
func (s Store) Times(ctx context.Context, recent []string) map[string]DirectoryTimes {
	result := make(map[string]DirectoryTimes)
	for _, path := range recent {
		if ctx.Err() != nil {
			return result
		}
		if stamp, ok := directoryTimes(path); ok {
			result[path] = stamp
		}
	}
	// A damaged scan index does not invalidate the independent recent list.
	folders, _ := s.List()
	for _, folder := range folders {
		for _, path := range folder.Projects {
			if ctx.Err() != nil {
				return result
			}
			if _, known := result[path]; known || verify(folder.Root, path) != nil {
				continue
			}
			if stamp, ok := directoryTimes(path); ok {
				result[path] = stamp
			}
		}
	}
	return result
}

func directoryTimes(path string) (DirectoryTimes, bool) {
	if !filepath.IsAbs(path) {
		return DirectoryTimes{}, false
	}
	before, err := os.Lstat(path)
	if err != nil || !before.IsDir() || !plain(before) {
		return DirectoryTimes{}, false
	}
	if canonical, err := filepath.EvalSymlinks(path); err != nil || canonical != path {
		return DirectoryTimes{}, false
	}
	dir, err := os.Open(path)
	if err != nil {
		return DirectoryTimes{}, false
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil || !os.SameFile(before, info) {
		return DirectoryTimes{}, false
	}
	// Read both timestamps from the same directory even if the path is renamed.
	_, created := evidence.DirectoryIdentity(dir)
	return DirectoryTimes{Created: created, Modified: info.ModTime().UnixMilli()}, true
}
