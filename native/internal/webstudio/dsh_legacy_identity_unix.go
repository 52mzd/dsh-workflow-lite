//go:build (darwin && !ios) || (linux && !android)

package webstudio

import (
	"fmt"
	"os"
	"syscall"
)

// A newly created link can have the very same destination as the preview.
func dshLegacyIdentity(info os.FileInfo) string {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d:%d", stat.Dev, stat.Ino, info.ModTime().UnixNano())
}
