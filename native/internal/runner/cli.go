package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var ErrUnavailable = errors.New("当前平台不能启动本机客户端，请在 macOS、Windows 或 Linux 桌面版执行。")

func Available() bool {
	switch runtime.GOOS {
	case "darwin", "windows", "linux":
		return true
	}
	return false
}

func Find(engine string) (string, error) { return Resolve(engine, "") }

// PrepareCommand gives auxiliary tools the same cancellation and window
// behavior as the clients, including subprocesses of npm launchers.
func PrepareCommand(cmd *exec.Cmd) { prepare(cmd) }

var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

// ValidateModel allows one identifier. The DSH headless CLI inherits its
// profile's model and does not expose the SDK's model override.
func ValidateModel(engine, model string) error {
	if model == "" {
		return nil
	}
	switch engine {
	case "pi", "opencode":
		provider, name, ok := strings.Cut(model, "/")
		if !ok || provider == "" || name == "" || !modelID.MatchString(provider) ||
			!modelID.MatchString(name) || !modelID.MatchString(model) ||
			strings.Contains(name, "//") || strings.HasSuffix(name, "/") {
			return errors.New("请使用 提供方/模型 的格式，或留空沿用客户端配置。")
		}
		return nil
	case "dsh":
		return errors.New("DSH 使用 headless 配置中的模型。")
	case "codex":
	default:
		return errors.New("不支持此客户端。")
	}
	if !ValidModelID(model) {
		return errors.New("请输入有效的模型名，或留空沿用客户端配置。")
	}
	return nil
}

// ValidModelID accepts an optional model or provider identifier for either SDK.
func ValidModelID(id string) bool { return id == "" || modelID.MatchString(id) }

func arguments(engine, model string) []string {
	if engine == "dsh" {
		return []string{"--profile", "headless", "--permission-mode", "read-only", "-"}
	}
	args := []string{"exec", "--sandbox", "read-only", "--color", "never", "--skip-git-repo-check"}
	if model != "" {
		args = append(args, "--model", model)
	}
	return append(args, "-")
}

var launcherArg = regexp.MustCompile(`^[\pL\pN_./:\\@+ -]+$`)

// ClientCommand launches a desktop client with protocol arguments only.
// Windows npm shims need an explicit command interpreter. Implicit batch
// execution can leave the child's stdin open after the last byte was sent.
// Expand the quoted path once, with AutoRun and delayed expansion disabled.
// Messages stay on stdin. Callers filtering the environment must retain
// the launcher variable from cmd.Environ().
func ClientCommand(ctx context.Context, exe string, args ...string) (*exec.Cmd, error) {
	if !filepath.IsAbs(exe) {
		return nil, errors.New("请指定客户端程序的完整路径。")
	}
	ext := strings.ToLower(filepath.Ext(exe))
	if runtime.GOOS != "windows" || ext != ".cmd" && ext != ".bat" {
		return exec.CommandContext(ctx, exe, args...), nil
	}
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) || strings.ContainsAny(exe, "\"\r\n\x00") {
		return nil, errors.New("请检查 Windows 客户端的启动路径。")
	}
	for _, arg := range args {
		if !launcherArg.MatchString(arg) {
			return nil, errors.New("客户端启动参数无效。")
		}
	}
	params := []string{"/d", "/v:off", "/c", "%WORKFLOW_LITE_CLIENT%"}
	cmd := exec.CommandContext(ctx, filepath.Join(root, "System32", "cmd.exe"), append(params, args...)...)
	// cmd.exe otherwise checks the active project before PATH for node.exe.
	cmd.Env = append(cmd.Environ(), "NoDefaultCurrentDirectoryInExePath=1", `WORKFLOW_LITE_CLIENT="`+exe+`"`)
	return cmd, nil
}

func invoke(ctx context.Context, req Request, prompt string, notify func(string)) error {
	// No shell interpolation: user prompts and previous answers travel via
	// stdin, including when the first line begins with an option-like token.
	cmd, err := ClientCommand(ctx, req.Executable, arguments(req.Engine, req.Model)...)
	if err != nil {
		return err
	}
	cmd.Dir = req.Workspace
	cmd.Stdin = strings.NewReader(prompt)
	cmd.WaitDelay = 2 * time.Second
	prepare(cmd)
	cmd.Env = append(cmd.Environ(), "PATH="+ClientSearchPath(req.Executable, req.Workspace))
	stdout := &capture{limit: 256 << 10, notify: notify}
	stderr := &capture{limit: 8 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err = cmd.Run()
	output := stdout.text()
	if output != "" {
		notify(output)
	}
	if err != nil {
		return fmt.Errorf("%s 执行失败，%w %s", req.Engine, err, stderr.text())
	}
	if output == "" {
		return fmt.Errorf("%s 没有返回结果。%s", req.Engine, stderr.text())
	}
	return nil
}

// The command pipes must keep draining even if a client is very verbose.
type capture struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
	last      time.Time
	notify    func(string)
}

func (c *capture) Write(p []byte) (int, error) {
	n := len(p)
	if n > c.limit {
		p = p[n-c.limit:]
		c.truncated = true
	}
	if remove := c.buf.Len() + len(p) - c.limit; remove > 0 {
		c.buf.Next(remove)
		c.truncated = true
	}
	c.buf.Write(p)
	if c.notify != nil && time.Since(c.last) >= 150*time.Millisecond {
		c.last = time.Now()
		c.notify(c.text())
	}
	return n, nil
}

const clipped = "…（仅保留末尾内容）\n"

func (c *capture) text() string {
	s := strings.TrimSpace(strings.ToValidUTF8(c.buf.String(), ""))
	if c.truncated {
		return clipped + s
	}
	return s
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return clipped + strings.ToValidUTF8(s[len(s)-n:], "")
}
