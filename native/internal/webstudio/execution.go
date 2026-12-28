//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
)

func (w *Window) executionCommand(r web.Request, respond answer) bool {
	switch r.Cmd {
	case "studio_manage":
		var in managementRequest
		if json.Unmarshal(r.Args, &in) != nil {
			respond(nil, errors.New("无法读取托管方案。"))
			return true
		}
		w.startPlan(in.plan(), respond)
	case "studio_manage_control":
		var in struct{ Root, ID, Action string }
		if json.Unmarshal(r.Args, &in) != nil {
			respond(nil, errors.New("无法读取托管操作。"))
			return true
		}
		respond(nil, w.controlManagement(in.Root, in.ID, in.Action))
	case "studio_relay":
		var in planInput
		if json.Unmarshal(r.Args, &in) != nil {
			respond(nil, errors.New("无法读取接力方案。"))
			return true
		}
		w.startPlan(executionPlan{planInput: in}, respond)
	case "studio_continue":
		var in continuation
		if json.Unmarshal(r.Args, &in) != nil {
			respond(nil, errors.New("请重新选择会话。"))
			return true
		}
		w.startPlan(executionPlan{planInput: planInput{Root: in.Root}, continuing: &in}, respond)
	case "studio_answer":
		var a struct {
			Root, ID, Question string
			Reply              runner.Reply
		}
		if json.Unmarshal(r.Args, &a) != nil || w.ws.path != a.Root || w.job == nil || w.job.ID() != a.ID || a.Question == "" {
			respond(nil, errors.New("原请求已结束或切换。"))
			return true
		}
		if a.Reply.Allow {
			if err := w.ws.check(); err != nil {
				respond(nil, err)
				return true
			}
		}
		respond(nil, w.job.Answer(a.Question, a.Reply))
	case "studio_sessions", "studio_bound_sessions":
		var in struct{ Root string }
		ws, cx, dir := w.ws, w.cx, filepath.Join(w.data, "runs")
		if json.Unmarshal(r.Args, &in) != nil || in.Root != ws.path || ws.path == "" {
			respond(nil, errors.New("请先打开项目。"))
			return true
		}
		go func() {
			var rows any
			var err error
			if r.Cmd == "studio_sessions" {
				rows, err = ws.recentSessions(dir)
			} else {
				rows, err = ws.boundSessions()
			}
			cx.Post(func() {
				if w.ws != ws || ws.check() != nil {
					respond(nil, errors.New("工作区已切换。"))
					return
				}
				respond(rows, err)
			})
		}()
	default:
		return false
	}
	return true
}

// Only return resumable metadata. Transcripts stay in the per-run reader.
func (ws *workspace) recentSessions(dir string) ([]runner.Run, error) {
	history, err := runner.SessionHistory(dir, ws.path)
	if err != nil {
		return nil, err
	}
	id := workspaceGeneration(ws)
	result := []runner.Run{}
	for _, r := range history {
		if id == "" || r.WorkspaceID != id || r.Active() {
			continue
		}
		hasSession := false
		for i, step := range r.Steps {
			if step.Session == "" {
				continue
			}
			if err := ws.checkRecordedSession(r, i, id); err != nil {
				// The index is part of the resume request. Never shift valid
				// siblings when one stage has moved to another task.
				r.Steps[i].Session = ""
				continue
			}
			hasSession = true
		}
		if !hasSession {
			continue
		}
		r.Error = ""
		result = append(result, r)
		if len(result) >= 200 {
			break
		}
	}
	return result, nil
}

func (w *Window) startPlan(p executionPlan, respond answer) {
	ws, cx := w.ws, w.cx
	if w.executing() || w.launching || w.openingProject || w.closing != nil {
		respond(nil, errors.New("请先完成当前操作。"))
		return
	}
	if ws.path == "" || p.Root != ws.path {
		respond(nil, errors.New("请先打开当前工作区。"))
		return
	}
	if in := p.canvas; in != nil {
		if in.Session == "" || (in.Resume != "") != (in.ResumeStage != nil) {
			respond(nil, errors.New("请重新选择执行会话。"))
			return
		}
		if in.Resume != "" {
			p.continuing = &continuation{Root: p.Root, Report: in.Resume, Stage: *in.ResumeStage, Prompt: in.Prompt}
		}
	}
	w.launching = true
	dir := filepath.Join(w.data, "runs")
	// Storage belongs to the event loop. Probe the SDK only after the
	// requested stages (including any recorded session) have been resolved.
	available := map[string]clientInfo{}
	for _, c := range w.clients() {
		available[c.Host] = c
	}
	ctx, override := cx.Context(), w.sdkOverride()
	go func() {
		err := p.resolve(ws, dir)
		if err == nil && p.Task != "" {
			p.program, err = ws.taskProgram(ctx)
		}
		var clients map[string]clientInfo
		var alert core.AlertConfig
		if err == nil {
			clients, alert, err = planClients(ctx, &p, available, override)
		}
		cx.Post(func() {
			if err != nil {
				w.launching = false
				respond(nil, err)
				return
			}
			w.confirmPlan(ws, &p, dir, clients, alert, respond)
		})
	}()
}

