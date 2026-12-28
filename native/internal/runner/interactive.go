package runner

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RPC ids never leave this adapter. Callbacks run serially even when the
// client withdraws an input form.
func interact(ctx context.Context, t Turn, h Hooks) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(t.Prompt) == "" || len(t.Prompt) > 1<<20 {
		return errors.New("执行内容为空或超过 1 MiB。")
	}
	if !filepath.IsAbs(t.Executable) || !filepath.IsAbs(t.Workspace) || h.Session == nil {
		return errors.New("缺少客户端、工作区或会话验证。")
	}
	if t.Resume != "" && !clientSessionID.MatchString(t.Resume) {
		return errors.New("无效的会话标识。")
	}
	var args []string
	switch t.Engine {
	case "codex":
		args = []string{"app-server", "--listen", "stdio://"}
	case "opencode", "pi":
		if _, err := ResolveForWorkspace(t.Engine, t.Executable, t.Workspace); err != nil {
			return err
		}
		if err := ValidateModel(t.Engine, t.Model); err != nil {
			return err
		}
		if t.Provider != "" {
			return errors.New("提供方和模型请一起填入模型名称。")
		}
		if t.Engine == "pi" {
			return piSubprocess(ctx, t, h)
		}
		args = []string{"acp"}
	case "dsh":
		if t.Provider == "" || t.Model == "" || !ValidModelID(t.Provider) || !ValidModelID(t.Model) {
			return errors.New("请检查 DSH SDK 的模型和提供方。")
		}
		// The path is fixed at confirmation. Revalidate it without
		// discovery in case a launcher now points into the workspace.
		if _, err := ResolveForWorkspace("dsh", t.Executable, t.Workspace); err != nil {
			return err
		}
		args = []string{"--profile", "sdk"}
	default:
		return errors.New("不支持此客户端。")
	}

	err := subprocessTurn(ctx, t, h, args)
	// Only a refused resume is eligible. Never retry after binding a
	// session, sending input or losing a response to turn/start.
	var busy *codexWriterBusy
	if !errors.As(err, &busy) || ctx.Err() != nil {
		return err
	}
	conn, openErr := openCodexSocket(ctx)
	if ctx.Err() != nil {
		if conn != nil {
			_ = conn.Close()
		}
		return ctx.Err()
	}
	if openErr != nil {
		return err
	}
	return continueSharedCodex(ctx, t, h, conn, busy)
}

func subprocessTurn(ctx context.Context, t Turn, h Hooks, args []string) (err error) {
	// Keep the transport alive briefly on cancellation to send turn/interrupt
	// or shutdown first. prepare kills the process group if EOF is ignored.
	lifetime, kill := context.WithCancel(context.Background())
	defer kill()
	cmd, err := ClientCommand(lifetime, t.Executable, args...)
	if err != nil {
		return err
	}
	cmd.Dir = t.Workspace
	cmd.Env, err = interactiveEnv(cmd, t)
	if err != nil {
		return err
	}
	prepare(cmd)
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer output.Close()
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("无法启动 %s，请检查客户端路径和运行环境。%w", t.Engine, err)
	}
	rpc := newTurnRPC(ctx, t, h)
	go rpc.read(lifetime, output)
	go rpc.write(lifetime, input)
	defer func() {
		close(rpc.writes)
		timer := time.AfterFunc(2*time.Second, kill)
		defer timer.Stop()
		if waitErr := cmd.Wait(); waitErr != nil && err == nil && (t.Engine == "opencode" || t.Engine == "pi") {
			err = fmt.Errorf("%s 客户端未正常退出，已停止接力。%w", t.Engine, waitErr)
		}
		if err == nil {
			err = ctx.Err()
		}
	}()
	switch t.Engine {
	case "opencode":
		err = rpc.openCode(t)
	case "pi":
		err = rpc.piTurn(t)
	case "dsh":
		err = rpc.deepseek(t)
	default:
		err = rpc.codex(t)
	}
	return rpc.finish(err)
}

func newTurnRPC(ctx context.Context, t Turn, h Hooks) *turnRPC {
	return &turnRPC{
		ctx: ctx, engine: t.Engine, dsh: t.Engine == "dsh", ui: h,
		frames: make(chan packet, 2), writes: make(chan []byte, 16),
		text: capture{limit: 256 << 10, notify: h.Output},
	}
}

