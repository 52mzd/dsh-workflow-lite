//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/52mzd/dsh-workflow-lite/native/internal/goalterm"
	"github.com/nsgo-dev/nsgo/core"
)

func (w *Window) executing() bool { return w.job != nil || w.goalLive != nil }

func (w *Window) mayStopGoal(s *goalSnapshot) bool {
	if w.job != nil || w.launching || w.openingProject || w.closing != nil {
		return false
	}
	if w.goalLive == nil {
		return true
	}
	owner := w.goalLive.snapshot.owner
	return owner.target == s.owner.target && owner.binding == s.owner.binding && owner.task.entry.Generation == s.owner.task.entry.Generation
}

func (w *Window) qualifyGoal(r goalReply) {
	s := r.snapshot
	if v, ok := r.view.(*goalStatusView); ok {
		if v.Reason != "active" {
			return
		}
		if err := s.owner.target.CheckControl(v.Status); err != nil {
			v.ActionBlock, v.StopBlock = err.Error(), err.Error()
			return
		}
		if !w.mayStopGoal(s) {
			v.StopBlock = "请先完成当前工作台操作，再查询要停止的运行。"
		}
		if v.RequiredFlags == nil || v.Rounds == 0 {
			return
		}
	}
	if w.executing() || w.launching || w.openingProject || w.closing != nil {
		r.blockGoal(errors.New("工作台已在执行其他操作，请待其结束后重新查询。"))
		return
	}
	if s.owner.unavailable != "" {
		r.blockGoal(errGoalBusy)
		return
	}
	r.qualifyClient(w.client(s.owner.target.Host))
}

type ticketFactory func(context.Context, goalterm.Run) (goalTicket, error)

func (w *Window) actGoal(raw []byte, newTicket ticketFactory, respond answer) {
	a, s, err := w.ws.decodeGoalAction(raw)
	if err != nil {
		respond(nil, err)
		return
	}
	if w.openingProject || w.launching || w.job != nil || w.closing != nil {
		respond(nil, errGoalBusy)
		return
	}
	if a.Op == "cancel" {
		w.confirmGoalStop(a, s, respond)
		return
	}
	w.issueGoal(&goalHandoff{action: a, snapshot: s}, newTicket, respond)
}

func (w *Window) checkGoalClient(s *goalSnapshot) error {
	host := s.owner.target.Host
	c, err := resolveGoalClient(w.ws.path, host, w.client(host))
	if err != nil || !s.client.matches(c) {
		return errGoalClient
	}
	return nil
}

func (w *Window) issueGoal(h *goalHandoff, newTicket ticketFactory, respond answer) {
	ws, cx := w.ws, w.cx
	if w.executing() || w.openingProject || w.launching || w.closing != nil {
		respond(nil, errGoalBusy)
		return
	}
	if err := w.checkGoalClient(h.snapshot); err != nil {
		respond(nil, err)
		return
	}
	w.launching = true
	ctx := cx.Context()
	go func() {
		err := ws.handoff(ctx, h, nil)
		cx.Post(func() {
			w.launching = false
			if err != nil {
				respond(nil, err)
				return
			}
			if w.ws != ws || ws.check() != nil || w.executing() || w.closing != nil || w.openingProject {
				respond(nil, errGoalChanged)
				return
			}
			run := func(ctx context.Context, in, out, errOut *os.File) error {
				return w.attachGoal(ctx, ws, h, in, out, errOut)
			}
			ticket, err := newTicket(ctx, run)
			if err != nil {
				respond(nil, errors.New("无法准备本机终端交接，请检查应用和临时目录。"))
				return
			}
			h.ticket = ticket
			if !ws.goals.offer(h) {
				ticket.Close()
				respond(nil, errGoalChanged)
				return
			}
			// Opening a terminal may take time. The native reservation has been
			// released and the terminal still needs to win its own launch check.
			go func() {
				result, err := h.deliver()
				cx.Post(func() {
					if w.ws != ws || ws.check() != nil {
						respond(nil, errGoalChanged)
						return
					}
					respond(result, err)
				})
			}()
		})
	}()
}

// Only the event loop may transfer ownership of the window to a terminal.
// Once claimed, the process has its own lifetime independent of subsequent
// status queries, the dialog and the short-lived ticket.
func (w *Window) attachGoal(parent context.Context, ws *workspace, h *goalHandoff, in, out, errOut *os.File) error {
	cx := w.cx
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	ready := make(chan error, 1)
	cx.Post(func() {
		if ctx.Err() != nil || w.ws != ws || w.openingProject || w.closing != nil || w.launching || w.executing() {
			ready <- errGoalBusy
			return
		}
		if !ws.goals.claim(h) {
			ready <- errGoalChanged
			return
		}
		if err := w.checkGoalClient(h.snapshot); err != nil {
			ready <- err
			return
		}
		h.stop, h.done = cancel, done
		w.goalLive = h
		ready <- nil
	})
	defer cx.Post(func() {
		if w.goalLive == h {
			w.goalLive = nil
		}
	})
	select {
	case err := <-ready:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return errGoalChanged
	}
	return ws.handoff(ctx, h, func(cmd goalCommand) error {
		return cmd.run(ctx, in, out, errOut)
	})
}

func (w *Window) confirmGoalStop(a goalAction, s *goalSnapshot, respond answer) {
	ws, cx := w.ws, w.cx
	host := s.owner.target.Host
	if !w.mayStopGoal(s) {
		respond(nil, errGoalBusy)
		return
	}
	w.launching = true
	msg := fmt.Sprintf("项目 %s\n任务 %s · %s\n\n仅撤销本次运行的后续权限，保留已有改动。正在执行的步骤可能需要人工核查。", ws.path, a.Task, host)
	cx.ShowAlert(core.AlertConfig{Title: "停止这次共享 Goal？", Message: msg, Cancelable: true, Actions: []core.AlertAction{
		{Label: "保留运行", Role: core.AlertCancel}, {Label: "撤销权限", Role: core.AlertDestructive},
	}}, func(i int) {
		if i != 1 {
			w.launching = false
			respond(goalResult{Message: "已保留运行。"}, nil)
			return
		}
		local := w.goalLive != nil
		ctx := cx.Context()
		go func() {
			result, err := ws.stopGoal(ctx, a, s, local)
			cx.Post(func() {
				w.launching = false
				if w.ws != ws {
					respond(nil, errGoalChanged)
					return
				}
				respond(result, err)
			})
		}()
	})
}