// Resolve executables and models once so the exact settings the user saw
// in the native confirmation are also used for every stage after a handoff.
func planClients(ctx context.Context, p *executionPlan, available map[string]clientInfo, override sdkModel) (map[string]clientInfo, core.AlertConfig, error) {
	// Older DSH records have neither field. Resolve the same pair shown in
	// the confirmation dialog. recordedStep rejects a partial pair.
	legacyDSH := p.original != nil && p.original.Host == "dsh" && p.original.Model == ""
	clients := map[string]clientInfo{}
	var programs []string
	for _, s := range p.Stages {
		if _, ok := clients[s.Host]; ok {
			continue
		}
		c, ok := available[s.Host]
		if !ok || c.Host != s.Host || !client.SupportsRelay(c.Host) {
			return nil, core.AlertConfig{}, errors.New("找不到指定的接力客户端。")
		}
		if !c.Available {
			return nil, core.AlertConfig{}, errors.New(c.Error)
		}
		if c.Host == "dsh" {
			path, err := runner.ResolveDSHSDK(ctx, c.Path, p.Root, c.Custom, p.needsDSHResume())
			if err != nil {
				return nil, core.AlertConfig{}, err
			}
			if path != c.Path {
				programs = append(programs, sdkDesktopNotice)
				c.Path = path
			}
		}
		if p.original != nil && !legacyDSH {
			c.Model, c.Provider = p.original.Model, p.original.Provider
		} else if c.Host == "dsh" {
			sdk, err := override.resolve(ctx, p.Root, c)
			if err != nil {
				return nil, core.AlertConfig{}, err
			}
			c.Model, c.Provider = sdk.Model, sdk.Provider
		}
		if c.Host != "dsh" {
			if err := runner.ValidateModel(c.Host, c.Model); err != nil {
				return nil, core.AlertConfig{}, err
			}
		}
		clients[s.Host] = c
		model := cmp.Or(c.Model, "客户端默认模型")
		if c.Provider != "" {
			model = c.Provider + " / " + model
		}
		programs = append(programs, fmt.Sprintf("%s · %s\n%s", clientName(c.Host), model, c.Path))
	}
	title, button := "开始执行「"+p.Name+"」？", "开始执行"
	summary := fmt.Sprintf("%d 步", len(p.Stages))
	if len(p.Stages) > 1 {
		summary += " · " + map[bool]string{true: "自动交接", false: "逐步确认"}[p.Auto]
	}
	if p.managed != nil {
		title, button = "开始托管「"+p.Name+"」？", "开始托管"
		summary = p.managed.confirmation()
	}
	if p.continuing != nil {
		client := clientName(p.Stages[0].Host)
		if p.continuing.External != nil {
			title, button = "接管 "+client+" 外部会话？", "接管会话"
			summary = "已绑定的外部会话 · " + p.session + "\n使用当前模型设置。请先确认原客户端已经停止操作。"
		} else {
			title, button = "继续 "+client+" 原会话？", "继续会话"
			modelSource := "沿用原步骤的模型设置。"
			if legacyDSH {
				modelSource = "原记录未保存模型，使用当前模型设置。"
			}
			summary = fmt.Sprintf("本机执行 · 第 %d 步「%s」\n%s\n%s", p.continuing.Stage+1, p.original.Name, p.session, modelSource)
		}
		switch p.Stages[0].Host {
		case "codex":
			summary += "\n如本机会话可共享，将沿用原会话权限。请勿在两端同时发送。"
		case "opencode", "pi":
			summary += "\n请先结束原客户端的当前操作，接管期间请勿在原端同时发送。"
		}
		summary += "\n仅追加一轮，不重放后续步骤。"
	}
	if p.Task != "" {
		summary += "\n关联任务 · " + p.task.Title
		if p.program.bundled {
			summary += "\n任务操作使用内置 SpecRune CLI " + hostkit.ReceiptVersion() + "。"
			if clients["pi"].Path != "" || clients["opencode"].Path != "" {
				summary += "本次启动的 Pi 或 OpenCode 也将使用此 CLI。"
			}
		} else {
			summary += "\n任务操作使用全局 SpecRune CLI。没有内置回执组件时，Pi 和 OpenCode 只显示静态任务图。"
		}
	}
	if _, ok := clients["opencode"]; ok {
		summary += "\nOpenCode 沿用原客户端的权限设置，已授权的工具可直接运行。"
	}
	msg := strings.Join([]string{p.Root, summary, strings.Join(programs, "\n"), "指令、任务资料和交接内容将发送给所选模型，可能产生费用并修改文件。客户端提出的审批仍需逐项处理。"}, "\n\n")
	return clients, core.AlertConfig{Title: title, Message: msg, Cancelable: true, Actions: []core.AlertAction{{Label: button}, {Label: "取消", Role: core.AlertCancel}}}, nil
}

