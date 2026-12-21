//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

type SessionLocation uint8

const (
	UnknownSession SessionLocation = iota
	WorkspaceSession
	NestedSession
)

func (r *Reader) HasSession(workspace, host, id string) bool {
	return r.SessionLocation(workspace, host, id) != UnknownSession
}

// SessionLocation reads only the current client header. Live follow accepts
// descendants, but resuming in a different working directory isn't safe.
// Do not expose the path or rely on a projection or a cached observation.
func (r *Reader) SessionLocation(workspace, host, id string) SessionLocation {
	base := r.codex
	if host == "dsh" {
		base = r.dsh
	} else if host != "codex" {
		return UnknownSession
	}
	if !validSession.MatchString(id) || !filepath.IsAbs(workspace) || !filepath.IsAbs(base) || inside(workspace, base) {
		return UnknownSession
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return UnknownSession
	}
	defer root.Close()
	key := sessionKey{host, workspace, id}
	name := sessionPath(root, key)
	if name == "" {
		return UnknownSession
	}
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return UnknownSession
	}
	f, err := root.Open(name)
	if err != nil {
		return UnknownSession
	}
	defer f.Close()
	if actual, err := f.Stat(); err != nil || !os.SameFile(info, actual) {
		return UnknownSession
	}
	var in io.Reader = f
	if strings.HasSuffix(name, ".zstd") {
		z, err := zstd.NewReader(in, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return UnknownSession
		}
		defer z.Close()
		in = z
	}
	line, _, err := readLine(bufio.NewReader(io.LimitReader(in, 1<<20)))
	if err != nil {
		return UnknownSession
	}
	var log sessionLog
	log.readHeader(line, key)
	if !log.valid {
		return UnknownSession
	}
	project, err := os.Stat(workspace)
	if err != nil {
		return UnknownSession
	}
	cwd, err := os.Stat(log.cwd)
	if err != nil || !cwd.IsDir() {
		return UnknownSession
	}
	if !os.SameFile(project, cwd) {
		return NestedSession
	}
	return WorkspaceSession
}
