package webstudio

import (
	"fmt"
	"os"
	"syscall"
)

// Include the creation time of the junction itself, not its target.
// os.SameFile also compares the actual file IDs on the write path.
func dshLegacyIdentity(info os.FileInfo) string {
	stat := info.Sys().(*syscall.Win32FileAttributeData)
	return fmt.Sprintf("%d:%d", stat.CreationTime.Nanoseconds(), info.ModTime().UnixNano())
}
