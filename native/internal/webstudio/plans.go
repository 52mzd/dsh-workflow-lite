//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

type stage struct{ Host, Role, Title, Prompt string }
type planInput struct {
	Root, Name, Task, Generation string
	GuideRevision                string
	Stages                       []stage
	Auto                         bool
}

type continuation struct {
	Root, Report, Prompt string
	Stage                int
	External             *boundSession
}

type executionPlan struct {
	program taskProgram
	managed *managementRequest
	planInput
	canvas                     *launch
	continuing                 *continuation
	session, instance, receipt string
	task                       follow.Entry
	original                   *runner.Result
	resumeProof                *evidence.ResumeProof
}

func (p *executionPlan) needsDSHResume() bool {
	if p.managed == nil {
		return p.continuing != nil
	}
	for _, person := range p.managed.participants() {
		if person.Host == "dsh" && (person.Session != "" || p.managed.MaxRepairs > 0) {
			// A repair or re-review resumes the initial visit, even if
			// that visit will start a new session.
			return true
		}
	}
	return false
}

func canvasPlan(in launch) executionPlan {
	return executionPlan{planInput: planInput{Root: in.Root, Name: cmp.Or(in.Workflow, "工作流请求"), Task: in.Task, Generation: in.Generation,
		Stages: []stage{{Host: in.Host, Role: "implement", Title: cmp.Or(in.Workflow, "工作流请求"), Prompt: in.Prompt}}},
		canvas: &in, instance: in.Instance}
}

func validStage(host, role, title string) bool {
	return client.SupportsRelay(host) && (role == "research" || role == "implement" || role == "check") &&
		strings.TrimSpace(title) != "" && len(title) <= 1024
}

func (p *executionPlan) validate() error {
	if len(p.Stages) < 1 || len(p.Stages) > 32 || strings.TrimSpace(p.Name) == "" || len(p.Name) > 1024 {
		return errors.New("请填写方案名称，并保留 1 至 32 个步骤。")
	}
	total := 0
	for _, s := range p.Stages {
		if (p.managed != nil || p.canvas != nil || p.instance != "") && !client.Lookup(s.Host).Workflow {
			return errors.New("此客户端仅支持多端接力和继续会话。")
		}
		if !validStage(s.Host, s.Role, s.Title) || strings.TrimSpace(s.Prompt) == "" {
			return errors.New("请检查步骤的客户端、角色、名称和指令。")
		}
		total += len(s.Prompt)
	}
	if total > 512<<10 {
		return errors.New("执行指令总长不能超过 512 KiB。")
	}
	return nil
}

// Keep the history detail, session picker and launch checks in sync. Old
// reports can be inspected even if they predate workspace or task identity.
func recordedStep(r runner.Run, index int, workspaceID string) (runner.Result, error) {
	if workspaceID == "" || r.WorkspaceID != workspaceID || index < 0 || index > r.Index || index >= len(r.Steps) {
		return runner.Result{}, errors.New("无法确认原会话所在的工作区或步骤。")
	}
	if r.Active() {
		return runner.Result{}, errors.New("本次执行仍在进行，请结束后再继续会话。")
	}
	s := r.Steps[index]
	if s.Session == "" {
		return runner.Result{}, errors.New("该步骤没有可恢复的会话。")
	}
	if !validStage(s.Host, s.Role, s.Name) || strings.TrimSpace(r.Name) == "" || len(r.Name) > 1024 || (r.Task == "") != (r.Generation == "") {
		return runner.Result{}, errors.New("原记录的任务或步骤信息不完整，无法继续会话。")
	}
	if !runner.ValidModelID(s.Model) || !runner.ValidModelID(s.Provider) ||
		!client.Lookup(s.Host).Workflow && (s.Provider != "" || runner.ValidateModel(s.Host, s.Model) != nil) ||
		s.Host == "dsh" && (s.Model == "") != (s.Provider == "") {
		return runner.Result{}, errors.New("原会话的模型或提供方无效。")
	}
	return s, nil
}

func (ws *workspace) checkRecordedSession(r runner.Run, index int, workspaceID string) error {
	s, err := recordedStep(r, index, workspaceID)
	if err != nil {
		return err
	}
	_, err = ws.recordedProof(follow.Entry{ID: r.Task, Generation: r.Generation}, s)
	return err
}

func (ws *workspace) recordedProof(task follow.Entry, s runner.Result) (*evidence.ResumeProof, error) {
	if err := ws.verifyBinding(task, s.Host, s.Session); err != nil {
		return nil, err
	}
	if s.Host == "opencode" || s.Host == "pi" {
		proof, err := evidence.InspectResume(ws.path, s.Host, s.Session)
		if err != nil {
			return nil, err
		}
		// The client already owned this ID at SessionAt. Only use the end
		// of this stage when its claim time was not recorded.
		if !proof.ExistedAt(cmp.Or(s.SessionAt, s.EndedAt)) || s.EndedAt != 0 && s.EndedAt < s.SessionAt {
			return nil, evidence.ErrSessionUnknown
		}
		return &proof, nil
	}
	return nil, nil
}

