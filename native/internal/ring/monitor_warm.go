//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"os"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

// MonitorFeed shares the watcher's synchronized event cursor, not messages,
// snapshots or grants. Replaced directories must never inherit that cursor.
type MonitorFeed struct {
	Root     string
	Identity os.FileInfo
	Events   *follow.Feed
}

func (m *MonitorFeed) matches(p *project) bool {
	return m != nil && m.Events != nil && m.Root == p.Path && m.Identity != nil && os.SameFile(p.identity, m.Identity)
}

// SameTask reopens only the previously selected directory. A session
// pointer can still name the same path after its task was recreated.
func (m *MonitorFeed) SameTask(ref, generation string) bool {
	id, ok := strings.CutPrefix(ref, ".specrune/tasks/")
	if !ok || m.Identity == nil {
		return false
	}
	p := project{directory: directory{Path: m.Root}, identity: m.Identity}
	base := p.open()
	if base == nil {
		return false
	}
	defer base.Close()
	return sameTask(base, follow.Entry{ID: id, Generation: generation})
}

// WarmMonitor prepares only live clients, even for a registered project.
// Reuse the native monitor's checks on both sides of the read. No history
// lookup, host projection, visit selection or renderer capability is needed.
func (db *Service) WarmMonitor(ctx context.Context, scope Scope, q StepRequest) (bool, error) {
	q.Temporary = true
	result, err := db.monitorRead(ctx, scope, q, monitorWarmView)
	if err != nil {
		return false, err
	}
	return result.(bool), nil
}

func (db *Service) warmBound(ctx context.Context, scope Scope, s source, e follow.Entry) (bool, error) {
	if !s.temporary || len(s.sessions) == 0 || e.Ref != s.entry.Ref || ctx.Err() != nil {
		return false, missing
	}
	// A receipt proves a visit, never permission to read the user's chat.
	var keys []string
	for _, key := range s.sessions {
		host, _, _ := strings.Cut(key, "_")
		if !receiptHost(host) {
			keys = append(keys, key)
			if len(keys) == evidence.DialogueFileLimit {
				break
			}
		}
	}
	if len(keys) == 0 {
		return true, nil
	}
	// Both an event scan and the preceding dialogue can outlast a binding.
	check := func() error {
		if !db.allowed(ctx, scope, s) || ctx.Err() != nil {
			return missing
		}
		return nil
	}
	if !scope.Monitor.matches(s.project) {
		// Without a watcher, prime the per-session cursors on the same feed.
		// monitorReadWith has just checked the first binding.
		for i := range keys {
			if i > 0 && check() != nil {
				return false, missing
			}
			found, _, err := s.project.feed.ReadBoundContext(ctx, s.project.Path, e.Generation, keys[i:i+1])
			// Reading just one client excludes sibling receipt metadata.
			// Verify the task identity here and the complete grant in check.
			if err != nil || len(found) != 1 || found[0].Generation != e.Generation || found[0].Ref != e.Ref || found[0].Status != e.Status {
				return false, missing
			}
		}
	}
	return db.chats.WarmBound(ctx, s.project.Path, keys, check)
}
