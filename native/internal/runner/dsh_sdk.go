package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// initialize reports the same server version on clients with different
// method sets. Empty parameters fail validation before touching a session.
type dshMethod struct{ name, validation string }

func dshMethods(resume bool) []dshMethod {
	methods := []dshMethod{
		{"session/wait", "session/wait requires a sessionId string"},
		{"session/resume", "session/resume requires a non-empty sessionId string"},
		{"session/working-directory/get", "working-directory requests require a non-empty sessionId"},
	}
	if !resume {
		return methods[:1]
	}
	return methods
}

type missingDSHMethod string

func (m missingDSHMethod) Error() string {
	return fmt.Sprintf("DSH SDK 不支持 %s，本轮指令未发送。请在「本地客户端」中选择兼容的 DSH 程序或恢复自动检测。", string(m))
}

var errDSHProbe = errors.New("无法确认 DSH SDK 支持所需的会话方法，未发送指令。请检查 SDK 配置，或在「本地客户端」中直接选择可独立运行的 dsh 或 Desktop 内置命令行程序。")

// The SDK uses -32603 for both unknown methods and invalid parameters.
// Never expose arbitrary SDK diagnostics or interpret a timeout as absence.
func (m dshMethod) check(f frame, id json.Number) error {
	if f.JSONRPC != "2.0" || f.Method != "" || f.ID != id || f.Result != nil || f.Error == nil {
		return errDSHProbe
	}
	message := f.Error.str("message")
	switch f.Error["code"] {
	case json.Number("-32603"):
		switch message {
		case m.validation:
			return nil
		case "unknown DeepSeek Harness SDK runtime method: " + m.name:
			return missingDSHMethod(m.name)
		}
	case json.Number("-32601"):
		if strings.EqualFold(message, "Method not found") || strings.EqualFold(message, "method not found: "+m.name) {
			return missingDSHMethod(m.name)
		}
	}
	return errDSHProbe
}

func (r *turnRPC) checkDSHMethods(resume bool) error {
	ctx, cancel := context.WithTimeout(r.ctx, 4*time.Second)
	defer cancel()
	for _, m := range dshMethods(resume) {
		id, err := r.request(m.name, object{})
		if err != nil {
			return errDSHProbe
		}
		f, _ := r.next(ctx) // Expected validation errors are returned with their frame.
		if err := m.check(f, id); err != nil {
			return err
		}
	}
	return nil
}

// Version managers may use either $DSH_HOME or $HOME/.dsh, even when
// both exist. Keep the same distinction inside the disposable probe.
func dshProbeHome(exe, workspace, dir string) (string, error) {
	target := filepath.Join(dir, ".dsh")
	const limit = 16 << 10
	info, err := os.Stat(exe)
	if err != nil {
		return "", err
	}
	if info.Size() > limit {
		return target, nil
	}
	f, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(body) > limit {
		return "", errDSHProbe
	}
	ext := strings.ToLower(filepath.Ext(exe))
	if (!bytes.HasPrefix(body, []byte("#!")) && ext != ".cmd" && ext != ".bat") ||
		!bytes.Contains(body, []byte("core-versions")) {
		return target, nil
	}
	user, _ := os.UserHomeDir()
	standard := filepath.Join(user, ".dsh")
	roots := make(map[string]string)
	if bytes.Contains(body, []byte(".dsh")) {
		roots[target] = standard
	}
	active := os.Getenv("DSH_HOME")
	if active == "" {
		active = standard
	} else if filepath.Clean(active) != standard {
		target = filepath.Join(dir, "DSH_HOME")
	}
	if bytes.Contains(body, []byte("DSH_HOME")) {
		roots[target] = active
	}
	for dest, src := range roots {
		// A wrapper with a default branch can reference an uninstalled tree.
		if err := linkDSHCoreVersions(workspace, src, dest); err != nil && !(len(roots) == 2 && os.IsNotExist(err)) {
			return "", errDSHProbe
		}
	}
	return target, nil
}

// Only project the version directory. Never link a profile or session store.
func linkDSHCoreVersions(workspace, source, target string) error {
	if !filepath.IsAbs(source) {
		return errDSHProbe
	}
	source = filepath.Clean(source)
	resolved, err := filepath.EvalSymlinks(filepath.Dir(source))
	if err != nil {
		return err
	}
	for _, name := range []string{filepath.Base(source), "core-versions"} {
		resolved = filepath.Join(resolved, name)
		info, err := os.Lstat(resolved)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errDSHProbe
		}
	}
	if !newClientSearch(workspace).trustedDir(resolved) || os.MkdirAll(target, 0700) != nil {
		return errDSHProbe
	}
	return os.Symlink(resolved, filepath.Join(target, "core-versions"))
}

