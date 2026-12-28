//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
)

var (
	errTaskQuery = errors.New("无法核实 SpecRune 任务查询结果，请检查 CLI 版本和任务材料后重试。")
	taskSlug     = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,254}$`)
)

type taskChild struct {
	Ref       string   `json:"ref"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	WaitingOn []string `json:"waitingOn,omitempty"`
}

type taskFamily struct {
	Parent   string      `json:"parent"`
	Ready    []taskChild `json:"ready"`
	Blocked  []taskChild `json:"blocked"`
	Warnings []string    `json:"warnings"`
}

type taskFacts struct {
	Valid       bool         `json:"valid"`
	Problems    []string     `json:"problems"`
	Parent      *taskFamily  `json:"parent,omitempty"`
	Children    *taskFamily  `json:"children,omitempty"`
	Sessions    []goalChoice `json:"sessions"`
	Unavailable string       `json:"unavailable,omitempty"`
	Block       string       `json:"block,omitempty"`
}

type goalTask struct {
	entry follow.Entry
	meta  taskMetadata
}

func (ws *workspace) goalTask(id, generation string) (goalTask, error) {
	var t goalTask
	var err error
	if !taskSlug.MatchString(id) {
		return t, errTaskGone
	}
	t.entry, _, err = ws.readTaskDetails(id, generation, false, &t.meta)
	if err != nil {
		return t, errTaskGone
	}
	if _, err = os.Lstat(ws.path + "/.specrune-disabled"); !os.IsNotExist(err) {
		return t, errors.New("项目已停用 SpecRune 或状态无法核实，请检查项目设置。")
	}
	if _, err = ws.checkedCLIPaths(t.entry); err != nil {
		return t, errTaskQuery
	}
	return t, nil
}

// The renderer selects one task, never a parent directory or a CLI argument.
func (ws *workspace) goalParent(t goalTask) (goalTask, error) {
	name := t.meta.Parent
	if !taskSlug.MatchString(name) || name == t.entry.ID || strings.EqualFold(name, "archive") {
		return goalTask{}, errTaskQuery
	}
	root, err := os.OpenRoot(ws.path)
	if err != nil {
		return goalTask{}, errTaskGone
	}
	defer root.Close()
	dir, err := root.Open(".specrune/tasks/" + name)
	if err != nil {
		return goalTask{}, errors.New("找不到关联的父任务，请在 SpecRune 中核对任务关系。")
	}
	defer dir.Close()
	generation, _ := evidence.DirectoryIdentity(dir)
	return ws.goalTask(name, generation)
}

func (t goalTask) unchanged(ws *workspace) bool {
	now, err := ws.goalTask(t.entry.ID, t.entry.Generation)
	return err == nil && now.entry.Updated == t.entry.Updated && now.meta.Status == t.meta.Status &&
		now.meta.Parent == t.meta.Parent && now.meta.Reason == t.meta.Reason &&
		slices.Equal(now.meta.DependsOn, t.meta.DependsOn) &&
		slices.Equal(now.meta.Children, t.meta.Children)
}

// Only explicit, structured diagnostics may reach the UI. Never forward
// stderr, absolute paths from the host or internal runtime references.
func taskMessages(root string, lines []string) []string {
	out := []string{}
	for _, s := range lines {
		if len(out) >= 32 {
			return append(out, "还有其他提示，请在终端查看完整检查结果。")
		}
		s = strings.ReplaceAll(s, root+"/", "")
		if len(s) > 1024 || strings.IndexFunc(s, unicode.IsControl) >= 0 || strings.Contains(s, ".runtime") ||
			strings.Contains(s, "contextKey") || strings.Contains(s, "--context-key") || strings.Contains(s, "/Users/") || strings.Contains(s, "/home/") {
			s = "有一项检查需在终端中核对。"
		}
		out = append(out, s)
	}
	return out
}

