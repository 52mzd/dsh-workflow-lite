//go:build (darwin && !ios) || (linux && !android)

package goalterm

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func noRun(t *testing.T) Run {
	return func(context.Context, *os.File, *os.File, *os.File) error {
		t.Error("unexpected action")
		return nil
	}
}

func TestHelperArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"-psn_123"}, {"--other", helperFlag}} {
		if handled, err := Handle(args); handled || err != nil {
			t.Fatalf("intercepted desktop startup %q", args)
		}
	}
	for _, args := range [][]string{{helperFlag}, {helperFlag, strings.Repeat("../", part)}, {helperFlag, strings.Repeat("a", 3*part), "extra"}} {
		if handled, err := Handle(args); !handled || !errors.Is(err, errUnavailable) {
			t.Fatal("accepted invalid helper arguments")
		}
	}
}

func TestTicketOpen(t *testing.T) {
	for _, fail := range []bool{true, false} {
		ticket := ticketFor(t, t.Context(), noRun(t))
		dir := directory(ticket.token)
		script := filepath.Join(dir, "Goal.command")
		if ticket.Command() == "" || strings.ContainsAny(ticket.Command(), "\r\n") {
			t.Fatal("missing single-line command")
		}
		if _, err := os.Stat(script); !os.IsNotExist(err) {
			t.Fatal("copying created launch script")
		}
		calls := 0
		open := func(cmd *exec.Cmd) error {
			calls++
			if cmd.Dir != "/" || !slices.Equal(cmd.Args, []string{"/usr/bin/open", "-b", "com.apple.Terminal", script}) {
				t.Fatal("unexpected terminal invocation")
			}
			body, err := os.ReadFile(script)
			if err != nil || string(body) != "#!/bin/sh\nexec "+ticket.Command()+"\n" {
				t.Fatalf("script does not match copy command %v", err)
			}
			if info, err := os.Lstat(script); err != nil || info.Mode() != 0700 {
				t.Fatal("script not private")
			}
			if fail {
				return errors.New("test failure")
			}
			return nil
		}
		if err := ticket.open(macTerminal, open); (err != nil) != fail || ticket.Available() == fail {
			t.Fatalf("unexpected launch outcome %v", err)
		}
		if ticket.open(macTerminal, open) == nil || calls != 1 {
			t.Fatal("retried launch")
		}
		ticket.Close()
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("ticket files left behind")
		}
	}
}

func TestLinuxTerminal(t *testing.T) {
	ticket := ticketFor(t, t.Context(), noRun(t))
	for _, target := range []string{"", "x-terminal-emulator", "gnome-terminal", "konsole", "xterm"} {
		path := "/usr/bin/" + target
		cmd, err := selectTerminal(ticket, func(candidate string) (string, error) {
			if candidate == path {
				return candidate, nil
			}
			return "", os.ErrNotExist
		})
		if target == "" {
			if err == nil || cmd != nil {
				t.Fatal("unexpected terminal fallback")
			}
			continue
		}
		flag := "-e"
		if target == "gnome-terminal" {
			flag = "--"
		}
		if err != nil || !slices.Equal(cmd.Args, []string{path, flag, ticket.exe, helperFlag, ticket.token}) {
			t.Fatalf("unexpected %s invocation", target)
		}
	}
}

func TestTicketRevocation(t *testing.T) {
	for _, mode := range []string{"expiry", "close", "parent"} {
		t.Run(mode, func(t *testing.T) {
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			duration := time.Minute
			if mode == "expiry" {
				duration = 20 * time.Millisecond
			}
			ticket, err := New(parent, duration, noRun(t))
			if err != nil {
				t.Fatal(err)
			}
			defer ticket.Close()
			switch mode {
			case "close":
				ticket.Close()
			case "parent":
				cancel()
			}
			select {
			case <-ticket.wait.Done():
			case <-time.After(time.Second):
				t.Fatal("ticket not revoked")
			}
			if ticket.Available() || ticket.Command() != "" || ticket.open(macTerminal, func(*exec.Cmd) error {
				t.Error("launcher called after revocation")
				return nil
			}) == nil {
				t.Fatal("revoked ticket remained available")
			}
			dir := directory(ticket.token)
			for deadline := time.Now().Add(time.Second); ; {
				if _, err := os.Stat(dir); os.IsNotExist(err) {
					return
				}
				if time.Now().After(deadline) {
					t.Fatal("revoked ticket was not cleaned up")
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}
