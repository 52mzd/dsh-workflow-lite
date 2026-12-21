//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"os"
	"path/filepath"
)

// OpenRegular pins an ordinary, unaliased file before reading a private
// document or a conversation. The caller checks parent directory components.
// OS-specific open flags avoid blocking on a FIFO substituted during open.
func OpenRegular(dir *os.Root, name string) (*os.File, os.FileInfo) {
	if dir == nil || !filepath.IsLocal(name) {
		return nil, nil
	}
	before, err := dir.Lstat(name)
	if err != nil || !before.Mode().IsRegular() {
		return nil, nil
	}
	file, err := dir.OpenFile(name, readFlags, 0)
	if err != nil {
		return nil, nil
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !uniqueFile(file) || !os.SameFile(before, info) {
		file.Close()
		return nil, nil
	}
	return file, info
}
