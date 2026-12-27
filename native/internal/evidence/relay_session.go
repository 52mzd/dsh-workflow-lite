//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

// ResumeProof never crosses the webview boundary. Compare the physical store,
// the session's creation time and the last completed assistant message before
// and after confirmation. Neither a pointer nor a new RPC process proves that
// another client has finished writing the original conversation.
type ResumeProof struct {
	File               string // Pi needs an exact path. A partial UUID can open a different branch.
	Updated            int64
	stamp              os.FileInfo
	created, completed int64
	message            string
}

// ExistedAt checks the original binding or stage before taking a new proof
// for confirmation. Later replies can move Updated past that observation.
func (p ResumeProof) ExistedAt(unixMillis int64) bool {
	return p.created > 0 && p.created <= unixMillis
}

func (p ResumeProof) Matches(other ResumeProof) bool {
	return p.stamp != nil && other.stamp != nil && os.SameFile(p.stamp, other.stamp) &&
		p.File == other.File && p.created == other.created && p.completed == other.completed && p.message == other.message
}

var (
	openCodeID        = regexp.MustCompile(`^ses_[a-zA-Z0-9]{16,96}$`)
	piID              = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	ErrSessionUnknown = errors.New("无法核实原会话、客户端版本或项目目录，请在原客户端检查。")
	ErrSessionBusy    = errors.New("原会话仍在执行或上轮未正常结束，请在原客户端完成后重试。")
)

func sessionDirectory(root, cwd string) bool {
	if !filepath.IsAbs(cwd) || !filepath.IsAbs(root) {
		return false
	}
	dir, err := os.Stat(root)
	if err != nil || !dir.IsDir() {
		return false
	}
	other, err := os.Stat(cwd)
	return err == nil && os.SameFile(dir, other)
}

// InspectResume is only for a specific, locally selected target. It doesn't
// authorize a send. The caller must separately verify task and workspace.
func InspectResume(root, host, id string) (ResumeProof, error) {
	var p ResumeProof
	switch host {
	case "opencode":
		if !openCodeID.MatchString(id) {
			return p, ErrSessionUnknown
		}
		db, stamp, err := openCodeDB(root)
		if err != nil {
			return p, ErrSessionUnknown
		}
		defer db.Close()
		s, err := openCodeSession(db, id)
		if err != nil || !sessionDirectory(root, s.cwd) || s.created <= 0 {
			return p, ErrSessionUnknown
		}
		p = ResumeProof{stamp: stamp, created: s.created, Updated: s.latest, completed: s.completed, message: s.message}
		if !s.done {
			return p, ErrSessionBusy
		}
	case "pi":
		if !piID.MatchString(id) {
			return p, ErrSessionUnknown
		}
		f, stamp := piFile(root, id)
		if f == nil {
			return p, ErrSessionUnknown
		}
		defer f.Close()
		s, ok := piSession(f, stamp)
		if !ok || s.id != id || !sessionDirectory(root, s.cwd) {
			return p, ErrSessionUnknown
		}
		p = ResumeProof{File: f.Name(), stamp: stamp, created: s.created, Updated: s.latest, completed: s.completed, message: s.message}
		if !s.done {
			return p, ErrSessionBusy
		}
	default:
		return p, ErrSessionUnknown
	}
	if p.message == "" || p.completed < p.created {
		return ResumeProof{}, ErrSessionUnknown
	}
	return p, nil
}

// Keep the command and transcript out of identity probes.
type storedTurn struct {
	id, cwd, message           string
	created, latest, completed int64
	done, active               bool
	store                      int // OpenCode table generation
}
