package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Cancel = func() error {
		// Use the system utility to include children of launcher scripts.
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if root := os.Getenv("SystemRoot"); filepath.IsAbs(root) {
			stop := exec.CommandContext(ctx, filepath.Join(root, "System32", "taskkill.exe"), "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
			stop.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			if stop.Run() == nil {
				return nil
			}
		}
		return cmd.Process.Kill()
	}
}
