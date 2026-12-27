package runner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
)

type desktopClient struct {
	program string
	app     string // Evidence of a desktop install, never a command to run.
}

// Only cache the installation records and version directories. Recheck the
// actual files and PATH on use, including after a selected client disappears.
var installations sync.Map // engine -> func() []desktopClient

func RefreshClients() { installations.Clear() }

func installedClients(engine string) []desktopClient {
	load, _ := installations.LoadOrStore(engine, sync.OnceValue(func() []desktopClient {
		return registeredClients(engine)
	}))
	return load.(func() []desktopClient)()
}

func Resolve(engine, path string) (string, error) {
	return ResolveForWorkspace(engine, path, "")
}

// ResolveDSHDesktop is only for the protected "desktop" profile. A standalone
// dsh on PATH may run conversations but cannot manage that profile. Keep the
// user's choice of client for all other profiles and for ordinary sessions.
func ResolveDSHDesktop(configured, workspace string) string {
	if !Available() {
		return ""
	}
	return newClientSearch(workspace).dshDesktop(configured, desktopClients, installedClients)
}

func (s clientSearch) dshDesktop(configured string, sources ...func(string) []desktopClient) string {
	launcher := func(path string) string {
		if path == "" || s.check(path, false) != nil {
			return ""
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return ""
		}
		// Resolve symlinks from the desktop app's optional shell integration.
		// Never promote a bare npm shim to a desktop management command.
		resources := filepath.Join(filepath.Dir(real), "../../..")
		if !strings.EqualFold(filepath.Base(resources), "resources") || !regularFile(filepath.Join(resources, "app.asar")) {
			return ""
		}
		for _, name := range programNames("dsh") {
			if strings.EqualFold(real, filepath.Join(resources, "runtime/cli/bin", name)) {
				return real
			}
		}
		return ""
	}
	if path := launcher(configured); path != "" {
		return path
	}
	for _, source := range sources {
		for _, c := range source("dsh") {
			if path := launcher(c.program); path != "" {
				return path
			}
		}
	}
	return ""
}

// ResolveForWorkspace accepts a native picker path, or searches absolute
// machine locations. Never fall back silently if a selected client moved.
func ResolveForWorkspace(engine, path, workspace string) (string, error) {
	if !Available() {
		return "", ErrUnavailable
	}
	if !client.SupportsRelay(engine) {
		return "", errors.New("不支持此客户端。")
	}
	search := newClientSearch(workspace)
	if path != "" {
		if err := search.check(path, true); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				err = errClientPath
			}
			return "", fmt.Errorf("指定的 %s 程序不可用。%w", engine, err)
		}
		return path, nil
	}
	if engine == "opencode" {
		// The official installer adds this directory to shell startup files.
		// Finder and Explorer launches need not inherit a login shell's PATH.
		if home, err := os.UserHomeDir(); err == nil {
			// Honor explicit PATH order before any conventional locations.
			n := len(filepath.SplitList(os.Getenv("PATH")))
			search.paths = slices.Insert(search.paths, n, filepath.Join(home, ".opencode", "bin"))
		}
	}
	return search.find(engine, desktopClients, installedClients)
}

func (search clientSearch) find(engine string, sources ...func(string) []desktopClient) (string, error) {
	var problem error
	check := func(program string) bool {
		err := search.check(program, false)
		if err != nil && !errors.Is(err, os.ErrNotExist) && problem == nil {
			problem = err
		}
		return err == nil
	}
	for _, dir := range search.paths {
		if !localDir(dir) {
			continue
		}
		for _, name := range programNames(engine) {
			path := filepath.Join(dir, name)
			if check(path) {
				return path, nil
			}
		}
	}
	var desktop bool
	for _, source := range sources {
		for _, c := range source(engine) {
			if localDir(filepath.Dir(c.program)) && check(c.program) {
				return c.program, nil
			}
			if c.app != "" && filepath.IsAbs(c.app) {
				if _, err := os.Stat(c.app); err == nil {
					desktop = true
				}
			}
		}
	}
	if desktop {
		return "", fmt.Errorf("已找到桌面应用，但没有可用的 %s 命令行程序。请检查安装或手动选择 CLI。", engine)
	}
	if problem != nil {
		return "", fmt.Errorf("无法启动 %s。%w", engine, problem)
	}
	return "", fmt.Errorf("未找到 %s 命令行程序，请先安装客户端或手动选择 CLI。", engine)
}

