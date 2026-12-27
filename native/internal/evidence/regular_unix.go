//go:build (darwin && !ios) || (linux && !android)

package evidence

import (
	"os"

	"golang.org/x/sys/unix"
)

const readFlags = os.O_RDONLY | unix.O_NONBLOCK | unix.O_NOFOLLOW

func uniqueFile(f *os.File) bool {
	var stat unix.Stat_t
	return unix.Fstat(int(f.Fd()), &stat) == nil && stat.Nlink == 1
}
