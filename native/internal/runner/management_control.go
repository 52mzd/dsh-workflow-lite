package runner

import (
	"errors"
)

// All fields are protected by Job.mu. Only the relay goroutine owns Run.
type managementControl struct {
	pause, returning, finished bool
	wake                       chan struct{}
}

type ManagedStatus struct {
	Managed        bool   `json:"managed,omitempty"`
	Phase          string `json:"phase,omitempty"`
	Round          int    `json:"round,omitempty"`
	Paused         bool   `json:"paused,omitempty"`
	PauseRequested bool   `json:"pauseRequested,omitempty"`
	Returning      bool   `json:"returning,omitempty"`
	Summary        string `json:"summary,omitempty"`
}

func (j *Job) Control(action string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	m := j.management
	if m == nil || m.finished || m.returning {
		return errors.New("托管已结束或正在交还。")
	}
	switch action {
	case "pause":
		m.pause = true
	case "resume":
		m.pause = false
	case "return":
		m.pause, m.returning = false, true
		// Only withdraw a handoff prompt. Never answer SDK approvals or input.
		if p := j.pending; p != nil && p.q.Kind == "handoff" {
			j.pending = nil
			p.ch <- Reply{}
		}
	default:
		return errors.New("无效的托管操作。")
	}
	select {
	case m.wake <- struct{}{}:
	default:
	}
	return nil
}

func (j *Job) finishManagement() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.management.finished = true
}

func (j *Job) ControlStatus(s ManagedStatus) ManagedStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	if m := j.management; m != nil && !m.finished {
		s.Returning = m.returning
		s.PauseRequested = m.pause && !s.Paused
	}
	return s
}
