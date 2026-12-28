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
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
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
	return ws.checkedCLIPaths(t)
}

func (ws *workspace) checkedCLIPaths(t follow.Entry) (follow.Entry, error) {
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

type taskProgram struct {
	exe, path string
	bundled   bool
	file      os.FileInfo
}

// Revalidate the kit on every invocation. A missing bundle allows the
// legacy CLI only if the workspace has not already selected another source.
func (ws *workspace) taskProgram(ctx context.Context) (taskProgram, error) {
	if err := ws.check(); err != nil {
		return taskProgram{}, err
	}
	var cli string
	if ws.tools != nil {
		var err error
		cli, err = ws.tools.kit.TaskCLI(ctx)
		if err != nil {
			return taskProgram{}, err
		}
	}
	p, err := specProgram(ws.path, cli)
	if err != nil {
		return taskProgram{}, err
	}
	if err := ws.check(); err != nil {
		return taskProgram{}, err
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if old := ws.program; old != nil {
		if old.bundled != p.bundled || old.exe != p.exe || !os.SameFile(old.file, p.file) ||
			old.file.Size() != p.file.Size() || !old.file.ModTime().Equal(p.file.ModTime()) {
			return taskProgram{}, errors.New("SpecRune CLI 已变化，请重新打开项目并核对后重试。")
		}
	} else {
		ws.program = &p
	}
	return p, nil
}

// Desktop launchers can inherit a minimal PATH. Search only absolute
// directories outside the project, including for npm's node interpreter.
func specProgram(root, bundled string) (taskProgram, error) {
	paths := filepath.SplitList(panel.SearchPath())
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
	program := bundled
	if program != "" && !outside(program) {
		return taskProgram{}, errors.New("内置 SpecRune CLI 位置无效。")
	}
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
		return taskProgram{}, errors.New("未找到全局 SpecRune CLI，请先安装 specrune。")
	}
	info, err := os.Stat(program)
	if err != nil || !info.Mode().IsRegular() {
		return taskProgram{}, errors.New("无法核实 SpecRune CLI，请检查安装。")
	}
	return taskProgram{exe: program, path: strings.Join(dirs, string(os.PathListSeparator)), bundled: bundled != "", file: info}, nil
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
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	program, err := ws.taskProgram(ctx)
	if err != nil {
		return err
	}
	data, _, err := ws.specOutput(ctx, program, args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("SpecRune 未返回有效的 JSON，请检查 CLI 版本。")
	}
	return nil
}

// task validate returns useful JSON even with an exit status of one.
// Only that query may interpret an unsuccessful reply.
func (ws *workspace) specOutput(ctx context.Context, program taskProgram, args ...string) ([]byte, int, error) {
	cmd, err := runner.ClientCommand(ctx, program.exe, args...)
	if err != nil {
		return nil, -1, err
	}
	cmd.Dir = ws.path
	specEnv(cmd, program.path)
	data, diagnostic, code, err := boundedOutput(ctx, cmd, 1<<20)
	if err != nil && diagnostic != "" {
		return data, code, fmt.Errorf("SpecRune 执行失败：%s", diagnostic)
	}
	if err != nil {
		return data, code, fmt.Errorf("SpecRune 执行失败：%w", err)
	}
	return data, code, nil
}

func boundedOutput(ctx context.Context, cmd *exec.Cmd, limit int) ([]byte, string, int, error) {
	cmd.WaitDelay = 2 * time.Second
	runner.PrepareCommand(cmd)
	stdout, stderr := &specBuffer{limit: limit}, &specBuffer{limit: 4096}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, "", -1, ctx.Err()
	}
	if stdout.overflow {
		return nil, "", -1, errors.New("SpecRune 输出过长，请缩小范围。")
	}
	exit := -1
	if cmd.ProcessState != nil {
		exit = cmd.ProcessState.ExitCode()
	}
	return stdout.data, strings.TrimSpace(string(stderr.data)), exit, err
}

func specEnv(cmd *exec.Cmd, path string) {
	env := cmd.Environ()
	cmd.Env = nil
	for _, pair := range env {
		name, _, _ := strings.Cut(pair, "=")
		key := strings.ToUpper(name)
		if key == "PATH" || key == "CODEX_THREAD_ID" || strings.HasPrefix(key, "SPECRUNE_") || key == "NODE_OPTIONS" || key == "NODE_PATH" || key == "CURSOR_CONVERSATION_ID" || key == "CURSOR_CONVERSATIONID" || key == "COPILOT_SESSIONID" ||
			strings.HasSuffix(key, "_SESSION_ID") || strings.HasSuffix(key, "_TRANSCRIPT_PATH") {
			continue
		}
		cmd.Env = append(cmd.Env, pair)
	}
	cmd.Env = append(cmd.Env, "PATH="+path, "SPECRUNE_AUTO_UPDATE=0", "NO_COLOR=1", "GIT_TERMINAL_PROMPT=0")
}
