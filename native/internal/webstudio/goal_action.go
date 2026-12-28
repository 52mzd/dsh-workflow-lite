//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json/v2"
	"errors"
	"runtime"

	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

// Only a handle to a previously displayed query crosses the boundary.
// The operation, driver and original plan are resolved in native code.
type goalHandle struct {
	Root       string `json:"root"`
	Task       string `json:"task"`
	Generation string `json:"generation"`
	Session    string `json:"session"`
	Stamp      string `json:"stamp"`
}

type goalAction struct {
	goalHandle
	Op     string             `json:"op"`
	Resume *sharedgoal.Resume `json:"resume,omitempty"`
}

type goalResult struct {
	Message string `json:"message"`
	Command string `json:"command,omitempty"`
	CanCopy bool   `json:"canCopy,omitempty"`
}

func (q *goalQueries) findLocked(h goalHandle) *goalSnapshot {
	s := q.last
	if s == nil || h.Stamp == "" || h.Stamp != s.stamp || h.Session == "" || h.Session != s.session ||
		h.Root != s.owner.target.Root || h.Task != s.owner.task.entry.ID || h.Generation != s.owner.task.entry.Generation {
		return nil
	}
	owner, ok := q.choices[h.Session]
	if !ok || owner.target != s.owner.target || owner.binding != s.owner.binding || owner.session != s.owner.session {
		return nil
	}
	return s
}

func (ws *workspace) decodeGoalAction(raw []byte) (goalAction, *goalSnapshot, error) {
	var a goalAction
	if runtime.GOOS == "windows" || ws == nil || ws.path == "" || len(raw) > 96<<10 ||
		json.Unmarshal(raw, &a, json.RejectUnknownMembers(true)) != nil || a.Root != ws.path ||
		(a.Op != "open" && a.Op != "copy" && a.Op != "cancel") {
		return a, nil, errGoalRequest
	}
	q := &ws.goals
	q.mu.Lock()
	s := q.findLocked(a.goalHandle)
	q.mu.Unlock()
	if s == nil {
		return a, nil, errGoalChanged
	}
	if _, err := s.args(a); err != nil {
		return a, nil, err
	}
	return a, s, nil
}

func (s *goalSnapshot) args(a goalAction) ([]string, error) {
	t := s.owner.target
	if a.Op == "cancel" {
		if s.status == nil || a.Resume != nil {
			return nil, errGoalRequest
		}
		return t.CancelArgs(*s.status)
	}
	if a.Op != "open" && a.Op != "copy" {
		return nil, errGoalRequest
	}
	if s.plan != nil && s.status == nil && a.Resume == nil && s.owner.task.entry.Status == "in_progress" {
		return t.StartArgs(*s.plan)
	}
	if s.status == nil || s.plan != nil || a.Resume == nil {
		return nil, errGoalRequest
	}
	// finish changes the local task before its confirmation. Only the
	// original closing sequence can be reconciled on a completed leaf.
	if s.owner.task.entry.Status == "completed" && s.status.Pending != "finish" && s.status.Next != "archive" {
		return nil, errGoalChanged
	}
	return t.ResumeArgs(*s.status, *a.Resume)
}

func (s *goalSnapshot) request() goalRequest {
	t := s.owner.task.entry
	r := goalRequest{Root: s.owner.target.Root, Task: t.ID, Generation: t.Generation, Session: s.session, Op: "status"}
	if s.plan != nil {
		r.Op, r.Plan = "preview", s.plan
	} else if s.status != nil {
		r.run = s.status.Run
	}
	return r
}

type goalCommand struct {
	driver goalDriver
	args   []string
}

// Run once before issuing a ticket, then again under the workspace lock
// when a terminal claims it. Never publish the result as a new UI choice.
func (ws *workspace) prepareGoal(ctx context.Context, s *goalSnapshot, a goalAction) (goalCommand, error) {
	var c goalCommand
	r := s.request()
	if !s.owner.current(ws, r) || ws.path != a.Root || s.stamp != a.Stamp || s.session != a.Session ||
		r.Task != a.Task || r.Generation != a.Generation {
		return c, errGoalChanged
	}
	args, err := s.args(a)
	if err != nil {
		return c, err
	}
	p, err := ws.taskProgram(ctx)
	if err != nil {
		return c, err
	}
	if a.Op != "cancel" && s.status != nil {
		f, err := ws.taskFacts(ctx, s.owner.task, p)
		if err != nil {
			return c, err
		}
		if !f.Valid || f.Unavailable != "" || (s.owner.task.entry.Status != "completed" && f.Block != "") ||
			(f.Parent != nil && len(f.Parent.Warnings) != 0) {
			return c, errors.New("材料或任务依赖尚未就绪，请核对后再恢复。")
		}
	}
	fresh, err := ws.readGoal(ctx, r, s.owner, p)
	if err != nil {
		return c, err
	}
	if fresh.snapshot == nil || fresh.snapshot.digest != s.digest || fresh.snapshot.materials != s.materials {
		return c, errGoalChanged
	}
	d, err := ws.goalDriver(ctx, p, s.owner.target.Host)
	if err != nil {
		return c, err
	}
	if a.Op != "cancel" {
		if s.status != nil {
			if err := ws.checkGoalOwner(ctx, p, s.owner, true); err != nil {
				return c, err
			}
		}
		if err := s.client.configure(&d); err != nil {
			return c, err
		}
	}
	if ctx.Err() != nil || !s.owner.current(ws, r) {
		return c, errGoalChanged
	}
	return goalCommand{d, args}, nil
}
