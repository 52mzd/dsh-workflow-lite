//go:build (darwin && !ios) || (linux && !android)

package goalterm

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Open is only called for an explicit user request. Never retry an uncertain
// launch, even with another terminal.
func (t *Ticket) Open() error {
	if runtime.GOOS == "darwin" {
		return t.open(macTerminal, (*exec.Cmd).Run)
	}
	// On Linux the terminal itself may live as long as the action.
	return t.open(linuxTerminal, func(cmd *exec.Cmd) error {
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	})
}

func (t *Ticket) open(prepare func(context.Context, *Ticket) (*exec.Cmd, error), start func(*exec.Cmd) error) error {
	t.mu.Lock()
	if !t.Available() || t.opened {
		t.mu.Unlock()
		return errUnavailable
	}
	t.opened = true
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	cmd, err := prepare(ctx, t)
	t.mu.Unlock() // A pending ticket can be revoked while the launcher returns.
	if err == nil && t.Available() {
		cmd.Dir = "/"
		if start(cmd) == nil {
			return nil
		}
	}
	t.Close()
	return errors.New("无法打开系统终端，请在工作台重新核对后复制命令。")
}

func macTerminal(ctx context.Context, t *Ticket) (*exec.Cmd, error) {
	name := filepath.Join(directory(t.token), "Goal.command")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString("#!/bin/sh\nexec " + t.Command() + "\n")
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return nil, errUnavailable
	}
	return exec.CommandContext(ctx, "/usr/bin/open", "-b", "com.apple.Terminal", name), nil
}

func linuxTerminal(_ context.Context, t *Ticket) (*exec.Cmd, error) {
	return selectTerminal(t, exec.LookPath)
}

func selectTerminal(t *Ticket, lookup func(string) (string, error)) (*exec.Cmd, error) {
	for _, candidate := range []struct{ name, flag string }{
		{"/usr/bin/x-terminal-emulator", "-e"},
		{"/usr/bin/gnome-terminal", "--"},
		{"/usr/bin/konsole", "-e"},
		{"/usr/bin/xterm", "-e"},
	} {
		if _, err := lookup(candidate.name); err != nil {
			continue
		}
		return exec.Command(candidate.name, candidate.flag, t.exe, helperFlag, t.token), nil
	}
	return nil, errUnavailable
}
