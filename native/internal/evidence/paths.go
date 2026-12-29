//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// DSHProjectKey follows @deepseek-ai/dsh-session-persistence-jsonl's format.ts.
// The JS key escapes UTF-16 units, including both halves of astral characters.
func DSHProjectKey(path string) string {
	var key strings.Builder
	separator := false
	for _, c := range utf16.Encode([]rune(path)) {
		switch {
		case c == '/' || c == '\\' || c == ':':
			if !separator {
				key.WriteByte('-')
			}
			separator = true
			continue
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '.', c == '_', c == '-':
			key.WriteByte(byte(c))
		default:
			fmt.Fprintf(&key, "~%04X", c)
		}
		separator = false
	}
	slug := strings.TrimLeft(key.String(), "-")
	if slug == "" {
		slug = "root"
	}
	return "--" + slug[:min(len(slug), 251)] + "--"
}

var (
	uuidV7   = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	rollout  = regexp.MustCompile(`^rollout-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-(.+)\.jsonl$`)
	datePart = regexp.MustCompile(`^\d{2}(?:\d{2})?$`)
)

func sessionHome(base string) bool {
	if !filepath.IsAbs(base) {
		return false
	}
	info, err := os.Lstat(base)
	return err == nil && info.IsDir()
}

// Disallow links even when they point to another session inside the same home.
func openSessionLog(dir *os.Root, name string) (*os.File, os.FileInfo) {
	if !filepath.IsLocal(name) {
		return nil, nil
	}
	for path := filepath.Dir(name); path != "."; path = filepath.Dir(path) {
		st, err := dir.Lstat(path)
		if err != nil || !st.IsDir() {
			return nil, nil
		}
	}
	return OpenRegular(dir, name)
}

func sessionPath(root *os.Root, key sessionKey) string {
	if key.host == "dsh" {
		project := DSHProjectKey(key.root)
		if path := dshLog(root, project, key.id); path != "" {
			return path
		}
		// DSH groups sessions by launch directory. If launched inside the
		// project, probe only this ID under matching project directory keys.
		prefix := strings.TrimSuffix(project, "--") + "-"
		dirs, _ := fs.ReadDir(root.FS(), "sessions")
		for _, dir := range dirs {
			if dir.IsDir() && dir.Name() != project && strings.HasPrefix(dir.Name(), prefix) {
				if path := dshLog(root, dir.Name(), key.id); path != "" {
					return path
				}
			}
		}
		return ""
	}
	// A UUIDv7 identifies the likely rollout date. Local and UTC dates can
	// differ by a day. Never open a neighboring session to discover its ID.
	if uuidV7.MatchString(key.id) {
		ms, _ := strconv.ParseInt(key.id[:8]+key.id[9:13], 16, 64)
		created := time.UnixMilli(ms).UTC()
		for _, days := range []int{0, -1, 1} {
			date := created.AddDate(0, 0, days).Format("2006/01/02")
			if path := findRollout(root.FS(), "sessions/"+date, key.id, 0); path != "" {
				return path
			}
		}
	}
	if path := findRollout(root.FS(), "archived_sessions", key.id, 0); path != "" {
		return path
	}
	return findRollout(root.FS(), "sessions", key.id, 3)
}

func dshLog(root *os.Root, project, id string) string {
	for _, name := range []string{"session.v4.jsonl.zstd", "session.v4.jsonl", "session.jsonl.zstd", "session.jsonl"} {
		path := filepath.Join("sessions", project, id, name)
		if info, err := root.Lstat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func findRollout(fsys fs.FS, dir, id string, depth int) string {
	files, _ := fs.ReadDir(fsys, dir)
	// Search names only. This also covers older non-v7 IDs and imported logs.
	for i := len(files) - 1; i >= 0; i-- {
		entry := files[i]
		name := entry.Name()
		if depth > 0 && entry.IsDir() && datePart.MatchString(name) {
			if match := findRollout(fsys, dir+"/"+name, id, depth-1); match != "" {
				return match
			}
		} else if entry.Type().IsRegular() && strings.HasSuffix(name, id+".jsonl") {
			if m := rollout.FindStringSubmatch(name); name == id+".jsonl" || (m != nil && m[1] == id) {
				return filepath.FromSlash(dir + "/" + name)
			}
		}
	}
	return ""
}
