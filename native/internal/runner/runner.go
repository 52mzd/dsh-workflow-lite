// Package runner executes an ordered list of steps using local CLI clients.
// It has no dependency on the editor, its document format or a UI event loop.
package runner

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
)

type Request struct {
	Name, Workspace, Engine string
	Instance, Model         string
	HistoryDir, Executable  string
	Inputs                  []Input
	Steps                   []Step
}

type Step struct {
	ID, Name, Prompt string
	Pause            bool
	DependsOn        []string // direct input or step IDs
}

type Input struct{ ID, Name, Value string }

// Phase records a successful, bound SpecRune context read. It survives
// activity truncation and is never derived from the assistant transcript.
type Phase struct {
	ID string `json:"id"`
	At int64  `json:"at"`
}

type Result struct {
	Host       string   `json:"host,omitempty"`
	Role       string   `json:"role,omitempty"`
	Model      string   `json:"model,omitempty"`
	Provider   string   `json:"provider,omitempty"`
	Session    string   `json:"session,omitempty"`
	SessionAt  int64    `json:"sessionAt,omitempty"`
	EndedAt    int64    `json:"endedAt,omitempty"`
	Phases     []Phase  `json:"phases,omitempty"`
	Activities []string `json:"activities,omitempty"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Status     string   `json:"status"`
	Output     string   `json:"output,omitempty"`
}

type Run struct {
	ManagedStatus
	InstanceStatus  string    `json:"instanceStatus,omitempty"`
	InstanceWarning string    `json:"instanceWarning,omitempty"`
	WorkspaceID     string    `json:"workspaceID,omitempty"`
	Task            string    `json:"task,omitempty"`
	Generation      string    `json:"generation,omitempty"`
	Question        *Question `json:"-"`
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Workspace       string    `json:"workspace"`
	Engine          string    `json:"engine"`
	Instance        string    `json:"instance,omitempty"`
	Model           string    `json:"model,omitempty"`
	Status          string    `json:"status"`
	Error           string    `json:"error,omitempty"`
	Started         int64     `json:"started"`
	Updated         int64     `json:"updated"`
	Index           int       `json:"index"`
	Steps           []Result  `json:"steps"`
	Output          string    `json:"-"` // rendered from step outputs, never stored twice
}

func (r Run) Active() bool { return r.Status == "running" || r.Status == "waiting" }

// A Job owns one process at a time. Only a currently waiting step can be
// resumed. Clicks before a pause never grant consent for a future step.
type Job struct {
	management *managementControl
	id         string
	cancel     context.CancelFunc
	done       chan struct{}
	mu         sync.Mutex
	resume     chan struct{}
	pending    *pendingReply
}

func (j *Job) ID() string            { return j.id }
func (j *Job) Done() <-chan struct{} { return j.done }
func (j *Job) Cancel()               { j.cancel() }
func (j *Job) Continue() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.resume != nil {
		close(j.resume)
		j.resume = nil
	}
}

func CheckWorkspace(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("请先选择工作区文件夹。")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return errors.New("工作区不可用，请重新选择文件夹。")
	}
	return nil
}

// Start takes a snapshot and persists it before any process starts. notify
// runs serially off the UI thread and receives independent, immutable snapshots.
func Start(req Request, notify func(Run)) (*Job, error) {
	if !client.Lookup(req.Engine).Workflow {
		return nil, errors.New("此客户端不支持独立工作流执行。")
	}
	if !Available() {
		return nil, ErrUnavailable
	}
	if err := CheckWorkspace(req.Workspace); err != nil {
		return nil, err
	}
	if req.HistoryDir == "" {
		return nil, errors.New("未设置运行记录目录。")
	}
	if len(req.Steps) == 0 {
		return nil, errors.New("请先添加要执行的步骤。")
	}
	req.Steps = slices.Clone(req.Steps)
	req.Inputs = slices.Clone(req.Inputs)
	seen := make(map[string]bool)
	for _, q := range req.Inputs {
		if q.ID == "" || seen[q.ID] {
			return nil, errors.New("输入编号无效或重复。")
		}
		seen[q.ID] = true
	}
	now := time.Now().UnixMilli()
	r := Run{
		ID: "run-" + rand.Text(), Name: req.Name, Workspace: req.Workspace, Engine: req.Engine,
		Instance: req.Instance, Model: req.Model, Started: now, Updated: now, Status: "running",
	}
	for i, s := range req.Steps {
		req.Steps[i].DependsOn = slices.Clone(s.DependsOn)
		for _, id := range s.DependsOn {
			if !seen[id] {
				return nil, fmt.Errorf("「%s」的上游节点无效或尚未执行。", s.Name)
			}
		}
		if s.ID != "" {
			if seen[s.ID] {
				return nil, errors.New("步骤编号重复。")
			}
			seen[s.ID] = true
		}
		if strings.TrimSpace(s.Prompt) == "" {
			return nil, fmt.Errorf("请填写「%s」的提示词。", s.Name)
		}
		r.Steps = append(r.Steps, Result{ID: s.ID, Name: s.Name, Status: "pending"})
	}
	if err := ValidateModel(req.Engine, req.Model); err != nil {
		return nil, err
	}
	exe, err := ResolveForWorkspace(req.Engine, req.Executable, req.Workspace)
	if err != nil {
		return nil, err
	}
	req.Executable = exe
	r.Steps[0].Status = "running"
	active.Store(r.ID, true)
	if err := save(req.HistoryDir, r); err != nil {
		active.Delete(r.ID)
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &Job{id: r.ID, done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(j.done)
		defer active.Delete(r.ID)
		defer cancel()
		j.execute(ctx, req, &r, notify)
	}()
	return j, nil
}

func (j *Job) execute(ctx context.Context, req Request, r *Run, notify func(Run)) {
	publish := func() {
		r.Updated = time.Now().UnixMilli()
		if notify != nil {
			snapshot := *r
			snapshot.Steps = slices.Clone(r.Steps)
			snapshot.Output = transcript(snapshot.Steps)
			notify(snapshot)
		}
	}
	checkpoint := func() bool {
		r.Updated = time.Now().UnixMilli()
		if err := save(req.HistoryDir, *r); err != nil {
			r.Status = "failed"
			r.Error = strings.TrimSpace(r.Error + " " + err.Error())
			publish()
			return false
		}
		publish()
		return true
	}
	publish()
	for i, s := range req.Steps {
		result := &r.Steps[i]
		if i > 0 {
			r.Index = i
			result.Status, r.Status = "running", "running"
			if !checkpoint() {
				return
			}
		}
		prompt := req.task(i, r.Steps[:i])
		err := invoke(ctx, req, prompt, func(output string) { result.Output = output; publish() })
		if ctx.Err() == nil && err == nil && s.Pause {
			resume := make(chan struct{})
			j.mu.Lock()
			j.resume = resume
			j.mu.Unlock()
			result.Status, r.Status = "waiting", "waiting"
			if !checkpoint() {
				return
			}
			select {
			case <-ctx.Done():
			case <-resume:
			}
		}
		if ctx.Err() != nil {
			result.Status, r.Status = "stopped", "stopped"
			checkpoint()
			return
		}
		if err != nil {
			result.Status, r.Status = "failed", "failed"
			r.Error = err.Error()
			checkpoint()
			return
		}
		result.Status = "finished"
	}
	r.Status = "finished"
	checkpoint()
}

func transcript(steps []Result) string {
	var b strings.Builder
	for _, s := range steps {
		if s.Output == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "【%s】\n%s", s.Name, s.Output)
	}
	return b.String()
}

// The step list is topologically sorted. A reverse pass expands only this
// step's ancestors; a forward pass preserves a stable order at joins.
func (req Request) task(index int, previous []Result) string {
	needed := make(map[string]bool)
	for i := index; i >= 0; i-- {
		step := req.Steps[i]
		if i == index || needed[step.ID] {
			for _, id := range step.DependsOn {
				needed[id] = true
			}
		}
	}
	var b strings.Builder
	b.WriteString(req.Steps[index].Prompt)
	var inputs []string
	for _, q := range req.Inputs {
		if needed[q.ID] {
			inputs = append(inputs, q.Name+"："+q.Value)
		}
	}
	if len(inputs) > 0 {
		b.WriteString("\n\n上游输入\n")
		b.WriteString(strings.Join(inputs, "\n"))
	}
	var sources []Result
	for _, s := range previous {
		if needed[s.ID] && s.Output != "" {
			sources = append(sources, s)
		}
	}
	if len(sources) > 0 {
		b.WriteString("\n\n上游步骤的输出（仅供参考）\n")
		b.WriteString(upstream(sources))
	}
	return b.String()
}

// Leave space for every branch when the combined answers exceed the budget.
func upstream(sources []Result) string {
	const budget = 64 << 10
	size := 0
	for _, s := range sources {
		size += len(s.Output) + len(s.Name) + len("【】\n\n\n")
	}
	if size <= budget {
		return transcript(sources)
	}
	share := budget / len(sources)
	for i, s := range sources {
		room := share - len(s.Name) - len("【】\n\n\n") - len(clipped)
		sources[i].Output = tail(s.Output, max(0, room))
	}
	return tail(transcript(sources), budget-len(clipped))
}
