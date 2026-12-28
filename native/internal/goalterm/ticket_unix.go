//go:build (darwin && !ios) || (linux && !android)

package goalterm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Only the first part is visible in /tmp. The helper and the desktop prove
// knowledge of independent parts before the helper sends any descriptors.
const part = 32

func directory(token string) string { return "/tmp/studio-goal-" + token[:part] }

type Ticket struct {
	wait     context.Context
	cancel   context.CancelFunc
	listener *net.UnixListener
	exe      string
	token    string

	mu     sync.Mutex
	opened bool
}

// New prepares a private rendezvous. It never launches the terminal.
func New(parent context.Context, validFor time.Duration, run Run) (*Ticket, error) {
	if parent.Err() != nil || validFor <= 0 || run == nil {
		return nil, errUnavailable
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, errUnavailable
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil || !filepath.IsAbs(exe) || !utf8.ValidString(exe) || strings.IndexFunc(exe, unicode.IsControl) >= 0 {
		return nil, errUnavailable
	}
	var random [3 * part / 2]byte
	rand.Read(random[:])
	token := hex.EncodeToString(random[:])
	dir := directory(token)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, errUnavailable
	}
	path := filepath.Join(dir, "terminal")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix", Name: path})
	if err != nil || os.Chmod(path, 0600) != nil {
		if listener != nil {
			listener.Close()
		}
		os.RemoveAll(dir)
		return nil, errUnavailable
	}
	wait, cancel := context.WithTimeout(parent, validFor)
	t := &Ticket{wait: wait, cancel: cancel, listener: listener, exe: exe, token: token}
	context.AfterFunc(wait, t.Close)
	go func() {
		defer t.Close()
		for t.Available() {
			c, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			t.serve(parent, c, run)
		}
	}()
	return t, nil
}

func (t *Ticket) Available() bool {
	deadline, _ := t.wait.Deadline()
	return t.wait.Err() == nil && time.Now().Before(deadline)
}

func (t *Ticket) Command() string {
	if !t.Available() {
		return ""
	}
	return "'" + strings.ReplaceAll(t.exe, "'", "'\\''") + "' " + helperFlag + " " + t.token
}

// Close revokes the pending handoff. The run has a separate lifetime.
func (t *Ticket) Close() { t.retire() }

func (t *Ticket) retire() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.listener == nil {
		return false
	}
	ready := t.Available()
	t.cancel()
	t.listener.Close()
	t.listener = nil
	os.RemoveAll(directory(t.token))
	return ready
}