// Resume references a saved report and stage. An external session instead
// requires both the live task pointer and matching project-bound CLI evidence.
func (p *executionPlan) resolve(ws *workspace, dir string) error {
	if err := ws.check(); err != nil {
		return err
	}
	if p.managed != nil {
		return p.resolveManaged(ws)
	}
	var old runner.Run
	var selected runner.Result
	var err error
	c := p.continuing
	if c != nil {
		if c.External != nil && c.Report != "" || strings.TrimSpace(c.Prompt) == "" || len(c.Prompt) > 512<<10 {
			return errors.New("请指定一个会话并填写本轮指令。")
		}
		if ext := c.External; ext != nil {
			if ext.Session == "" || ext.Task == "" {
				return errExternal
			}
			p.session, p.Task, p.Generation = ext.Session, ext.Task, ext.Generation
			selected = runner.Result{Host: ext.Host, Role: "implement", Name: "继续会话"}
		} else {
			old, err = runner.WorkspaceRun(dir, ws.path, c.Report)
			if err != nil {
				return err
			}
			selected, err = recordedStep(old, c.Stage, workspaceGeneration(ws))
			if err != nil {
				return err
			}
			p.original = &selected
			p.session, p.Task, p.Generation = selected.Session, old.Task, old.Generation
		}
		if p.canvas != nil {
			in := p.canvas
			if p.session != in.Session || selected.Host != in.Host || p.Task != in.Task || p.Generation != in.Generation {
				return errors.New("会话与当前工作流的项目、任务或客户端不匹配。")
			}
		} else {
			p.Name, p.instance = old.Name, old.Instance
			p.Stages = []stage{{Title: selected.Name, Host: selected.Host, Role: selected.Role, Prompt: c.Prompt}}
		}
	}
	if p.Task != "" {
		p.task, err = ws.relayTask(p.Task, p.Generation)
		if err != nil {
			return err
		}
	}
	if c != nil {
		if c.External != nil {
			p.Name = p.task.Title
		}
		if err := p.verifySession(ws, selected.Host); err != nil {
			return err
		}
	}
	if err := ws.checkGuide(p.GuideRevision, p.Task); err != nil {
		return err
	}
	return p.validate()
}

// plans.load/restore may update the local plan and state. Never call these
// before the native confirmation and the shared workspace writer lock.
func (p *executionPlan) load(ctx context.Context, ws *workspace, svc service) error {
	if err := ws.check(); err != nil {
		return err
	}
	if p.managed != nil {
		return p.verifyParticipants(ws, p.managed.participants())
	}
	if p.continuing != nil {
		if err := p.verifySession(ws, p.Stages[0].Host); err != nil {
			return err
		}
	}
	if p.canvas != nil {
		in, err := ws.plan(ctx, svc, *p.canvas)
		if err != nil {
			return err
		}
		p.Name = cmp.Or(in.Workflow, p.Name)
		p.Stages[0].Title = p.Name
		p.Stages[0].Prompt = in.Prompt
	} else if p.instance != "" {
		args, _ := json.Marshal(map[string]any{"instance": p.instance, "session": p.session, "resume": true})
		raw, err := ws.request(ctx, svc, upstream.Request{Method: "launch", Args: args})
		if err != nil {
			return err
		}
		var next struct{ Root, Session, Instance, Prompt, Receipt string }
		if json.Unmarshal(raw, &next) != nil || next.Session != p.session || next.Instance != p.instance || next.Root != ws.path || next.Prompt == "" {
			return errors.New("工作流实例已发生变化。")
		}
		p.Stages[0].Prompt = next.Prompt + "\n\n" + p.continuing.Prompt
		p.receipt = next.Receipt
	}
	if err := ws.checkGuide(p.GuideRevision, p.Task); err != nil {
		return err
	}
	return p.validate()
}

func (p *executionPlan) verifySession(ws *workspace, host string) error {
	var proof *evidence.ResumeProof
	var err error
	if p.continuing.External != nil {
		proof, err = ws.checkExternal(p.task, host, p.session)
	} else if p.original != nil && p.original.Host == host && p.original.Session == p.session {
		proof, err = ws.recordedProof(p.task, *p.original)
	} else {
		return evidence.ErrSessionUnknown
	}
	if err != nil {
		return err
	}
	if p.resumeProof != nil && (proof == nil || !p.resumeProof.Matches(*proof)) {
		return errors.New("确认期间原会话已更新，请重新选择后再发送。")
	}
	p.resumeProof = proof
	return nil
}

