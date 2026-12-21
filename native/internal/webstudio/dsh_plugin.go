//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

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
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/nsgo-dev/nsgo/core"
)

const dshPlugin = "specrune-dsh-host"

var errDesktopPlugin = errors.New("请在 DeepSeek Harness Desktop 的插件页管理此配置。")

type dshProfile struct {
	root      string
	Profile   string `json:"profile"`
	Directory string `json:"directory"`
	Available bool   `json:"available"`
	Desktop   bool   `json:"desktop"`
}

// A declared dependency and an enabled bundle are separate in DSH. Neither
// guarantees a running session has loaded the new version.
type dshPluginStatus struct {
	dshProfile
	Initialized bool `json:"initialized"`
	Declared    bool `json:"declared"`
	Selected    bool `json:"selected"`
}

func dshHome() (string, error) {
	raw := os.Getenv("DSH_HOME")
	if strings.TrimSpace(raw) == "" {
		raw = "~/.dsh"
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		raw = filepath.Join(home, strings.TrimLeft(raw[1:], "/\\"))
	}
	return filepath.Abs(raw)
}

var (
	profileName = regexp.MustCompile(`^[\pL\pN][\pL\pN._-]*$`)
	deviceName  = regexp.MustCompile(`(?i)^(aux|con|nul|prn|(com|lpt)[0-9¹²³])(\.|$)`)
)

func newDSHProfile(root, name string, available bool) (dshProfile, error) {
	if len(name) > 128 || !profileName.MatchString(name) || strings.HasSuffix(name, ".") ||
		strings.Contains(name, "..") || strings.EqualFold(name, "node_modules") || deviceName.MatchString(name) {
		return dshProfile{}, errors.New("配置名须以字母或数字开头，可包含短横线、下划线和点。")
	}
	s := dshProfile{root: root, Profile: name, Available: available, Desktop: strings.EqualFold(name, "desktop")}
	if s.Desktop {
		name = "desktop"
	}
	s.Directory = filepath.Join(root, "profiles", name)
	return s, nil
}

// Reading a missing profile must never create it. Reject redirects at each
// level, then constrain the actual open to the profile's directory.
func (p dshProfile) inspect() (dshPluginStatus, error) {
	const limit = 1 << 20
	s := dshPluginStatus{dshProfile: p}
	manifest := filepath.Join(s.Directory, "package.json")
	for _, path := range []string{p.root, filepath.Dir(s.Directory), s.Directory, manifest} {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		if err != nil {
			return s, fmt.Errorf("无法读取 DSH 配置：%w", err)
		}
		if path == manifest && !info.Mode().IsRegular() || path != manifest && info.Mode().Type() != os.ModeDir {
			return s, errors.New("DSH 配置路径含链接或类型异常，请在 DSH 内管理。")
		}
	}
	file, err := os.OpenInRoot(s.Directory, "package.json")
	if err != nil {
		return s, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return s, err
	}
	if len(data) > limit {
		return s, errors.New("DSH 配置清单超过 1 MiB。")
	}
	var pkg map[string]any
	if !utf8.Valid(data) || json.Unmarshal(data, &pkg) != nil || pkg == nil {
		return s, errors.New("DSH 的 package.json 格式异常，请先检查该配置。")
	}
	s.Initialized = true
	for _, field := range []string{"dependencies", "optionalDependencies", "devDependencies"} {
		if entry, found := pkg[field]; found {
			deps, ok := entry.(map[string]any)
			if !ok {
				return s, errors.New("DSH 依赖清单格式异常。")
			}
			if _, exists := deps[dshPlugin]; exists {
				s.Declared = true
			}
		}
	}
	dsh, _ := pkg["dsh"].(map[string]any)
	profile, _ := dsh["profile"].(map[string]any)
	bundles, _ := profile["bundles"].([]any)
	for _, bundle := range bundles {
		if bundle == dshPlugin {
			s.Selected = true
		}
	}
	return s, nil
}

