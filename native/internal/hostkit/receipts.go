package hostkit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

func receiptHost(name string) bool { return name == "pi" || name == "opencode" }

// Old bundles contain neither the marker nor the directory. Once the build
// has selected the private release, missing resources are an error.
func (s *Store) hasReceipts() (bool, error) {
	marker := filepath.Join(s.bundle, "receipt-version")
	file, err := os.Lstat(marker)
	dir, dirErr := os.Lstat(s.receipts.bundle)
	if os.IsNotExist(err) && os.IsNotExist(dirErr) {
		return false, nil
	}
	if err != nil || !file.Mode().IsRegular() || dirErr != nil || !dir.IsDir() {
		return false, errors.New("内置工作流回执包缺失或类型异常，请检查应用资源")
	}
	if file.Size() == int64(len(ReceiptVersion())) {
		if b, err := os.ReadFile(marker); err == nil && string(b) == ReceiptVersion() {
			return true, nil
		}
	}
	return false, errors.New("内置工作流回执包版本不匹配，请检查应用资源")
}

// TaskCLI returns an empty path only for builds without the optional release.
// A selected release must verify in full before any executable is prepared.
func (s *Store) TaskCLI(ctx context.Context) (string, error) {
	return s.taskCLI(ctx, nil)
}

func (s *Store) taskCLI(ctx context.Context, drivers map[string]*installation) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !filepath.IsAbs(s.bundle) || !filepath.IsAbs(s.cache) {
		return "", errors.New("无效的回执资源目录")
	}
	if ok, err := s.hasReceipts(); err != nil || !ok {
		return "", err
	}
	platform := "specrune-" + target()
	if s.receipts.lock.Packages[platform] == "" {
		return "", errors.New("内置工作流回执包不支持当前平台，请检查应用版本")
	}
	// Match receiptNames in go-hosts.mjs. Goal queries retain just the
	// archives they need to extract after this whole release has verified.
	names := []string{"specrune-pi", "specrune-opencode"}
	if runtime.GOOS != "windows" {
		names = append(names, "specrune", "specrune-codex", "specrune-dsh-host")
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		pkg := drivers[name]
		body, err := s.receipts.read(ctx, "local", name, s.receipts.lock.Packages[name], pkg == nil || pkg.known != nil)
		if err != nil {
			return "", receiptError(name, err)
		}
		if pkg != nil {
			pkg.archive = body
		}
	}
	dir, err := s.installReceipt(ctx, platform, "")
	if err != nil {
		return "", err
	}
	return cliPath(dir), nil
}

// ReceiptCLI deliberately has no PATH, online or pre-v1 fallback.
func (s *Store) ReceiptCLI(ctx context.Context) (string, error) {
	cli, err := s.TaskCLI(ctx)
	if err == nil && cli == "" {
		return "", errors.New("未提供工作流回执包")
	}
	return cli, err
}

// Filesystem errors can contain private application and cache paths.
// The panel forwards this diagnostic directly to the renderer.
func receiptError(name string, err error) error {
	if errors.Is(err, errArchiveMissing) {
		return errors.New("内置 " + name + " 回执包缺失或类型异常，请检查应用资源")
	}
	if errors.Is(err, errArchiveIntegrity) {
		return errors.New("内置 " + name + " 回执包校验失败，请检查应用资源")
	}
	return errors.New("无法验证内置 " + name + " 回执包，请检查应用资源和宿主缓存")
}

func (s *Store) installReceipt(ctx context.Context, name, cli string) (string, error) {
	dir, err := s.receipts.install(ctx, "local", name, cli)
	if err == nil {
		return dir, nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", receiptError(name, err)
}

// Derive expected paths for installer records without touching an old CLI.
func (s *Store) installationIdentity(version string) *Published {
	dir := filepath.Join(filepath.Dir(s.cache), version+"-"+target(), "specrune-"+target())
	return &Published{Version: version, CLI: cliPath(dir)}
}

func (s *Store) Prepare(ctx context.Context, source string, hosts ...string) (*Kit, error) {
	if source != "local" || !slices.ContainsFunc(hosts, receiptHost) {
		return s.PrepareLegacy(ctx, source, hosts...)
	}
	ok, err := s.hasReceipts()
	if err != nil {
		return nil, err
	}
	if !ok {
		return s.PrepareLegacy(ctx, source, hosts...)
	}
	// Codex, both DSH bridges and standalone Skills keep their existing CLI.
	legacy := slices.DeleteFunc(slices.Clone(hosts), receiptHost)
	kit := &Kit{Source: source, Packages: make(map[string]string)}
	if len(legacy) != 0 {
		kit, err = s.PrepareLegacy(ctx, source, legacy...)
		if err != nil {
			return nil, err
		}
	}
	kit.Published = s.installationIdentity(Version())
	kit.PreviousReceipt = s.installationIdentity("0.18.1-local.16")
	kit.Version = ReceiptVersion()
	kit.CLI, err = s.ReceiptCLI(ctx)
	if err != nil {
		return nil, err
	}
	for _, host := range hosts {
		if receiptHost(host) {
			dir, err := s.installReceipt(ctx, "specrune-"+host, kit.CLI)
			if err != nil {
				return nil, err
			}
			kit.Packages[host] = dir
		}
	}
	return kit, nil
}
