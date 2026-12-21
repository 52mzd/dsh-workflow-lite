package runner

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"
)

type pendingReply struct {
	ctx     context.Context
	expires time.Time
	q       Question
	ch      chan Reply
}

// An answer is consumed exactly once. A second click, a late response or an
// answer from another window can never pre-authorize the next operation.
func (j *Job) Answer(id string, reply Reply) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	p := j.pending
	if p == nil || id != p.q.ID || p.ctx.Err() != nil || !time.Now().Before(p.expires) {
		return errors.New("这项请求已失效，请查看当前执行。")
	}
	if !validReply(p.q, reply) {
		return errors.New("请检查回答和可选项。")
	}
	j.pending = nil
	p.ch <- reply
	return nil
}

func validReply(q Question, r Reply) bool {
	if !r.Allow || q.Kind != "input" {
		return len(r.Answers) == 0
	}
	if len(q.Items) == 0 || len(r.Answers) != len(q.Items) {
		return false
	}
	for i, item := range q.Items {
		a := r.Answers[i]
		if a.ID != item.ID || len(a.Custom) > 65536 || len(a.Selected) > len(item.Options) {
			return false
		}
		count := len(a.Selected)
		if a.Custom != "" {
			if !item.IsOther || strings.TrimSpace(a.Custom) == "" {
				return false
			}
			count++
		}
		if count == 0 || count > 1 && !item.MultiSelect {
			return false
		}
		seen := make(map[string]bool)
		for _, choice := range a.Selected {
			if seen[choice] || !slices.ContainsFunc(item.Options, func(o Option) bool { return choice == o.Label }) {
				return false
			}
			seen[choice] = true
		}
	}
	return true
}

func (j *Job) ask(ctx context.Context, q Question, timeout time.Duration, show func(*Question) error) (Reply, error) {
	switch q.Kind {
	case "input", "approval", "handoff":
	default:
		return Reply{}, errors.New("客户端请求不受支持。")
	}
	if err := ctx.Err(); err != nil {
		return Reply{}, err
	}
	q.ID = rand.Text()
	p := &pendingReply{q: q, ctx: ctx, expires: time.Now().Add(timeout), ch: make(chan Reply, 1)}
	j.mu.Lock()
	if q.Kind == "handoff" && j.management != nil && j.management.returning {
		j.mu.Unlock()
		return Reply{}, context.Canceled
	}
	if j.pending != nil {
		j.mu.Unlock()
		return Reply{}, errors.New("上一项请求仍在等待回答。")
	}
	j.pending = p
	j.mu.Unlock()
	withdraw := func() {
		j.mu.Lock()
		if j.pending == p {
			j.pending = nil
		}
		j.mu.Unlock()
	}
	if err := show(&q); err != nil {
		withdraw()
		return Reply{}, err
	}
	timer := time.NewTimer(time.Until(p.expires))
	defer timer.Stop()
	var reply Reply
	select {
	case reply = <-p.ch:
	case <-ctx.Done():
	case <-timer.C: // no implicit grant on timeout
	}
	withdraw()
	if err := show(nil); err != nil {
		return Reply{}, err
	}
	return reply, ctx.Err()
}
