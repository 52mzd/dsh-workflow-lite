//go:build !ios

package goalterm

import "golang.org/x/sys/unix"

const (
	ttyAttributes  = unix.TIOCGETA
	receiveCloexec = 0 // Darwin needs a separate close-on-exec operation.
)
