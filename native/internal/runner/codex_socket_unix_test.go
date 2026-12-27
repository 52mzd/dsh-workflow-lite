//go:build (darwin && !ios) || (linux && !android)

package runner

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func testControlSocket(t *testing.T) (*net.UnixListener, string) {
	t.Helper()
	// t.TempDir + the default socket name exceeds Darwin's sun_path limit.
	dir, err := os.MkdirTemp("/tmp", "wl-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	home := filepath.Join(dir, ".codex")
	t.Setenv("HOME", dir)
	t.Setenv("CODEX_HOME", home)
	control := filepath.Join(home, "app-server-control")
	if err := os.MkdirAll(control, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(control, "app-server-control.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return listener, path
}

func testCodexStream(t *testing.T, handler websocket.Handler) io.ReadWriteCloser {
	t.Helper()
	listener, _ := testControlSocket(t)
	server := &http.Server{Handler: handler}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	stream, err := openCodexSocket(ctx)
	cancel() // The caller owns the connection after the handshake.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Close() })
	if err := stream.(*codexSocket).ws.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return stream
}

func TestCodexSocketJSONL(t *testing.T) {
	const request = "{\"id\":1,\"method\":\"initialize\"}"
	received := make(chan string, 1)
	stream := testCodexStream(t, func(ws *websocket.Conn) {
		_ = ws.SetDeadline(time.Now().Add(3 * time.Second))
		codec := websocket.Codec{Unmarshal: func(data []byte, kind byte, _ any) error {
			if kind == websocket.TextFrame && ws.Request().Host == "localhost" && ws.Request().Header.Get("Origin") == "http://localhost" {
				received <- string(data)
			}
			return nil
		}}
		_ = codec.Receive(ws, nil)
		close(received)
		_ = websocket.Message.Send(ws, "{\n \"id\": 1, \"result\": \"a\\nb\"\n}")
		_ = websocket.Message.Send(ws, "{\"id\":2}")
	})
	for _, invalid := range []string{"", request, "{}\n{}\n", "{}\n\n", "{\xff}\n"} {
		if n, err := io.WriteString(stream, invalid); err == nil || n != 0 {
			t.Fatalf("invalid request %q accepted", invalid)
		}
	}
	if n, err := io.WriteString(stream, request+"\n"); err != nil || n != len(request)+1 {
		t.Fatalf("write = %d, %v", n, err)
	}
	if got := <-received; got != request {
		t.Fatalf("unexpected request frame %q", got)
	}
	reader := bufio.NewReaderSize(stream, 16)
	for _, want := range []string{"{\"id\":1,\"result\":\"a\\nb\"}\n", "{\"id\":2}\n"} {
		if got, err := reader.ReadString('\n'); err != nil || got != want {
			t.Fatalf("read = %q, %v; want %q", got, err, want)
		}
	}
}

func TestCodexSocketRejectsInvalidFrames(t *testing.T) {
	for _, value := range []any{"{}\n{}\n", "not JSON", []byte("{}"), "\"\xff\""} {
		stream := testCodexStream(t, func(ws *websocket.Conn) { _ = websocket.Message.Send(ws, value) })
		if n, err := stream.Read(make([]byte, 256)); n != 0 || err == nil || errors.Is(err, io.EOF) {
			t.Fatalf("received %d bytes from invalid frame %q: %v", n, value, err)
		}
	}
	stream := testCodexStream(t, func(ws *websocket.Conn) { _ = websocket.Message.Send(ws, "{\"id\":1}") })
	s := stream.(*codexSocket)
	if s.ws.MaxPayloadBytes != (16<<20)-1 {
		t.Fatal("WebSocket limit must reserve space for the scanner delimiter")
	}
	s.ws.MaxPayloadBytes = 4
	if _, err := stream.Read(make([]byte, 256)); !errors.Is(err, websocket.ErrFrameTooLarge) {
		t.Fatalf("oversize frame: %v", err)
	}
}

func TestCodexSocketTrustBoundary(t *testing.T) {
	_, path := testControlSocket(t)
	home, control := os.Getenv("CODEX_HOME"), filepath.Dir(path)
	t.Setenv("CODEX_HOME", "")
	if got, _, err := codexControlSocket(); err != nil || got != path {
		t.Fatalf("default control socket = %q, %v", got, err)
	}
	reject := func() {
		t.Helper()
		if _, _, err := codexControlSocket(); !errors.Is(err, os.ErrPermission) {
			t.Fatalf("untrusted socket: %v", err)
		}
	}
	t.Setenv("CODEX_HOME", "./.codex")
	reject()
	t.Setenv("CODEX_HOME", home)
	for _, target := range []string{home, control, path} {
		if err := os.Chmod(target, 0o770); err != nil {
			t.Fatal(err)
		}
		reject()
		if err := os.Chmod(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(target, target+".real"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target+".real", target); err != nil {
			t.Fatal(err)
		}
		reject()
		if err := os.Remove(target); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(target+".real", target); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCodexSocketCancelDuringUpgrade(t *testing.T) {
	listener, _ := testControlSocket(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		stream, err := openCodexSocket(ctx)
		if stream != nil {
			stream.Close()
		}
		done <- err
	}()
	_ = listener.SetDeadline(time.Now().Add(2 * time.Second))
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 128)); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := io.Copy(io.Discard, peer); err != nil {
		t.Fatalf("client left the handshake open: %v", err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("handshake cancellation: %v", err)
	}
}

func TestCodexDaemonLinkLayout(t *testing.T) {
	base := "/private/tmp/codex-daemon-501"
	name := strings.Repeat("a3", 32)
	if !validCodexDaemonTarget(base, base+"/"+name) {
		t.Fatal("official link rejected")
	}
	for _, dest := range []string{base + "/../" + name, base + "1/" + name, base + "/link", base + "/" + name + "0", base + "/" + strings.ToUpper(name), base + "//" + name, base + "/dir/" + name, name} {
		if validCodexDaemonTarget(base, dest) {
			t.Fatal("invalid target", dest)
		}
	}
}