func (p dshProfile) apply(parent context.Context, program, cwd string, install bool) (dshPluginStatus, error) {
	if p.Desktop {
		return dshPluginStatus{}, errDesktopPlugin
	}
	lock, err := lockWorkspace(p.Directory)
	if err != nil {
		return dshPluginStatus{}, err
	}
	defer lock.Close()
	before, err := p.inspect()
	if err != nil || before.Declared == install {
		return before, err // Never turn a stale confirmation into an upgrade.
	}
	verb := "remove"
	if install {
		verb = "add"
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "plugin", "--profile", p.Profile, verb, dshPlugin)
	cmd.Dir = cwd
	runner.PrepareCommand(cmd)
	for _, pair := range cmd.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "PATH", "NODE_OPTIONS", "NODE_PATH", "GIT_TERMINAL_PROMPT", "DSH_HOME", "DSH_SESSION_ID":
			continue
		}
		cmd.Env = append(cmd.Env, pair)
	}
	search := panel.SearchPath()
	if dir := filepath.Dir(program); !strings.ContainsRune(dir, os.PathListSeparator) {
		if search != "" {
			dir += string(os.PathListSeparator) + search
		}
		search = dir
	}
	cmd.Env = append(cmd.Env, "PATH="+search, "DSH_HOME="+p.root, "GIT_TERMINAL_PROMPT=0")
	// Keep package manager logs private, including registry diagnostics.
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return before, errors.New("DSH 操作中断或超时，请刷新后检查配置。")
		}
		return before, fmt.Errorf("DSH 执行失败（%w）。请检查 pnpm、网络和插件版本兼容性。", err)
	}
	after, err := p.inspect()
	if err == nil && after.Declared != install {
		err = errors.New("DSH 已退出，但依赖清单未按预期变化，请在插件页检查。")
	}
	return after, err
}

func (w *Window) dshPluginCommand(r web.Request, respond answer) bool {
	if r.Cmd != "dsh_plugin_status" && r.Cmd != "dsh_plugin_apply" {
		return false
	}
	var a struct {
		Profile string
		Install *bool
	}
	decoder := json.NewDecoder(bytes.NewReader(r.Args))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&a) != nil || (r.Cmd == "dsh_plugin_apply") != (a.Install != nil) {
		respond(nil, errors.New("无效的 DSH 插件请求。"))
		return true
	}
	root, err := dshHome()
	if err != nil {
		respond(nil, err)
		return true
	}
	client := w.client("dsh")
	s, err := newDSHProfile(root, a.Profile, client.Available)
	if err != nil {
		respond(nil, err)
		return true
	}
	cx := w.cx
	switch {
	case a.Install == nil:
		go func() {
			status, err := s.inspect()
			cx.Post(func() { respond(status, err) })
		}()
	case s.Desktop:
		respond(nil, errDesktopPlugin)
	case !client.Available:
		respond(nil, errors.New(client.Error))
	default:
		respond, ok := w.reserveWrite(respond)
		if !ok {
			return true
		}
		action := core.AlertAction{Label: "安装"}
		note := "DSH 将联网下载插件并更新配置。插件可在本机运行代码。"
		if !*a.Install {
			action = core.AlertAction{Label: "移除", Role: core.AlertDestructive}
			note = "重启 DSH 后，此配置将失去 SpecRune 任务面板、角色工具和上下文注入。"
		}
		cx.ShowAlert(core.AlertConfig{
			Title: action.Label + " DSH 的 SpecRune 插件？", Cancelable: true,
			Message: fmt.Sprintf("%s\n\n%s\n%s\n%s", note, dshPlugin, s.Directory, client.Path),
			Actions: []core.AlertAction{{Label: "取消", Role: core.AlertCancel}, action},
		}, func(i int) {
			if i != 1 {
				respond(nil, errors.New("已取消"+action.Label+"。"))
				return
			}
			ctx, cwd := cx.Context(), w.data
			go func() {
				status, err := s.apply(ctx, client.Path, cwd, *a.Install)
				cx.Post(func() { respond(status, err) })
			}()
		})
	}
	return true
}
