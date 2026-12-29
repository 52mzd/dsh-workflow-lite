// Package evidence reads the local, read-only inputs of a SpecRune projection.
// It neither discovers bindings nor assigns steps. Those are responsibilities
// of the workspace catalog and the original workflow rules, respectively.
package evidence

import (
	"fmt"
	"os"
)

// DirectoryIdentity matches directoryGeneration in src/sources/specrune/tasks.ts.
// The file stays open so renaming a directory cannot mix two generations.
func DirectoryIdentity(f *os.File) (generation string, birthMillis int64) {
	if f == nil {
		return "", 0
	}
	dev, inode, birth := directoryStats(f)
	if inode == 0 && birth == 0 {
		return "", 0
	}
	return fmt.Sprintf("%d:%d:%d", dev, inode, birth), birth / 1_000_000
}

type Query struct {
	ArchiveTitle                  string // Compare old DSH archives with the project task metadata.
	Root, Dir, Ref, Host, Session string
	Created, Bound, Birth         int64 // milliseconds, 0 when unknown
	Reused                        bool
	ArchiveRecord                 bool // An ended session identified only by a project record.
	// Readers with a separate history pass can require a matching owner
	// for session-scoped reads, including when old snapshots omit it.
	MatchProjectionSession bool
}

type Event struct {
	Command, Via, Tool, Path, Skill string
	At                              int64
	Batch                           int  // Ordered segments of one confirmed shell invocation, local to this log.
	Unconfirmed                     bool // A legacy dispatch request retained without a successful receipt.
}

type Step struct {
	ID, Title, Via string
	Inferred       bool
	Signal         bool `json:"-"` // A native command suggests a role, subject to the project guide.
	At             int64
}

// ProjectionHistory is the display history of a validated DSH projection.
// It can include timeless legacy cards and phase or document fallbacks.
// These are kept separate from explicit execution evidence.
type ProjectionHistory struct {
	Steps   []Step
	SavedAt int64
}

// LogVersion identifies the complete records used for one event projection.
// A partial line or compressed frame may leave offset short of stamp.Size().
type LogVersion struct {
	stamp  os.FileInfo
	offset int64
	tail   [32]byte
}

type Evidence struct {
	Version    LogVersion `json:"-"`
	Projection *ProjectionHistory
	Events     []Event
	Steps      []Step
	Detached   bool // History from another workspace interval or an unbound projection.
	Cursor     string
	Started    int64 // Verified native session creation time in milliseconds, independent of polling.
	Updated    int64
	Source     string
}
