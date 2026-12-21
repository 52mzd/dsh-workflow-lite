//go:build windows || (darwin && !ios) || (linux && !android)

// Package webstudio hosts the original WorkflowView and the desktop workflow
// service. Neither protocol is shared with untrusted WebView navigation.
package webstudio

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/nsgo-dev/nsgo/core"
)

type paths struct{ node, script, ui, data string }

func locations() (paths, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return paths{}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return paths{}, err
	}
	bin := filepath.Dir(exe)
	assets := filepath.Join(bin, "resources")
	if runtime.GOOS == "darwin" {
		assets = filepath.Join(bin, "..", "Resources", "workflow")
	}
	if core.App().Development {
		assets, err = filepath.Abs(".studio")
		if err != nil {
			return paths{}, err
		}
	}
	p := paths{data: filepath.Join(config, "app.workflowlite.studio"), ui: filepath.Join(assets, "ui"), script: filepath.Join(assets, "runtime", "workflow.mjs")}
	for _, file := range []string{filepath.Join(p.ui, "index.html"), p.script, filepath.Join(assets, "panel", "host.mjs"), filepath.Join(assets, "panel", "vendor", "panel", "lib", "index.js")} {
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			return paths{}, errors.New("找不到画布或项目管理服务。请在 native 目录运行 make studio 后重新启动。")
		}
	}
	name := "wl-node"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	p.node = filepath.Join(bin, name)
	if _, err := os.Stat(p.node); err != nil || core.App().Development {
		p.node, err = exec.LookPath("node")
		if err != nil || !filepath.IsAbs(p.node) {
			return paths{}, errors.New("没有找到工作流服务所需的 Node.js 24 或更高版本。")
		}
	}
	return p, nil
}
