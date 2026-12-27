//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"strings"
	"unicode/utf8"
)

// MonitorVisit belongs to one open history tab. Reuse it across refreshes,
// even when the visit moves to a different position in the short trail.
type MonitorVisit struct {
	ID    string
	At    int64
	token string
}

const MonitorTrailLimit = 12

// TrailExcerpt is native-only. No session identifiers, grants, user prompts
// or tool output leave the visit reader.
type TrailExcerpt struct {
	ID, Host, Text string
	At             int64
}

// ReadMonitorTrail reuses ReadStep's exact visit lookup within one projection.
// Opening the log should not queue a separate scan or host RPC per row.
func (db *Service) ReadMonitorTrail(ctx context.Context, scope Scope, q StepRequest, rows []MonitorVisit) ([]TrailExcerpt, error) {
	if len(rows) == 0 || len(rows) > MonitorTrailLimit {
		return nil, ErrInactive
	}
	var confirmed [MonitorTrailLimit]string
	result, err := db.monitorReadWith(ctx, scope, q, snapshotView, func(s snapshot) any {
		logs := db.chats.Batch(s.root)
		excerpts := make([]TrailExcerpt, len(rows))
		for i, row := range rows {
			if row.ID == "" || row.At <= 0 || ctx.Err() != nil {
				continue
			}
			d := s.stepDialogue(ctx, logs, StepRequest{StepID: row.ID, At: row.At, Token: row.token})
			if d.Token == "" || d.At != row.At {
				continue
			}
			confirmed[i] = d.Token
			if d.Note != "" {
				continue
			}
			for j := len(d.Messages) - 1; j >= 0; j-- {
				m := d.Messages[j]
				line := strings.TrimSpace(m.Text)
				if m.Role != "assistant" || line == "" {
					continue
				}
				const limit = 112
				if utf8.RuneCountInString(line) > limit {
					line = string([]rune(line)[:limit]) + "…"
				}
				excerpts[i] = TrailExcerpt{ID: row.ID, At: d.At, Host: d.Host, Text: strings.Clone(line)}
				break
			}
		}
		return excerpts
	})
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ErrInactive
	}
	for i := range rows {
		if rows[i].token == "" {
			rows[i].token = confirmed[i]
		}
	}
	return result.([]TrailExcerpt), nil
}
