// Until the bridge-only bundle reaches npm, both the offline build and
// explicit online installs package the same immutable upstream snapshot.
package hostkit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// DSHBundle is an installer choice, independent of the SDK used to run a workflow.
type DSHBundle bool

const (
	Bridge       DSHBundle = false
	CompatBridge DSHBundle = true
)

func (b DSHBundle) Adapter() string {
	if b == CompatBridge {
		return "dsh-host-compat"
	}
	return "dsh-host"
}
func (b DSHBundle) Version() string { return release.DSH["specrune-"+b.Adapter()].Version }
func (b DSHBundle) Path(data string) string {
	return filepath.Join(cacheDir(data), "specrune-"+b.Adapter()+"-"+b.Version())
}

type dshPin struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Source  string `json:"source"`
}

func integrity(b []byte) string {
	digest := sha512.Sum512(b)
	return "sha512-" + base64.StdEncoding.EncodeToString(digest[:])
}

// PackDSH never executes upstream code. Exclude unrelated repository files,
// including installers and other hosts, and keep the upstream license.
func PackDSH(src []byte) ([]byte, error) {
	digest := integrity(src)
	compat := digest == release.DSH["specrune-dsh-host-compat"].Source
	pin := release.DSH["specrune-"+DSHBundle(compat).Adapter()]
	if len(src) > maxArchive || digest != pin.Source {
		return nil, errors.New("DSH 宿主源码完整性校验失败")
	}
	gz, err := gzip.NewReader(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	reader := tar.NewReader(io.LimitReader(gz, 64<<20))
	var out bytes.Buffer
	// Use stored blocks to keep the frozen archive independent of the
	// toolchain's compression heuristics. This bundle is less than 128 KiB.
	zip, _ := gzip.NewWriterLevel(&out, gzip.NoCompression)
	tw := tar.NewWriter(zip)
	root := "SpecRune-" + pin.Commit + "/"
	// A bridge registers no commands. A bin entry lets pnpm replace a
	// profile's own launcher during installation and delete it on removal.
	// The upstream README describes the omitted command-line tools.
	files := []string{"agents", "skills", "plugin.js", "locate.js", "cordis.patch.yml", "locale"}
	if !compat {
		files = append(files, "state-dir.mjs", "quarantine.mjs", "icon.svg")
	}
	seen := map[string]bool{}
	for {
		h, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name, ok := strings.CutPrefix(h.Name, root+"plugins/dsh/")
		if h.Name == root+"LICENSE" {
			name = "LICENSE"
		} else if !ok || h.Typeflag == tar.TypeDir {
			continue
		}
		head, _, _ := strings.Cut(name, "/")
		if name != "LICENSE" && name != "package.json" && !slices.Contains(files, head) {
			continue
		}
		if !fs.ValidPath(name) || seen[name] || h.Typeflag != tar.TypeReg || h.Size > 256<<10 {
			return nil, errors.New("DSH 宿主归档结构异常")
		}
		seen[name] = true
		body, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		switch name {
		case "package.json":
			var pkg map[string]json.RawMessage
			if json.Unmarshal(body, &pkg) != nil || string(pkg["name"]) != `"specrune-dsh-host"` {
				return nil, errors.New("DSH 宿主包名异常")
			}
			delete(pkg, "bin")
			pkg["files"], _ = json.Marshal(files)
			pkg["version"], _ = json.Marshal(pin.Version)
			body, err = json.MarshalIndent(pkg, "", "  ")
			if err != nil {
				return nil, err
			}
		case "plugin.js":
			if compat {
				body, err = removePanelRecorder(body)
				if err != nil {
					return nil, err
				}
			}
		case "cordis.patch.yml":
			if compat {
				before, _, ok := bytes.Cut(body, []byte("    - id: specrune-panel\n"))
				start := bytes.Index(before, []byte("- insert:"))
				if !ok || start < 0 || bytes.Count(before, []byte("    - id: ")) != 4 {
					return nil, errors.New("无法核对兼容版补丁")
				}
				body = before[start:]
				break
			}
			// A shared DSH_HOME can still serve other profiles. Startup
			// must never move their code without a separate user decision.
			if bytes.Count(body, []byte("config: {}")) != 1 || bytes.Contains(body, []byte("specrune-panel")) {
				return nil, errors.New("DSH 宿主补丁与预期不符")
			}
			body = bytes.Replace(body, []byte("config: {}"), []byte(`config: {quarantineLegacy: "off"}`), 1)
		}
		if err := tw.WriteHeader(&tar.Header{Name: "package/" + name, Mode: 0644, Size: int64(len(body)), Format: tar.FormatUSTAR}); err != nil {
			return nil, err
		}
		if _, err := tw.Write(body); err != nil {
			return nil, err
		}
	}
	if err := errors.Join(tw.Close(), zip.Close()); err != nil {
		return nil, err
	}
	for _, name := range []string{"LICENSE", "plugin.js", "package.json", "locate.js", "cordis.patch.yml"} {
		if !seen[name] {
			return nil, errors.New("DSH 宿主包缺少必要文件")
		}
	}
	return out.Bytes(), nil
}

// The older provider protocol still needs the v0.18 entry point. Drop the
// recorder at build time, including its import. Both the upstream source and
// the result have pinned hashes; an update requires an explicit re-review.
func removePanelRecorder(src []byte) ([]byte, error) {
	for _, block := range []string{
		`import { createActiveRepoRecorder } from "./panel_follow.js";
`,
		`// 面板跟随信号（实现见 panel_follow.js）。
const recordActiveRepo = createActiveRepoRecorder(MODULE_DIR, debug);
`,
		`      // 面板跟随信号（last-write-wins）；子代理不记，它跟父会话的 cwd。
      if (session?.header?.origin !== "subagent") {
        recordActiveRepo(root);
      }
`,
	} {
		if bytes.Count(src, []byte(block)) != 1 {
			return nil, errors.New("无法核对兼容版宿主入口")
		}
		src = bytes.Replace(src, []byte(block), nil, 1)
	}
	return src, nil
}
