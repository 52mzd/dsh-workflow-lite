package main

import (
	"os"
	"syscall"
)

func dirIdentity(info os.FileInfo) []any {
	stat := info.Sys().(*syscall.Stat_t)
	return []any{stat.Dev, stat.Ino, stat.Birthtimespec.Nano()}
}
