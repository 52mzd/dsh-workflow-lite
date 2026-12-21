//go:build (darwin && !ios) || (linux && !android)

package projects

import (
	"os"

	"golang.org/x/sys/unix"
)

func plain(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink == 0 }

func lock(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX)
}
