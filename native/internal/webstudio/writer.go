//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
)

// Match Store::writer in the Tauri desktop. Only the per-workspace advisory
// lock is shared. Neither application reads or migrates the other's history.
func lockWorkspace(root string) (*os.File, error) {
	base, err := os.UserConfigDir()
	if runtime.GOOS == "linux" {
		base = os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(base) {
			base, err = os.UserHomeDir()
			base = filepath.Join(base, ".local", "share")
		}
	}
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, "app.workflowlite.desktop")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	h := fnv.New64a()
	h.Write([]byte(root))
	f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("%016x.lock", h.Sum64())), os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, errors.New("工作区正在执行其他操作，请等待结束或先停止。")
	}
	return f, nil
}
