//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// The private store is a change notification only. Check access and file
// identity even on warm reads, without parsing or reading a single byte.
type signal struct {
	worktree            string
	repo                worktreeIdentity
	spec, runtime, file os.FileInfo
	changed             int64
}

func (s signal) sameProject(t signal) bool {
	return s.worktree == t.worktree && s.repo == t.repo &&
		os.SameFile(s.spec, t.spec) && os.SameFile(s.runtime, t.runtime)
}

func (s signal) sameFile(t signal) bool {
	return s.sameProject(t) && os.SameFile(s.file, t.file) && s.changed == t.changed &&
		s.file.Size() == t.file.Size() && s.file.ModTime().Equal(t.file.ModTime())
}

func signalInfo(dir *os.Root, path string, folder bool) (os.FileInfo, error) {
	info, err := dir.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrMissing
	}
	if err != nil || folder && !info.IsDir() || !folder && !info.Mode().IsRegular() {
		return nil, ErrInvalid
	}
	return info, nil
}

// The directory generation includes the device, file index and creation
// time. The CLI uses the opaque worktree ID without the creation timestamp.
type worktreeIdentity struct {
	generation string
	worktree   string
}

func openWorktree(root string) (*os.Root, worktreeIdentity, error) {
	physical, err := filepath.EvalSymlinks(root)
	if err != nil || physical != root {
		return nil, worktreeIdentity{}, ErrInvalid
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, worktreeIdentity{}, ErrInvalid
	}
	var id worktreeIdentity
	if home, err := dir.Open("."); err == nil {
		id.generation, _ = evidence.DirectoryIdentity(home)
		id.worktree = evidence.WorkflowDirectoryID(home)
		home.Close()
	}
	if id.generation == "" || id.worktree == "" {
		dir.Close()
		return nil, worktreeIdentity{}, ErrInvalid
	}
	return dir, id, nil
}

func (p *grant) watchSignal(root string) (signal, error) {
	dir, id, err := openWorktree(root)
	if err != nil {
		return signal{}, err
	}
	defer dir.Close()
	if id != p.identity {
		return signal{}, ErrInvalid
	}
	if _, err := dir.Lstat(".specrune-disabled"); !errors.Is(err, os.ErrNotExist) {
		return signal{}, ErrInvalid
	}
	s := signal{worktree: id.worktree}
	if s.spec, err = signalInfo(dir, ".specrune", true); err != nil {
		return signal{}, err
	}
	if s.runtime, err = signalInfo(dir, ".specrune/.runtime", true); err != nil {
		return signal{}, err
	}
	const name = ".specrune/.runtime/workflow-v1.json"
	info, err := signalInfo(dir, name, false)
	if err != nil {
		return signal{}, err
	}
	f, stat := evidence.OpenRegular(dir, name)
	if f == nil {
		return signal{}, ErrInvalid
	}
	s.changed = evidence.WorkflowFileChangeTime(f, stat)
	f.Close()
	if s.changed == 0 || !os.SameFile(stat, info) || stat.Size() > 512<<10 {
		return signal{}, ErrInvalid
	}
	s.file = stat
	s.repo, err = repositoryIdentity(dir, id)
	if err != nil || p.repository.generation != "" && p.repository != s.repo {
		return signal{}, ErrInvalid
	}
	return s, nil
}