func (r *turnRPC) finish(err error) error {
	if r.ui.Output != nil && r.text.buf.Len() != 0 {
		r.ui.Output(r.text.text())
	}
	if r.ctx.Err() != nil && !errors.Is(err, errSharedTurnUnconfirmed) {
		return r.ctx.Err()
	}
	return err
}

func interactiveEnv(cmd *exec.Cmd, turn Turn) ([]string, error) {
	pinned := turn.SpecRuneCLI != "" && (turn.Engine == "pi" || turn.Engine == "opencode")
	// Never let an inherited shell context direct work to an unrelated task.
	var env []string
	for _, entry := range cmd.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "SPECRUNE_BIN", "SPECRUNE_REPO", "SPECRUNE_AUTO_UPDATE":
			if pinned {
				continue
			}
		case "PATH", "DSH_SESSION_ID", "CODEX_THREAD_ID", "SPECRUNE_CONTEXT_ID",
			"PI_SESSION_ID", "PI_SESSION_FILE", "OPENCODE_SESSION_ID":
			continue
		}
		env = append(env, entry)
	}
	if !pinned {
		return append(env, "PATH="+ClientSearchPath(turn.Executable, cmd.Dir)), nil
	}
	// Task instructions invoke bare specrune. Keep the client and its
	// interpreters behind the verified CLI, using ClientSearchPath's filters.
	search := newClientSearch(cmd.Dir)
	search.paths = append([]string{filepath.Dir(turn.Executable)}, search.paths...)
	dirs := search.dirs(turn.SpecRuneCLI)
	dir := filepath.Dir(turn.SpecRuneCLI)
	cli, err := exec.LookPath(filepath.Join(dir, "specrune"))
	if len(dirs) == 0 || dirs[0] != dir || err != nil || cli != turn.SpecRuneCLI {
		return nil, errors.New("无法在客户端中使用内置 SpecRune CLI，请检查应用资源和宿主缓存。")
	}
	env = append(env, "SPECRUNE_BIN="+turn.SpecRuneCLI, "SPECRUNE_AUTO_UPDATE=0")
	return append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator))), nil
}

var clientSessionID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,159}$")

type object map[string]any

func (o object) get(key string) object {
	v, _ := o[key].(map[string]any)
	return v
}

func (o object) str(key string) string {
	v, _ := o[key].(string)
	return v
}

type frame struct {
	JSONRPC               string
	Method                string
	ID                    any
	Params, Result, Error object
}

type packet struct {
	data []byte
	err  error
}

type turnRPC struct {
	ctx          context.Context
	engine       string
	dsh          bool
	shared       bool
	ui           Hooks
	nextID       int
	frames       chan packet
	writes       chan []byte
	backlog      []frame
	backlogBytes int
	text         capture
}

func (r *turnRPC) activity(s string) {
	if r.ui.Activity != nil {
		r.ui.Activity(shortMessage(s))
	}
}

func shortMessage(s string) string {
	if len(s) <= 1024 {
		return s
	}
	return strings.ToValidUTF8(s[:1024], "") + "…"
}

func (r *turnRPC) bind(t Turn, id string) error {
	if !clientSessionID.MatchString(id) || t.Resume != "" && t.Resume != id {
		return errors.New("客户端返回的会话标识无效或与原会话不符。")
	}
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if err := r.ui.Session(id); err != nil {
		return err
	}
	return r.ctx.Err()
}

func (r *turnRPC) accepted() error {
	if r.ui.Accepted != nil {
		return r.ui.Accepted()
	}
	return nil
}

func sameWorkspace(a, b string) bool {
	if !filepath.IsAbs(b) {
		return false
	}
	want, e1 := os.Stat(a)
	got, e2 := os.Stat(b)
	return e1 == nil && e2 == nil && os.SameFile(want, got)
}

func (r *turnRPC) read(lifetime context.Context, src io.Reader) {
	scanner := bufio.NewScanner(src)
	scanner.Buffer(nil, 16<<20)
	for scanner.Scan() {
		select {
		case r.frames <- packet{data: bytes.Clone(scanner.Bytes())}:
		case <-lifetime.Done():
			return
		}
	}
	err := scanner.Err()
	if err == nil {
		err = errors.New("客户端意外退出，请检查路径、版本和运行环境。")
	} else {
		err = fmt.Errorf("无法读取客户端消息（单条上限 16 MiB）。%w", err)
	}
	select {
	case r.frames <- packet{err: err}:
	case <-lifetime.Done():
	}
}

