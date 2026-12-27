//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

func seedDSHBridge(t *testing.T, data string) string {
	t.Helper()
	dir := hostkit.Bridge.Path(data)
	state, _ := json.Marshal(map[string]string{"cliPath": hostkit.CLIPath(data)})
	bindingFile(t, filepath.Join(dir, "specrune-install.json"), string(state))
	bindingFile(t, filepath.Join(dir, "package.json"), `{"name":"specrune-dsh-host","version":"`+hostkit.Bridge.Version()+`","main":"plugin.js","dsh":{"bundle":{"patch":"./cordis.patch.yml"}}}`)
	bindingFile(t, filepath.Join(dir, "plugin.js"), "export function apply() {}")
	patch, _, _ := strings.Cut(dshLegacyPatchFixture, "    - id: specrune-panel")
	patch = strings.ReplaceAll(strings.TrimPrefix(patch, dshManagedStart+"\n"), "provider-managed", "1")
	bindingFile(t, filepath.Join(dir, dshPatchName), strings.Replace(patch, "config: {}", `config: {quarantineLegacy: "off"}`, 1))
	return dir
}

// Only an isolated resolution probe creates this profile.
func fixtureDSHBundle() bool {
	file := filepath.Join(os.Getenv("DSH_HOME"), "profiles", "sdk", "node_modules", dshPlugin, dshPatchName)
	raw, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	out := strings.TrimPrefix(string(raw), "- insert:\n")
	os.Stdout.WriteString(strings.ReplaceAll(strings.TrimPrefix(out, "    "), "\n    ", "\n"))
	return true
}
