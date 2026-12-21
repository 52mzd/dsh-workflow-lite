package evidence

import (
	"os"

	"golang.org/x/sys/windows"
)

func directoryStats(f *os.File) (dev, inode uint64, birthNS int64) {
	var s windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &s) != nil {
		return 0, 0, 0
	}
	index := uint64(s.FileIndexHigh)<<32 | uint64(s.FileIndexLow)
	return uint64(s.VolumeSerialNumber), index, s.CreationTime.Nanoseconds()
}
