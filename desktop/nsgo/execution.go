package main

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The desktop catalog exposes DSH and Codex as provider/model pairs. A choice
// on the workflow takes precedence over the client's current selection.
func (g *graph) launchHost(selected string) (string, error) {
	nodes, _ := g.document["nodes"].([]any)
	for _, item := range nodes {
		node, _ := item.(map[string]any)
		if node["type"] == "wfInput" {
			return "", errors.New("此工作流需要先填写输入，请在「完整画布」中执行。")
		}
	}
	settings, _ := g.document["settings"].(map[string]any)
	if settings["preset"] != nil || settings["permission"] != nil {
		return "", errors.New("此工作流指定了预设或运行权限，请在「完整画布」中确认设置并执行。")
	}
	if settings["model"] != nil {
		model, _ := settings["model"].(map[string]any)
		selected, _ = model["provider"].(string)
		if model["model"] != selected || model["effort"] != nil {
			return "", errors.New("请在「完整画布」中确认此工作流的模型和思考强度后执行。")
		}
	}
	if selected != "codex" && selected != "dsh" {
		return "", errors.New("请在「完整画布」中确认此工作流的客户端后执行。")
	}
	return selected, nil
}

func (c client) launch(root string, g *graph, selected string, done func(string, error)) {
	// run/start snapshots the saved document. Check that the user reviewed
	// this version before creating an instance or starting a client.
	name, hash := g.Name, g.Hash
	c.loadGraph(root, name, func(fresh *graph, err error) {
		if err != nil {
			done("", err)
			return
		}
		if fresh.Name != name || fresh.Hash != hash {
			done("", errors.New("工作流已更改，请重新打开并核对后执行。"))
			return
		}
		host, err := fresh.launchHost(selected)
		if err != nil {
			done("", err)
			return
		}
		c.prepareRun(root, fresh, host, done)
	})
}

func (c client) prepareRun(root string, g *graph, host string, done func(string, error)) {
	session := rand.Text()
	title := []rune(strings.TrimSpace(g.Name))
	if len(title) > 16 {
		title = append(title[:15], '…')
	}
	setup := map[string]any{"session": session, "title": string(title) + " · 手动 · " + time.Now().Format("01-02 15:04")}
	start := map[string]any{"session": session, "workflow": g.Name, "cwd": root}
	settings, _ := g.document["settings"].(map[string]any)
	if settings["mode"] == "team" {
		setup["team"] = true
	}
	if model := settings["model"]; model != nil {
		setup["model"] = model
		start["agent"] = map[string]any{"model": model}
	}
	var prepared struct{ Fallbacks []json.RawMessage }
	c.rpc(root, "host/prepareSession", setup, &prepared, func(err error) {
		if err != nil {
			done("", err)
			return
		}
		if len(prepared.Fallbacks) != 0 {
			done("", errors.New("当前客户端无法应用工作流的会话设置，请在「完整画布」中确认后执行。"))
			return
		}
		var started struct {
			Instance struct{ ID string }
			Prompt   string
		}
		c.rpc(root, "run/start", start, &started, func(err error) {
			if err != nil {
				done("", err)
				return
			}
			if started.Instance.ID == "" {
				done("", errors.New("工作流服务没有返回实例编号。"))
				return
			}
			c.dispatchRun(root, g.Name, host, started.Instance.ID, started.Prompt, done)
		})
	})
}

// Like StudioHost, deliver the compiled prompt in one stage. The Rust client
// supplies its model defaults and associates the real session with the instance.
func (c client) dispatchRun(root, name, host, instance, prompt string, done func(string, error)) {
	rollback := func(cause error) {
		c.rpc(root, "run/delete", map[string]any{"id": instance, "withState": true}, nil, func(err error) {
			if err != nil {
				cause = fmt.Errorf("%w。清理未启动的实例失败，%v", cause, err)
			}
			done("", cause)
		})
	}
	if strings.TrimSpace(prompt) == "" {
		rollback(errors.New("工作流服务没有返回执行计划。"))
		return
	}
	plan := map[string]any{
		"root": root, "task": nil, "name": name, "instance": instance, "auto": false,
		"stages": []map[string]string{{"title": name, "role": "implement", "host": host, "prompt": prompt}},
	}
	var result json.RawMessage
	c.call("start_run", map[string]any{"plan": plan}, &result, func(err error) {
		if err != nil {
			rollback(err)
			return
		}
		// Once the host accepts the plan, the client may already be running.
		// A missing or malformed ID must not delete a live instance.
		var id string
		if json.Unmarshal(result, &id) != nil || id == "" {
			done("", errors.New("没有收到运行编号，请先在「完整画布」中查看运行记录。"))
			return
		}
		done(id, nil)
	})
}

