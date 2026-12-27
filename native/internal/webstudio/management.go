//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projection"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

type participant struct{ Host, Session string }
type managementRequest struct {
	Root, Task, Generation, Goal string
	Origin, Implement, Review    participant
	Auto                         bool
	MaxRepairs                   int
}

func (m managementRequest) plan() executionPlan {
	return executionPlan{managed: &m, planInput: planInput{Root: m.Root, Task: m.Task, Generation: m.Generation, Auto: m.Auto}}
}

func (m managementRequest) participants() [3]participant {
	return [3]participant{m.Implement, m.Review, m.Origin}
}

func (m managementRequest) confirmation() string {
	rows := []string{map[bool]string{true: "自动交接", false: "逐步确认"}[m.Auto] + fmt.Sprintf(" · 最多回修 %d 次", m.MaxRepairs)}
	for i, person := range m.participants() {
		rows = append(rows, []string{"实现和回修", "独立审查", "交还原会话"}[i]+" · "+clientName(person.Host)+" · "+cmp.Or(person.Session, "新会话"))
	}
	return strings.Join(rows, "\n") + "\n请先停止原客户端操作和其他自动目标。共享会话沿用客户端权限。审查通过后交还验收。\n\n目标 · " + m.Goal
}

func (p *executionPlan) resolveManaged(ws *workspace) error {
	m := p.managed
	for _, person := range m.participants() {
		if !client.Lookup(person.Host).Workflow {
			return errors.New("自动托管仅支持 Codex 和 DSH。")
		}
	}
	m.Goal = strings.TrimSpace(m.Goal)
	if m.Root != ws.path || m.Goal == "" || utf8.RuneCountInString(m.Goal) > 4096 || strings.ContainsRune(m.Goal, 0) ||
		m.Origin.Session == "" || m.MaxRepairs < 0 || m.MaxRepairs > 2 {
		return errors.New("请确认目标、原会话和回修次数。")
	}
	if m.Review.Session != "" && (m.Review == m.Implement || m.Review == m.Origin) {
		return errors.New("请使用独立的审查会话。")
	}
	t, err := ws.relayTask(m.Task, m.Generation)
	if err != nil {
		return err
	}
	p.task, p.Name = t, t.Title
	guide, err := ws.relayGuide()
	if err != nil {
		return err
	}
	// Only explicitly defined steps may authorize a visit. Use the same
	// parser as the canvas without its display-only fallback presets.
	engine, err := projection.New()
	if err != nil {
		return err
	}
	defs, err := engine.Project(projection.Input{Markdown: guide.Markdown, DefinitionsOnly: true})
	if err != nil {
		return err
	}
	steps := map[string]bool{}
	for _, step := range defs.Steps {
		steps[step.ID] = true
	}
	if !steps["2.1"] || !steps["2.2"] || !steps["3.4"] || m.MaxRepairs > 0 && !steps["2.3"] {
		return errors.New("工作流缺少托管所需的实现、审查、回修或汇总步骤。")
	}
	p.GuideRevision = guide.Revision
	goal := "当前 SpecRune 任务 " + t.Ref + "，只在已授权范围内完成以下目标。\n" + m.Goal
	p.Stages = []stage{
		{Host: m.Implement.Host, Role: "implement", Title: "实现", Prompt: goal},
		{Host: m.Review.Host, Role: "check", Title: "独立审查", Prompt: goal},
		{Host: m.Origin.Host, Role: "research", Title: "交还原会话", Prompt: goal},
	}
	if err := p.validate(); err != nil {
		return err
	}
	return p.verifyParticipants(ws, m.participants())
}

// Revalidate the entire transfer, including the sender and original task,
// after confirmation and again on either side of every client boundary.
func (p *executionPlan) verifyParticipants(ws *workspace, people [3]participant) error {
	if _, err := os.Lstat(filepath.Join(ws.path, ".specrune-disabled")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("当前项目已禁用 SpecRune 或无法读取。")
	}
	if err := ws.checkGuide(p.GuideRevision, p.Task); err != nil {
		return err
	}
	t, err := ws.relayTask(p.Task, p.Generation)
	if err != nil {
		return err
	}
	if t.Status != "in_progress" || t.HasChildren {
		return errors.New("托管只支持进行中的叶子任务。")
	}
	checked := make(map[participant]bool)
	for i, dest := range people {
		if dest.Session == "" || checked[dest] {
			continue
		}
		if p.managed.participants()[i].Session != "" {
			err = ws.verifyExternal(t, dest.Host, dest.Session)
		} else {
			err = ws.verifyBinding(t, dest.Host, dest.Session)
		}
		if err != nil {
			return fmt.Errorf("%s会话不可用：%w", p.Stages[i].Title, err)
		}
		checked[dest] = true
	}
	return nil
}

func (p *executionPlan) managedRelay(ws *workspace, r runner.Relay) runner.Relay {
	people := p.managed.participants()
	for i, dest := range people {
		r.Stages[i].Turn.Resume = dest.Session
	}
	r.Management = &runner.Management{MaxRepairs: p.managed.MaxRepairs}
	r.Prepare = func(ctx context.Context, i int) (string, error) {
		if err := p.verifyParticipants(ws, people); err != nil {
			return "", err
		}
		text, err := ws.taskPrompt(ctx, p.task, p.Stages[i].Role)
		if err != nil {
			return "", err
		}
		return "任务上下文\n" + text, nil
	}
	r.Bind = func(ctx context.Context, i int, id string) error {
		if err := p.verifyParticipants(ws, people); err != nil {
			return err
		}
		dest := &people[i]
		if dest.Session != "" {
			if dest.Session != id {
				return errExternal
			}
			return nil
		}
		if err := ws.bindTask(ctx, p.task, dest.Host, id); err != nil {
			return err
		}
		dest.Session = id
		return p.verifyParticipants(ws, people)
	}
	r.VerifyPhase = func(i int, id string) error {
		if people[i].Session != id {
			return errExternal
		}
		return p.verifyParticipants(ws, people)
	}
	return r
}

func (w *Window) controlManagement(root, id, action string) error {
	if root == "" || w.ws.path != root || w.job == nil || w.job.ID() != id || !liveRun(w.run) || !w.run.Managed || w.run.ID != id {
		return errors.New("托管已结束或切换。")
	}
	if action == "resume" {
		if err := w.ws.check(); err != nil {
			return err
		}
	}
	if err := w.job.Control(action); err != nil {
		return err
	}
	w.run.ManagedStatus = w.job.ControlStatus(w.run.ManagedStatus)
	w.run.Revision++
	w.updateLauncherRun()
	w.send("run-update", "")
	return nil
}
