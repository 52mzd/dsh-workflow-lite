//go:build darwin && !ios

package evidence

import (
	"os"
	"syscall"
)

func directoryStats(f *os.File) (dev, inode uint64, birthNS int64) {
	var s syscall.Stat_t
	if syscall.Fstat(int(f.Fd()), &s) != nil {
		return 0, 0, 0
	}
	return uint64(s.Dev), s.Ino, s.Birthtimespec.Nano()
}
