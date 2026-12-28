package hostkit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// GoalDriver prepares only the selected private driver and the same CLI used
// by TaskCLI. No host installation, PATH lookup or online fallback is involved.
func (s *Store) GoalDriver(ctx context.Context, host string) (script, cli string, err error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if runtime.GOOS == "windows" {
		return "", "", errors.New("Windows 暂不支持共享 Goal，请保留手动流程")
	}
	name := "specrune-" + host
	switch host {
	case "codex", "pi", "opencode":
	case "dsh":
		name = "specrune-dsh-host"
	default:
		return "", "", errors.New("不支持该共享 Goal 宿主")
	}
	modules, err := s.goalModules()
	if err != nil {
		return "", "", err
	}
	driver := s.receipts.destination(filepath.Join(modules, name))
	packages := map[string]*installation{name: driver}
	runner := driver
	if host == "dsh" {
		// DSH resolves specrune/lib/goal-runner.mjs from its own bin/.
		// The other three entry points use the runner in their own package.
		runner = s.receipts.destination(filepath.Join(modules, "specrune"))
		packages["specrune"] = runner
	}
	cli, err = s.taskCLI(ctx, packages)
	if err != nil {
		return "", "", err
	}
	if cli == "" {
		return "", "", errors.New("未提供共享 Goal 增强包")
	}
	for pkgName, pkg := range packages {
		if err := s.receipts.publish(ctx, pkg, pkgName, ""); err != nil {
			if ctx.Err() != nil {
				return "", "", ctx.Err()
			}
			return "", "", receiptError(pkgName, err)
		}
	}
	entry := filepath.Join("bin", "specrune-"+host+"-goal.mjs")
	if driver.known[entry].size == 0 || runner.known[filepath.Join("lib", "goal-runner.mjs")].size == 0 {
		return "", "", errors.New("内置共享 Goal 驱动缺少入口或运行库")
	}
	return filepath.Join(driver.dir, entry), cli, nil
}

// Package verification rejects links and extra files inside each package,
// including a shadowing node_modules. Check the shared ancestors as well.
func (s *Store) goalModules() (string, error) {
	cache := s.receipts.cache
	hosts := filepath.Dir(cache)
	goal := filepath.Join(cache, "goal")
	modules := filepath.Join(goal, "node_modules")
	if !filepath.IsAbs(cache) {
		return "", errors.New("无效的共享 Goal 资源目录")
	}
	for _, dir := range []string{filepath.Dir(hosts), hosts, cache, goal, modules} {
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			break
		}
		if err != nil || !info.IsDir() {
			return "", errors.New("共享 Goal 缓存目录异常，请检查应用的宿主缓存")
		}
	}
	return modules, nil
}
