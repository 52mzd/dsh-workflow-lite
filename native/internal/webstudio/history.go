//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
)

type historyEntry struct {
	runner.ManagedStatus
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Host     string   `json:"host"`
	Hosts    []string `json:"hosts,omitempty"`
	Instance string   `json:"instance,omitempty"`
	Model    string   `json:"model,omitempty"`
	Status   string   `json:"status"`
	Error    string   `json:"error,omitempty"`
	Started  int64    `json:"started"`
	Updated  int64    `json:"updated"`
}

type historyStep struct {
	runner.Result
	Unavailable string `json:"unavailable,omitempty"`
}

type historyDetail struct {
	InstanceStatus string        `json:"instanceStatus,omitempty"`
	Failure        string        `json:"failure,omitempty"`
	Steps          []historyStep `json:"steps,omitempty"`
	Index          int           `json:"index"`
	Task           string        `json:"task,omitempty"`
	Generation     string        `json:"generation,omitempty"`
	historyEntry
	Output string `json:"output"`
}

func runEntry(r runner.Run) historyEntry {
	var hosts []string
	for i, s := range r.Steps {
		if i <= r.Index && s.Status != "pending" && client.SupportsRelay(s.Host) && !slices.Contains(hosts, s.Host) {
			hosts = append(hosts, s.Host)
		}
	}
	return historyEntry{
		ManagedStatus: r.ManagedStatus,
		ID:            r.ID, Name: r.Name, Host: r.Engine, Hosts: hosts, Instance: r.Instance, Model: r.Model,
		Status: r.Status, Error: runErrorMessage(r), Started: r.Started, Updated: r.Updated,
	}
}

func (ws *workspace) history(dir, id string) (any, error) {
	if err := ws.check(); err != nil {
		return nil, err
	}
	if id != "" {
		run, err := runner.WorkspaceRun(dir, ws.path, id)
		if err != nil {
			return nil, err
		}
		steps := make([]historyStep, len(run.Steps))
		workspaceID := workspaceGeneration(ws)
		for i, step := range run.Steps {
			steps[i].Result = step
			if step.Session != "" {
				if err := ws.checkRecordedSession(run, i, workspaceID); err != nil {
					steps[i].Unavailable = err.Error()
				}
			}
		}
		return &historyDetail{
			historyEntry: runEntry(run), Output: run.Output, Steps: steps, Index: run.Index,
			Task: run.Task, Generation: run.Generation, InstanceStatus: run.InstanceStatus, Failure: run.InstanceWarning,
		}, nil
	}
	if ws.path == "" {
		return []historyEntry{}, nil
	}
	// Use the per-step metadata to summarize all clients in a relay.
	runs, err := runner.SessionHistory(dir, ws.path)
	if err != nil {
		return nil, err
	}
	items := make([]historyEntry, len(runs))
	for i, run := range runs {
		items[i] = runEntry(run)
	}
	return items, nil
}

func (w *Window) historyCommand(r web.Request, respond answer) {
	ws, cx := w.ws, w.cx
	var args struct{ Root, ID string }
	if json.Unmarshal(r.Args, &args) != nil || args.Root != ws.path ||
		(r.Cmd == "studio_history_detail") != (args.ID != "") {
		respond(nil, errors.New("请重新选择当前项目的运行记录。"))
		return
	}
	dir := filepath.Join(w.data, "runs")
	go func() {
		result, err := ws.history(dir, args.ID)
		cx.Post(func() {
			// A↔B↔A is still a new workspace, even with an identical path.
			if ws != w.ws || ws.check() != nil {
				respond(nil, errors.New("工作区已切换。"))
				return
			}
			// Streaming output is kept in memory until the next checkpoint.
			if row, ok := result.(*historyDetail); ok && row.Status == "running" &&
				w.run != nil && w.run.State == "running" && w.run.ID == row.ID {
				row.Output = w.run.Output
			}
			respond(result, err)
		})
	}()
}
