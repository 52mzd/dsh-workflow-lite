package panel

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// SearchPath supplements the limited PATH of applications launched from a
// desktop. Never resolve npm tools relative to the project or a local .bin.
func SearchPath() string {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	if home, err := os.UserHomeDir(); err == nil {
		for _, sub := range []string{".local/bin", ".volta/bin", ".npm-global/bin", ".cargo/bin", "AppData/Roaming/npm", "AppData/Local/Programs/nodejs"} {
			dirs = append(dirs, filepath.Join(home, sub))
		}
	}
	if runtime.GOOS == "windows" {
		dirs = append(dirs, filepath.Join(os.Getenv("APPDATA"), "npm"), filepath.Join(os.Getenv("ProgramFiles"), "nodejs"))
	} else {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin")
	}

	var paths []string
	seen := make(map[string]bool)
	for _, dir := range dirs {
		dir = filepath.Clean(dir)
		if !filepath.IsAbs(dir) || seen[dir] || strings.EqualFold(filepath.Base(dir), ".bin") || strings.ContainsRune(dir, os.PathListSeparator) {
			continue
		}
		seen[dir] = true
		paths = append(paths, dir)
	}
	return strings.Join(paths, string(os.PathListSeparator))
}

// Match the adapter's own subprocess environment. In particular, no injected
// Node preload, CLI override or live client session reaches the private host.
func environment(data, state string) []string {
	path := SearchPath()
	env := []string{"PATH=" + path, "DSH_HOME=" + state, "WF_DATA_DIR=" + filepath.Join(data, "workflows"), "GIT_TERMINAL_PROMPT=0"}
	for _, key := range []string{
		"HOME", "USER", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "SystemRoot", "WINDIR",
		"LOCALAPPDATA", "APPDATA", "PATHEXT", "COMSPEC", "LANG", "LC_ALL",
		"TMPDIR", "TEMP", "TMP", "SSH_AUTH_SOCK", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "CODEX_HOME",
		"DISPLAY", "WAYLAND_DISPLAY", "DBUS_SESSION_BUS_ADDRESS",
	} {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if file, err := exec.LookPath(filepath.Join(dir, "specrune")); err == nil {
			env = append(env, "SPECRUNE_BIN_APP="+file)
			break
		}
	}
	return env
}
