//go:build windows || (darwin && !ios) || (linux && !android)

package ring

import (
	"context"
	"errors"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

// StepRequest is only constructed by the native monitor. Root and generation
// must match an active binding, not just an entry in the studio's history.
type StepRequest struct {
	Root, Ref, Generation string
	Temporary             bool
	StepID, Token         string
	At                    int64 // exact time of a visit selected in the monitor trail
	Round                 int   // one-based, or 0 for latest, -1 for the previous occurrence
}

type StepDialogue struct {
	Token, Host, Note string
	Round, Total      int
	At                int64
	Messages          []evidence.Message
}

var ErrInactive = errors.New("该任务的活动会话已变化。")

// ReadStep never issues a renderer grant. The native monitor can ask for a
// visit while the main window is hidden and its catalog has never been opened.
func (db *Service) ReadStep(ctx context.Context, scope Scope, q StepRequest) (StepDialogue, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if q.Root == "" || q.Generation == "" || q.Ref == "" || q.StepID == "" || ctx.Err() != nil {
		return StepDialogue{}, ErrInactive
	}
	scope.boundOnly = q.Temporary
	for _, src := range db.active(ctx, scope, q.Root) {
		if src.entry.Generation != q.Generation || src.entry.Ref != q.Ref {
			continue
		}
		result, err := db.readSource(ctx, scope, src, false, func(current snapshot) any {
			return current.stepDialogue(&db.chats, q)
		})
		if errors.Is(err, missing) {
			return StepDialogue{}, ErrInactive
		}
		if err != nil {
			return StepDialogue{}, err
		}
		// readSource already revalidates live bindings for temporary
		// projects. A registered history grant alone cannot keep this view open.
		if !src.temporary {
			now, ok := db.active(ctx, scope, q.Root)[src.ID]
			if !ok || now.project != src.project || now.entry.Ref != q.Ref {
				return StepDialogue{}, ErrInactive
			}
		}
		return result.(StepDialogue), nil
	}
	return StepDialogue{}, ErrInactive
}

func (s snapshot) stepDialogue(logs *evidence.DialogueReader, q StepRequest) StepDialogue {
	visits := make([]visit, 0)
	for _, v := range s.Visits {
		if v.ID == q.StepID {
			visits = append(visits, v)
		}
	}
	out := StepDialogue{Total: len(visits)}
	round := q.Round
	switch {
	case q.Token != "":
		// An earlier visit may have been recovered since the last refresh.
		// Stay on the explicitly opened visit even if its number changes.
		round = 1 + slices.IndexFunc(visits, func(v visit) bool { return v.Token == q.Token })
	case q.At != 0:
		// The short trail may include a visit from an idle client that
		// this surface isn't allowed to read. Never substitute a different
		// conversation just because it has the same position from the end.
		round = 0
		for i, v := range visits {
			if v.At != q.At {
				continue
			}
			if round != 0 {
				out.Note = "同一时刻有多条执行记录，请从步骤中选择轮次。"
				return out
			}
			round = i + 1
		}
	case round <= 0:
		round += len(visits)
	}
	if round < 1 || round > len(visits) {
		out.Note = "该步骤暂无可确认的执行记录。"
		if q.Token != "" || q.At != 0 || q.Round != 0 || len(visits) > 0 {
			out.Note = "该轮执行记录已变化，请重新选择。"
		}
		return out
	}
	v := visits[round-1]
	chat := s.conversation(logs, v.Token)
	out.Round, out.Token, out.Host, out.At = round, v.Token, v.Host, v.At
	out.Messages, out.Note = chat.Messages, chat.Note
	return out
}
