//go:build (!windows && !darwin && !linux) || ios || android

package runner

import "os/exec"

// Start and Find surface ErrUnavailable before consulting the filesystem.
func prepare(*exec.Cmd) {}
