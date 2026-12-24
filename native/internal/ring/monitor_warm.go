//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"os"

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
	keys := s.sessions[:min(len(s.sessions), evidence.DialogueFileLimit)]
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
			if err != nil || len(found) != 1 || found[0] != e {
				return false, missing
			}
		}
	}
	return db.chats.WarmBound(ctx, s.project.Path, keys, check)
}
