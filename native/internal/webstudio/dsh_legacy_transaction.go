//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// The caller holds the profile lock. Other editors and DSH itself do not,
// so check again after backup, before each replacement and during recovery.
func (plan *dshLegacyPlan) apply(ctx context.Context, before dshPluginStatus, data string) (dshPluginStatus, error) {
	return plan.transact(ctx, before, data, "旧版卸载", "已卸载当前配置中的旧版 SpecRune。")
}

// Both removal and interrupted installation use the same compare-and-replace
// transaction. The caller constructs an explicit, ownership-checked delta.
func (plan *dshLegacyPlan) transact(ctx context.Context, before dshPluginStatus, data, action, success string) (dshPluginStatus, error) {
	root, err := os.OpenRoot(before.Directory)
	if err != nil {
		return before, errDSHLegacyChanged
	}
	defer root.Close()
	if dir, err := root.Stat("."); err != nil || !os.SameFile(dir, plan.profile) || ctx.Err() != nil {
		return before, errDSHLegacyChanged
	}
	backup := ".specrune-backup-" + rand.Text()
	if err := plan.backup(root, backup); err != nil {
		return before, errors.New("无法在当前 DSH 配置目录备份文件和链接，未应用变更。请检查写入权限和磁盘空间。")
	}
	locator := "备份位于当前配置目录的 " + backup + "。"
	fresh, err := before.inspect(data)
	if err != nil || fresh.LegacyRevision != before.LegacyRevision || fresh.Revision != before.Revision {
		return before, fmt.Errorf("%w%s", errDSHLegacyChanged, locator)
	}
	err = plan.commit(ctx, root, backup)
	after, checkErr := before.inspect(data)
	if err != nil || checkErr != nil || !plan.matches(root, before.Directory) || after.Legacy ||
		after.Declared != (before.Declared && !before.LegacyHostRegistration) ||
		after.PanelDeclared != (before.PanelDeclared && !before.LegacyPanelRegistration) ||
		after.Selected != (before.Selected && !before.LegacyBundle) {
		if !plan.rollback(root, backup) {
			return before, errors.New(action + "未完成，配置已变化或无法自动恢复，请核对后手动恢复。" + locator)
		}
		return before, errors.New(action + "未完成，已撤销本次变更，请重新检测。" + locator)
	}
	// Renaming the actual links back during rollback works for Windows
	// junctions too. After verification only their recorded paths are needed.
	for _, link := range plan.links {
		if link.script != nil {
			continue // Keep the original launcher itself, including its mode.
		}
		name := filepath.Join(backup, link.name)
		if !link.unchanged(root, name) || root.Remove(name) != nil {
			locator += "备份中仍有暂存链接，请检查。"
		}
	}
	after.Output = success + locator
	return after, nil
}

func (plan *dshLegacyPlan) matches(root *os.Root, path string) bool {
	dir, err := os.Lstat(path)
	if err != nil || !os.SameFile(dir, plan.profile) {
		return false
	}
	for _, file := range plan.files {
		info, raw, err := readDSHRegular(root, file.name)
		if err != nil || !os.SameFile(info, file.written) || !bytes.Equal(raw, file.next) {
			return false
		}
	}
	for _, link := range plan.links {
		if _, err := root.Lstat(link.relative()); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func (plan *dshLegacyPlan) backup(root *os.Root, name string) (err error) {
	if err := root.Mkdir(name, 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			root.Remove(name) // Only if empty.
		}
	}()
	backup, err := root.OpenRoot(name)
	if err != nil {
		return err
	}
	defer backup.Close()
	entry, err := root.Lstat(name)
	opened, openErr := backup.Stat(".")
	if err != nil || openErr != nil || !os.SameFile(entry, opened) {
		return errDSHLegacyChanged
	}
	write := func(file string, raw []byte) error {
		_, err := writeDSHNew(backup, file, raw, 0600)
		return err
	}
	for _, file := range plan.files {
		if err := write(file.name, file.raw); err != nil {
			return err
		}
		// A partial copy is not a valid backup.
		defer func() {
			if err != nil {
				backup.Remove(file.name)
			}
		}()
	}
	if len(plan.links) != 0 {
		targets := map[string]string{}
		for _, link := range plan.links {
			if link.script == nil {
				targets[filepath.ToSlash(link.relative())] = link.target
			}
		}
		raw, err := json.MarshalIndent(targets, "", "  ")
		if err != nil {
			return err
		}
		return write("links.json", raw)
	}
	return nil
}

func (plan *dshLegacyPlan) commit(ctx context.Context, root *os.Root, backup string) error {
	for i := range plan.files {
		file := &plan.files[i]
		info, err := file.replace(root, ctx)
		if err != nil {
			return err
		}
		file.written = info
	}
	for i, link := range plan.links {
		from, to := link.relative(), filepath.Join(backup, link.name)
		parent, err := root.Lstat(filepath.Dir(from))
		_, exists := root.Lstat(to)
		if err != nil || !os.SameFile(link.parent, parent) || !os.IsNotExist(exists) || !link.unchanged(root, from) || ctx.Err() != nil {
			return errDSHLegacyChanged
		}
		if err := root.Rename(from, to); err != nil {
			return err
		}
		plan.moved = i + 1
		if !link.unchanged(root, to) {
			return errDSHLegacyChanged
		}
	}
	return ctx.Err()
}

func (plan *dshLegacyPlan) rollback(root *os.Root, backup string) bool {
	ok := true
	for _, link := range plan.links[:plan.moved] {
		from, to := filepath.Join(backup, link.name), link.relative()
		parent, err := root.Lstat(filepath.Dir(to))
		_, exists := root.Lstat(to)
		if err != nil || !os.SameFile(link.parent, parent) || !os.IsNotExist(exists) ||
			!link.unchanged(root, from) || root.Rename(from, to) != nil {
			ok = false
		}
	}
	for _, file := range plan.files {
		if file.written == nil {
			continue
		}
		file.info, file.raw, file.next = file.written, file.next, file.raw
		if _, err := file.replace(root, context.Background()); err != nil {
			ok = false
		}
	}
	return ok
}

func (link dshLink) unchanged(root *os.Root, path string) bool {
	if link.script != nil {
		info, raw, err := readDSHRegular(root, path)
		return err == nil && os.SameFile(info, link.entry) && info.Mode() == link.entry.Mode() && bytes.Equal(raw, link.script)
	}
	entry, err := root.Lstat(path)
	target, readErr := root.Readlink(path)
	return err == nil && readErr == nil && os.SameFile(entry, link.entry) && target == link.target
}

func (file dshLegacyFile) replace(root *os.Root, ctx context.Context) (os.FileInfo, error) {
	temp := ".specrune-tmp-" + rand.Text()
	next, err := writeDSHNew(root, temp, file.next, file.info.Mode().Perm())
	if err != nil {
		return nil, err
	}
	info, raw, err := readDSHRegular(root, file.name)
	if err != nil || !os.SameFile(info, file.info) || info.Mode() != file.info.Mode() || !bytes.Equal(raw, file.raw) || ctx.Err() != nil {
		err = errDSHLegacyChanged
	} else {
		err = root.Rename(temp, file.name)
	}
	if err != nil {
		root.Remove(temp)
	}
	return next, err
}

func writeDSHNew(dir *os.Root, name string, raw []byte, mode os.FileMode) (os.FileInfo, error) {
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	info, statErr := f.Stat()
	if err = errors.Join(err, statErr, f.Close()); err != nil {
		dir.Remove(name)
		return nil, err
	}
	return info, nil
}