func (w *Window) confirmPlan(ws *workspace, p *executionPlan, dir string, clients map[string]clientInfo, alert core.AlertConfig, respond answer) {
	fail := func(err error) { w.launching = false; respond(nil, err) }
	if w.ws != ws || ws.check() != nil {
		fail(errors.New("工作区已经变化。"))
		return
	}
	cx, svc := w.cx, w.host
	ctx := cx.Context()
	cx.ShowAlert(alert, func(i int) {
		if i != 0 || w.ws != ws || ws.check() != nil || w.closing != nil {
			fail(errors.New("已取消执行。"))
			return
		}
		lock, err := lockWorkspace(ws.path)
		if err != nil {
			fail(err)
			return
		}
		go func() {
			var err error
			if p.Task != "" {
				_, err = ws.taskProgram(ctx)
			}
			if err == nil {
				err = p.load(ctx, ws, svc)
			}
			cx.Post(func() {
				if err != nil {
					lock.Close()
					fail(err)
					return
				}
				if w.ws != ws || ws.check() != nil {
					lock.Close()
					fail(errors.New("工作区已经变化。"))
					return
				}
				req := p.build(ws, dir, svc, clients)
				job, err := runner.StartRelay(req, w.observe(ws, lock))
				if err != nil {
					lock.Close()
					fail(err)
					return
				}
				w.launching = false
				w.job, w.run = job, &output{ID: job.ID(), Instance: p.instance, State: "running"}
				w.updateLauncherRun()
				respond(true, nil)
			})
		}()
	})
}

func clientName(host string) string {
	return client.Lookup(host).Name
}

var codexWriterConflict = regexp.MustCompile(`^thread [A-Za-z0-9][A-Za-z0-9._-]* already has an active writer$`)

// Keep the original RPC error in the run file. In a relay Engine is the
// first client, which may differ from the client that refused the resume.
func runErrorMessage(r runner.Run) string {
	if r.Status != "failed" || !codexWriterConflict.MatchString(r.Error) {
		return r.Error
	}
	host := r.Engine
	if r.Index >= 0 && r.Index < len(r.Steps) {
		host = cmp.Or(r.Steps[r.Index].Host, host)
	}
	if host == "codex" {
		return "原客户端仍占用这个 Codex 会话。可在原客户端继续，或等本轮结束后切换到其他会话。原客户端取消订阅后通常约 1 分钟释放，届时可重试。"
	}
	return r.Error
}

func (w *Window) observe(ws *workspace, lock *os.File) func(runner.Run) {
	cx := w.cx
	return func(r runner.Run) {
		ws.trackManaged(r)
		status := &output{
			ManagedStatus: r.ManagedStatus,
			ID:            r.ID, Instance: r.Instance, InstanceStatus: r.InstanceStatus,
			State: r.Status, Steps: r.Steps, Index: r.Index, Task: r.Task, Generation: r.Generation,
			Question: r.Question, Failure: strings.TrimSpace(runErrorMessage(r) + "\n" + r.InstanceWarning),
		}
		if !r.Active() {
			lock.Close()
		}
		cx.Post(func() {
			if w.ws != ws || w.job == nil || w.job.ID() != r.ID {
				return
			}
			if r.Active() && r.Managed {
				status.ManagedStatus = w.job.ControlStatus(status.ManagedStatus)
			}
			changed := w.run == nil || w.run.ManagedStatus != status.ManagedStatus || w.run.State != status.State || w.run.Index != status.Index
			status.Revision = 1
			if w.run != nil {
				status.Revision += w.run.Revision
			}
			w.run = status
			w.updateLauncherRun()
			if changed {
				w.send("run-update", "")
			}
			if !r.Active() {
				w.job = nil
			}
		})
	}
}
