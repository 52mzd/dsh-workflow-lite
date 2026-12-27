//go:build windows || (darwin && !ios) || (linux && !android)

package runner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A managed relay has three authorized destinations. The actual transcript
// contains visits, never speculative repairs or synthetic phase events.
type Management struct{ MaxRepairs int }

const (
	workerSlot = iota
	reviewerSlot
	originSlot
)

func (r Relay) validateManagement() error {
	if len(r.Stages) != 3 || r.Task == "" || r.Generation == "" || r.Prepare == nil || r.VerifyPhase == nil ||
		r.Management.MaxRepairs < 0 || r.Management.MaxRepairs > 2 || r.Stages[originSlot].Turn.Resume == "" {
		return errors.New("请确认进行中的任务、原会话和回修上限。")
	}
	review := r.Stages[reviewerSlot].Turn
	for _, i := range []int{workerSlot, originSlot} {
		t := r.Stages[i].Turn
		if review.Resume != "" && t.Engine == review.Engine && t.Resume == review.Resume {
			return errors.New("请单独选择审查会话。")
		}
	}
	return nil
}

type visit struct {
	slot                           int
	id, title, instruction, result string
}

var (
	workVisit  = visit{workerSlot, "2.1", "实现", "执行已确认的需求，逐项验证并报告证据。", "READY"}
	checkVisit = visit{reviewerSlot, "2.2", "独立审查", "每轮派发新的独立审查，对照需求、实际改动、验证结果和历次发现检查并记录审查结论。只审查，不修改实现。通过用 PASS，需回修列出可复现的问题并用 REVISE。", "PASS 或 WL_RESULT: REVISE"}
	fixVisit   = visit{workerSlot, "2.3", "回修", "逐项处理本轮审查发现，重新验证并报告结果，等待独立复审。", "READY"}
	wrapVisit  = visit{originSlot, "3.4", "交还原会话", "仅汇总实现、审查证据、风险和需要用户验收的事项，不继续修改。", "DONE"}
)

func (v visit) stage(s Stage, round int) Stage {
	s.Title = fmt.Sprintf("第 %d 轮 · %s", round, v.title)
	s.Turn.Prompt += fmt.Sprintf("\n本轮仅执行 %s %s。首先单独运行 specrune context --mode phase --step %s 并核对指引。%s\n不要跨阶段、绕过审批、提交、推送、完成或归档任务。回复先列出具体结果和证据，最后单独一行写 WL_RESULT: %s。缺少权限、证据、需要决策或有冲突时说明原因，末行写 WL_RESULT: BLOCKED。", v.id, v.title, v.id, v.instruction, v.result)
	return s
}

func (v visit) verdict(s Result) (string, error) {
	text := strings.TrimSpace(s.Output)
	i := strings.LastIndexByte(text, '\n')
	if i < 1 || strings.Count(text, "WL_RESULT:") != 1 {
		return "", errors.New("缺少明确的结论或证据，未自动交接。")
	}
	marker := strings.TrimSpace(text[i+1:])
	if marker == "WL_RESULT: BLOCKED" {
		return "", errors.New("客户端报告阻塞，请查看本轮回复。")
	}
	if !slices.ContainsFunc(s.Phases, func(p Phase) bool { return p.ID == v.id }) {
		return "", fmt.Errorf("未收到 SpecRune %s 的成功执行记录，已停止自动交接。", v.id)
	}
	if (v.slot == reviewerSlot && (marker == "WL_RESULT: PASS" || marker == "WL_RESULT: REVISE")) ||
		(v.slot != reviewerSlot && marker == "WL_RESULT: "+v.result) {
		return marker, nil
	}
	return "", errors.New("本轮结论不明确，已停止自动交接。")
}

// Never suspend an in-flight SDK operation. Waiting for a boundary is
// independent of SDK questions, whose IDs and timeout remain authoritative.
func (x *relayRun) boundary(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		state := x.job.ControlStatus(ManagedStatus{})
		if state.Returning {
			return context.Canceled
		}
		if !state.PauseRequested {
			if x.run.Paused {
				x.run.Paused, x.run.Status = false, "running"
				return x.emit(true)
			}
			return nil
		}
		if !x.run.Paused {
			x.run.Paused, x.run.Status = true, "waiting"
			if err := x.emit(true); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-x.job.management.wake:
		}
	}
}

func (x *relayRun) driveManaged(ctx context.Context, invoke clientTurn) error {
	var previous, implementation string
	for v, round, first := workVisit, 1, true; ; first = false {
		s := v.stage(x.req.Stages[v.slot], round)
		if err := x.boundary(ctx); err != nil {
			return err
		}
		if !first && !x.req.Auto {
			reply, err := x.ask(ctx, Question{Kind: "handoff", Message: fmt.Sprintf("将结果交给 %s 执行「%s」？", s.Turn.Engine, s.Title)})
			if err != nil {
				return err
			}
			if !reply.Allow {
				return context.Canceled
			}
			if err := x.boundary(ctx); err != nil {
				return err
			}
		}
		x.run.Phase, x.run.Round = v.title, round
		if !first {
			x.run.Index++
			x.run.Steps = append(x.run.Steps, stageResult(s, x.run.Index))
		}
		x.run.Steps[x.run.Index].Name = s.Title
		if err := x.execute(ctx, invoke, v.slot, s, previous); err != nil {
			return err
		}
		result := x.run.Steps[x.run.Index]
		if err := x.req.VerifyPhase(v.slot, result.Session); err != nil {
			return err
		}
		if x.job.ControlStatus(ManagedStatus{}).Returning {
			return context.Canceled
		}
		verdict, err := v.verdict(result)
		if err != nil {
			return err
		}
		x.req.Stages[v.slot].Turn.Resume = result.Session
		previous = tail(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(result.Output), verdict)), 16000)
		switch v.slot {
		case workerSlot:
			implementation = previous
			v = checkVisit
		case reviewerSlot:
			if verdict == "WL_RESULT: PASS" {
				previous = "实现与验证\n" + implementation + "\n\n独立审查\n" + previous
				v = wrapVisit
			} else {
				if round > x.req.Management.MaxRepairs {
					return fmt.Errorf("第 %d 轮审查仍需修改，已达到回修上限，请人工决定下一步。", round)
				}
				round++
				v = fixVisit
			}
		case originSlot:
			x.run.Summary = fmt.Sprintf("第 %d 轮审查通过，已把结果交还原会话，等待验收。", round)
			return nil
		}
	}
}