// A workflow instance has a provisional session until the SDK confirms its
// actual id. Only acknowledge queued changes after turn acceptance.
func (p *executionPlan) build(ws *workspace, dir string, svc service, clients map[string]clientInfo) runner.Relay {
	r := runner.Relay{Name: p.Name, Workspace: ws.path, WorkspaceID: workspaceGeneration(ws), Task: p.Task, Generation: p.Generation, HistoryDir: dir, Instance: p.instance, Auto: p.Auto}
	for i, s := range p.Stages {
		client := clients[s.Host]
		t := runner.Turn{Workspace: ws.path, Engine: s.Host, Model: client.Model, Provider: client.Provider, Executable: client.Path, Prompt: s.Prompt, Resume: p.session}
		if p.program.bundled && p.Task != "" && (s.Host == "pi" || s.Host == "opencode") {
			t.SpecRuneCLI = p.program.exe
		}
		if p.resumeProof != nil {
			t.SessionFile = p.resumeProof.File
		}
		if p.canvas == nil && p.continuing == nil && p.managed == nil {
			t.Prompt = fmt.Sprintf("当前工作流「%s」，只执行第 %d 步「%s」，角色 %s。请在结束时说明结果、证据和未解决的问题。未经明确授权，不要提交、推送或归档任务。\n\n%s", p.Name, i+1, s.Title, s.Role, s.Prompt)
		}
		r.Stages = append(r.Stages, runner.Stage{Title: s.Title, Role: s.Role, Turn: t})
	}
	if p.managed != nil {
		return p.managedRelay(ws, r)
	}
	// Do not send the previous reply after that session has been unbound.
	var previousHost, previousSession string
	checkPrevious := func() error {
		if previousSession == "" {
			return ws.check()
		}
		return ws.verifyBinding(p.task, previousHost, previousSession)
	}
	r.VerifyPhase = func(i int, id string) error { return ws.verifyBinding(p.task, p.Stages[i].Host, id) }
	r.Prepare = func(ctx context.Context, i int) (string, error) {
		if err := ws.checkGuide(p.GuideRevision, p.Task); err != nil {
			return "", err
		}
		if err := checkPrevious(); err != nil {
			return "", err
		}
		if p.continuing != nil {
			if err := p.verifySession(ws, p.Stages[i].Host); err != nil {
				return "", err
			}
		}
		if p.Task == "" {
			return "", nil
		}
		role := p.Stages[i].Role
		text, err := ws.taskPrompt(ctx, p.task, role)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("SpecRune 任务 %s，角色 %s。以下是该任务的上下文资料。\n%s", p.task.Ref, role, text), checkPrevious()
	}
	r.Bind = func(ctx context.Context, i int, id string) error {
		if err := ws.check(); err != nil {
			return err
		}
		if err := checkPrevious(); err != nil {
			return err
		}
		host := p.Stages[i].Host
		if p.continuing != nil {
			if id != p.session {
				return errors.New("客户端返回了不同的会话。")
			}
			if err := p.verifySession(ws, host); err != nil {
				return err
			}
		} else if p.Task != "" {
			if err := ws.bindTask(ctx, p.task, host, id); err != nil {
				return err
			}
		} else if err := ws.verifyBinding(follow.Entry{}, host, id); err != nil {
			return err
		}
		previousHost, previousSession = host, id
		if p.instance == "" {
			return nil
		}
		expected := p.session
		if p.canvas != nil {
			expected = p.canvas.Session
		}
		args, _ := json.Marshal(map[string]string{"id": p.instance, "session": id, "expectedSession": expected})
		raw, err := ws.request(ctx, svc, upstream.Request{Method: "rpc", Target: json.RawMessage(`{"channel":"/api","endpoint":"workflow-lite/run/bind"}`), Args: args})
		if err != nil {
			return err
		}
		var result struct {
			OK    bool
			Error struct{ Message string }
		}
		if json.Unmarshal(raw, &result) != nil || !result.OK {
			return errors.New(cmp.Or(result.Error.Message, "工作流实例无法绑定会话。"))
		}
		p.session = id
		event := "started"
		if p.continuing != nil {
			event = "resumed"
		}
		_, err = p.lifecycle(ws, svc, event, "")
		return err
	}
	if p.instance != "" {
		r.Finalize = func(status, reason string) (string, error) {
			event := map[string]string{"finished": "returned", "failed": "failed", "stopped": "cancelled"}[status]
			return p.lifecycle(ws, svc, event, reason)
		}
	}
	if p.receipt != "" {
		r.Accepted = func(ctx context.Context) error {
			args, _ := json.Marshal(map[string]string{"instance": p.instance, "session": p.session, "receipt": p.receipt})
			_, err := ws.request(ctx, svc, upstream.Request{Method: "notice/ack", Args: args})
			return err
		}
	}
	return r
}

func (p *executionPlan) lifecycle(ws *workspace, svc service, event, reason string) (string, error) {
	session := p.session
	if session == "" && p.canvas != nil {
		session = p.canvas.Session
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	args, _ := json.Marshal(map[string]string{"instance": p.instance, "session": session, "event": event, "reason": reason})
	data, err := ws.request(ctx, svc, upstream.Request{Method: "lifecycle", Args: args})
	if err != nil {
		return "", err
	}
	var result struct{ Status string }
	if err := json.Unmarshal(data, &result); err != nil {
		return "", err
	}
	return result.Status, nil
}
