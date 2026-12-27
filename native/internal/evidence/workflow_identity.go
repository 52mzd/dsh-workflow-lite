//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"runtime"
)

// WorkflowDirectoryID is the opaque physical directory ID used by SpecRune's
// workflow.read v1 and workflow_task_hash. The workflow service separately
// needs DirectoryIdentity, which also includes the creation timestamp.
func WorkflowDirectoryID(f *os.File) string {
	if f == nil {
		return ""
	}
	info, err := f.Stat()
	if err != nil || !info.IsDir() {
		return ""
	}
	device, index, _ := directoryStats(f)
	if index == 0 {
		return ""
	}
	id := fmt.Sprintf("%d/%d", device, index)
	if runtime.GOOS == "windows" {
		id = fmt.Sprintf("%d/%d/%d", device, index>>32, uint32(index))
	}
	return WorkflowHash(id)
}

// WorkflowFileChangeTime returns Unix nanoseconds for an open file or directory.
// Zero means unavailable. Windows needs the handle as well as its metadata.
func WorkflowFileChangeTime(f *os.File, info os.FileInfo) int64 {
	if f == nil || info == nil {
		return 0
	}
	return fileChangeTime(f, info)
}

// WorkflowHash matches the core's short ID for a physical file or context key.
func WorkflowHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:12])
}
