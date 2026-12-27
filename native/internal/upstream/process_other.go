//go:build !windows

package upstream

import "os/exec"

func configureProcess(*exec.Cmd) {}
