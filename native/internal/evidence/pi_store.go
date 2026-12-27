//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func piHome() string {
	base := home("PI_CODING_AGENT_DIR", ".pi/agent")
	if !filepath.IsAbs(base) {
		return ""
	}
	return filepath.Join(base, "sessions")
}

// Pi uses an escaped cwd as an index. Escaping is lossy, so the header
// remains authoritative and duplicate IDs are never resolved by recency.
func piFolder(cwd string) string {
	path := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(cwd)), "/")
	return "--" + strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(path) + "--"
}

func piFile(workspace, id string) (*os.File, os.FileInfo) {
	return findPiFile(workspace, id, false)
}

func piProjectFolder(workspace, folder string) bool {
	prefix := piFolder(workspace)
	return prefix == folder || strings.HasPrefix(folder, strings.TrimSuffix(prefix, "--")+"-")
}

func findPiFile(workspace, id string, nested bool) (*os.File, os.FileInfo) {
	base := piHome()
	if base == "" || !filepath.IsAbs(workspace) || inside(canonical(workspace), base) || !piID.MatchString(id) {
		return nil, nil
	}
	if info, err := os.Lstat(base); err != nil || !info.IsDir() {
		return nil, nil
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, nil
	}
	defer root.Close()
	folder := piFolder(workspace)
	if !nested {
		return piFileIn(root, folder, id)
	}
	dirs, err := os.ReadDir(base)
	if err != nil {
		return nil, nil
	}
	var file *os.File
	var info os.FileInfo
	for _, d := range dirs {
		if !d.IsDir() || !piProjectFolder(workspace, d.Name()) {
			continue
		}
		next, stamp := piFileIn(root, d.Name(), id)
		if next == nil {
			continue
		}
		if file != nil {
			file.Close()
			next.Close()
			return nil, nil
		}
		file, info = next, stamp
	}
	return file, info
}

func piFileIn(root *os.Root, folder, id string) (*os.File, os.FileInfo) {
	if info, err := root.Lstat(folder); err != nil || !info.IsDir() {
		return nil, nil
	}
	dir, err := root.OpenRoot(folder)
	if err != nil {
		return nil, nil
	}
	defer dir.Close()
	files, err := dir.Open(".")
	if err != nil {
		return nil, nil
	}
	defer files.Close()
	var path string
	for {
		names, err := files.Readdirnames(256)
		for _, name := range names {
			if strings.HasSuffix(name, "_"+id+".jsonl") {
				if path != "" {
					return nil, nil
				}
				path = name
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil
		}
	}
	return OpenRegular(dir, path)
}

type piRecord struct {
	Type, ID, ParentID, Cwd, Timestamp, ParentSession string
	Version                                           int
	Message                                           struct {
		Role, StopReason string
	}
}

// Read a bounded tail, never decode the transcript just to show the picker.
// Unknown, branched and partially written tails cannot authorize a resume.
func piSession(f *os.File, stamp os.FileInfo) (storedTurn, bool) {
	var s storedTurn
	header, _, err := readLine(bufio.NewReader(io.LimitReader(f, 1<<20)))
	var h piRecord
	if err != nil || json.Unmarshal(header, &h) != nil || h.Type != "session" || h.Version != 3 || h.ParentSession != "" || !piID.MatchString(h.ID) || !filepath.IsAbs(h.Cwd) {
		return s, false
	}
	created, err := time.Parse(time.RFC3339Nano, h.Timestamp)
	if err != nil || created.UnixMilli() <= 0 {
		return s, false
	}
	s.id, s.cwd, s.created = h.ID, h.Cwd, created.UnixMilli()
	n := min(stamp.Size(), 1<<20)
	tail := make([]byte, n)
	if _, err := f.ReadAt(tail, stamp.Size()-n); err != nil || len(tail) == 0 || tail[n-1] != '\n' {
		return s, false
	}
	if info, err := f.Stat(); err != nil || !unchanged(info, stamp) {
		return s, false
	}
	// Metadata can move Pi's leaf to an earlier branch. Only skip it when
	// every parent links to the preceding record, back to the last message.
	var parent string
	seen := make(map[string]bool)
	for len(tail) > 0 {
		tail = bytes.TrimSpace(tail)
		sep := bytes.LastIndexByte(tail, '\n')
		if sep < 0 {
			break
		}
		var row piRecord
		if json.Unmarshal(tail[sep+1:], &row) != nil || row.ID == "" || parent != "" && row.ID != parent {
			return s, false
		}
		seen[row.ID] = true
		if seen[row.ParentID] {
			return s, false
		}
		tail = tail[:sep]
		switch row.Type {
		case "session_info", "model_change", "thinking_level_change", "custom", "label":
			if row.ParentID == "" {
				return s, false
			}
			parent = row.ParentID
			continue
		case "message":
		default:
			return s, false
		}
		when, err := time.Parse(time.RFC3339Nano, row.Timestamp)
		if err != nil || when.UnixMilli() < s.created {
			return s, false
		}
		s.latest, s.message = when.UnixMilli(), row.ID
		s.done = row.Message.Role == "assistant" && row.Message.StopReason == "stop"
		if s.done {
			s.completed = s.latest
		}
		s.active = row.Message.Role == "user" || row.Message.Role == "toolResult" || row.Message.Role == "assistant" && row.Message.StopReason == "toolUse"
		return s, true
	}
	return s, false
}
