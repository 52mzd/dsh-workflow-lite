// Package hostkit provisions the private, versioned SpecRune installation
// tools. The renderer can choose a source, never a URL, binary or package.
package hostkit

import (
	"bytes"
	"context"
	"crypto/sha512"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
)

//go:embed packages.json
var pins []byte

type packageLock struct {
	Version  string            `json:"version"`
	Packages map[string]string `json:"packages"`
}

var release struct {
	packageLock
	Receipts    packageLock       `json:"receipts"`
	DSH         map[string]dshPin `json:"dsh"`
	PnpmVersion string            `json:"pnpmVersion"`
}

func init() {
	if err := json.Unmarshal(pins, &release); err != nil || release.Version == "" || release.Receipts.Version == "" || release.Receipts.Version == release.Version || release.PnpmVersion == "" || Bridge.Version() == "" || CompatBridge.Version() == "" {
		panic("invalid desktop SpecRune package lock")
	}
}

func Version() string { return release.Version }

func ReceiptVersion() string { return release.Receipts.Version }

// PreviousDSHPath identifies the last desktop package which linked the panel.
func PreviousDSHPath(data string) string {
	return filepath.Join(data, "hosts", "0.18.0-"+target(), "specrune-dsh-host")
}

func CLIPath(data string) string {
	return cliPath(filepath.Join(cacheDir(data), "specrune-"+target()))
}

func cliPath(dir string) string {
	cli := filepath.Join(dir, "bin", "specrune")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	return cli
}

func cacheDir(data string) string {
	return filepath.Join(data, "hosts", release.Version+"-"+target())
}

const maxArchive = 8 << 20

func target() string {
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	return runtime.GOOS + "-" + arch
}

type Store struct {
	archives
	receipts archives
}

type archives struct {
	lock          *packageLock
	bundle, cache string
	client        *http.Client
	files         sync.Map // fixed installation paths -> immutable fileList
}

func New(panelDir, data string) *Store {
	bundle := filepath.Join(panelDir, "hostkit")
	return &Store{
		archives: archives{
			lock:   &release.packageLock,
			bundle: bundle,
			cache:  cacheDir(data),
			client: &http.Client{
				Timeout:       30 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			},
		},
		receipts: archives{
			lock:   &release.Receipts,
			bundle: filepath.Join(bundle, "receipts"),
			cache:  filepath.Join(data, "hosts", ReceiptVersion()+"-"+target()),
		},
	}
}

// Kit travels only on the native-to-Node pipe. Both the CLI recorded by Hooks
// and the DSH profile links must outlive the app and its installation directory.
type Kit struct {
	Source   string            `json:"source"`
	Version  string            `json:"version"`
	CLI      string            `json:"cli"`
	Packages map[string]string `json:"packages"`
	// A mixed host query still needs Codex's published tools. For Pi and
	// OpenCode these identify an existing desktop installation during upgrade.
	Published *Published `json:"published,omitempty"`
	// Identity only, for matching the previous local Pi/OpenCode installation.
	PreviousReceipt *Published `json:"previousReceipt,omitempty"`
}

type Published struct {
	Version string `json:"version"`
	CLI     string `json:"cli"`
}

// StandaloneHosts excludes the DSH bundles, which require a profile.
func StandaloneHosts() []string {
	return []string{"codex", "opencode", "pi"}
}

// PrepareLegacy explicitly selects the published tools, including for the
// old-client compatibility fixtures and the opt-in online installer.
func (s *Store) PrepareLegacy(ctx context.Context, source string, hosts ...string) (*Kit, error) {
	if !filepath.IsAbs(s.bundle) || !filepath.IsAbs(s.cache) || (source != "local" && source != "online") {
		return nil, errors.New("无效的宿主安装来源或资源目录")
	}
	for _, host := range hosts {
		if !slices.Contains(StandaloneHosts(), host) && host != Bridge.Adapter() && host != CompatBridge.Adapter() {
			return nil, errors.New("无效的宿主类型")
		}
	}
	// The CLI is part of the app, including for online adapter installs.
	cliRoot, err := s.install(ctx, "local", "specrune-"+target(), "")
	if err != nil {
		return nil, err
	}
	cli := cliPath(cliRoot)
	kit := &Kit{Source: source, Version: release.Version, CLI: cli, Packages: make(map[string]string)}
	for _, host := range hosts {
		dir, err := s.install(ctx, source, "specrune-"+host, cli)
		if err != nil {
			return nil, err
		}
		kit.Packages[host] = dir
	}
	return kit, nil
}

