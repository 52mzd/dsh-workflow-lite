package sharedgoal

import (
	"errors"
	"slices"
	"strconv"
)

// Resume supplies only the values missing from a driver checkpoint. The
// original files and grants stay with the driver, including for reconciliation.
type Resume struct {
	Verify    string `json:"verify,omitempty"`
	Assertion string `json:"assertion,omitempty"`
	Rounds    *int   `json:"rounds,omitempty"`
}

// CheckControl rejects observations that cannot identify the original binding.
// local.18 permits lookup by key and path alone while archive moves the task.
func (t Target) CheckControl(s Status) error {
	if s.target != t || s.Reason != "active" || !s.valid() {
		return errStatus
	}
	if s.Pending == "archive" {
		return errors.New("无法确认这次运行属于当前绑定。请回原终端核实归档结果。")
	}
	return nil
}

func (t Target) runArgs(verb string, s Status) ([]string, error) {
	if err := t.CheckControl(s); err != nil {
		return nil, err
	}
	args, err := t.args(verb)
	if err != nil {
		return nil, errStatus
	}
	return append(args, "--run="+s.Run), nil
}

func (t Target) ResumeArgs(s Status, r Resume) ([]string, error) {
	args, err := t.runArgs("resume", s)
	if err != nil {
		return nil, err
	}
	// A legacy checkpoint may omit the selection or budget. Do not let the
	// driver silently substitute its default six rounds.
	flags := s.RequiredFlags
	if flags == nil || s.Rounds == 0 || s.Recovery == "inspect" || s.Incompatible {
		return nil, errors.New("无法核实原运行的恢复范围，请在原会话核对")
	}
	if slices.Contains(flags, "--verify") != (r.Verify != "") ||
		slices.Contains(flags, "--assertion") != (r.Assertion != "") ||
		slices.Contains(flags, "--rounds") != (r.Rounds != nil) {
		return nil, errors.New("恢复参数与当前提示不符，请核对后再提交")
	}
	if r.Verify != "" {
		// A saved profile is restored automatically. Only an original inline
		// command can cause the driver to request --verify.
		if !verifyCommand(r.Verify) {
			return nil, errors.New("请用非空 JSON 字符串数组补充原验证命令")
		}
		args = append(args, "--verify="+r.Verify)
	}
	if r.Assertion != "" {
		if !singleLine(r.Assertion) {
			return nil, errors.New("失败断言标识必须是非空单行文本")
		}
		args = append(args, "--assertion="+r.Assertion)
	}
	if r.Rounds != nil {
		if *r.Rounds <= s.Rounds || *r.Rounds > maxRounds {
			return nil, errors.New("新的复审上限须高于原上限且不超过 50 轮")
		}
		args = append(args, "--rounds="+strconv.Itoa(*r.Rounds))
	}
	return args, nil
}

func (t Target) CancelArgs(s Status) ([]string, error) {
	return t.runArgs("cancel", s)
}

// ParseCancellation accepts the guard's direct response. Cancellation can
// race with completion, but cannot itself supply checkpoint evidence or clear
// an in-flight operation. Ask for a fresh status on any ambiguous transition.
func (t Target) ParseCancellation(raw []byte, prior Status) (Status, error) {
	s, err := t.ParseStatus(raw)
	if err == nil && t.CheckControl(prior) == nil && s.Run == prior.Run && s.Revision > prior.Revision {
		switch s.Reason {
		case "revoked":
			if s.Revision == prior.Revision+1 && s.Round == prior.Round &&
				s.Pending == prior.Pending && s.Operation == prior.Operation {
				return s, nil
			}
		case "done":
			if s.Round >= prior.Round && (prior.Rounds == 0 || s.Round <= prior.Rounds) &&
				s.Completed == "" && s.Rounds == 0 && s.Rechecked == nil {
				return s, nil
			}
		}
	}
	return Status{}, errors.New("无法核实共享 Goal 的停止结果，请重新查询状态，勿重复操作")
}
