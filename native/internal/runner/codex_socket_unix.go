//go:build (darwin && !ios) || (linux && !android)

package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/websocket"
)

const codexSocketLimit = 16 << 20 // Includes turnRPC's JSONL delimiter.

// openCodexSocket only attaches to an existing local app-server. The caller
// owns the stream after the handshake and must close it to stop pending I/O.
func openCodexSocket(ctx context.Context) (io.ReadWriteCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, socket, err := codexControlSocket()
	if err != nil {
		return nil, err
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	// NewClient performs a blocking HTTP upgrade. Closing the socket also
	// interrupts a stalled handshake when the caller cancels before timeout.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	ws, err := upgradeCodexSocket(conn.(*net.UnixConn), path, socket)
	stop()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	ws.MaxPayloadBytes = codexSocketLimit - 1
	return &codexSocket{conn: conn, ws: ws}, nil
}

func codexControlSocket() (string, os.FileInfo, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", nil, err
		}
		home = filepath.Join(userHome, ".codex")
	}
	home = strings.TrimRight(home, "/")
	if !filepath.IsAbs(home) || filepath.Clean(home) != home {
		return "", nil, os.ErrPermission
	}
	if err := checkCodexParents(filepath.Dir(home)); err != nil {
		return "", nil, err
	}
	control := filepath.Join(home, "app-server-control")
	path := filepath.Join(control, "app-server-control.sock")
	if _, err := codexPrivateFile(home, os.ModeDir, 0o022); err != nil {
		return "", nil, err
	}
	if _, err := codexPrivateFile(control, os.ModeDir, 0o077); err != nil {
		return "", nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return "", nil, os.ErrPermission
		}
		dest, err := os.Readlink(path)
		if err != nil {
			return "", nil, err
		}
		// Current Codex uses an absolute link even for short CODEX_HOME paths.
		// Accept just its per-user daemon directory and a single socket name.
		base := "/tmp"
		if runtime.GOOS == "darwin" {
			base = "/private/tmp"
		}
		daemon := filepath.Join(base, "codex-daemon-"+strconv.Itoa(os.Geteuid()))
		if !validCodexDaemonTarget(daemon, dest) {
			return "", nil, os.ErrPermission
		}
		if _, err := codexPrivateFile(daemon, os.ModeDir, 0o077); err != nil {
			return "", nil, err
		}
		path = dest
	}
	info, err = codexPrivateFile(path, os.ModeSocket, 0o077)
	if err != nil {
		return "", nil, err
	}
	return path, info, nil
}

var daemonSocketName = regexp.MustCompile("^[a-f0-9]{64}$")

func validCodexDaemonTarget(daemon, dest string) bool {
	return dest == filepath.Join(daemon, filepath.Base(dest)) && daemonSocketName.MatchString(filepath.Base(dest))
}

func codexPrivateFile(path string, kind, deny os.FileMode) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode().Type() != kind || info.Mode()&deny != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, os.ErrPermission
	}
	return info, nil
}

func upgradeCodexSocket(conn *net.UnixConn, path string, socket os.FileInfo) (*websocket.Conn, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, err
	}
	var uid uint32
	var peerErr error
	if err := raw.Control(func(fd uintptr) { uid, peerErr = codexPeerUID(int(fd)) }); err != nil {
		return nil, err
	}
	if peerErr != nil {
		return nil, peerErr
	}
	current, err := os.Lstat(path)
	if err != nil || uid != uint32(os.Geteuid()) || !os.SameFile(socket, current) {
		return nil, os.ErrPermission
	}
	// Host and Origin are handshake fields only. NewClient uses the Unix
	// connection above and never resolves a host or opens a TCP connection.
	config, err := websocket.NewConfig("ws://localhost/", "http://localhost")
	if err != nil {
		return nil, err
	}
	return websocket.NewClient(config, conn)
}

// codexSocket translates app-server text frames to turnRPC's JSONL stream.
// turnRPC has one reader and one writer. They can be interrupted by Close.
type codexSocket struct {
	conn    net.Conn
	ws      *websocket.Conn
	pending bytes.Buffer
}

func (s *codexSocket) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if s.pending.Len() == 0 {
		codec := websocket.Codec{Unmarshal: func(data []byte, kind byte, _ any) error {
			if kind != websocket.TextFrame || !utf8.Valid(data) {
				return websocket.ErrNotSupported
			}
			// Compact accepts pretty-printed JSON but rejects multiple documents.
			if err := json.Compact(&s.pending, data); err != nil {
				return err
			}
			return s.pending.WriteByte('\n')
		}}
		if err := codec.Receive(s.ws, nil); err != nil {
			return 0, err
		}
	}
	return s.pending.Read(p)
}

func (s *codexSocket) Write(p []byte) (int, error) {
	if len(p) > codexSocketLimit {
		return 0, websocket.ErrFrameTooLarge
	}
	data, ok := bytes.CutSuffix(p, []byte{'\n'})
	if !ok || bytes.ContainsAny(data, "\r\n") || !utf8.Valid(data) || !json.Valid(data) {
		return 0, errors.New("Codex 请求必须是单条 JSON 消息。")
	}
	if _, err := s.ws.Write(data); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *codexSocket) Close() error {
	// A WebSocket close frame can itself wait on a blocked writer. Closing
	// our own descriptor directly unblocks both turnRPC goroutines.
	err := s.conn.Close()
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

// Only the root-owned /tmp and /var aliases used on macOS may be symlinks.
func checkCodexParents(dir string) error {
	for ; dir != "/"; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() && !(runtime.GOOS == "darwin" && (dir == "/var" || dir == "/tmp") && info.Sys().(*syscall.Stat_t).Uid == 0 && info.Mode()&os.ModeSymlink != 0) {
			return os.ErrPermission
		}
	}
	return nil
}
