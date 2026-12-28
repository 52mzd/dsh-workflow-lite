//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	dshPlugin = "specrune-dsh-host"
	dshPanel  = "specrune-panel"
)

var errDesktopUninitialized = errors.New("desktop 配置尚未初始化。请先打开一次 DeepSeek Harness Desktop，完全退出后重新检测。")

type dshProfile struct {
	root              string
	program           string
	bundle            hostkit.DSHBundle
	Profile           string `json:"profile"`
	Directory         string `json:"directory"`
	Available         bool   `json:"available"`
	Desktop           bool   `json:"desktop"`
	UnavailableReason string `json:"unavailableReason,omitempty"`
}

// A declared dependency and an enabled bundle are separate in DSH. Neither
// guarantees a running session has loaded the new version.
type dshPluginStatus struct {
	dshProfile
	dshLegacyStatus
	hostLink         string
	manifestHash     [sha256.Size]byte
	panelSpec        string
	Residual         bool `json:"residual,omitempty"`
	launcherPresent  bool
	Revision         string `json:"revision,omitempty"`
	BridgeOnly       bool   `json:"bridgeOnly"`
	ClientMismatch   bool   `json:"clientMismatch,omitempty"`
	BridgeUnverified bool   `json:"bridgeUnverified,omitempty"`
	ManagementError  string `json:"managementError,omitempty"`
	Initialized      bool   `json:"initialized"`
	Declared         bool   `json:"declared"`
	Selected         bool   `json:"selected"`
	PanelDeclared    bool   `json:"panelDeclared"`
	PairedPanel      bool   `json:"pairedPanel"`
	LocalVersion     string `json:"localVersion"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	PanelVersion     string `json:"panelVersion,omitempty"`
	Output           string `json:"output,omitempty"`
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
		s.Profile = "desktop"
	}
	s.Directory = filepath.Join(root, "profiles", s.Profile)
	return s, nil
}

// Disk snapshots for confirmation and recovery never execute a client.
func (p dshProfile) inspect(data string) (dshPluginStatus, error) {
	s, _, err := p.inspectPlan(data)
	return s, err
}

func (p dshProfile) inspectPlan(data string) (dshPluginStatus, dshLegacyPlan, error) {
	s, err := p.manifest()
	var plan dshLegacyPlan
	if err == nil {
		err = plan.inspect(&s, data)
	}
	return s, plan, err
}

// Reading a missing profile must never create it. Reject redirects at each
// level, then constrain the actual open to the profile's directory.
func (p dshProfile) manifest() (dshPluginStatus, error) {
	const limit = 1 << 20
	s := dshPluginStatus{dshProfile: p, LocalVersion: p.bundle.Version()}
	manifest := filepath.Join(s.Directory, "package.json")
	for _, path := range []string{p.root, filepath.Dir(s.Directory), s.Directory, manifest} {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		if err != nil {
			return s, errors.New("无法读取 DSH 配置，请检查目录权限。")
		}
		if path == manifest && !info.Mode().IsRegular() || path != manifest && info.Mode().Type() != os.ModeDir {
			return s, errors.New("DSH 配置路径含链接或类型异常，请在 DSH 内管理。")
		}
	}
	file, err := os.OpenInRoot(s.Directory, "package.json")
	if err != nil {
		return s, errors.New("无法打开 DSH 配置清单，请检查文件权限。")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return s, errors.New("无法读取 DSH 配置清单，请检查文件权限。")
	}
	if len(data) > limit {
		return s, errors.New("DSH 配置清单超过 1 MiB。")
	}
	var pkg map[string]any
	if !jsontext.Value(data).IsValid() || json.Unmarshal(data, &pkg) != nil || pkg == nil {
		return s, errors.New("DSH 的 package.json 格式异常，请先检查该配置。")
	}
	s.Initialized = true
	// Reject a stale confirmation even if only another dependency changed
	// while the installer and package manager were being prepared.
	s.manifestHash = sha256.Sum256(data)
	var hostLink string
	for _, field := range []string{"dependencies", "optionalDependencies", "devDependencies"} {
		if entry, found := pkg[field]; found {
			deps, ok := entry.(map[string]any)
			if !ok {
				return s, errors.New("DSH 依赖清单格式异常。")
			}
			if spec, exists := deps[dshPlugin]; exists {
				hostLink, _ = spec.(string)
				if s.Declared || hostLink == "" {
					return s, errors.New("DSH 的 SpecRune 插件声明重复或无效，请先检查依赖清单。")
				}
				s.Declared = true
			}
			if spec, exists := deps[dshPanel]; exists {
				s.panelSpec, _ = spec.(string)
				if s.PanelDeclared || s.panelSpec == "" {
					return s, errors.New("DSH 的 SpecRune 面板声明重复或无效，请先检查依赖清单。")
				}
				s.PanelDeclared = true
			}
		}
	}
	// These declarations only indicate a possible old pairing. The cleanup
	// plan also requires the direct links, matching metadata and ownership.
	host, linked := strings.CutPrefix(hostLink, "link:")
	panel, linkedPanel := strings.CutPrefix(s.panelSpec, "link:")
	if linked && host != "" {
		s.hostLink = filepath.Clean(host)
		if !filepath.IsAbs(s.hostLink) {
			s.hostLink = filepath.Join(p.Directory, s.hostLink)
		}
		s.PairedPanel = linkedPanel && dshDirectPath(p.Directory, panel, filepath.Join(s.hostLink, "panel"))
	}
	dsh, _ := pkg["dsh"].(map[string]any)
	profile, _ := dsh["profile"].(map[string]any)
	bundles, _ := profile["bundles"].([]any)
	for _, bundle := range bundles {
		if bundle == dshPlugin {
			if s.Selected {
				return s, errors.New("DSH 的 SpecRune 组合包重复，请先在 DSH 内检查。")
			}
			s.Selected = true
		}
	}
	return s, nil
}

func (w *Window) dshPluginCommand(r web.Request, respond answer) bool {
	if r.Cmd != "dsh_plugin_status" && r.Cmd != "dsh_plugin_apply" {
		return false
	}
	w.dispatchDSHPlugin(r, respond, w.panel.DSHPlugin, w.panel.DSHManager)
	return true
}

func (w *Window) dispatchDSHPlugin(r web.Request, respond answer, prepare dshPackage, manager dshManager) {
	var a struct {
		Profile        string
		Install        *bool
		Source         json.RawMessage
		Revision       json.RawMessage
		Version        json.RawMessage
		LegacyRevision json.RawMessage
	}
	decoder := json.NewDecoder(bytes.NewReader(r.Args))
	decoder.DisallowUnknownFields()
	if !jsontext.Value(r.Args).IsValid() || decoder.Decode(&a) != nil || (r.Cmd == "dsh_plugin_apply") != (a.Install != nil) {
		respond(nil, errors.New("无效的 DSH 插件请求。"))
		return
	}
	var source, revision, preview, version string
	if a.Install != nil && a.LegacyRevision == nil && a.Revision != nil {
		if json.Unmarshal(a.Revision, &preview) != nil || !dshLegacyRevision.MatchString(preview) {
			respond(nil, errDSHLegacyChanged)
			return
		}
		if *a.Install && (json.Unmarshal(a.Version, &version) != nil || (version != hostkit.Bridge.Version() && version != hostkit.CompatBridge.Version())) {
			respond(nil, errors.New("请重新检查 DSH 宿主桥版本。"))
			return
		}
	} else if a.Revision != nil || a.Version != nil {
		respond(nil, errDSHLegacyChanged)
		return
	}
	if a.Install != nil && !*a.Install && a.Version != nil {
		respond(nil, errDSHLegacyChanged)
		return
	}
	if a.LegacyRevision != nil {
		if a.Install == nil || *a.Install || a.Source != nil || json.Unmarshal(a.LegacyRevision, &revision) != nil || !dshLegacyRevision.MatchString(revision) {
			respond(nil, errors.New("无效的 DSH 旧版卸载请求，请重新检测。"))
			return
		}
	} else if a.Source == nil {
		source = "local"
	} else if a.Install == nil || !*a.Install || json.Unmarshal(a.Source, &source) != nil || (source != "local" && source != "online") {
		respond(nil, errors.New("无效的 DSH 插件安装来源。"))
		return
	}
	root, err := dshHome()
	if err != nil {
		respond(nil, errors.New("无法定位 DSH 配置目录，请检查 DSH_HOME。"))
		return
	}
	if w.ws == nil {
		respond(nil, errors.New("工作台尚未就绪，请稍后重新检测。"))
		return
	}
	client := w.client("dsh")
	s, err := newDSHProfile(root, a.Profile, client.Available)
	if err != nil {
		respond(nil, err)
		return
	}
	if s.Desktop {
		// The npm CLI can implement the same subcommand but reserve this
		// profile for the installed Desktop launcher.
		client.Path = runner.ResolveDSHDesktop(client.Path, w.ws.path)
		s.Available = client.Path != ""
		if !s.Available {
			s.UnavailableReason = "未找到桌面版 DSH 命令行工具，请安装或更新 DeepSeek Harness Desktop 后重新检测。"
		}
	} else if !s.Available {
		s.UnavailableReason = "未找到可用的 DSH 客户端，请在客户端设置中选择 DSH 程序。"
	}
	cx := w.cx
	data, workspace := w.data, w.ws.path
	ctx := cx.Context()
	switch {
	case a.Install == nil:
		go func() {
			status, err := s.withClient(ctx, client.Path, workspace).inspectStatus(ctx, data, workspace)
			cx.Post(func() { respond(status, err) })
		}()
	case !s.Available && revision == "":
		respond(nil, errors.New(s.UnavailableReason))
	default:
		respond, ok := w.reserveWrite(respond)
		if !ok {
			return
		}
		change := dshPluginChange{program: client.Path, data: data, workspace: workspace, revision: preview, version: version,
			install: *a.Install, source: source, legacyRevision: revision, prepare: prepare, manager: manager}
		if preview != "" || revision != "" {
			w.confirmDSHChange(s, change, respond)
			return
		}
		// Older windows did not send a snapshot. Create a native preview
		// before prompting, then apply the same snapshot checks. This path
		// cannot authorize migration, even if it finds an old installation.
		go func() {
			now, err := s.withClient(ctx, client.Path, workspace).inspect(data)
			cx.Post(func() {
				if err != nil {
					respond(nil, err)
					return
				}
				if now.Legacy || now.Revision == "" || now.ManagementError != "" {
					respond(nil, errDSHLegacyChanged)
					return
				}
				change.revision = now.Revision
				if change.install {
					change.version = now.LocalVersion
				}
				w.confirmDSHChange(s, change, respond)
			})
		}()
	}
}

func (w *Window) confirmDSHChange(s dshProfile, change dshPluginChange, respond answer) {
	cx := w.cx
	ctx := cx.Context()
	action := core.AlertAction{Label: "安装"}
	note := "将校验应用内置的插件包。"
	if change.legacyRevision != "" {
		action = core.AlertAction{Label: "卸载旧版", Role: core.AlertDestructive}
		note = "将先在当前配置目录备份受影响的文件和链接信息，再移除预览中列出的旧版 SpecRune 项。共享目录和独立面板会保留。"
	} else if !change.install {
		action = core.AlertAction{Label: "移除", Role: core.AlertDestructive}
		note = "仅移除已核实的宿主桥，保留独立面板。重启 DSH 后，此配置将失去 SpecRune 角色工具和上下文注入。"
	} else {
		if change.source == "online" {
			note = "将从 GitHub 在线下载并校验指定版本的插件包。"
		}
		note += "DSH 将离线链接宿主桥和 implement、check、research 三个子代理工具，保留独立面板。插件可在本机运行代码。"
		note += "版本 " + change.version + "。"
	}
	if s.Desktop {
		note = "请先完全退出 DeepSeek Harness Desktop，再确认操作。\n" + note
	}
	title := action.Label + " DSH 的 SpecRune 插件？"
	message := fmt.Sprintf("%s\n\n%s\n%s\n%s", note, dshPlugin, s.Directory, change.program)
	if change.legacyRevision != "" {
		title = "卸载旧版 SpecRune 插件？"
		message = note + "\n\n" + s.Directory
	}
	cx.ShowAlert(core.AlertConfig{
		Title: title, Cancelable: true,
		Message: message,
		Actions: []core.AlertAction{{Label: "取消", Role: core.AlertCancel}, action},
	}, func(i int) {
		if i != 1 {
			if change.legacyRevision != "" {
				respond(nil, errors.New("已取消卸载。"))
				return
			}
			respond(nil, errors.New("已取消"+action.Label+"。"))
			return
		}
		go func() {
			status, err := s.withClient(ctx, change.program, change.workspace).apply(ctx, change)
			cx.Post(func() { respond(status, err) })
		}()
	})
}
