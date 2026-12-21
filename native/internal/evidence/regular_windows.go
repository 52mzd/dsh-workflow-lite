package evidence

import (
	"os"

	"golang.org/x/sys/windows"
)

const readFlags = os.O_RDONLY

func uniqueFile(f *os.File) bool {
	var stat windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &stat) == nil && stat.NumberOfLinks == 1 && stat.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}
