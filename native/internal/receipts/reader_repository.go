//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// Match workflow.read v1: only <main>/.git/worktrees/<name> identifies a
// shared repository. Never inspect the target gitdir or the main tree's files.
func repositoryIdentity(dir *os.Root, local worktreeIdentity) (worktreeIdentity, error) {
	info, err := dir.Lstat(".git")
	if errors.Is(err, os.ErrNotExist) || err == nil && info.IsDir() {
		return local, nil
	}
	if err != nil {
		return worktreeIdentity{}, ErrInvalid
	}
	target, err := gitDirectory(dir, info)
	if err != nil {
		return worktreeIdentity{}, err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir.Name(), target)
	}
	worktrees := filepath.Dir(target)
	git := filepath.Dir(worktrees)
	if filepath.Base(worktrees) != "worktrees" || filepath.Base(git) != ".git" {
		return local, nil // Includes submodules under .git/modules.
	}
	primary := filepath.Dir(git)
	// Reject filesystem roots and Windows UNC/device paths before lookup.
	if !filepath.IsAbs(primary) || filepath.Dir(primary) == primary || len(filepath.VolumeName(primary)) > 2 {
		return worktreeIdentity{}, ErrInvalid
	}
	if st, err := os.Lstat(primary); err != nil || !st.IsDir() {
		return worktreeIdentity{}, ErrInvalid
	}
	main, id, err := openWorktree(primary)
	if err != nil {
		return worktreeIdentity{}, err
	}
	main.Close()
	return id, nil
}

// Re-read this bounded pointer even on warm hits. A retarget can keep the
// file's inode, size and mtime, or only its destination can change.
func gitDirectory(dir *os.Root, entry os.FileInfo) (string, error) {
	const limit = 4096
	if !entry.Mode().IsRegular() || entry.Size() > limit {
		return "", ErrInvalid
	}
	f, st := evidence.OpenRegular(dir, ".git")
	if f == nil {
		return "", ErrInvalid
	}
	defer f.Close()
	if !os.SameFile(st, entry) || st.Size() > limit {
		return "", ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != st.Size() {
		return "", ErrInvalid
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir:")
	target = strings.TrimSpace(target)
	if !ok || target == "" || strings.ContainsAny(target, "\x00\r\n") {
		return "", ErrInvalid
	}
	return target, nil
}
