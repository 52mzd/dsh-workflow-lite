//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// pnpm prunes links throughout .bin on both add and remove, even when the
// bridge publishes no commands. Never follow or claim a profile's commands.
// Legacy removal has its own transaction and does not invoke pnpm.
func (s *dshPluginStatus) inspectCommands(h hash.Hash) {
	if s.ManagementError != "" {
		return
	}
	if !s.independentPanelSafe(h) {
		s.ManagementError = "无法核实独立面板 specrune-panel 的依赖声明和实际链接，请先在 DSH 中核对。"
		return
	}
	modules := filepath.Join(s.Directory, "node_modules")
	if s.BridgeOnly || s.Residual {
		var pkg struct {
			Bin         json.RawMessage
			Directories struct{ Bin json.RawMessage }
		}
		if !readDSHMetadata(filepath.Join(modules, dshPlugin), "package.json", &pkg) || pkg.Bin != nil || pkg.Directories.Bin != nil {
			s.ManagementError = "无法核实宿主桥的命令声明，请先在 DSH 内核对插件。"
			return
		}
	}
	dir := filepath.Join(modules, ".bin")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) || err == nil && len(entries) == 0 {
		return
	}
	if err != nil || !s.safeCommands(dir, entries, h) {
		s.ManagementError = "无法确认装卸时能保留 node_modules/.bin 中的命令，请先核对第三方依赖、命令文件和链接。"
	}
}

func (s dshPluginStatus) safeCommands(dir string, entries []os.DirEntry, h hash.Hash) bool {
	targets, ok := s.commandTargets(h)
	if !ok {
		return false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	for _, entry := range entries {
		name := entry.Name()
		file, info := evidence.OpenRegular(root, name)
		if file == nil {
			return false
		}
		// pnpm checks the first 128 bytes for stale shims and recognizes
		// current shell launchers only up to 64 KiB.
		raw, err := io.ReadAll(io.LimitReader(file, 64<<10))
		file.Close()
		if err != nil || !safeDSHCommand(dir, name, string(raw), targets) {
			return false
		}
		fmt.Fprintf(h, "%q %q %x", name, dshLegacyIdentity(info), sha256.Sum256(raw))
	}
	return true
}
