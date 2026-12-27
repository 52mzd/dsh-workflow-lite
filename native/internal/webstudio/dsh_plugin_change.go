//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

type dshPackage func(context.Context, string, hostkit.DSHBundle) (string, error)
type dshManager func(context.Context) (string, []string, error)

type dshPluginChange struct {
	program, data, workspace string
	install                  bool
	source, legacyRevision   string
	revision, version        string
	prepare                  dshPackage
	manager                  dshManager
}

var errDSHUnselected = errors.New("DSH 尚未选用 SpecRune 组合包。")

func (p dshProfile) apply(parent context.Context, change dshPluginChange) (dshPluginStatus, error) {
	lock, err := lockWorkspace(p.Directory)
	if err != nil {
		return dshPluginStatus{}, errors.New("无法锁定 DSH 配置，请等待其他操作完成并检查应用目录的写入权限。")
	}
	defer lock.Close()
	before, plan, err := p.inspectPlan(change.data)
	if err != nil {
		return before, err
	}
	if change.legacyRevision != "" {
		if change.install || change.source != "" || change.legacyRevision != before.LegacyRevision {
			return before, errDSHLegacyChanged
		}
	} else if before.Legacy {
		return before, errors.New("检测到旧版 SpecRune，请重新检测并确认「卸载旧版」后再安装。")
	} else if change.revision != "" && change.revision != before.Revision || change.version != "" && change.version != before.LocalVersion {
		return before, errDSHLegacyChanged
	}
	if before.ManagementError != "" {
		return before, errors.New(before.ManagementError)
	}
	if change.legacyRevision != "" {
		after, err := plan.apply(parent, before, change.data)
		if err != nil {
			return after, err
		}
		return after.checkLoading(parent, change)
	}
	if p.Desktop && !before.Initialized {
		return before, errDesktopUninitialized
	}
	if before.Declared == change.install {
		// Never turn a stale confirmation into an upgrade.
		if !change.install {
			before.Output = "DSH 已无此插件的依赖声明，未重复卸载。"
			return before, nil
		}
		if before.ClientMismatch {
			return before, errors.New("已安装的宿主桥与当前 DSH 客户端不匹配，请切换客户端或先卸载再重新安装。")
		}
		if !before.Selected {
			return before, errDSHUnselected
		}
		before, err = before.checkLoading(parent, change)
		if err != nil {
			return before, err
		}
		if !before.BridgeOnly || before.BridgeUnverified {
			return before, errors.New("未确认当前 DSH 客户端加载了已安装的宿主桥，请核对客户端来源和全局同名插件后重新检查。")
		}
		before.Output = "DSH 已登记并选用此插件，未重复安装。"
		return before, nil
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	cwd := change.data
	var links []dshLink
	if change.install {
		cwd, err = change.prepare(ctx, change.source, p.bundle)
		if err != nil {
			return before, dshResourceFailure(change.source, err)
		}
		if !filepath.IsAbs(cwd) || before.Residual && filepath.Clean(cwd) != p.bundle.Path(change.data) {
			return before, errors.New("未找到已校验的 DSH 插件包。")
		}
	} else {
		links = before.managedLinks(change.data)
	}
	output, started, err := change.run(ctx, before, cwd)
	if err != nil {
		if started && change.install {
			return before.recoverDSHInstall(change.data, err)
		}
		current, _ := p.inspect(change.data)
		return current, err
	}
	if len(links) > 0 {
		status, err := p.manifest()
		if err != nil {
			return status, err
		}
		if status.verifyChange(before, cwd) == nil {
			if err := p.unlinkLeftovers(links); err != nil {
				return status, err
			}
		}
	}
	after, err := p.inspect(change.data)
	if err != nil {
		return after, err
	}
	if err := after.verifyChange(before, cwd); err != nil {
		err = fmt.Errorf("DSH 已退出（退出码 0）。%w", err)
		if change.install {
			return before.recoverDSHInstall(change.data, err)
		}
		return after, err
	}
	after.Output = output
	return after, nil
}

func (change dshPluginChange) args(before dshPluginStatus) []string {
	args := []string{"plugin", "--profile", before.Profile}
	if change.install {
		// DSH anchors link: paths to the invoking directory before it runs
		// pnpm inside the profile. Keep absolute paths out of Windows shims.
		args = append(args, "add", "--offline", "--ignore-scripts", "link:.")
	} else {
		args = append(args, "remove", dshPlugin)
	}
	return args
}

func dshPluginEnvironment(inherited, manager []string, searchPath, home string) []string {
	env := make([]string, 0, len(inherited)+len(manager)+8)
	for _, pair := range inherited {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "PATH", "NODE_OPTIONS", "NODE_PATH", "GIT_TERMINAL_PROMPT", "DSH_HOME", "DSH_SESSION_ID",
			"WORKFLOW_LITE_NODE", "WORKFLOW_LITE_PNPM",
			"PNPM_CONFIG_MANAGE_PACKAGE_MANAGER_VERSIONS", "PNPM_CONFIG_UPDATE_NOTIFIER", "PNPM_CONFIG_IGNORE_PNPMFILE",
			"COREPACK_ENABLE_NETWORK", "PNPM_CONFIG_OFFLINE", "NPM_CONFIG_OFFLINE",
			"PNPM_CONFIG_IGNORE_SCRIPTS", "NPM_CONFIG_IGNORE_SCRIPTS":
			continue
		}
		env = append(env, pair)
	}
	// Both sources have already been verified locally. pnpm 11 rejects
	// "remove --offline", so set offline mode for the whole child process.
	env = append(env, manager...)
	return append(env, "PATH="+searchPath,
		"DSH_HOME="+home, "GIT_TERMINAL_PROMPT=0", "COREPACK_ENABLE_NETWORK=0",
		"PNPM_CONFIG_OFFLINE=true", "npm_config_offline=true",
		"PNPM_CONFIG_IGNORE_SCRIPTS=true", "npm_config_ignore_scripts=true")
}

