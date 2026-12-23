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
	if q.StepID == "" {
		return StepDialogue{}, ErrInactive
	}
	result, err := db.monitorRead(ctx, scope, q, snapshotView)
	if err != nil {
		return StepDialogue{}, err
	}
	return result.(StepDialogue), nil
}

// ReadMonitorDocs applies the same active-session checks as a conversation.
// The native panel never receives arbitrary document paths or grants.
func (db *Service) ReadMonitorDocs(ctx context.Context, scope Scope, q StepRequest) (map[string]string, error) {
	result, err := db.monitorRead(ctx, scope, q, monitorFilesView)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for key, file := range result.(map[string]markdownFile) {
		out[key] = file.Content
		if file.Truncated {
			out[key] += "\n（长文档已截断）"
		}
	}
	return out, nil
}

func (db *Service) monitorRead(ctx context.Context, scope Scope, q StepRequest, view sourceView) (any, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if q.Root == "" || q.Generation == "" || q.Ref == "" || ctx.Err() != nil {
		return nil, ErrInactive
	}
	scope.boundOnly = q.Temporary
	for _, src := range db.active(ctx, scope, q.Root) {
		if src.entry.Generation != q.Generation || src.entry.Ref != q.Ref {
			continue
		}
		result, err := db.readSource(ctx, scope, src, view, func(current snapshot) any {
			return current.stepDialogue(&db.chats, q)
		})
		if errors.Is(err, missing) {
			return nil, ErrInactive
		}
		if err != nil {
			return nil, err
		}
		// readSource already revalidates live bindings for temporary
		// projects. A registered history grant alone cannot keep this view open.
		if !src.temporary {
			now, ok := db.active(ctx, scope, q.Root)[src.ID]
			if !ok || now.project != src.project || now.entry.Ref != q.Ref {
				return nil, ErrInactive
			}
		}
		return result, nil
	}
	return nil, ErrInactive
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
