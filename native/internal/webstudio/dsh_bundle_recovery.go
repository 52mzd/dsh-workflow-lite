//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// DSH can stop between writing a dependency, linking it and selecting the
// bundle. Never run a second installer or replay a saved manifest. Remove
// only new registrations and verified direct links, using the latest bytes
// so another editor's unrelated changes survive.
func (before dshPluginStatus) recoverDSHInstall(data string, failure error) (dshPluginStatus, error) {
	now, err := before.inspect(data)
	conflict := fmt.Errorf("%w安装尚未完成，无法核实部分改动，已保留现场，请重新检查。", failure)
	if err != nil || now.Legacy || before.Declared || before.panelSpec != now.panelSpec {
		return now, conflict
	}
	if !now.Declared && !now.Residual {
		if now.Selected != before.Selected {
			return now, conflict
		}
		return now, failure
	}
	host := before.bundle.Path(data)
	if !now.cachedHost(data, host, before.LocalVersion) ||
		now.Declared && !dshDirectPath("", now.hostLink, host) || before.Selected && !now.Selected {
		return now, conflict
	}
	var plan dshLegacyPlan
	plan.profile, err = os.Lstat(now.Directory)
	if err != nil || !plan.profile.IsDir() {
		return now, conflict
	}
	// The manifest may precede the link. A wrong or redirected link is
	// different from a missing one, and is never automatically removed.
	if _, err := os.Lstat(filepath.Join(now.Directory, "node_modules", dshPlugin)); !os.IsNotExist(err) {
		if dest, ok := now.bridge(data); !ok || dest != host {
			return now, conflict
		}
		now.hostLink = host
		for _, link := range now.managedLinks(data) {
			if link.name == dshPlugin && !before.Residual || link.name == dshLauncher && !before.launcherPresent {
				plan.links = append(plan.links, link)
			}
		}
	}
	now.LegacyHostRegistration = now.Declared
	now.LegacyBundle = now.Selected && !before.Selected
	if now.Declared || now.LegacyBundle {
		file, err := readDSHLegacyFile(now.Directory, "package.json")
		if err != nil || file.info == nil || sha256.Sum256(file.raw) != now.manifestHash {
			return now, conflict
		}
		file.next, err = now.cleanLegacyManifest(file.raw)
		if err != nil {
			return now, conflict
		}
		plan.files = append(plan.files, file)
	}
	if len(plan.links)+len(plan.files) == 0 {
		return now, failure
	}
	// A cancelled CLI context must not interrupt a bounded local recovery.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	restored, err := plan.transact(ctx, now, data, "安装回退", "已撤销本次宿主桥安装，请重新检查后再试。")
	if err != nil {
		current, _ := before.inspect(data)
		return current, fmt.Errorf("%w%v", failure, err)
	}
	return restored, fmt.Errorf("%w%s", failure, restored.Output)
}