// Pnpm always uses the verified app resources, including for an online host
// install. Never delegate an offline operation to a system Corepack shim.
func (s *Store) Pnpm(ctx context.Context) (string, error) {
	if !filepath.IsAbs(s.bundle) || !filepath.IsAbs(s.cache) {
		return "", errors.New("无效的 pnpm 资源目录")
	}
	return s.install(ctx, "local", "pnpm", "")
}

func (s *archives) install(ctx context.Context, source, name, cli string) (string, error) {
	want := s.lock.Packages[name]
	if want == "" {
		return "", fmt.Errorf("未提供 %s 的安装资源", name)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dest := filepath.Join(s.cache, name)
	if pin, ok := release.DSH[name]; ok {
		dest += "-" + pin.Version
	} else if name == "pnpm" {
		dest += "-" + release.PnpmVersion
	}
	pkg := s.destination(dest)
	archive, err := s.read(ctx, source, name, want, pkg.known != nil)
	if err != nil {
		if source == "online" {
			return "", fmt.Errorf("无法在线获取 %s，可切换到「本地安装」重试。%w", name, err)
		}
		return "", fmt.Errorf("无法验证内置 %s，请检查应用资源。%w", name, err)
	}
	pkg.archive = archive
	if err := s.publish(ctx, pkg, name, cli); err != nil {
		return "", fmt.Errorf("无法验证 %s 的安装文件，请检查应用的宿主缓存。%w", name, err)
	}
	return dest, nil
}

// Keep the bytes only for a cold destination. A release can verify all its
// archives in one pass before publishing any of the requested packages.
type installation struct {
	dir     string
	known   fileList
	archive []byte
}

func (s *archives) destination(dir string) *installation {
	pkg := &installation{dir: dir}
	if value, ok := s.files.Load(dir); ok {
		if _, err := os.Lstat(dir); !os.IsNotExist(err) {
			pkg.known = value.(fileList)
		}
	}
	return pkg
}

func (s *archives) publish(ctx context.Context, pkg *installation, name, cli string) error {
	if pkg.known != nil {
		return pkg.known.verify(ctx, pkg.dir)
	}
	files, err := materialize(ctx, pkg.archive, pkg.dir, name, cli)
	if err != nil {
		return err
	}
	pkg.known = files
	s.files.Store(pkg.dir, files)
	return nil
}

var (
	errArchiveMissing   = errors.New("安装资源缺失或类型异常")
	errArchiveIntegrity = errors.New("安装包完整性校验失败")
)

func (s *archives) read(ctx context.Context, source, name, want string, verifyOnly bool) ([]byte, error) {
	var body io.ReadCloser
	var size int64
	if source == "online" {
		if s.client == nil {
			return nil, errors.New("回执版仅提供离线安装包")
		}
		url := "https://registry.npmjs.org/" + name + "/-/" + name + "-" + release.Version + ".tgz"
		if pin, ok := release.DSH[name]; ok {
			url = "https://codeload.github.com/SpecRune/SpecRune/tar.gz/" + pin.Commit
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		client := *s.client
		if _, ok := release.DSH[name]; ok {
			// The immutable source snapshot is larger than an npm adapter.
			client.Timeout = 90 * time.Second
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return nil, fmt.Errorf("下载失败 HTTP %d", res.StatusCode)
		}
		body = res.Body
		size = res.ContentLength
	} else {
		path := filepath.Join(s.bundle, name+".tgz")
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			return nil, errArchiveMissing
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			file.Close()
			return nil, errors.New("安装资源异常")
		}
		body = file
		size = info.Size()
	}
	defer body.Close()
	if size > maxArchive {
		return nil, errors.New("安装包超出限制")
	}
	if _, ok := release.DSH[name]; source == "online" && ok {
		raw, err := io.ReadAll(io.LimitReader(body, maxArchive+1))
		if err != nil {
			return nil, err
		}
		pkg, err := PackDSH(raw)
		if err != nil {
			return nil, err
		}
		if integrity(pkg) != want {
			return nil, errors.New("DSH 宿主包完整性校验失败")
		}
		return pkg, nil
	}
	digest := sha512.New()
	var archive bytes.Buffer
	var dest io.Writer = digest
	if !verifyOnly {
		if size > 0 {
			archive.Grow(int(size))
		}
		dest = io.MultiWriter(&archive, digest)
	}
	n, err := io.Copy(dest, io.LimitReader(body, maxArchive+1))
	if err != nil {
		return nil, err
	}
	if n > maxArchive || "sha512-"+base64.StdEncoding.EncodeToString(digest.Sum(nil)) != want {
		return nil, errArchiveIntegrity
	}
	return archive.Bytes(), nil
}
