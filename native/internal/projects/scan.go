//go:build windows || (darwin && !ios) || (linux && !android)

// Package projects indexes shortcuts to SpecRune projects. Scanning does not
// open workspaces, inspect tasks, register projects with a client or run tools.
package projects

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type Folder struct {
	Root     string   `json:"root"`
	Projects []string `json:"projects"`
	Skipped  int      `json:"skipped"`
}

var (
	errUnavailable = errors.New("无法访问该目录，请检查路径、磁盘连接和读取权限。")
	errChanged     = errors.New("项目已移动或包含链接，请检查目录后重新扫描。")
)

func excluded(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".hg", ".svn", ".bzr", "_darcs", ".specrune", ".workflow-lite",
		"node_modules", ".pnpm", ".pnpm-store", ".yarn", ".npm", ".cache",
		".gradle", ".m2", ".tox", ".venv", "__pycache__":
		return true
	}
	return false
}

// A repository can itself be called vendor. Check its marker, not its dependencies.
func dependency(name string) bool {
	switch strings.ToLower(name) {
	case "target", "vendor", "venv":
		return true
	}
	return false
}

func canonical(path string) (string, error) {
	if !filepath.IsAbs(path) || !utf8.ValidString(path) {
		return "", errUnavailable
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", errUnavailable
	}
	if !info.IsDir() || !plain(info) {
		return "", errors.New("请选择普通目录，不能选择链接或连接点。")
	}
	base, err := filepath.EvalSymlinks(path)
	if err != nil || !utf8.ValidString(base) {
		return "", errUnavailable
	}
	if excluded(filepath.Base(base)) {
		return "", errors.New("请选择版本库元数据和依赖缓存以外的目录。")
	}
	return base, nil
}

// AliasKey groups possible case and Unicode variants before a filesystem
// lookup. Always confirm directory identity with os.SameFile. Never open a
// transformed path or use this key to grant access.
func AliasKey(path string) string {
	for i := 0; i < len(path); i++ {
		if path[i] >= utf8.RuneSelf {
			return norm.NFD.String(cases.Fold().String(norm.NFD.String(path)))
		}
	}
	return strings.ToLower(path)
}

// DirectoryInfo captures the identity of a resolved project at selection
// time. Windows Lstat can defer opening the path until the first SameFile
// call. By then another directory could have taken the original's name.
func DirectoryInfo(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || !plain(info) {
		return nil, errUnavailable
	}
	if runtime.GOOS != "windows" {
		return info, nil
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.Stat(".")
}

// The .specrune directory and marker are independent link boundaries.
func workflow(root *os.Root, rel string) (bool, error) {
	spec := filepath.Join(rel, ".specrune")
	info, err := root.Lstat(spec)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil || !info.IsDir() || !plain(info) {
		return false, err
	}
	file, err := root.Lstat(filepath.Join(spec, "workflow.md"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil && file.Mode().IsRegular() && plain(file), err
}

// Use a bounded number of file descriptors even in very deep trees. Open
// children relative to a pinned parent rather than following absolute paths.
func discover(ctx context.Context, path string, refresh bool) (Folder, error) {
	if err := ctx.Err(); err != nil {
		return Folder{}, err
	}
	base, err := canonical(path)
	if err != nil {
		return Folder{}, err
	}
	if refresh && path != base {
		return Folder{}, errChanged
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return Folder{}, errUnavailable
	}
	defer root.Close()
	start, err := root.Stat(".")
	if err != nil {
		return Folder{}, errUnavailable
	}
	result := Folder{Root: base, Projects: []string{}}
	pending := []string{"."}
	for len(pending) > 0 {
		if err := ctx.Err(); err != nil {
			return Folder{}, err
		}
		last := len(pending) - 1
		rel := pending[last]
		pending = pending[:last]
		dir, err := root.Lstat(rel)
		if err != nil {
			result.Skipped++
			continue
		}
		if !dir.IsDir() || !plain(dir) {
			continue
		}
		if rel == "." || !dependency(filepath.Base(rel)) {
			if err := result.children(ctx, root, rel, &pending); err != nil {
				if ctx.Err() != nil {
					return Folder{}, ctx.Err()
				}
				if rel == "." {
					return Folder{}, errUnavailable
				}
				result.Skipped++
				continue
			}
		}
		if found, err := workflow(root, rel); err != nil {
			result.Skipped++
		} else if found {
			result.Projects = append(result.Projects, filepath.Join(base, rel))
		}
	}
	end, err := os.Lstat(base)
	if err != nil || !plain(end) || !os.SameFile(start, end) {
		return Folder{}, errUnavailable
	}
	slices.Sort(result.Projects)
	return result, ctx.Err()
}

func (f *Folder) children(ctx context.Context, root *os.Root, rel string, pending *[]string) error {
	dir, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		entries, err := dir.ReadDir(256)
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !entry.IsDir() || excluded(entry.Name()) {
				continue
			}
			if !utf8.ValidString(entry.Name()) {
				f.Skipped++
				continue
			}
			*pending = append(*pending, filepath.Join(rel, entry.Name()))
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Membership is a shortcut, not a path grant. Recheck every component and
// the marker when a row is opened, even after a successful scan.
func verify(source, project string) error {
	rel, err := filepath.Rel(source, project)
	if err != nil || !filepath.IsLocal(rel) || filepath.Join(source, rel) != project {
		return errChanged
	}
	if base, err := canonical(source); err != nil || base != source {
		return errChanged
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return errUnavailable
	}
	defer root.Close()
	dir := "."
	for _, name := range strings.Split(rel, string(filepath.Separator)) {
		if excluded(name) || dependency(filepath.Base(dir)) {
			return errChanged
		}
		dir = filepath.Join(dir, name)
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() || !plain(info) {
			return errChanged
		}
	}
	if ok, err := workflow(root, rel); err != nil || !ok {
		return errors.New("未找到普通的 .specrune/workflow.md 文件，请重新扫描。")
	}
	return nil
}
