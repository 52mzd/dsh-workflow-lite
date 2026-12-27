package panel

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

// Only private native paths may be used to resolve the CLI or adapters. Both
// old and new UI requests use the local kit unless explicitly installing online.
func (s *Service) installation(ctx context.Context, u *url.URL) (*hostkit.Kit, error) {
	q := u.Query()
	source := "local"
	var hosts []string
	switch u.Path {
	case "/specrune/hosts":
		if host := q.Get("host"); host != "" {
			hosts = []string{host}
			break
		}
		hosts = hostkit.StandaloneHosts()
		if q.Get("codex") == "local" {
			hosts = []string{"codex"}
		}
	case "/specrune/host":
		if q.Get("source") == "online" {
			source = "online"
		}
		// Project Codex includes the desktop-specific Goal adapter.
		if q.Get("host") != "codex" || !projectHost(q) {
			hosts = []string{q.Get("host")}
		}
	case "/specrune/skills":
		// Standalone Skills need only the platform CLI.
	default:
		return nil, nil
	}
	kit, err := s.tools.Prepare(ctx, source, hosts...)
	if err == nil && q.Has("version") && kit.Version != q.Get("version") {
		return nil, errors.New("宿主安装包版本已变更，请重新检查并预览")
	}
	return kit, err
}

func (s *Service) DSHPlugin(ctx context.Context, source string, bundle hostkit.DSHBundle) (string, error) {
	kit, err := s.tools.Prepare(ctx, source, bundle.Adapter())
	if err != nil {
		return "", err
	}
	return kit.Packages[bundle.Adapter()], nil
}

// DSHManager prepares only the package manager. Removing an existing plugin
// does not require the host archive, a network connection or global pnpm.
func (s *Service) DSHManager(ctx context.Context) (string, []string, error) {
	if info, err := os.Stat(s.node); !filepath.IsAbs(s.node) || err != nil || !info.Mode().IsRegular() {
		return "", nil, errors.New("找不到应用内置的 Node.js")
	}
	dir, err := s.tools.Pnpm(ctx)
	if err != nil {
		return "", nil, err
	}
	launcher := filepath.Join(dir, "launcher")
	if runtime.GOOS == "windows" {
		launcher = filepath.Join(filepath.Dir(s.script), "hostkit", "launcher")
		if info, err := os.Lstat(filepath.Join(launcher, "pnpm.exe")); err != nil || !info.Mode().IsRegular() {
			return "", nil, errors.New("找不到应用内置的 pnpm 启动器")
		}
	}
	return launcher, []string{
		"WORKFLOW_LITE_NODE=" + s.node,
		"WORKFLOW_LITE_PNPM=" + filepath.Join(dir, "bin", "pnpm.mjs"),
		"PNPM_CONFIG_MANAGE_PACKAGE_MANAGER_VERSIONS=false",
		"PNPM_CONFIG_UPDATE_NOTIFIER=false",
		"PNPM_CONFIG_IGNORE_PNPMFILE=true",
	}, nil
}
