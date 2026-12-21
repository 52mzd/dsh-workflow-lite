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

// Finder and the other desktop launchers often start with only a system PATH.
func clientDirs() []string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		return []string{filepath.Join(os.Getenv("APPDATA"), "npm")}
	}
	dirs := []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, ".npm-global", "bin"), filepath.Join(home, ".volta", "bin"), filepath.Join(home, ".cargo", "bin"), "/opt/homebrew/bin", "/usr/local/bin"}
	if runtime.GOOS == "darwin" {
		dirs = append(dirs, "/Applications/Codex.app/Contents/Resources", "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS")
	}
	return dirs
}

// Resolve accepts a path selected by the desktop shell, or an empty string
// to search the machine. Never fall back silently if a selected client moved.
func Resolve(engine, path string) (string, error) {
	if !Available() {
		return "", ErrUnavailable
	}
	if engine != "codex" && engine != "dsh" {
		return "", errors.New("请选择 Codex 或 DSH。")
	}
	if path != "" {
		if filepath.IsAbs(path) && validProgram(path) {
			return path, nil
		}
		return "", fmt.Errorf("指定的 %s 程序不可用，请检查文件路径。", engine)
	}
	if exe, err := exec.LookPath(engine); err == nil && filepath.IsAbs(exe) && validProgram(exe) {
		return exe, nil
	}
	for _, dir := range clientDirs() {
		if !filepath.IsAbs(dir) {
			continue
		}
		if exe, err := exec.LookPath(filepath.Join(dir, engine)); err == nil && validProgram(exe) {
			return exe, nil
		}
	}
	return "", fmt.Errorf("没有找到 %s，请先安装客户端，或切换到已安装的客户端。", engine)
}

func validProgram(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".exe", ".bat", ".cmd":
			return true
		}
		return false
	}
	_, err = exec.LookPath(path)
	return err == nil
}

var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

// ValidateModel allows one identifier. The DSH headless CLI inherits its
// profile's model and does not expose the SDK's model override.
func ValidateModel(engine, model string) error {
	if model == "" {
		return nil
	}
	if engine != "codex" {
		return errors.New("DSH 使用 headless 配置中的模型。")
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

func invoke(ctx context.Context, req Request, prompt string, notify func(string)) error {
	// No shell interpolation: user prompts and previous answers travel via
	// stdin, including when the first line begins with an option-like token.
	cmd := exec.CommandContext(ctx, req.Executable, arguments(req.Engine, req.Model)...)
	cmd.Dir = req.Workspace
	cmd.Stdin = strings.NewReader(prompt)
	cmd.WaitDelay = 2 * time.Second
	prepare(cmd)
	if runtime.GOOS != "windows" {
		// Support client launchers which resolve their interpreter via env.
		paths := filepath.SplitList(os.Getenv("PATH"))
		paths = append(paths, filepath.Dir(req.Executable))
		for _, path := range clientDirs() {
			if filepath.IsAbs(path) {
				paths = append(paths, path)
			}
		}
		cmd.Env = append(cmd.Environ(), "PATH="+strings.Join(paths, string(os.PathListSeparator)))
	}
	stdout := &capture{limit: 256 << 10, notify: notify}
	stderr := &capture{limit: 8 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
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
