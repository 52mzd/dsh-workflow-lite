//go:build !android

package goalterm

import "golang.org/x/sys/unix"

const (
	ttyAttributes  = unix.TCGETS
	receiveCloexec = unix.MSG_CMSG_CLOEXEC
)
