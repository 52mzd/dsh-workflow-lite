// Command pnpm forwards DSH's argument list directly to the bundled Node.js.
// A .cmd shim introduces a second shell that can split a spaced link: path.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func main() {
	node, entry := os.Getenv("WORKFLOW_LITE_NODE"), os.Getenv("WORKFLOW_LITE_PNPM")
	if !filepath.IsAbs(node) || !filepath.IsAbs(entry) {
		os.Exit(127)
	}
	cmd := exec.Command(node, append([]string{entry}, os.Args[1:]...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "cannot start bundled pnpm")
		os.Exit(127)
	}
}