func (change dshPluginChange) run(ctx context.Context, before dshPluginStatus, cwd string) (string, bool, error) {
	searchPath := runner.ClientSearchPath(change.program, change.workspace)
	var managerEnv []string
	if change.manager != nil {
		bin, env, err := change.manager(ctx)
		if err != nil {
			return "", false, dshResourceFailure("pnpm", err)
		}
		if !filepath.IsAbs(bin) || strings.ContainsRune(bin, os.PathListSeparator) {
			return "", false, errors.New("内置 pnpm 的启动目录无效，请检查应用资源。")
		}
		if searchPath != "" {
			searchPath = string(os.PathListSeparator) + searchPath
		}
		searchPath = bin + searchPath
		managerEnv = env
	}
	current, err := before.dshProfile.inspect(change.data)
	if err != nil {
		return "", false, err
	}
	if current != before {
		return "", false, errors.New("准备插件时 DSH 配置已变化，请重新检测后重试。")
	}
	if change.install {
		if !dshDirectPath("", cwd, before.bundle.Path(change.data)) || dshPackageVersion(cwd, dshPlugin) != before.LocalVersion {
			return "", false, errors.New("宿主桥版本或路径与预览不符，请重新检查安装资源。")
		}
		if err := change.probeBridge(ctx, cwd, before.bundle); err != nil {
			return "", false, err
		}
		current, err = before.dshProfile.inspect(change.data)
		if err != nil || current != before {
			return "", false, errDSHLegacyChanged
		}
	}
	cmd, err := runner.ClientCommand(ctx, change.program, change.args(before)...)
	if err != nil {
		return "", false, err
	}
	cmd.Dir = cwd
	cmd.WaitDelay = 2 * time.Second
	runner.PrepareCommand(cmd)
	cmd.Env = dshPluginEnvironment(cmd.Environ(), managerEnv, searchPath, before.root)
	var log dshDiagnostics
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", cmd.Process != nil, errors.New("DSH 操作已取消或超时，请重新检测配置后再试。")
		}
		return "", cmd.Process != nil, log.failure(err, before.Desktop)
	}
	return log.success(change.install), true, nil
}

func (after dshPluginStatus) verifyChange(before dshPluginStatus, pkg string) error {
	// Changing the host must preserve an independent panel in either direction.
	install := !before.Declared
	wantPanel := before.PanelDeclared
	if !after.Initialized || after.Declared != install || after.PanelDeclared != wantPanel || !install && after.Selected {
		return errors.New("依赖清单未按预期变化，请在 DSH 插件页检查。")
	}
	if before.PanelDeclared && before.panelSpec != after.panelSpec {
		return errors.New("独立安装的面板依赖已变化，请在 DSH 插件页检查。")
	}
	if !install {
		return nil
	}
	if !after.Selected {
		return errDSHUnselected
	}
	if !after.BridgeOnly || after.ClientMismatch || after.InstalledVersion != before.LocalVersion || !after.linked(dshPlugin, pkg) {
		return errors.New("DSH 未正确链接已校验的宿主桥，请在 DSH 插件页检查。")
	}
	if after.ManagementError != "" {
		return errors.New(after.ManagementError)
	}
	return nil
}

func (p dshProfile) linked(name, target string) bool {
	actual, err := os.Stat(filepath.Join(p.Directory, "node_modules", name))
	expected, targetErr := os.Stat(target)
	return err == nil && targetErr == nil && expected.IsDir() && os.SameFile(actual, expected)
}
