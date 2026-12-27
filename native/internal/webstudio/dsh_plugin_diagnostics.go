//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Drain both CLI streams, keeping only the tail for classification. pnpm can
// echo registry credentials, commands and local paths even on success. Only
// fixed descriptions, numeric exit codes and a numeric pnpm version leave Go.
type dshDiagnostics struct {
	tail bytes.Buffer
}

func (d *dshDiagnostics) Write(data []byte) (int, error) {
	const limit = 16 << 10
	n := len(data)
	if n > limit {
		data = data[n-limit:]
	}
	if excess := d.tail.Len() + len(data) - limit; excess > 0 {
		d.tail.Next(excess)
	}
	d.tail.Write(data)
	return n, nil
}

var pnpmVersion = regexp.MustCompile(`using pnpm v([0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3})\b`)

func (d *dshDiagnostics) success(install bool) string {
	action := "卸载"
	if install {
		action = "安装"
	}
	version := ""
	if match := pnpmVersion.FindSubmatch(d.tail.Bytes()); match != nil {
		version = "，pnpm " + string(match[1])
	}
	return "DSH 已完成离线" + action + "并核对配置（退出码 0" + version + "）。"
}

func (d *dshDiagnostics) failure(err error, desktop bool) error {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		if errors.Is(err, os.ErrPermission) {
			return errors.New("无法启动 DSH，请检查客户端的执行权限。")
		}
		return errors.New("DSH 客户端未能正常启动或退出，请检查客户端安装后重新检测。")
	}
	return fmt.Errorf("DSH 操作失败（退出码 %d）。%s", exit.ExitCode(), d.reason(exit.ExitCode(), desktop))
}

func (d *dshDiagnostics) reason(code int, desktop bool) string {
	log := strings.ToLower(d.tail.String())
	has := func(terms ...string) bool {
		for _, term := range terms {
			if strings.Contains(log, term) {
				return true
			}
		}
		return false
	}
	switch {
	case desktop && has("open deepseek harness desktop once", "initialize its profile"):
		return errDesktopUninitialized.Error()
	case desktop && has("managed exclusively", "reserved profile", "desktop is reserved", "electron application", "unknown option", "unknown command"):
		return "当前 DSH 客户端不支持管理 desktop 配置。请安装或更新 DeepSeek Harness Desktop，使用桌面版自带的命令行工具。"
	case has("file_lock_timeout", "waiting for the writer lock", "earlier package operation", "is still running in this profile", "does not name a package run", "ebusy"):
		if desktop {
			return "desktop 配置正被占用。请完全退出 DeepSeek Harness Desktop，等其他插件操作结束后再试。"
		}
		return "DSH 配置正被占用，请等其他插件操作结束后再试。"
	case has("enospc", "no space left"):
		return "磁盘空间不足（ENOSPC），请清理空间后重试。"
	case has("eacces", "eperm", "permission denied"):
		return "没有写入权限，请检查 DSH 配置和依赖缓存目录的权限。"
	case has("bundle activation rejected", "unsupported platform"):
		return "当前平台不支持此组合包，已添加的依赖可能仍在。请重新检测，并在 DSH 插件页检查。"
	case has("err_pnpm_unexpected_store", "err_pnpm_modules_breaking_change", "err_pnpm_abort_modules_purge_no_tty", "incompatible lockfile"):
		return "现有依赖目录或锁文件与当前 pnpm 不兼容，请先在 DSH 中修复依赖，再重试。"
	case has("err_pnpm_linked_pkg_dir_not_found", "err_pnpm_local_dir_not_found"):
		return "配置中引用的本地依赖目录不存在，请在 DSH 中修复依赖链接后重试。"
	case has("err_pnpm_no_offline", "offline mode", "missing from the store", "cached metadata", "not found in cache", "not in the store"):
		return "此配置已有依赖缺少离线缓存。请先在 DSH 中联网补齐依赖，再重试。切换插件来源不会补齐其他依赖。"
	case has("installation rejected", "incompatible", "allow-version", "err_pnpm_unsupported_engine"):
		return "DSH 拒绝了安装，请检查客户端、插件和运行环境是否兼容，再使用匹配版本重试。"
	case has("node: no such file or directory", "node: command not found"):
		return "DSH 无法启动 Node.js，请检查客户端所需的运行环境。"
	case has("corepack", "pnpm was not found", "pnpm: command not found", "spawn pnpm enoent") || code == 127:
		return "无法启动离线 pnpm。请检查应用的内置安装资源及 DSH 客户端是否完整。"
	case has("unknown command", "unknown option", "invalid option"):
		return "当前 DSH 或 pnpm 不支持所需的插件操作，请更新客户端后重试。"
	default:
		return "请重新检测配置，并在 DSH 插件页查看本次操作的诊断记录。"
	}
}

// Keep the original failure for errors.Is without exposing its paths or URL.
type dshResourceError struct {
	cause   error
	message string
}

func (e dshResourceError) Error() string { return e.message }
func (e dshResourceError) Unwrap() error { return e.cause }

var dshDownloadStatus = regexp.MustCompile(`下载失败 HTTP [1-5][0-9]{2}\b`)

func dshResourceFailure(resource string, cause error) error {
	message := "内置 DSH 插件包校验失败，请检查应用资源。"
	switch {
	case errors.Is(cause, context.Canceled), errors.Is(cause, context.DeadlineExceeded):
		message = "准备 DSH 安装资源已取消或超时，请重新检测后再试。"
	case errors.Is(cause, os.ErrPermission):
		message = "无法访问 DSH 安装资源，请检查应用目录和缓存目录的权限。"
	case strings.Contains(cause.Error(), "缓存文件已更改"), strings.Contains(cause.Error(), "安装文件缺失"):
		message = "本地安装缓存已更改或缺少文件，请检查应用缓存后重试。"
	case strings.Contains(cause.Error(), "找不到应用内置的 Node.js"):
		message = "找不到应用内置的 Node.js，请检查应用安装是否完整。"
	case resource == "pnpm":
		message = "无法准备内置 pnpm，请检查应用的安装资源及缓存目录。"
	case resource == "online":
		message = "在线获取或校验 DSH 插件包失败，请检查网络或选择本地安装。"
		if status := dshDownloadStatus.FindString(cause.Error()); status != "" {
			message = "DSH 插件包" + status + "，请检查网络或选择本地安装。"
		}
	}
	return dshResourceError{cause, message}
}
