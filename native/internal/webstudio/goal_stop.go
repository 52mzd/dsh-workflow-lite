//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"errors"
	"time"
)

// Use the active driver’s lock for a local revocation. Never wait behind
// the very process whose future permissions the user is revoking.
func (ws *workspace) stopGoal(parent context.Context, a goalAction, s *goalSnapshot, local bool) (goalResult, error) {
	var result goalResult
	if a.Op != "cancel" || s.status == nil {
		return result, errGoalRequest
	}
	if !local {
		lock, err := lockWorkspace(ws.path)
		if err != nil {
			return result, err
		}
		defer lock.Close()
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	cmd, err := ws.prepareGoal(ctx, s, a)
	if err != nil {
		return result, err
	}
	q := &ws.goals
	q.mu.Lock()
	if q.findLocked(a.goalHandle) != s {
		q.mu.Unlock()
		return result, errGoalChanged
	}
	q.dropLocked()
	q.mu.Unlock()
	// A missing or ambiguous reply consumes this request. Never repeat cancel.
	raw, _, _, err := boundedOutput(ctx, cmd.driver.command(ctx, cmd.args), 1<<20)
	if err != nil || !s.owner.current(ws, s.request()) {
		return result, errors.New("无法确认是否已停止，请重新查询原运行，勿重复操作。")
	}
	stopped, err := s.owner.target.ParseCancellation(raw, *s.status)
	if err != nil {
		return result, err
	}
	if stopped.Reason == "done" {
		return goalResult{Message: "停止前运行已结束，请查询最终状态。"}, nil
	}
	return goalResult{Message: "已撤销本次运行的后续权限，请核查现场和待确认步骤。"}, nil
}
