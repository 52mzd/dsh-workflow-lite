package testclient

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Isolate replaces inherited credentials, profiles, caches, and session
// selectors with disposable directories. Resolve any test executable paths
// before calling it. t.Setenv restores the original environment at cleanup.
func Isolate(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(k) {
		case "PATH", "SYSTEMROOT", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "WINDIR":
			continue
		}
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range map[string]string{
		"HOME": "home", "CFFIXED_USER_HOME": "home", "USERPROFILE": "home",
		"XDG_DATA_HOME": "data", "XDG_CACHE_HOME": "cache", "XDG_STATE_HOME": "state",
		"XDG_CONFIG_HOME": "config", "APPDATA": "appdata", "LOCALAPPDATA": "local",
		"PI_CODING_AGENT_DIR": "pi", "TMPDIR": "tmp", "TMP": "tmp", "TEMP": "tmp",
	} {
		dir := filepath.Join(root, v)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(k, dir)
	}
	t.Setenv("SPECRUNE_AUTO_UPDATE", "0")
	return root
}
