//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"os"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

// A label describes a real, bound conversation without disclosing a
// checkpoint ID, a CLI context key or the client's store path.
type goalChoice struct {
	ID      string `json:"id"`
	Host    string `json:"host"`
	Updated int64  `json:"updated"`
}

type goalSession struct {
	task                          goalTask
	target                        sharedgoal.Target
	session, binding, unavailable string
	updated                       int64
	proof                         *evidence.ResumeProof
}

func (s goalSession) current(ws *workspace, r goalRequest) bool {
	if s.binding == "" || s.target.Root != ws.path || s.task.entry.ID != r.Task || s.task.entry.Generation != r.Generation ||
		!s.task.unchanged(ws) {
		return false
	}
	project, err := os.OpenRoot(ws.path)
	if err != nil {
		return false
	}
	defer project.Close()
	key, binding := follow.GoalBinding(project, s.target.Host, s.session, s.task.entry)
	return key == s.target.Key && binding == s.binding && ws.check() == nil
}

func (ws *workspace) goalSessions(ctx context.Context, t goalTask, host, id string) []goalSession {
	if (t.entry.Status != "in_progress" && t.entry.Status != "completed") || t.entry.HasChildren || ws.check() != nil {
		return nil
	}
	project, err := os.OpenRoot(ws.path)
	if err != nil {
		return nil
	}
	defer project.Close()
	candidates, err := follow.GoalBindingCandidates(ctx, ws.path, t.entry)
	if err != nil {
		return nil
	}
	reader := evidence.New()
	var out []goalSession
	for _, c := range candidates {
		if ctx.Err() != nil {
			return nil
		}
		if host != "" && (c.Host != host || c.Session != id) {
			continue
		}
		key, version := follow.GoalBinding(project, c.Host, c.Session, t.entry)
		if version == "" {
			continue
		}
		row, err := ws.external(c, reader, false)
		if err != nil || row.Unavailable == errNestedSession.Error() {
			continue
		}
		s := goalSession{task: t, session: c.Session, binding: version, updated: row.Updated, proof: row.proof, unavailable: row.Unavailable,
			target: sharedgoal.Target{Root: ws.path, Task: t.entry.Ref, Key: key, Host: c.Host}}
		if _, err := s.target.StatusArgs(); err == nil {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b goalSession) int { return cmp.Compare(b.updated, a.updated) })
	return out
}

func (ws *workspace) checkGoalOwner(ctx context.Context, p taskProgram, s goalSession, preview bool) error {
	_, err := ws.verifiedGoalOwner(ctx, p, s, preview)
	return err
}

// A visible choice cannot grant permission. Ask the CLI about that exact
// owner before and after a driver call, without using the shell identity.
func (ws *workspace) verifiedGoalOwner(ctx context.Context, p taskProgram, s goalSession, preview bool) (goalSession, error) {
	if !p.bundled || ws.tools == nil || ws.tools.kit == nil || ctx.Err() != nil {
		return goalSession{}, errGoalRequest
	}
	owners := ws.goalSessions(ctx, s.task, s.target.Host, s.session)
	if len(owners) != 1 || owners[0].target != s.target || owners[0].binding != s.binding {
		return goalSession{}, errBinding
	}
	owner := owners[0]
	if preview {
		if owner.unavailable != "" {
			return goalSession{}, errGoalBusy
		}
		if s.proof != nil && (owner.proof == nil || !s.proof.Matches(*owner.proof)) {
			return goalSession{}, errBinding
		}
	}
	raw, _, err := ws.specOutput(ctx, p, "task", "current", "--json", "--repo", ".", "--context-key", s.target.Key)
	var reply struct {
		Ref    string `json:"taskRef"`
		Source string `json:"source"`
		Key    string `json:"contextKey"`
		Status string `json:"status"`
		Stale  bool   `json:"stale"`
	}
	if err != nil || json.Unmarshal(raw, &reply) != nil || reply.Stale || reply.Ref != s.target.Task || reply.Key != s.target.Key ||
		reply.Source != "session:"+s.target.Key || reply.Status != s.task.entry.Status {
		return goalSession{}, errBinding
	}
	return owner, nil
}
