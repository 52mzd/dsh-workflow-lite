package upstream

import (
	"os/exec"
	"syscall"
)

// Avoid flashing a console when the packaged desktop app starts Node.
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
