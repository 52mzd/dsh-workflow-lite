//go:build (darwin && !ios) || (linux && !android)

package goalterm

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const handshakeTimeout = 5 * time.Second

func expect(c net.Conn, text string) bool {
	buf := make([]byte, len(text))
	_, err := io.ReadFull(c, buf)
	return err == nil && subtle.ConstantTimeCompare(buf, []byte(text)) == 1
}

// Require readable stdin and writable stdout/stderr on the same tty at both
// ends. Only the helper belongs to that terminal's foreground process group.
func terminal(fds []int) bool {
	if len(fds) != 3 {
		return false
	}
	var first unix.Stat_t
	for i, fd := range fds {
		var st unix.Stat_t
		if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFCHR {
			return false
		}
		if i == 0 {
			first = st
		} else if st.Rdev != first.Rdev {
			return false
		}
		if _, err := unix.IoctlGetTermios(fd, ttyAttributes); err != nil {
			return false
		}
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
		if err != nil || i == 0 && flags&unix.O_ACCMODE == unix.O_WRONLY || i > 0 && flags&unix.O_ACCMODE == unix.O_RDONLY {
			return false
		}
	}
	return true
}

func attach(token string) error {
	if len(token) != 3*part || token != strings.ToLower(token) {
		return errUnavailable
	}
	if _, err := hex.DecodeString(token); err != nil {
		return errUnavailable
	}
	group, err := unix.IoctlGetInt(0, unix.TIOCGPGRP)
	if err != nil || group != unix.Getpgrp() || !terminal([]int{0, 1, 2}) {
		return errors.New("请在前台终端直接执行，不能使用管道或重定向。")
	}
	dir := directory(token)
	var st unix.Stat_t
	if unix.Lstat(dir, &st) != nil || int(st.Uid) != os.Geteuid() || st.Mode&(unix.S_IFMT|0777) != unix.S_IFDIR|0700 {
		return errUnavailable
	}
	path := filepath.Join(dir, "terminal")
	if unix.Lstat(path, &st) != nil || int(st.Uid) != os.Geteuid() || st.Mode&(unix.S_IFMT|0777) != unix.S_IFSOCK|0600 {
		return errUnavailable
	}
	conn, err := net.DialTimeout("unix", path, handshakeTimeout)
	if err != nil {
		return errUnavailable
	}
	defer conn.Close()
	c := conn.(*net.UnixConn)
	c.SetDeadline(time.Now().Add(handshakeTimeout))
	if _, err := io.WriteString(c, token[part:2*part]); err != nil || !expect(c, token[2*part:]) {
		return errUnavailable
	}
	if _, _, err := c.WriteMsgUnix([]byte{1}, unix.UnixRights(0, 1, 2), nil); err != nil || !expect(c, "ready") {
		return errUnavailable
	}
	// Wait in the foreground without reading stdin. Only the official
	// driver sees the user's response.
	c.SetDeadline(time.Time{})
	result, err := io.ReadAll(io.LimitReader(c, 4096))
	if err == nil && string(result) == "ok" {
		return nil
	}
	if err == nil && len(result) > 1 && result[0] == '!' {
		return errors.New(string(result[1:]))
	}
	return errors.New("共享 Goal 终端连接中断，请先回工作台核对状态。")
}

// Keep descriptors private from concurrent exec even on Darwin, which has
// no MSG_CMSG_CLOEXEC. Never hold ForkLock while waiting for socket data.
func receiveTTY(c *net.UnixConn) (fds []int, valid bool) {
	raw, err := c.SyscallConn()
	if err != nil {
		return nil, false
	}
	var marker [1]byte
	control := make([]byte, unix.CmsgSpace(3*4))
	err = raw.Read(func(socket uintptr) bool {
		if receiveCloexec == 0 {
			syscall.ForkLock.RLock()
			defer syscall.ForkLock.RUnlock()
		}
		n, size, flags, _, err := unix.Recvmsg(int(socket), marker[:], control, unix.MSG_DONTWAIT|receiveCloexec)
		if err != nil {
			return err != unix.EAGAIN
		}
		messages, err := unix.ParseSocketControlMessage(control[:size])
		if err != nil {
			return true
		}
		for i := range messages {
			rights, _ := unix.ParseUnixRights(&messages[i])
			for _, fd := range rights {
				if receiveCloexec == 0 {
					unix.CloseOnExec(fd)
				}
				fds = append(fds, fd)
			}
		}
		valid = len(messages) == 1 && n == 1 && marker[0] == 1 && flags&unix.MSG_CTRUNC == 0
		return true
	})
	return fds, valid && err == nil
}

func (t *Ticket) serve(parent context.Context, c *net.UnixConn, run Run) {
	defer c.Close()
	stop := context.AfterFunc(t.wait, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(handshakeTimeout))
	if !expect(c, t.token[part:2*part]) {
		return
	}
	if _, err := io.WriteString(c, t.token[2*part:]); err != nil {
		return
	}
	fds, valid := receiveTTY(c)
	var files []*os.File
	for _, fd := range fds {
		f := os.NewFile(uintptr(fd), "terminal")
		defer f.Close()
		files = append(files, f)
	}
	if !valid || !terminal(fds) || !stop() || !t.retire() {
		return
	}
	if _, err := io.WriteString(c, "ready"); err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	go func() {
		c.Read(make([]byte, 1)) // helper exited or disconnected
		cancel()
	}()
	if err := run(ctx, files[0], files[1], files[2]); err != nil {
		io.WriteString(c, "!"+err.Error())
		return
	}
	io.WriteString(c, "ok")
}
