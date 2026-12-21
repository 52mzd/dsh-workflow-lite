//go:build windows || (darwin && !ios) || (linux && !android)

package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

type Store struct{ file string }

func New(data string) Store {
	return Store{filepath.Join(data, "project-folders.json")}
}

var errUnknown = errors.New("未添加此目录，请重新选择父目录。")

// List never visits the listed volumes, which may be offline.
func (s Store) List() ([]Folder, error) {
	data, err := os.ReadFile(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return []Folder{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取项目目录列表，%w", err)
	}
	var list []Folder
	if json.Unmarshal(data, &list) != nil || list == nil || slices.ContainsFunc(list, func(f Folder) bool {
		return !filepath.IsAbs(f.Root) || f.Projects == nil || f.Skipped < 0
	}) {
		return nil, errors.New("项目目录列表格式不正确。")
	}
	return list, nil
}

func index(folders []Folder, path string) int {
	return slices.IndexFunc(folders, func(f Folder) bool { return f.Root == path })
}

// Only the native directory picker supplies a path on first addition.
// Refresh requests from the page must match a registered directory exactly.
func (s Store) Scan(ctx context.Context, path string, refresh bool) (Folder, error) {
	if refresh {
		list, err := s.List()
		if err != nil {
			return Folder{}, err
		}
		if index(list, path) < 0 {
			return Folder{}, errUnknown
		}
	}
	folder, err := discover(ctx, path, refresh)
	if err != nil {
		return Folder{}, err
	}
	return folder, s.save(ctx, folder, refresh)
}

func (s Store) save(ctx context.Context, folder Folder, refresh bool) error {
	return s.update(ctx, func(list []Folder) ([]Folder, error) {
		if i := index(list, folder.Root); i >= 0 {
			list[i] = folder
			return list, nil
		}
		if refresh {
			// Do not resurrect a group removed during discovery.
			return nil, errUnknown
		}
		return append(list, folder), nil
	})
}

func (s Store) Remove(ctx context.Context, root string) error {
	return s.update(ctx, func(list []Folder) ([]Folder, error) {
		i := index(list, root)
		if i < 0 {
			return nil, errUnknown
		}
		return slices.Delete(list, i, i+1), nil
	})
}

func (s Store) CheckListed(path string) error {
	list, err := s.List()
	if err != nil {
		return err
	}
	for _, f := range list {
		if slices.Contains(f.Projects, path) {
			return verify(f.Root, path)
		}
	}
	return errors.New("此项目不在目录列表中，请重新扫描。")
}

// Lock only the read/modify/replace across windows, never the directory walk.
func (s Store) update(ctx context.Context, change func([]Folder) ([]Folder, error)) error {
	dir := filepath.Dir(s.file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	guard, err := os.OpenFile(s.file+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer guard.Close()
	if err := lock(guard); err != nil {
		return err
	}
	list, err := s.List()
	if err != nil {
		return err
	}
	next, err := change(list)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".folders-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(next)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.file)
}
