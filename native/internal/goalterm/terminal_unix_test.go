//go:build (darwin && !ios) || (linux && !android)

package goalterm

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The only subprocess receiving the tty is this test binary in helper mode.
func TestMain(m *testing.M) {
	if handled, err := Handle(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func testTTY(t *testing.T) (<-chan string, *os.File) {
	t.Helper()
	open := func(name string) *os.File {
		f, err := os.OpenFile(name, os.O_RDWR|unix.O_NOCTTY, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	master := open("/dev/ptmx")
	tty := open(slaveName(t, int(master.Fd())))
	// Darwin drains the tty before the controlling process can exit.
	lines := make(chan string, 8)
	go func() {
		defer close(lines)
		s := bufio.NewScanner(master)
		for s.Scan() {
			select {
			case lines <- s.Text():
			default:
			}
		}
	}()
	return lines, tty
}

func helper(t *testing.T, command string, tty *os.File) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "exec "+command)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	return cmd
}

func ticketFor(t *testing.T, parent context.Context, run Run) *Ticket {
	t.Helper()
	ticket, err := New(parent, time.Minute, run)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ticket.Close)
	return ticket
}

func TestTerminalHandoff(t *testing.T) {
	lines, tty := testTTY(t)
	done := make(chan struct{})
	ticket := ticketFor(t, t.Context(), func(ctx context.Context, in, out, errOut *os.File) error {
		defer close(done)
		for _, f := range []*os.File{in, out, errOut} {
			want, _ := tty.Stat()
			got, err := f.Stat()
			if err != nil || !os.SameFile(want, got) {
				t.Errorf("unexpected descriptor %v", err)
			}
			if flags, err := unix.FcntlInt(f.Fd(), unix.F_GETFD, 0); err != nil || flags&unix.FD_CLOEXEC == 0 {
				t.Errorf("terminal descriptor can leak across exec %v", err)
			}
		}
		fmt.Fprintln(out, "test stdout")
		fmt.Fprintln(errOut, "test stderr")
		return ctx.Err()
	})
	link := filepath.Join(t.TempDir(), "测试 '$HOME ; (helper)")
	if err := os.Symlink(ticket.exe, link); err != nil {
		t.Fatal(err)
	}
	ticket.exe = link
	command := ticket.Command()
	if err := helper(t, command, tty).Run(); err != nil {
		t.Fatal(err)
	}
	<-done
	if ticket.Available() || ticket.Command() != "" {
		t.Fatal("claimed ticket remained available")
	}
	for _, want := range []string{"test stdout", "test stderr"} {
		select {
		case got := <-lines:
			if !strings.Contains(got, want) {
				t.Fatalf("terminal output %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatal("missing terminal output")
		}
	}
	_, other := testTTY(t)
	if err := helper(t, command, other).Run(); err == nil {
		t.Fatal("ticket replayed")
	}
}

func TestRunLifetime(t *testing.T) {
	for _, mode := range []string{"parent", "interrupt", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			_, tty := testTTY(t)
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			started := make(chan context.Context, 1)
			var files []*os.File
			ticket := ticketFor(t, parent, func(ctx context.Context, in, out, errOut *os.File) error {
				files = []*os.File{in, out, errOut}
				started <- ctx
				<-ctx.Done()
				return ctx.Err()
			})
			cmd := helper(t, ticket.Command(), tty)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() { ended <- cmd.Wait() }()
			var ctx context.Context
			select {
			case ctx = <-started:
			case err := <-ended:
				t.Fatalf("premature exit %v", err)
			}
			ticket.Close()
			if ticket.Available() || ctx.Err() != nil {
				t.Fatal("closing a claimed ticket interrupted the action")
			}
			switch mode {
			case "parent":
				cancel()
			case "interrupt":
				if err := cmd.Process.Signal(os.Interrupt); err != nil {
					t.Fatal(err)
				}
			case "disconnect":
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-ctx.Done():
			case <-time.After(3 * time.Second):
				t.Fatal("action did not stop")
			}
			if err := <-ended; err == nil {
				t.Fatal("canceled action reported success")
			}
			deadline := time.Now().Add(time.Second)
			for _, f := range files {
				for {
					if _, err := f.Stat(); errors.Is(err, os.ErrClosed) {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("terminal descriptor left open")
					}
					time.Sleep(time.Millisecond)
				}
			}
		})
	}
}

func TestBothPeersRequireTicket(t *testing.T) {
	ticket := ticketFor(t, t.Context(), noRun(t))
	for _, index := range []int{part, 2 * part} {
		token := []byte(ticket.token)
		if token[index] == '0' {
			token[index] = '1'
		} else {
			token[index] = '0'
		}
		command := strings.Replace(ticket.Command(), ticket.token, string(token), 1)
		_, tty := testTTY(t)
		if err := helper(t, command, tty).Run(); err == nil || !ticket.Available() {
			t.Fatal("mismatched ticket accepted")
		}
	}
	_, tty := testTTY(t)
	cmd := exec.CommandContext(t.Context(), ticket.exe, helperFlag, ticket.token)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Run(); err == nil || !ticket.Available() {
		t.Fatal("helper without foreground tty accepted")
	}
}

func TestNoRedirectedDescriptors(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	ticket := ticketFor(t, t.Context(), func(context.Context, *os.File, *os.File, *os.File) error {
		t.Error("accepted pipe")
		return nil
	})
	_, tty := testTTY(t)
	cmd := helper(t, ticket.Command(), tty)
	cmd.Stdout = w
	if err := cmd.Run(); err == nil {
		t.Fatal("helper accepted redirected stdout")
	}
	// Bypass the helper to check the desktop validates received files too.
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Net: "unix", Name: filepath.Join(directory(ticket.token), "terminal")})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err = io.WriteString(c, ticket.token[part:2*part]); err != nil || !expect(c, ticket.token[2*part:]) {
		t.Fatalf("handshake failed %v", err)
	}
	if _, _, err = c.WriteMsgUnix([]byte{1}, unix.UnixRights(int(r.Fd()), int(w.Fd()), int(w.Fd())), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) || !ticket.Available() {
		t.Fatalf("expected rejection %v", err)
	}
}
