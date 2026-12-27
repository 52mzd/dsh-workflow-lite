//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"errors"
	"strings"
	"testing"
)

func TestDSHPluginPrivateDiagnostics(t *testing.T) {
	const private = "\x1b[31m/Users/private/profile C:\\private\\file https://user:private@example.invalid/token?api_key=private Authorization: Bearer private\x1b[0m"
	for _, c := range []struct {
		output, want string
	}{
		{`error: profile "desktop" is managed exclusively by the Electron application`, "桌面版自带"},
		{"Open DeepSeek Harness Desktop once to initialize its profile", "尚未初始化"},
		{"FileLockError: atomic-write: timed out waiting for the writer lock at", "完全退出"},
		{"dsh: an earlier package operation is still running in this profile", "占用"},
		{"ERR_PNPM_NO_OFFLINE_META", "离线缓存"},
		{"ERR_PNPM_NO_OFFLINE_TARBALL", "离线缓存"},
		{"ERR_PNPM_UNEXPECTED_STORE", "依赖目录"},
		{"ERR_PNPM_LINKED_PKG_DIR_NOT_FOUND", "本地依赖"},
		{"incompatible lockfile", "锁文件"},
		{"dsh: pnpm was not found", "pnpm"},
		{"dsh: bundle activation rejected", "已添加的依赖"},
		{"dsh: installation rejected: incompatible\ndsh plugin allow-version --accept-risk", "兼容"},
		{"ENOSPC: no space left on device", "磁盘空间"},
		{"EPERM: operation not permitted", "写入权限"},
		{"opaque package manager failure", "诊断记录"},
	} {
		var d dshDiagnostics
		raw := []byte(strings.Repeat(private, 1024) + "\n" + c.output)
		if n, err := d.Write(raw); err != nil || n != len(raw) {
			t.Fatal("must drain all output", n, err)
		}
		d.Write([]byte("\n" + private))
		message := d.reason(1, true)
		if !strings.Contains(message, c.want) || d.tail.Len() > 16<<10 || len(message) > 512 ||
			strings.ContainsAny(message, "\x1b/\\") || strings.Contains(message, "private") || strings.Contains(message, "accept-risk") {
			t.Fatal(c.output, message)
		}
	}
	var log dshDiagnostics
	log.Write([]byte(private + "\nDone in 340ms using pnpm v11.29.1\n" + private))
	if output := log.success(true); strings.Contains(output, "private") || !strings.Contains(output, "pnpm 11.29.1") || !strings.Contains(output, "退出码 0") {
		t.Fatal(output)
	}
	for _, source := range []string{"local", "online", "pnpm"} {
		cause := errors.New(private)
		err := dshResourceFailure(source, cause)
		if !errors.Is(err, cause) || strings.Contains(err.Error(), "private") {
			t.Fatal(source, err)
		}
	}
	if err := dshResourceFailure("online", errors.New("下载失败 HTTP 503 "+private)); !strings.Contains(err.Error(), "HTTP 503") || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
}

func TestDSHPluginFiltersInheritedSettings(t *testing.T) {
	env := dshPluginEnvironment([]string{
		"Path=untrusted", "node_OPTIONS=untrusted", "DSH_HOME=untrusted", "WORKFLOW_LITE_NODE=untrusted",
		"WORKFLOW_LITE_PNPM=untrusted", "pnpm_config_ignore_pnpmfile=untrusted", "PNPM_CONFIG_UPDATE_NOTIFIER=untrusted",
		"PNPM_CONFIG_MANAGE_PACKAGE_MANAGER_VERSIONS=untrusted", "WORKFLOW_LITE_CLIENT=trusted",
	}, []string{"WORKFLOW_LITE_NODE=trusted", "WORKFLOW_LITE_PNPM=trusted"}, "bin", "home")
	all := strings.Join(env, "\n")
	if strings.Contains(all, "untrusted") || !strings.Contains(all, "WORKFLOW_LITE_CLIENT=trusted") ||
		!strings.Contains(all, "WORKFLOW_LITE_NODE=trusted") || !strings.Contains(all, "WORKFLOW_LITE_PNPM=trusted") {
		t.Fatal("inherited settings changed the launcher")
	}
}
