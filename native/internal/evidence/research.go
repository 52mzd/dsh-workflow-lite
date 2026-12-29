//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"os"
	"path"
	"strings"
)

// HasResearch supplies a display hint only. Match the workflow host's
// bounded, one-level check without reading a report's contents.
func HasResearch(task *os.Root) bool {
	before, err := task.Lstat("research")
	if err != nil || !before.IsDir() {
		return false
	}
	dir, err := task.OpenRoot("research")
	if err != nil {
		return false
	}
	defer dir.Close()
	f, err := dir.Open(".")
	if err != nil {
		return false
	}
	defer f.Close()
	if actual, err := f.Stat(); err != nil || !os.SameFile(before, actual) {
		return false
	}
	entries, err := f.ReadDir(256)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if len(name) <= 3 || !strings.EqualFold(path.Ext(name), ".md") || strings.Contains(name, `\`) {
			continue
		}
		if file, info := OpenRegular(dir, name); file != nil {
			file.Close()
			if info.Size() > 0 {
				return true
			}
		}
	}
	return false
}
