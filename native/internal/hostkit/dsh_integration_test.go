//go:build upstream && (windows || (darwin && !ios) || (linux && !android))

package hostkit

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Load the actual modules with no system CLI, PATH or SPECRUNE_BIN overrides.
// Only an explicit WL_DSH_PLUGIN_SOURCE=online may fetch the pinned sources.
func TestPackagedDSHBridges(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	panel := os.Getenv("WL_DSH_PLUGIN_PANEL")
	if panel == "" {
		panel, err = filepath.Abs("../../.studio/panel")
		if err != nil {
			t.Fatal(err)
		}
	}
	data := filepath.Join(t.TempDir(), "临时 A & B")
	store := New(panel, data)
	if Bridge.Version() == CompatBridge.Version() || Bridge.Path(data) == CompatBridge.Path(data) {
		t.Fatal("bridge variants share a version or cache path")
	}
	for _, bundle := range []DSHBundle{Bridge, CompatBridge} {
		t.Run(bundle.Adapter(), func(t *testing.T) {
			kit, err := store.Prepare(t.Context(), "local", bundle.Adapter())
			if err != nil {
				t.Fatal(err)
			}
			dir := kit.Packages[bundle.Adapter()]
			if dir != bundle.Path(data) || dir == PreviousDSHPath(data) || kit.CLI != CLIPath(data) {
				t.Fatal("wrong installation paths", kit)
			}
			const verify = `
				import assert from "node:assert/strict"
				import { existsSync, readFileSync, realpathSync } from "node:fs"
				import { locateSpecruneBinary } from "./locate.js"
				import "./plugin.js"
				const [version, cli, adapter] = process.argv.slice(1)
				const read = path => readFileSync(path, "utf8")
				const pkg = JSON.parse(read("package.json"))
				assert.equal(pkg.name, "specrune-dsh-host")
				assert.equal(pkg.version, version)
				assert.equal(pkg.main, "plugin.js")
				assert.equal(pkg.dsh.bundle.patch, "./cordis.patch.yml")
				assert.equal(realpathSync(locateSpecruneBinary()), realpathSync(cli))
				for (const path of ["panel", "panel_follow.js", "src/install.mjs", "README.md"])
					assert(!existsSync(path), path)
				assert.doesNotMatch(read("plugin.js"), /panel_follow|recordActiveRepo/)
				assert.doesNotMatch(read("package.json"), /panel/)
				const patch = read(pkg.dsh.bundle.patch)
				assert.doesNotMatch(patch, /specrune-panel/)
				assert.deepEqual([...patch.matchAll(/- id: (\S+)/g)].map(m => m[1]).sort(),
					["specrune", "specrune-subagent-check", "specrune-subagent-implement", "specrune-subagent-research"])
				assert(!pkg.bin && !pkg.files.includes("bin") && !existsSync("bin"))
				if (adapter === "dsh-host")
					assert.match(patch, /quarantineLegacy: "off"/)
			`
			cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", verify, bundle.Version(), kit.CLI, bundle.Adapter())
			cmd.Dir = dir
			cmd.Env = []string{"HOME=" + data, "USERPROFILE=" + data, "PATH=" + data, "SystemRoot=" + os.Getenv("SystemRoot")}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("check %s: %v\n%s", bundle.Version(), err, out)
			}
			t.Log("verified", bundle.Version(), "with private CLI", kit.Version)
			if os.Getenv("WL_DSH_PLUGIN_SOURCE") == "online" {
				name := "specrune-" + bundle.Adapter()
				raw, err := store.read(t.Context(), "online", name, release.Packages[name], false)
				if err != nil {
					t.Fatal(err)
				}
				local, err := os.ReadFile(filepath.Join(store.bundle, name+".tgz"))
				if err != nil || !bytes.Equal(raw, local) {
					t.Fatal("online and packaged archives differ", err)
				}
				t.Log("online and local packages are byte-identical")
			}
		})
	}
}
