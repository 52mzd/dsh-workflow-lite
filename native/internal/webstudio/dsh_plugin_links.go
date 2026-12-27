//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

var dshVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// A range or link: in the profile isn't evidence of a package version.
// Follow pnpm's package directory, never a redirected manifest inside it.
func dshPackageVersion(dir, name string) string {
	var pkg struct{ Name, Version string }
	if !readDSHMetadata(dir, "package.json", &pkg) || pkg.Name != name ||
		len(pkg.Version) > 64 || !dshVersion.MatchString(pkg.Version) {
		return ""
	}
	return pkg.Version
}

func readDSHMetadata(dir, name string, out any) bool {
	const limit = 128 << 10
	info, err := os.Lstat(filepath.Join(dir, name))
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return false
	}
	f, err := os.OpenInRoot(dir, name)
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	return err == nil && len(data) <= limit && jsontext.Value(data).IsValid() && json.Unmarshal(data, out) == nil
}

// Some desktop versions of pnpm drop the dependency but keep link: entries.
// Remember only links to this application's versioned host, before DSH runs.
// A manually linked package, independent panel or regular shim is never ours.
type dshLink struct {
	dir, name, target string
	parent, entry     os.FileInfo
	script            []byte // Only for a verified legacy launcher kept in the backup.
}

const dshLauncher = "specrune-dsh"

func (link dshLink) relative() string {
	if link.name == dshLauncher {
		return filepath.Join("node_modules", ".bin", dshLauncher)
	}
	return filepath.Join("node_modules", link.name)
}

// Only a direct command link belonging to the verified old host is part
// of migration. Keep regular user shims and commands from other packages.
func (s dshPluginStatus) launcherLink() (dshLink, bool) {
	modules := filepath.Join(s.Directory, "node_modules")
	dir := filepath.Join(modules, ".bin")
	parent, err := os.Lstat(dir)
	if err != nil || !parent.IsDir() {
		return dshLink{}, false
	}
	link := filepath.Join(dir, dshLauncher)
	target, err := os.Readlink(link)
	if err != nil {
		return dshLink{}, false
	}
	entry, err := os.Lstat(link)
	if err != nil {
		return dshLink{}, false
	}
	bin := filepath.Join(modules, dshPlugin, "bin")
	if info, err := os.Lstat(bin); err != nil || !info.IsDir() {
		return dshLink{}, false
	}
	command := filepath.Join(bin, "specrune-dsh.mjs")
	if info, err := os.Lstat(command); err != nil || !info.Mode().IsRegular() || !dshDirectPath(dir, target, command) {
		return dshLink{}, false
	}
	return dshLink{dir: dir, name: dshLauncher, target: target, parent: parent, entry: entry}, true
}

func (s dshPluginStatus) managedLinks(data string) []dshLink {
	if !filepath.IsAbs(data) {
		return nil
	}
	for _, host := range []string{hostkit.Bridge.Path(data), hostkit.CompatBridge.Path(data), hostkit.PreviousDSHPath(data)} {
		if !dshDirectPath("", s.hostLink, host) {
			continue
		}
		link, ok := s.directLink(dshPlugin, s.hostLink, host)
		if !ok {
			return nil
		}
		links := []dshLink{link}
		if host == hostkit.PreviousDSHPath(data) {
			if bin, ok := s.launcherLink(); ok {
				links = append(links, bin)
			}
		}
		if s.PairedPanel {
			if panel, ok := s.directLink(dshPanel, "", filepath.Join(host, "panel")); ok {
				links = append(links, panel)
			}
		}
		return links
	}
	return nil
}

func (p dshProfile) unlinkLeftovers(links []dshLink) error {
	for _, link := range links {
		if err := link.unlink(); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("无法清理 DSH 的 %s 链接，请在 DSH 内检查。", link.name)
		}
	}
	return nil
}

func (link dshLink) unlink() error {
	dir, err := os.OpenRoot(link.dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	parent, err := dir.Stat(".")
	if err != nil || !os.SameFile(link.parent, parent) {
		return err
	}
	entry, err := dir.Lstat(link.name)
	if err != nil || !os.SameFile(link.entry, entry) {
		return err
	}
	if target, err := dir.Readlink(link.name); err == nil && target == link.target {
		return dir.Remove(link.name)
	}
	return nil
}
