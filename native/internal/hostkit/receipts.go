package hostkit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
	if err == nil && file.Mode().IsRegular() && file.Size() == int64(len(ReceiptVersion())) && dirErr == nil && dir.IsDir() {
		if b, err := os.ReadFile(marker); err == nil && string(b) == ReceiptVersion() {
			return true, nil
		}
	}
	return false, errors.New("内置工作流回执包缺失或版本不匹配，请检查应用资源")
}

// ReceiptCLI deliberately has no PATH, online or pre-v1 fallback. Verify
// both adapters against the same build lock without installing either.
func (s *Store) ReceiptCLI(ctx context.Context) (string, error) {
	if !filepath.IsAbs(s.bundle) || !filepath.IsAbs(s.cache) {
		return "", errors.New("无效的回执资源目录")
	}
	if ok, err := s.hasReceipts(); err != nil || !ok {
		return "", errors.New("未提供完整的工作流回执包")
	}
	for _, name := range []string{"specrune-pi", "specrune-opencode"} {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if _, err := s.receipts.read(ctx, "local", name, release.Receipts.Packages[name], true); err != nil {
			return "", errors.New("无法验证内置 " + name + " 回执包，请检查应用资源")
		}
	}
	dir, err := s.installReceipt(ctx, "specrune-"+target(), "")
	if err != nil {
		return "", err
	}
	return cliPath(dir), nil
}

// Filesystem errors can contain private application and cache paths.
// The panel forwards this diagnostic directly to the renderer.
func (s *Store) installReceipt(ctx context.Context, name, cli string) (string, error) {
	dir, err := s.receipts.install(ctx, "local", name, cli)
	if err == nil {
		return dir, nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", errors.New("无法验证内置 " + name + " 回执包，请检查应用资源和宿主缓存")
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
	kit.Published = &Published{Version: Version(), CLI: cliPath(filepath.Join(s.cache, "specrune-"+target()))}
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
