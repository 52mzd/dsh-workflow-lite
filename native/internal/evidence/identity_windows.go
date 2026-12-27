package evidence

import (
	"encoding/binary"
	"os"

	"golang.org/x/sys/windows"
)

func fileChangeTime(f *os.File, _ os.FileInfo) int64 {
	// FILE_BASIC_INFO carries ChangeTime, unlike WIN32_FILE_ATTRIBUTE_DATA.
	var info [40]byte
	if f == nil || windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), windows.FileBasicInfo, &info[0], uint32(len(info))) != nil {
		return 0
	}
	changed := windows.Filetime{
		LowDateTime:  binary.LittleEndian.Uint32(info[24:28]),
		HighDateTime: binary.LittleEndian.Uint32(info[28:32]),
	}
	if changed == (windows.Filetime{}) {
		return 0
	}
	return changed.Nanoseconds()
}

func directoryStats(f *os.File) (dev, inode uint64, birthNS int64) {
	var s windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &s) != nil {
		return 0, 0, 0
	}
	index := uint64(s.FileIndexHigh)<<32 | uint64(s.FileIndexLow)
	return uint64(s.VolumeSerialNumber), index, s.CreationTime.Nanoseconds()
}