type clientSearch struct {
	root, cwd string
	paths     []string
}

func newClientSearch(workspace string) clientSearch {
	cwd, _ := os.Getwd()
	cwd, _ = filepath.EvalSymlinks(cwd)
	if workspace != "" {
		if real, err := filepath.EvalSymlinks(workspace); err == nil {
			workspace = real
		}
	}
	return clientSearch{workspace, cwd, clientDirs()}
}

func localDir(dir string) bool {
	return filepath.IsAbs(dir) && !strings.ContainsRune(dir, os.PathListSeparator) &&
		!strings.EqualFold(filepath.Base(dir), ".bin") &&
		(runtime.GOOS != "windows" || len(filepath.VolumeName(dir)) == 2)
}

func (s clientSearch) outside(path string) bool {
	if s.root == "" {
		return true
	}
	root := s.root
	if runtime.GOOS == "darwin" {
		root, path = strings.ToLower(root), strings.ToLower(path)
	}
	rel, err := filepath.Rel(root, path)
	return err != nil || !filepath.IsLocal(rel)
}

func (s clientSearch) trustedDir(dir string) bool {
	if !localDir(dir) || !s.outside(dir) {
		return false
	}
	real, err := filepath.EvalSymlinks(dir)
	return err == nil && localDir(real) && !strings.EqualFold(real, s.cwd) && s.outside(real)
}

var (
	errClientPath = errors.New("请检查程序路径、执行权限和文件类型。")
	errProjectCLI = errors.New("请使用项目目录以外的可信程序。")
	errClientGUI  = errors.New("请选择命令行程序，桌面应用主程序无法执行工作流。")
	errClientNode = errors.New("启动脚本需要可用的 Node.js，请检查安装或选择独立的命令行程序。")
)

func (s clientSearch) check(path string, explicit bool) error {
	if !filepath.IsAbs(path) {
		return errClientPath
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return os.ErrNotExist
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errClientPath
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return errClientPath
	}
	if !s.outside(path) || !s.outside(real) {
		return errProjectCLI
	}
	if !explicit && (!s.trustedDir(filepath.Dir(path)) || !s.trustedDir(filepath.Dir(real))) {
		return errProjectCLI
	}
	return s.checkProgram(path, real)
}

// ClientSearchPath is shared by the headless, interactive and SDK launches.
// Filter the interpreter too: an otherwise safe PATH entry could contain a
// node symlink back into the current checkout.
func ClientSearchPath(executable, workspace string) string {
	return strings.Join(newClientSearch(workspace).dirs(executable), string(os.PathListSeparator))
}

func (s clientSearch) dirs(executable string) []string {
	seen := make(map[string]bool)
	var dirs []string
nextDir:
	for _, dir := range append([]string{filepath.Dir(executable)}, s.paths...) {
		dir = filepath.Clean(dir)
		if seen[dir] || !s.trustedDir(dir) {
			continue
		}
		seen[dir] = true
		for _, name := range programNames("node") {
			if real, err := filepath.EvalSymlinks(filepath.Join(dir, name)); err == nil && !s.trustedDir(filepath.Dir(real)) {
				continue nextDir
			}
		}
		dirs = append(dirs, dir)
	}
	return dirs
}

func (s clientSearch) hasInterpreter(path, interpreter string) bool {
	for _, dir := range s.dirs(path) {
		for _, name := range programNames(interpreter) {
			file := filepath.Join(dir, name)
			if usableInterpreter(file) {
				real, err := filepath.EvalSymlinks(file)
				return err == nil && s.trustedDir(filepath.Dir(real))
			}
		}
	}
	return false
}

// npm runs the Node beside the launcher before consulting PATH. pnpm can
// resolve a symlinked launcher first, so check both possible base directories.
func (s clientSearch) hasShimNode(path, real string) bool {
	dirs := []string{filepath.Dir(path)}
	if dir := filepath.Dir(real); dir != dirs[0] {
		dirs = append(dirs, dir)
	}
	found := false
	for _, dir := range dirs {
		node := filepath.Join(dir, programNames("node")[0])
		if _, err := os.Lstat(node); os.IsNotExist(err) {
			continue
		}
		target, err := filepath.EvalSymlinks(node)
		if err != nil || !s.trustedDir(filepath.Dir(target)) || !usableInterpreter(node) {
			return false
		}
		found = true
	}
	return found || s.hasInterpreter(path, "node")
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}
