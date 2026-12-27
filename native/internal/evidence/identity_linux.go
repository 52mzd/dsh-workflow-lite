//go:build linux && !android

package evidence

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func fileChangeTime(_ *os.File, st os.FileInfo) int64 {
	return st.Sys().(*syscall.Stat_t).Ctim.Nano()
}

func directoryStats(f *os.File) (dev, inode uint64, birthNS int64) {
	var s unix.Stat_t
	if unix.Fstat(int(f.Fd()), &s) != nil {
		return 0, 0, 0
	}
	var x unix.Statx_t
	var birth int64
	if unix.Statx(int(f.Fd()), "", unix.AT_EMPTY_PATH, unix.STATX_BTIME, &x) == nil && x.Mask&unix.STATX_BTIME != 0 {
		birth = x.Btime.Sec*1e9 + int64(x.Btime.Nsec)
	}
	return uint64(s.Dev), s.Ino, birth
}
