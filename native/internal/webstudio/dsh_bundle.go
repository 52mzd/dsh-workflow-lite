//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"go.yaml.in/yaml/v3"
)

// Before rc.3 the subagent provider protocol was different. Never relax
// engines.dsh, switch the chosen executable or retry with a different package.
var oldDSHRuntime = regexp.MustCompile(`^0\.(2\.[0-9]+(-[0-9A-Za-z.-]+)?|3\.0-rc\.[012])$`)

func (p dshProfile) withClient(ctx context.Context, program, workspace string) dshProfile {
	if program == "" || !p.Available {
		return p
	}
	p.program = program
	dir, err := os.MkdirTemp("", "specrune-dsh-version-*")
	if err != nil {
		return p
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd, _, err := runner.DSHProbeCommand(ctx, program, workspace, dir, "--version")
	if err != nil {
		return p
	}
	var out dshDiagnostics
	cmd.Stdout = &out
	if cmd.Run() == nil {
		p.bundle = hostkit.DSHBundle(oldDSHRuntime.Match(bytes.TrimSpace(out.tail.Bytes())))
	}
	return p
}

// A client may prefer a global plugin even when its protocol matches.
// Keep the resolver result separate from ownership so removal remains safe.
func (p dshProfile) inspectStatus(ctx context.Context, data, workspace string) (dshPluginStatus, error) {
	s, err := p.inspect(data)
	if err != nil {
		return s, err
	}
	return s.checkLoading(ctx, dshPluginChange{program: p.program, data: data, workspace: workspace})
}

func (s dshPluginStatus) checkLoading(ctx context.Context, change dshPluginChange) (dshPluginStatus, error) {
	if !s.BridgeOnly || !s.Selected || s.Legacy || s.ClientMismatch || s.ManagementError != "" {
		return s, nil
	}
	if !s.Available || change.program == "" {
		s.BridgeUnverified = true
		return s, nil
	}
	s.BridgeUnverified = change.probeBridge(ctx, s.bundle.Path(change.data), s.bundle) != nil
	// The profile or link may have changed while the client was resolving.
	fresh, err := s.inspect(change.data)
	if err != nil || fresh.Revision != s.Revision || fresh.ManagementError != "" {
		return fresh, errDSHLegacyChanged
	}
	return s, nil
}

type dshRegistration struct {
	ID       string    `yaml:"id"`
	Name     string    `yaml:"name"`
	Disabled yaml.Node `yaml:"disabled"`
	Config   struct {
		Provider   string `yaml:"provider"`
		Tool       string `yaml:"toolName"`
		Quarantine string `yaml:"quarantineLegacy"`
		Depth      string `yaml:"maxDepth"`
	} `yaml:"config"`
}

func dshBridgeRole(id string) (string, bool) {
	role, ok := strings.CutPrefix(id, "specrune-subagent-")
	return role, ok && (role == "implement" || role == "check" || role == "research")
}

func hasDSHBridge(rows []dshRegistration, bridge string, bundle hostkit.DSHBundle) bool {
	if len(rows) != 4 {
		return false
	}
	depth, quarantine := "1", "off"
	if bundle == hostkit.CompatBridge {
		depth, quarantine = "provider-managed", ""
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if disabled := row.Disabled; disabled.Kind != 0 && (disabled.Tag != "!!bool" || disabled.Value != "false") {
			return false
		}
		if seen[row.ID] {
			return false
		}
		seen[row.ID] = true
		if row.ID == bridge {
			if row.Name != dshPlugin || row.Config.Quarantine != quarantine {
				return false
			}
			continue
		}
		role, ok := dshBridgeRole(row.ID)
		if !ok || row.Name != "@deepseek-ai/dsh-tool-subagent" || row.Config.Provider != "specrune-"+role ||
			row.Config.Tool != "specrune_"+role || row.Config.Depth != depth {
			return false
		}
	}
	return seen[bridge]
}

// Non-insert Cordis patches target an entry by id and can replace its
// entire config. Inspect only syntax, never load the user's layers into
// the executable resolver probe. Legacy inserts are checked separately.
func dshBridgePatchIssue(global, profile []byte) string {
	for _, layer := range []struct {
		name string
		raw  []byte
	}{{"DSH_HOME", global}, {"当前配置", profile}} {
		if len(layer.raw) == 0 {
			continue
		}
		root, err := parseDSHPatch(layer.raw)
		if err != nil {
			return err.Error()
		}
		for _, patch := range root.Content {
			if dshPatchField(patch, "insert").Kind != 0 {
				continue
			}
			id := dshPatchField(patch, "id").Value
			if _, tool := dshBridgeRole(id); id == "specrune" || tool {
				return layer.name + " 下的 cordis.patch.yml 可能覆盖 " + id + "，请先核对该项再重新检查。"
			}
		}
	}
	return ""
}

func bridgePatch(raw []byte, bundle hostkit.DSHBundle) bool {
	var patches []struct {
		Insert []dshRegistration `yaml:"insert"`
	}
	return yaml.Unmarshal(raw, &patches) == nil && len(patches) == 1 && hasDSHBridge(patches[0].Insert, "specrune", bundle)
}

// DSH resolves an installation-wide bundle before a profile-local dependency.
// Verify the actual resolver before touching the user's profile. The private
// dump does not start agents, evaluate user YAML or run the plugin. A unique
// ID proves the selected layer came from this package, even if another host
// has exactly the same four registrations.
func (change dshPluginChange) probeBridge(ctx context.Context, pkg string, bundle hostkit.DSHBundle) error {
	dir, err := os.MkdirTemp("", "specrune-dsh-bundle-*")
	if err != nil {
		return errors.New("无法创建 DSH 插件检查目录。")
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd, home, err := runner.DSHProbeCommand(ctx, change.program, change.workspace, dir, "--dump-config")
	if err != nil {
		return errors.New("无法启动 DSH 组合包检查。")
	}
	profile := filepath.Join(home, "profiles", "sdk")
	target := filepath.Join(profile, "node_modules", dshPlugin)
	manifest := []byte(`{"private":true,"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}`)
	if os.MkdirAll(target, 0700) != nil || os.WriteFile(filepath.Join(profile, "package.json"), manifest, 0600) != nil {
		return errors.New("无法准备 DSH 组合包检查。")
	}
	id := "specrune-" + rand.Text()
	for _, name := range []string{"package.json", "plugin.js", dshPatchName} {
		file, err := readDSHLegacyFile(pkg, name)
		if err != nil || file.info == nil {
			return errors.New("DSH 宿主包缺少入口文件。")
		}
		if name == dshPatchName {
			if !bridgePatch(file.raw, bundle) {
				return errors.New("DSH 宿主桥与角色补丁不完整。")
			}
			file.raw = bytes.Replace(file.raw, []byte("id: specrune\n"), []byte("id: "+id+"\n"), 1)
		}
		if os.WriteFile(filepath.Join(target, name), file.raw, 0600) != nil {
			return errors.New("无法准备 DSH 插件检查文件。")
		}
	}
	var out, log dshDiagnostics
	cmd.Stdout, cmd.Stderr = &out, &log
	var rows []dshRegistration
	if err := cmd.Run(); err != nil {
		return log.failure(err, false)
	}
	if yaml.Unmarshal(out.tail.Bytes(), &rows) != nil || !hasDSHBridge(rows, id, bundle) {
		return errors.New("DSH 未加载选定的宿主桥和三个子代理工具。请核对 DSH 版本和全局同名插件，或更换客户端后重试。当前配置未更改。")
	}
	return nil
}
