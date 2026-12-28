//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"sync"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

type goalRequest struct {
	Root       string           `json:"root"`
	Task       string           `json:"task"`
	Generation string           `json:"generation"`
	Op         string           `json:"op"`
	run        string           // only a native recheck can name a specific run
	Session    string           `json:"session,omitempty"`
	Plan       *sharedgoal.Plan `json:"plan,omitempty"`
}

var errGoalRequest = errors.New("共享 Goal 的项目、任务或请求无效，请刷新后重试。")

func (ws *workspace) decodeGoal(raw []byte) (goalRequest, error) {
	var r goalRequest
	if ws == nil || ws.path == "" || len(raw) > 96<<10 || json.Unmarshal(raw, &r, json.RejectUnknownMembers(true)) != nil ||
		r.Root != ws.path || !taskSlug.MatchString(r.Task) || r.Generation == "" {
		return r, errGoalRequest
	}
	switch r.Op {
	case "facts", "current", "status", "preview":
		if (r.Op == "facts") != (r.Session == "") || (r.Op == "preview") != (r.Plan != nil) {
			return r, errGoalRequest
		}
	default:
		return r, errGoalRequest
	}
	return r, nil
}

type goalReply struct {
	view     any
	choices  map[string]goalSession
	snapshot *goalSnapshot
}

// Only the newest user query can publish a result. The small background
// identity check does not compete with user requests or invoke any command.
type goalQueries struct {
	mu      sync.Mutex
	seq     uint64
	cancel  context.CancelFunc
	choices map[string]goalSession
	last    *goalSnapshot
	pending *goalHandoff
}

func (q *goalQueries) begin(r goalRequest, cancel context.CancelFunc) (uint64, goalSession) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if r.Op != "current" {
		if q.cancel != nil {
			q.cancel()
		}
		q.cancel = cancel
		q.seq++
		q.dropLocked()
		if r.Op == "facts" {
			q.choices = nil
		}
	}
	return q.seq, q.choices[r.Session]
}

func (q *goalQueries) publish(seq uint64, r goalRequest, reply goalReply) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if seq != q.seq {
		return false
	}
	if r.Op == "current" {
		if reply.view != true {
			delete(q.choices, r.Session)
			if q.last != nil && q.last.session == r.Session {
				q.dropLocked()
			}
		}
		return true
	}
	q.cancel = nil
	if r.Op == "facts" {
		q.choices = reply.choices
	}
	q.last = reply.snapshot
	return true
}

func (w *Window) queryGoal(raw []byte, respond answer) {
	ws, cx := w.ws, w.cx
	r, err := ws.decodeGoal(raw)
	if err != nil {
		respond(nil, err)
		return
	}
	ctx, cancel := context.WithTimeout(ws.context(), 45*time.Second)
	n, s := ws.goals.begin(r, cancel)
	go func() {
		result, err := ws.goalQuery(ctx, r, s)
		cx.Post(func() {
			defer cancel()
			if result.snapshot != nil && w.ws == ws && ctx.Err() == nil {
				w.qualifyGoal(result)
			}
			if w.ws != ws || ctx.Err() != nil || ws.check() != nil || !ws.goals.publish(n, r, result) {
				respond(nil, errors.New("查询已过期，请重新选择项目和任务。"))
				return
			}
			if err != nil {
				respond(nil, err)
				return
			}
			respond(result.view, nil)
		})
	}()
}

func (ws *workspace) goalQuery(ctx context.Context, r goalRequest, s goalSession) (goalReply, error) {
	if r.Root != ws.path || ctx.Err() != nil {
		return goalReply{}, errGoalRequest
	}
	if r.Op == "current" {
		return goalReply{view: s.current(ws, r)}, nil
	}
	t, err := ws.goalTask(r.Task, r.Generation)
	if err != nil {
		return goalReply{}, err
	}
	p, err := ws.taskProgram(ctx)
	if err != nil {
		return goalReply{}, err
	}
	if r.Op == "facts" {
		f, err := ws.taskFacts(ctx, t, p)
		if err != nil {
			return goalReply{}, err
		}
		choices := map[string]goalSession{}
		if f.Unavailable == "" {
			for _, owner := range ws.goalSessions(ctx, t, "", "") {
				handle := rand.Text()
				choices[handle] = owner
				f.Sessions = append(f.Sessions, goalChoice{handle, owner.target.Host, owner.updated})
			}
			if len(choices) == 0 {
				f.Unavailable = "未找到该任务可核实的客户端会话。请在原客户端核对绑定，或使用已有接力流程。"
			}
		}
		if !t.unchanged(ws) {
			return goalReply{}, errTaskGone
		}
		return goalReply{view: f, choices: choices}, nil
	}
	if !s.current(ws, r) {
		return goalReply{}, errBinding
	}
	return ws.readGoal(ctx, r, s, p)
}