// DSHProbeCommand confines SDK setup and config dumps to a fresh private
// directory. The second return value is the temporary DSH_HOME. Keep the
// Windows shim controls set by ClientCommand and derive
// PATH against the real workspace even though the probe runs elsewhere.
func DSHProbeCommand(ctx context.Context, exe, workspace, dir string, args ...string) (*exec.Cmd, string, error) {
	cmd, err := ClientCommand(ctx, exe, append([]string{"--profile", "sdk"}, args...)...)
	if err != nil || !filepath.IsAbs(dir) {
		return nil, "", errDSHProbe
	}
	home, err := dshProbeHome(exe, workspace, dir)
	if err != nil {
		return nil, "", errDSHProbe
	}
	cmd.Dir = dir
	cmd.WaitDelay = 500 * time.Millisecond
	prepare(cmd)
	env := []string{"PATH=" + ClientSearchPath(exe, workspace), "DSH_HOME=" + home, "NO_COLOR=1", "DSH_TELEMETRY_DISABLED=1"}
	for _, pair := range cmd.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT", "WORKFLOW_LITE_CLIENT", "NODEFAULTCURRENTDIRECTORYINEXEPATH":
			env = append(env, pair)
		}
	}
	for _, key := range []string{"HOME", "USERPROFILE", "CFFIXED_USER_HOME", "TMPDIR", "TMP", "TEMP"} {
		env = append(env, key+"="+dir)
	}
	for _, key := range []string{"DSH_AGENTS_HOME", "CODEX_HOME", "LOCALAPPDATA", "APPDATA",
		"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR"} {
		env = append(env, key+"="+filepath.Join(dir, key))
	}
	cmd.Env = env
	return cmd, home, nil
}

func probeDSH(ctx context.Context, exe, workspace string, resume bool) error {
	dir, err := os.MkdirTemp("", "specrune-dsh-sdk-*")
	if err != nil {
		return errDSHProbe
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd, _, err := DSHProbeCommand(ctx, exe, workspace, dir)
	if err != nil {
		return err
	}
	// A fixed batch, followed by EOF. No initialize, prompt, model, task,
	// session ID, or workspace is sent to a prospective client.
	methods := dshMethods(resume)
	var input bytes.Buffer
	enc := json.NewEncoder(&input)
	for i, m := range append(methods, dshMethod{name: "shutdown"}) {
		_ = enc.Encode(object{"jsonrpc": "2.0", "id": i + 1, "method": m.name, "params": object{}})
	}
	output := &capture{limit: 64 << 10}
	cmd.Stdin, cmd.Stdout = &input, output
	if err := cmd.Run(); err != nil || output.truncated || ctx.Err() != nil {
		return errDSHProbe
	}
	var missing error
	seen := make(map[json.Number]bool)
	for line := range bytes.Lines(output.buf.Bytes()) {
		f, _ := (packet{data: line}).decode()
		id, ok := f.ID.(json.Number)
		i, err := strconv.Atoi(id.String())
		if !ok || err != nil || seen[id] || i < 1 || i > len(methods)+1 {
			return errDSHProbe
		}
		seen[id] = true
		if i == len(methods)+1 {
			if f.JSONRPC != "2.0" || f.Method != "" || f.Error != nil || f.Result == nil {
				return errDSHProbe
			}
			continue
		}
		if err := methods[i-1].check(f, id); err != nil {
			if err == errDSHProbe {
				return err
			}
			if missing == nil {
				missing = err
			}
		}
	}
	if len(seen) != len(methods)+1 {
		return errDSHProbe
	}
	return missing
}

// ResolveDSHSDK selects only for an interactive plan. Neither headless
// execution nor plugin management should inherit a workflow fallback.
func ResolveDSHSDK(ctx context.Context, exe, workspace string, custom, resume bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return newClientSearch(workspace).resolveDSHSDK(ctx, exe, custom, resume, desktopClients, installedClients)
}

func (s clientSearch) resolveDSHSDK(ctx context.Context, exe string, custom, resume bool, sources ...func(string) []desktopClient) (string, error) {
	if s.check(exe, custom) != nil {
		return "", errDSHProbe
	}
	err := probeDSH(ctx, exe, s.root, resume)
	if err == nil {
		return exe, nil
	}
	if _, missing := err.(missingDSHMethod); custom || !missing || ctx.Err() != nil {
		return "", err
	}
	real, _ := filepath.EvalSymlinks(exe)
	seen := map[string]bool{real: true}
	for _, source := range sources {
		for _, candidate := range source("dsh") {
			if ctx.Err() != nil {
				return "", errDSHProbe
			}
			path := s.dshDesktop(candidate.program)
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			if err := probeDSH(ctx, path, s.root, resume); err == nil {
				return path, nil
			} else if _, missing := err.(missingDSHMethod); !missing {
				return "", err
			}
		}
	}
	return "", fmt.Errorf("没有找到可替代的 Desktop 内置程序。%w", err)
}