func (r *turnRPC) write(lifetime context.Context, dst io.WriteCloser) {
	defer dst.Close()
	for data := range r.writes {
		if _, err := dst.Write(data); err != nil {
			select {
			case r.frames <- packet{err: fmt.Errorf("客户端管道写入失败。%w", err)}:
			case <-lifetime.Done():
			}
			return
		}
	}
}

func (r *turnRPC) send(body object) error {
	if r.dsh || r.engine == "opencode" {
		body["jsonrpc"] = "2.0"
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	select {
	case r.writes <- append(data, '\n'):
		return nil
	default:
		return errors.New("客户端未及时读取输入，已中止。")
	}
}

func (r *turnRPC) request(method string, params object) (json.Number, error) {
	r.nextID++
	id := json.Number(strconv.Itoa(r.nextID))
	return id, r.send(object{"method": method, "id": id, "params": params})
}

func (r *turnRPC) unsupported(id any) error {
	return r.send(object{"id": id, "error": object{"code": -32601, "message": "Method not supported"}})
}

func (p packet) decode() (frame, error) {
	var f frame
	if p.err != nil {
		return f, p.err
	}
	d := json.NewDecoder(bytes.NewReader(p.data))
	d.UseNumber()
	if err := d.Decode(&f); err != nil || len(bytes.TrimSpace(p.data[d.InputOffset():])) != 0 {
		return frame{}, nil // A launcher can print text before the first frame.
	}
	switch f.ID.(type) {
	case nil, string, json.Number:
	default:
		return frame{}, errors.New("客户端请求标识无效。")
	}
	if f.Method == "" && f.Error != nil {
		return f, errors.New(shortMessage(cmp.Or(f.Error.str("message"), "客户端调用失败。")))
	}
	return f, nil
}

func (r *turnRPC) next(ctx context.Context) (frame, error) {
	if err := ctx.Err(); err != nil {
		return frame{}, err
	}
	if len(r.backlog) != 0 {
		f := r.backlog[0]
		r.backlog[0] = frame{}
		r.backlog = r.backlog[1:]
		if len(r.backlog) == 0 {
			r.backlogBytes = 0
		}
		return f, nil
	}
	select {
	case <-ctx.Done():
		return frame{}, ctx.Err()
	case p := <-r.frames:
		return r.decodeFrame(p)
	}
}

func (r *turnRPC) decodeFrame(p packet) (frame, error) {
	if r.engine == "pi" {
		return p.piFrame()
	}
	f, err := p.decode()
	// OpenCode can send provider diagnostics in any RPC error, including
	// while a permission request is pending. Keep the payload out of history.
	if r.engine == "opencode" && (err != nil || f.JSONRPC != "2.0") {
		return frame{}, errors.New("OpenCode 连接中断或返回了无效的 ACP 响应。")
	}
	return f, err
}

func (r *turnRPC) handshake(method string, params object) (object, error) {
	id, err := r.request(method, params)
	if err != nil {
		return nil, err
	}
	timeout := 90 * time.Second
	if r.shared {
		timeout = 5 * time.Second
	}
	ctx, done := context.WithTimeout(r.ctx, timeout)
	defer done()
	for {
		f, err := r.next(ctx)
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("客户端启动超时。")
		}
		if err != nil {
			if r.dsh && f.Error != nil {
				return nil, dshHandshakeError(method)
			}
			if !r.dsh && !r.shared && method == "thread/resume" && f.ID == id &&
				f.Error.str("message") == "thread "+params.str("threadId")+" already has an active writer" {
				return nil, &codexWriterBusy{err}
			}
			return nil, err
		}
		if f.Method != "" && f.ID != nil {
			if r.shared {
				continue
			}
			if err := r.unsupported(f.ID); err != nil {
				return nil, err
			}
		} else if f.ID == id {
			if f.Result == nil {
				return nil, fmt.Errorf("%s 缺少响应结果。", method)
			}
			return f.Result, nil
		}
	}
}
