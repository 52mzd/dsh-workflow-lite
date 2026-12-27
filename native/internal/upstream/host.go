// Package upstream connects a trusted desktop host to the original workflow
// service built by desktop/scripts/build-host.mjs. No HTTP listener is needed.
package upstream

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ManagedPhase identifies a confirmed completion in a multi-client report.
// The original launcher sees one observation with the latest host. The local
// timeline also needs to retain which host produced each individual phase.
type ManagedPhase struct {
	ID, Host string
	At       int64
}

// Session describes observations, never authority to control a client.
type Session struct {
	ID       string          `json:"id"`
	Cwd      string          `json:"cwd"`
	Host     string          `json:"host"`
	Task     string          `json:"task,omitempty"`
	Running  bool            `json:"running,omitempty"`
	Steps    []string        `json:"steps,omitempty"`
	Started  int64           `json:"started,omitempty"`
	Updated  int64           `json:"updated,omitempty"`
	External json.RawMessage `json:"external,omitempty"`
	Managed  []ManagedPhase  `json:"-"`
	// Only native run history produces this aggregate. It remains a
	// read-only source, never an addressable client in the editor.
	RelaySnapshot bool `json:"relaySnapshot,omitempty"`
}

// Request is assembled by Go. Roots and Sessions must be supplied by the
// trusted workspace registry, never copied from a WebView message.
type Request struct {
	Method   string          `json:"method"`
	Target   json.RawMessage `json:"target,omitempty"`
	Args     json.RawMessage `json:"args,omitempty"`
	Root     string          `json:"root,omitempty"`
	Roots    []string        `json:"roots,omitempty"`
	Sessions []Session       `json:"sessions,omitempty"`
}

type response struct {
	ID       uint64          `json:"id"`
	Result   json.RawMessage `json:"result"`
	Error    string          `json:"error"`
	Event    string          `json:"event"`
	Delivery string          `json:"delivery"`
}

var ErrClosed = errors.New("工作流服务已关闭")

const (
	deliveryRefused = "此版本不支持由工作流服务控制客户端会话"
	callTimeout     = 90 * time.Second
	shutdownTimeout = 5 * time.Second
)

type outbound struct {
	ctx  context.Context
	data []byte
}

// Host owns both pipes and all request IDs for a single workflow service.
type Host struct {
	seq     atomic.Uint64
	mu      sync.Mutex
	closed  bool
	pending map[uint64]chan response
	queue   chan outbound
	done    chan struct{}
	err     error // final error, only read after done
	cmd     *exec.Cmd
	stdout  io.ReadCloser
}

// Start launches the bundled workflow service with its own data directory.
func Start(nodePath, scriptPath, dataDir string) (*Host, error) {
	if !filepath.IsAbs(scriptPath) || !filepath.IsAbs(dataDir) {
		return nil, errors.New("工作流服务和数据目录需要绝对路径")
	}
	if info, err := os.Stat(scriptPath); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("找不到工作流服务，请重新构建桌面应用")
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}
	cmd := exec.Command(nodePath, scriptPath)
	cmd.Dir, cmd.Stderr = dataDir, os.Stderr
	configureProcess(cmd)
	for _, pair := range cmd.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "NODE_OPTIONS", "NODE_PATH", "DSH_SESSION_ID", "CODEX_THREAD_ID", "SPECRUNE_BIN", "SPECRUNE_BIN_APP", "WF_DATA_DIR", "DSH_HOME", "GIT_TERMINAL_PROMPT":
			continue
		}
		cmd.Env = append(cmd.Env, pair)
	}
	cmd.Env = append(cmd.Env, "WF_DATA_DIR="+dataDir, "DSH_HOME="+filepath.Join(dataDir, "dsh"), "GIT_TERMINAL_PROMPT=0")

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		return nil, fmt.Errorf("无法启动工作流服务: %w", err)
	}
	h := &Host{
		cmd: cmd, stdout: stdout,
		pending: make(map[uint64]chan response),
		queue:   make(chan outbound, 128), done: make(chan struct{}),
	}
	go h.write(stdin)
	go h.read()
	return h, nil
}