func (ws *workspace) nextTasks(ctx context.Context, p taskProgram, parent goalTask) (*taskFamily, error) {
	raw, _, err := ws.specOutput(ctx, p, "task", "next", parent.entry.Ref, "--json", "--repo", ".")
	var family taskFamily
	if err != nil || json.Unmarshal(raw, &family) != nil || family.Parent != parent.entry.ID ||
		family.Ready == nil || family.Blocked == nil || family.Warnings == nil || !parent.unchanged(ws) {
		return nil, errTaskQuery
	}
	seen := map[string]bool{}
	for i, group := range [][]taskChild{family.Ready, family.Blocked} {
		for _, child := range group {
			if !taskSlug.MatchString(child.Ref) || seen[child.Ref] || !slices.Contains(parent.meta.Children, child.Ref) ||
				child.Status == "" || len(child.Title) > 4096 || (i == 0) != (child.WaitingOn == nil) {
				return nil, errTaskQuery
			}
			for _, dep := range child.WaitingOn {
				if !taskSlug.MatchString(dep) {
					return nil, errTaskQuery
				}
			}
			seen[child.Ref] = true
		}
	}
	family.Warnings = taskMessages(ws.path, family.Warnings)
	return &family, nil
}

func (ws *workspace) taskFacts(ctx context.Context, t goalTask, p taskProgram) (taskFacts, error) {
	var valid struct {
		OK       *bool          `json:"ok"`
		Problems jsontext.Value `json:"problems"`
	}
	f := taskFacts{Sessions: []goalChoice{}}
	raw, code, err := ws.specOutput(ctx, p, "task", "validate", t.entry.Ref, "--json", "--repo", ".")
	// The CLI emits an explicit null on success. A truncated response
	// containing only "ok" is not a successful material check.
	var problems []string
	if (err != nil && code != 1) || json.Unmarshal(raw, &valid) != nil || valid.OK == nil ||
		json.Unmarshal(valid.Problems, &problems) != nil || *valid.OK != (code == 0) || *valid.OK != (len(problems) == 0) {
		return f, errTaskQuery
	}
	f.Valid = *valid.OK
	f.Problems = taskMessages(ws.path, problems)
	if t.entry.HasChildren {
		f.Children, err = ws.nextTasks(ctx, p, t)
		if err != nil {
			return f, err
		}
	}
	if t.meta.Parent != "" {
		parent, err := ws.goalParent(t)
		if err != nil {
			return f, err
		}
		f.Parent, err = ws.nextTasks(ctx, p, parent)
		if err != nil {
			return f, err
		}
	}
	switch {
	case !p.bundled:
		f.Unavailable = "此版本未附带共享 Goal 组件，可继续查看任务或手动接力。"
	case runtime.GOOS == "windows":
		f.Unavailable = "Windows 暂不支持共享 Goal，请使用原有接力或手动流程。"
	case t.entry.HasChildren:
		f.Unavailable = "请选择要推进的子任务，父任务只展示依赖和材料。"
	case t.meta.Status == "completed":
		f.Block = "任务已完成。可查询共享 Goal 状态，或核对尚未确认的收尾步骤。"
	case t.meta.Status != "in_progress":
		f.Unavailable = "仅可查询进行中或已完成的任务。请先在原客户端核实当前任务。"
	case !f.Valid:
		f.Block = "请先修复任务材料中的问题。"
	case strings.TrimSpace(t.meta.Reason) == "":
		f.Block = errDecomposition.Error()
	case f.Parent == nil && len(t.meta.DependsOn) > 0:
		f.Block = "无法核实前置任务所属的父任务。"
	case f.Parent != nil:
		ready := slices.ContainsFunc(f.Parent.Ready, func(c taskChild) bool { return c.Ref == t.entry.ID && c.Status == t.meta.Status })
		if !ready || len(f.Parent.Warnings) != 0 {
			f.Block = "任务依赖尚未就绪或有待核对的提示，请检查父任务。"
		}
	}
	if !t.unchanged(ws) {
		return f, errTaskGone
	}
	return f, nil
}