type runQuestion struct {
	ID, Kind, Message string
	Items             []struct{ Question string }
}

type nativeRun struct {
	ID, Name, Host, Root, Status, Error               string
	Text, Activity, Instance, InstanceStatus, Warning string
	Started                                           int64
	Question                                          *runQuestion
}

func (r nativeRun) active() bool { return r.Status == "running" || r.Status == "waiting" }

func (r nativeRun) statusLabel() string {
	switch r.Status {
	case "running":
		return "运行中"
	case "waiting":
		if r.Question != nil && r.Question.Kind == "input" {
			return "等待回答"
		}
		return "等待确认"
	case "finished":
		switch r.InstanceStatus {
		case "waiting":
			return "等待用户"
		case "failed":
			return "执行失败"
		case "cancelled":
			return "已取消"
		case "done":
			return "已完成"
		}
		return "执行结束"
	case "failed":
		return "执行失败"
	case "stopped":
		return "已停止"
	case "interrupted":
		return "已中断"
	}
	return r.Status
}

// Keep only the current stage in the native summary. Other stages, including
// their prompts and session IDs, remain available in the full run monitor.
type runReport struct {
	ID, Status, Error, InstanceStatus, InstanceWarning string
	Started                                            int64
	Question                                           *runQuestion
	Plan                                               struct {
		Root, Name, Instance string
		Stages               []struct{ Host string }
	}
	Index   int
	Outputs []struct {
		Text, InputWarning string
		Activities         []string
	}
}

func (p runReport) summary() nativeRun {
	r := nativeRun{
		ID: p.ID, Status: p.Status, Started: p.Started, Error: p.Error, Question: p.Question,
		Root: p.Plan.Root, Name: p.Plan.Name, Instance: p.Plan.Instance, InstanceStatus: p.InstanceStatus, Warning: p.InstanceWarning,
	}
	if p.Index >= 0 && p.Index < len(p.Plan.Stages) {
		r.Host = p.Plan.Stages[p.Index].Host
	}
	if p.Index >= 0 && p.Index < len(p.Outputs) {
		o := p.Outputs[p.Index]
		r.Text = o.Text
		r.Warning = strings.TrimSpace(r.Warning + "\n" + o.InputWarning)
		if n := len(o.Activities); n > 0 {
			r.Activity = o.Activities[n-1]
		}
	}
	if q := p.Question; q != nil && q.Kind == "input" {
		var lines []string
		for _, item := range q.Items {
			lines = append(lines, item.Question)
		}
		r.Question = &runQuestion{
			ID: q.ID, Kind: q.Kind,
			Message: strings.Join(append(lines, "请在「完整画布」的「运行记录」中回答。"), "\n"),
		}
	}
	return r
}

// Live reports span every open project and take precedence over the history
// copy, which is marked interrupted if the job was active at the last write.
func projectRuns(root string, live, history []runReport) []nativeRun {
	var runs []nativeRun
	seen := make(map[string]bool)
	for _, reports := range [][]runReport{live, history} {
		for _, p := range reports {
			if p.Plan.Root == root && !seen[p.ID] {
				runs = append(runs, p.summary())
				seen[p.ID] = true
			}
		}
	}
	slices.SortStableFunc(runs, func(a, b nativeRun) int { return cmp.Compare(b.Started, a.Started) })
	return runs
}

// The completion counter advances even for short-lived jobs that start and
// finish between polls. Only read the project archive when that changes.
func (c client) runs(root string, previous *uint64, done func(uint64, []nativeRun, error)) {
	var live []runReport
	var revision uint64
	result := [2]any{&revision, &live}
	c.call("live_runs", nil, &result, func(err error) {
		if err != nil {
			done(0, nil, err)
			return
		}
		if previous != nil && *previous == revision {
			done(revision, projectRuns(root, live, nil), nil)
			return
		}
		var history []runReport
		c.call("run_history", map[string]string{"root": root}, &history, func(err error) {
			done(revision, projectRuns(root, live, history), err)
		})
	})
}

func (c client) stop(id string, done func(error)) {
	c.call("stop_run", map[string]string{"id": id}, nil, done)
}

func (c client) answer(id, key string, allow bool, done func(error)) {
	c.call("answer_request", map[string]any{"id": id, "key": key, "allow": allow}, nil, done)
}
