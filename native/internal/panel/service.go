package panel

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

// Roots and Grants are always supplied by the native registry and directory
// chooser. Never accept these fields from a WebView request.
type Request struct {
	Method string   `json:"method"`
	Path   string   `json:"path"`
	Active string   `json:"active"`
	Roots  []string `json:"roots"`
	Grants []string `json:"grants"`
	Codex  string   `json:"codex"` // Resolved by the same runner as the client settings.
}

// The panel consumes the original result, including structured CLI failures.
// Registry changes are private to the native host.
type Reply struct {
	Result json.RawMessage `json:"result"`
	Add    []string        `json:"add,omitempty"`
	Remove []string        `json:"remove,omitempty"`
}

type response struct {
	ID    uint64 `json:"id"`
	Error string `json:"error,omitempty"`
	Reply
}

type outgoing struct {
	ctx  context.Context
	data []byte
}

const (
	maxPending       = 64
	maxRequest       = 1 << 20
	maxReply         = 64 << 20 // multiple documents and CLI output in one result
	timeout          = 1350 * time.Second
	hostCheckTimeout = 9 * time.Second
)

var ErrClosed = errors.New("项目面板服务已关闭")

// Service lazily starts one reusable panel process. Out-of-order replies are
// matched inside a single generation. A crashed host is replaced only on the
// next request, never by replaying a possibly committed operation.
type Service struct {
	node, script, data string
	tools              *hostkit.Store
	seq                atomic.Uint64
	mu                 sync.Mutex
	closed             bool
	current            *worker
}

type worker struct {
	cmd      *exec.Cmd
	cancel   context.CancelFunc
	out      io.ReadCloser
	queue    chan outgoing
	done     chan struct{}
	pending  map[uint64]chan response
	stopping bool
	err      error
}

func New(node, script, data string) *Service {
	return &Service{node: node, script: script, data: data, tools: hostkit.New(filepath.Dir(script), data)}
}

func (s *Service) Request(parent context.Context, req Request) (Reply, error) {
	u, err := Parse(req.Method, req.Path)
	if err != nil {
		return Reply{}, err
	}
	if err := parent.Err(); err != nil {
		return Reply{}, err
	}
	if u.Path == "/specrune/hosts" && u.Query().Has("host") {
		// A slow row must not stop the shared worker or an unrelated install.
		// Include the cost of checking and extracting the local archives.
		ctx, cancel := context.WithTimeout(parent, hostCheckTimeout)
		defer cancel()
		reply, err := s.request(ctx, req, u)
		if parent.Err() == nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Reply{}, errors.New("本地检查超时（9 秒），请重试该宿主。")
		}
		return reply, err
	}
	return s.request(parent, req, u)
}

func (s *Service) request(parent context.Context, req Request, u *url.URL) (Reply, error) {
	// The JS registry treats missing arrays as invalid, even for a new
	// installation with no projects and no folder grants.
	if req.Roots == nil {
		req.Roots = []string{}
	}
	if req.Grants == nil {
		req.Grants = []string{}
	}
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return Reply{}, ErrClosed
	}
	kit, err := s.installation(parent, u)
	if err != nil {
		return Reply{}, err
	}
	// The panel process can outlive several workspace and client switches.
	// Resolve the launcher's interpreter with the same exclusions as a turn.
	var codexPath string
	if kit != nil && req.Codex != "" {
		codexPath = runner.ClientSearchPath(req.Codex, req.Active)
	}
	id := s.seq.Add(1)
	data, err := json.Marshal(struct {
		ID        uint64       `json:"id"`
		Kit       *hostkit.Kit `json:"kit,omitempty"`
		CodexPath string       `json:"codexPath,omitempty"`
		Request
	}{id, kit, codexPath, req})
	if err != nil || len(data) > maxRequest {
		return Reply{}, invalid
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	result := make(chan response, 1)
	w, err := s.enqueue(id, outgoing{ctx, append(data, '\n')}, result)
	if err != nil {
		return Reply{}, err
	}
	select {
	case r := <-result:
		if r.Error != "" {
			return Reply{}, errors.New(r.Error)
		}
		return r.Reply, nil
	case <-ctx.Done():
		s.mu.Lock()
		delete(w.pending, id)
		if parent.Err() == nil {
			s.stop(w)
		}
		s.mu.Unlock()
		return Reply{}, ctx.Err()
	}
}

