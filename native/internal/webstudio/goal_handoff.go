//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/goalterm"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

const goalWait = 5 * time.Minute

// The command is an expiring local rendezvous, never the driver's argv.
type goalTicket interface {
	Open() error
	Close()
	Command() string
}

type goalHandoff struct {
	snapshot *goalSnapshot
	action   goalAction
	ticket   goalTicket
	stop     context.CancelFunc
	done     <-chan struct{}
}

func (q *goalQueries) dropLocked() {
	q.last = nil
	if q.pending != nil {
		q.pending.ticket.Close()
		q.pending = nil
	}
}

func (q *goalQueries) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
	q.seq++
	q.choices = nil
	q.dropLocked()
}

func (ws *workspace) releaseGoal(raw []byte) bool {
	var h goalHandle
	if ws == nil || len(raw) > 16<<10 || json.Unmarshal(raw, &h, json.RejectUnknownMembers(true)) != nil || h.Root != ws.path {
		return false
	}
	q := &ws.goals
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.findLocked(h) == nil {
		return false
	}
	q.dropLocked()
	return true
}

// Issuing a replacement revokes any unclaimed command. A terminal must
// claim the same issuance, even if it still holds a valid preview stamp.
func (q *goalQueries) offer(h *goalHandoff) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.findLocked(h.action.goalHandle) != h.snapshot {
		return false
	}
	if q.pending != nil {
		q.pending.ticket.Close()
	}
	q.pending = h
	return true
}

func (q *goalQueries) claim(h *goalHandoff) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pending != h || q.findLocked(h.action.goalHandle) != h.snapshot {
		return false
	}
	q.pending, q.last = nil, nil
	return true
}

func (h *goalHandoff) deliver() (goalResult, error) {
	switch h.action.Op {
	case "copy":
		if cmd := h.ticket.Command(); cmd != "" {
			return goalResult{Message: "请在当前电脑的终端执行此命令，并亲自确认范围。", Command: cmd}, nil
		}
	case "open":
		if err := h.ticket.Open(); err != nil {
			return goalResult{Message: "未能打开系统终端，请改用「复制命令」。", CanCopy: true}, nil
		}
		return goalResult{Message: "已请求打开终端，请在那里核对范围并输入确认码。"}, nil
	}
	return goalResult{}, errGoalChanged
}

// Check when the user clicks and once again on actual terminal attachment.
// Only the latter keeps the workspace lock for the lifetime of the driver.
func (ws *workspace) handoff(ctx context.Context, h *goalHandoff, run func(goalCommand) error) error {
	lock, err := lockWorkspace(ws.path)
	if err != nil {
		return err
	}
	defer lock.Close()
	preflight, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd, err := ws.prepareGoal(preflight, h.snapshot, h.action)
	if err != nil {
		return err
	}
	if preflight.Err() != nil {
		return errGoalChanged
	}
	if run == nil {
		return nil
	}
	return run(cmd)
}

func (c goalCommand) run(ctx context.Context, in, out, errOut *os.File) error {
	if len(c.args) == 0 || (c.args[0] != "run" && c.args[0] != "resume") || in == nil || out == nil || errOut == nil {
		return errGoalRequest
	}
	cmd := c.driver.command(ctx, c.args)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errOut
	runner.PrepareCommand(cmd)
	// The official driver owns detached subprocesses. On disconnect let its
	// SIGINT handler revoke and stop them before the hard timeout.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 30 * time.Second
	if err := cmd.Run(); err != nil {
		return errors.New("共享 Goal 未正常结束，请查询原运行状态，勿重复启动。")
	}
	return nil
}

func openGoalTicket(ctx context.Context, run goalterm.Run) (goalTicket, error) {
	return goalterm.New(ctx, goalWait, run)
}