// Call returns the service's raw result, including any upstream RPC error
// envelope. An expired request must not intercept another request's reply.
func (h *Host) Call(ctx context.Context, req Request) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id := h.seq.Add(1)
	data, err := json.Marshal(struct {
		ID uint64 `json:"id"`
		Request
	}{id, req})
	if err != nil {
		return nil, err
	}
	reply := make(chan response, 1)
	if err := h.enqueue(outbound{ctx, data}, id, reply); err != nil {
		return nil, err
	}
	select {
	case r := <-reply:
		if r.Error != "" {
			return nil, errors.New(r.Error)
		}
		if r.Result == nil {
			return json.RawMessage("null"), nil
		}
		return r.Result, nil
	case <-ctx.Done():
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (h *Host) enqueue(item outbound, id uint64, reply chan response) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return ErrClosed
	}
	select {
	case h.queue <- item:
		if reply != nil {
			h.pending[id] = reply
		}
		return nil
	default:
		return errors.New("工作流服务正忙，请稍后再试")
	}
}

func (h *Host) write(w io.WriteCloser) {
	defer w.Close()
	for item := range h.queue {
		if item.ctx.Err() != nil {
			continue
		}
		if _, err := w.Write(append(item.data, '\n')); err != nil {
			h.shutdown()
			return
		}
	}
}

// The service handles delivery receipts outside its serial RPC queue. A
// synchronous Call here would deadlock the request that emitted the event.
func (h *Host) receive(r response) error {
	if r.Event != "" {
		if r.Delivery == "" {
			return nil
		}
		ack, err := json.Marshal(map[string]any{
			"id": h.seq.Add(1), "method": "delivery", "delivery": r.Delivery,
			"ok": false, "error": deliveryRefused,
		})
		if err != nil {
			return err
		}
		err = h.enqueue(outbound{context.Background(), ack}, 0, nil)
		if errors.Is(err, ErrClosed) {
			// EOF rejects deliveries during shutdown.
			return nil
		}
		return err
	}
	h.mu.Lock()
	reply := h.pending[r.ID]
	delete(h.pending, r.ID)
	h.mu.Unlock()
	if reply != nil {
		reply <- r
	}
	return nil
}

func (h *Host) read() {
	// ReadBytes permits complete workflows larger than Scanner's 64 KiB.
	in := bufio.NewReader(h.stdout)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			if !errors.Is(err, io.EOF) {
				h.err = err
			}
			break
		}
		var msg response
		if err := json.Unmarshal(line, &msg); err != nil {
			h.err = fmt.Errorf("工作流服务返回无效消息: %w", err)
			break
		}
		if err := h.receive(msg); err != nil {
			h.err = err
			break
		}
	}
	h.stdout.Close()
	h.shutdown()
	h.err = errors.Join(h.err, h.cmd.Wait())
	h.mu.Lock()
	for id, reply := range h.pending {
		reply <- response{Error: "本机工作流服务已退出，请检查 Node.js 和应用资源。"}
		delete(h.pending, id)
	}
	h.mu.Unlock()
	close(h.done)
}

func (h *Host) shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	close(h.queue)
	go func() {
		select {
		case <-h.done:
		case <-time.After(shutdownTimeout):
			_ = h.cmd.Process.Kill()
			// A long-lived child of the service might still hold the pipe.
			// Unblock the reader so it can reap the original process.
			_ = h.stdout.Close()
		}
	}()
}

// Close stops accepting calls, drains queued writes and sends EOF. The
// upstream service commits pending work and releases its trigger lock on EOF.
func (h *Host) Close() error {
	h.shutdown()
	<-h.done
	return h.err
}
