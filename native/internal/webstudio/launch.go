//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
	"github.com/nsgo-dev/nsgo/core"
)

type output struct {
	runner.ManagedStatus
	Revision       uint64           `json:"revision,omitempty"`
	InstanceStatus string           `json:"instanceStatus,omitempty"`
	Steps          []runner.Result  `json:"steps,omitempty"`
	Index          int              `json:"index"`
	Question       *runner.Question `json:"question,omitempty"`
	Failure        string           `json:"failure,omitempty"`
	Task           string           `json:"task,omitempty"`
	Generation     string           `json:"generation,omitempty"`
	ID             string           `json:"id"`
	Instance       string           `json:"instance,omitempty"`
	State          string           `json:"state"`
	Output         string           `json:"output"`
}
type launch struct {
	Root, Host, Session, Instance, Workflow, Prompt, Resume, Task, Generation string
	ResumeStage                                                               *int
	Interactive                                                               bool
}

func (w *Window) launch(raw json.RawMessage, respond answer) {
	var a struct{ Input launch }
	if json.Unmarshal(raw, &a) != nil {
		respond(nil, errors.New("无效的执行请求。"))
		return
	}
	in := a.Input
	ws := w.ws
	if in.Interactive || in.Resume != "" || in.Task != "" {
		w.startPlan(canvasPlan(in), respond)
		return
	}
	if w.openingProject || w.launching || w.job != nil || w.closing != nil {
		respond(nil, errors.New("另一个操作正在进行。"))
		return
	}
	if ws.path == "" || in.Root != ws.path || in.Session == "" || in.Resume != "" || (in.Host != "dsh" && in.Host != "codex") {
		respond(nil, errors.New("请先选择当前工作区和新会话。"))
		return
	}
	client := w.client(in.Host)
	if !client.Available {
		respond(nil, errors.New(client.Error))
		return
	}
	if err := runner.ValidateModel(in.Host, client.Model); err != nil {
		respond(nil, err)
		return
	}
	w.launching = true
	w.cx.ShowAlert(core.AlertConfig{Title: "确认交给 " + in.Host + " 执行？",
		Message:    fmt.Sprintf("%s\n%s\n\n%s\n模型 · %s\n\n本地客户端以只读模式运行，可能向所选模型发送项目内容并产生费用。", cmp.Or(in.Workflow, "工作流请求"), ws.path, client.Path, cmp.Or(client.Model, "沿用客户端配置")),
		Cancelable: true, Actions: []core.AlertAction{{Label: "执行"}, {Label: "取消", Role: core.AlertCancel}}},
		func(i int) {
			if i != 0 || ws != w.ws {
				w.launching = false
				respond(nil, errors.New("已取消执行。"))
				return
			}
			ctx := w.cx.Context()
			go func() {
				plan, err := ws.plan(ctx, w.host, in)
				w.cx.Post(func() {
					w.launching = false
					if err != nil {
						respond(nil, err)
						return
					}
					if ws != w.ws || ws.check() != nil {
						respond(nil, errors.New("工作区已更换，请重新选择。"))
						return
					}
					w.execute(ws, plan, client, respond)
				})
			}()
		})
}

// Load the authoritative prompt from the upstream service. A whole compiled
// workflow is one client turn, never a second attempt at ordering its graph.
func (ws *workspace) plan(ctx context.Context, h service, in launch) (launch, error) {
	if err := ws.check(); err != nil {
		return launch{}, err
	}
	if in.Instance != "" {
		args, _ := json.Marshal(map[string]string{"instance": in.Instance})
		raw, err := ws.request(ctx, h, upstream.Request{Method: "launch", Args: args})
		if err != nil {
			return launch{}, err
		}
		var plan launch
		if json.Unmarshal(raw, &plan) != nil || plan.Root != ws.path || plan.Instance != in.Instance || plan.Session != in.Session {
			return launch{}, errors.New("实例或会话已变化，请重新执行。")
		}
		in.Prompt, in.Workflow = plan.Prompt, plan.Workflow
	}
	if strings.TrimSpace(in.Prompt) == "" {
		return launch{}, errors.New("没有可执行的计划。")
	}
	return in, nil
}

func (w *Window) execute(ws *workspace, in launch, client clientInfo, respond answer) {
	name := cmp.Or(in.Workflow, "Workflow Lite")
	req := runner.Request{
		Name: name, Workspace: ws.path, Engine: in.Host, HistoryDir: filepath.Join(w.data, "runs"),
		Instance: in.Instance, Executable: client.Path, Model: client.Model,
		Steps: []runner.Step{{ID: "plan", Name: name, Prompt: in.Prompt}}}
	first := true
	lock, err := lockWorkspace(ws.path)
	if err != nil {
		respond(nil, err)
		return
	}
	job, err := runner.Start(req, func(r runner.Run) {
		event := ""
		switch r.Status {
		case "running":
			if first {
				event = "started"
			}
		case "finished":
			event = "returned"
		case "failed":
			event = "failed"
		case "stopped":
			event = "cancelled"
		}
		first = false
		// A reply doesn't mark a task completed. The upstream lifecycle
		// preserves any more precise state the client has already reported.
		message := strings.TrimSpace(r.Output + "\n" + r.Error)
		if event != "" && in.Instance != "" {
			args, _ := json.Marshal(map[string]string{"instance": in.Instance, "session": in.Session, "event": event, "reason": r.Error})
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			_, err := ws.request(ctx, w.host, upstream.Request{Method: "lifecycle", Args: args})
			cancel()
			if err != nil {
				message += "\n更新实例状态失败：" + err.Error()
			}
		}
		if !r.Active() {
			lock.Close()
		}
		w.cx.Post(func() {
			w.run = &output{ID: r.ID, Instance: r.Instance, State: r.Status, Output: message}
			w.updateLauncherRun()
			if !r.Active() {
				w.job = nil
			}
		})
	})
	if err != nil {
		lock.Close()
		respond(nil, err)
		return
	}
	w.job, w.run = job, &output{ID: job.ID(), Instance: in.Instance, State: "running"}
	w.updateLauncherRun()
	respond(true, nil)
}
