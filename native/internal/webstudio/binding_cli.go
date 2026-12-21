//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

// Only the public CLI may compile a task snapshot or write a binding. Check
// both the generation and the reply across that process boundary.
func (ws *workspace) taskPrompt(ctx context.Context, entry follow.Entry, role string) (string, error) {
	if role != "research" && role != "implement" && role != "check" {
		return "", errors.New("请选择调研、实现或审查角色。")
	}
	t, err := ws.cliTask(entry)
	if err != nil {
		return "", err
	}
	var out struct {
		Task, Role, Context string
		Warnings            []string
	}
	if err := ws.runSpec(ctx, &out, "context", "compile", "--repo", ".", "--role", role, "--task", t.Ref); err != nil {
		return "", err
	}
	if _, err := ws.relayTask(t.ID, t.Generation); err != nil {
		return "", err
	}
	block := strings.TrimSpace(out.Context)
	if out.Task != t.Ref || out.Role != role || block == "" {
		return "", errors.New("SpecRune 没有返回所选任务和角色的上下文。")
	}
	var warnings []string
	for _, w := range out.Warnings {
		if !strings.Contains(block, w) {
			warnings = append(warnings, w)
		}
	}
	if len(warnings) > 0 {
		block = "[SpecRune] " + strings.Join(warnings, "\n") + "\n\n" + block
	}
	return block, nil
}

func (ws *workspace) bindTask(ctx context.Context, entry follow.Entry, host, session string) error {
	t, err := ws.cliTask(entry)
	if err != nil {
		return err
	}
	b, err := ws.pointer(host, session)
	if err != nil {
		return err
	}
	if b.Ref != "" {
		return errors.New("新会话已绑定任务，无法覆盖现有绑定。")
	}
	var out struct {
		TaskRef  string
		Degraded *bool
	}
	if err := ws.runSpec(ctx, &out, "task", "start", "--repo", ".", "--json", "--context-key", b.Key, t.Ref); err != nil {
		return err
	}
	if out.TaskRef != t.Ref || out.Degraded == nil || *out.Degraded {
		return errors.New("SpecRune 未确认任务绑定，已停止派发。")
	}
	return ws.verifyBinding(t, host, session)
}

func (ws *workspace) cliTask(entry follow.Entry) (follow.Entry, error) {
	t, err := ws.relayTask(entry.ID, entry.Generation)
	if err != nil {
		return follow.Entry{}, err
	}
	// Only ordinary files can be used as CLI inputs or existing outputs.
	// Missing optional paths may be created by the CLI under the project.
	project, err := os.OpenRoot(ws.path)
	if err != nil {
		return follow.Entry{}, err
	}
	defer project.Close()
	check := func(name string, dir bool) error {
		info, err := project.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || (dir && !info.IsDir()) || (!dir && !info.Mode().IsRegular()) {
			return fmt.Errorf("SpecRune 路径无效或包含链接：%s", name)
		}
		return nil
	}
	for _, sub := range []string{".state", ".state/snapshots", ".runtime", ".runtime/sessions", "spec"} {
		if err := check(".specrune/"+sub, true); err != nil {
			return follow.Entry{}, err
		}
	}
	for _, sub := range []string{"config.yaml", ".developer", ".state/snapshots/index.json", "workflow.md"} {
		if err := check(".specrune/"+sub, false); err != nil {
			return follow.Entry{}, err
		}
	}
	for _, sub := range []string{"prd.md", "design.md", "implement.md", "review.md", "implement.jsonl", "check.jsonl"} {
		if err := check(t.Ref+"/"+sub, false); err != nil {
			return follow.Entry{}, err
		}
	}
	return t, nil
}

// Desktop launchers can inherit a minimal PATH. Search only absolute
// directories outside the project, including for npm's node interpreter.
func specProgram(root string) (string, string, error) {
	paths := filepath.SplitList(os.Getenv("PATH"))
	if dir, err := os.UserHomeDir(); err == nil {
		for _, sub := range []string{".local/bin", ".volta/bin", ".npm-global/bin", ".cargo/bin", "AppData/Roaming/npm", "AppData/Local/Programs/nodejs"} {
			paths = append(paths, filepath.Join(dir, sub))
		}
	}
	if runtime.GOOS != "windows" {
		paths = append(paths, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
	}
	outside := func(path string) bool {
		if !filepath.IsAbs(path) {
			return false
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return false
		}
		rel, err := filepath.Rel(root, real)
		return err != nil || !filepath.IsLocal(rel)
	}
	var program string
	var dirs []string
	for _, dir := range paths {
		if !outside(dir) {
			continue
		}
		dirs = append(dirs, dir)
		if program != "" {
			continue
		}
		if exe, err := exec.LookPath(filepath.Join(dir, "specrune")); err == nil && outside(exe) {
			program = exe
		}
	}
	if program == "" {
		return "", "", errors.New("未找到全局 SpecRune CLI，请先安装 specrune。")
	}
	return program, strings.Join(dirs, string(os.PathListSeparator)), nil
}

// Retain bounded output while draining both pipes, including verbose hooks.
type specBuffer struct {
	data     []byte
	limit    int
	overflow bool
}

func (b *specBuffer) Write(p []byte) (int, error) {
	n := min(len(p), b.limit-len(b.data))
	b.data = append(b.data, p[:n]...)
	b.overflow = b.overflow || n < len(p)
	return len(p), nil
}

func (ws *workspace) runSpec(parent context.Context, out any, args ...string) error {
	exe, path, err := specProgram(ws.path)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = ws.path
	cmd.WaitDelay = 2 * time.Second
	runner.PrepareCommand(cmd)
	for _, pair := range cmd.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		key := strings.ToUpper(name)
		if key == "PATH" || key == "CODEX_THREAD_ID" || key == "SPECRUNE_CONTEXT_ID" || key == "CURSOR_CONVERSATION_ID" || key == "CURSOR_CONVERSATIONID" || key == "COPILOT_SESSIONID" ||
			strings.HasSuffix(key, "_SESSION_ID") || strings.HasSuffix(key, "_TRANSCRIPT_PATH") {
			continue
		}
		cmd.Env = append(cmd.Env, pair)
	}
	cmd.Env = append(cmd.Env, "PATH="+path, "NO_COLOR=1", "GIT_TERMINAL_PROMPT=0")
	stdout, stderr := &specBuffer{limit: 1 << 20}, &specBuffer{limit: 4096}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if msg := strings.TrimSpace(string(stderr.data)); msg != "" {
			return fmt.Errorf("SpecRune 执行失败：%s", msg)
		}
		return fmt.Errorf("SpecRune 执行失败：%w", err)
	}
	if stdout.overflow {
		return errors.New("SpecRune 输出超过 1 MiB。")
	}
	if err := json.Unmarshal(stdout.data, out); err != nil {
		return errors.New("SpecRune 未返回有效的 JSON，请检查 CLI 版本。")
	}
	return nil
}