func (s *Service) enqueue(id uint64, msg outgoing, result chan response) (*worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	if s.current == nil {
		w, err := s.start()
		if err != nil {
			return nil, err
		}
		s.current = w
	}
	w := s.current
	if w.stopping {
		return nil, ErrClosed
	}
	if len(w.pending) >= maxPending || len(w.queue) >= maxPending {
		return nil, errors.New("项目面板正忙，请稍后重试")
	}
	w.pending[id] = result
	w.queue <- msg
	return w, nil
}

func (s *Service) start() (*worker, error) {
	if !filepath.IsAbs(s.node) || !filepath.IsAbs(s.script) || !filepath.IsAbs(s.data) {
		return nil, errors.New("项目面板和数据目录需要绝对路径")
	}
	if info, err := os.Stat(s.script); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("安装包缺少项目面板，请重新构建应用。")
	}
	state := filepath.Join(s.data, "panel-state")
	if err := os.MkdirAll(state, 0700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, s.node, s.script)
	runner.PrepareCommand(cmd)
	cmd.Dir, cmd.Env, cmd.Stderr = s.data, environment(s.data, state), os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		in.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		in.Close()
		out.Close()
		return nil, fmt.Errorf("无法启动项目面板服务：%w", err)
	}
	w := &worker{
		cmd: cmd, cancel: cancel, out: out,
		queue: make(chan outgoing, maxPending), done: make(chan struct{}),
		pending: make(map[uint64]chan response),
	}
	go s.write(w, in)
	go s.read(w)
	return w, nil
}

func (s *Service) write(w *worker, in io.WriteCloser) {
	defer in.Close()
	for msg := range w.queue {
		if msg.ctx.Err() != nil {
			continue
		}
		if _, err := in.Write(msg.data); err != nil {
			s.mu.Lock()
			s.stop(w)
			s.mu.Unlock()
			return
		}
	}
}

func (s *Service) read(w *worker) {
	scan := bufio.NewScanner(w.out)
	scan.Buffer(nil, maxReply)
	var err error
	for scan.Scan() {
		var r response
		if json.Unmarshal(scan.Bytes(), &r) != nil || r.ID == 0 || (r.Result == nil && r.Error == "") {
			err = errors.New("项目面板返回了无效消息")
			break
		}
		s.mu.Lock()
		if ch := w.pending[r.ID]; ch != nil {
			delete(w.pending, r.ID)
			ch <- r
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	s.stop(w)
	s.mu.Unlock()
	w.out.Close()
	w.err = errors.Join(err, scan.Err(), w.cmd.Wait())
	w.cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = nil
	for _, ch := range w.pending {
		ch <- response{Error: "项目面板服务已退出，请检查应用资源和 Node.js 版本。"}
	}
	close(w.done)
}

// Called under s.mu. EOF lets the panel finish accepted writes. If the host
// stalls, SIGTERM asks the adapter to stop detached CLI children before the
// final process-group shutdown (taskkill /T on Windows).
func (s *Service) stop(w *worker) {
	if w.stopping {
		return
	}
	w.stopping = true
	close(w.queue)
	go func() {
		select {
		case <-w.done:
			return
		case <-time.After(5 * time.Second):
		}
		if runtime.GOOS != "windows" {
			_ = w.cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-w.done:
				return
			case <-time.After(2 * time.Second):
			}
		}
		w.cancel()
		w.out.Close()
	}()
}

// Close permanently stops accepting requests. An unused service starts no
// process and leaves no state directory behind.
func (s *Service) Close() error {
	s.mu.Lock()
	s.closed = true
	w := s.current
	if w == nil {
		s.mu.Unlock()
		return nil
	}
	s.stop(w)
	s.mu.Unlock()
	<-w.done
	return w.err
}
