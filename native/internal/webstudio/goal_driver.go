//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/sharedgoal"
)

var errGoalBusy = errors.New("会话正在使用或暂不可用，请先在原客户端核实状态。")

// The page can refer to a single observation. The plan, guard scope,
// execution identifiers and original command never come back from the page.
type goalSnapshot struct {
	stamp, session    string
	owner             goalSession
	client            goalClient
	digest, materials [32]byte
	plan              *sharedgoal.Plan
	status            *sharedgoal.Status
}

type goalPreviewView struct {
	Stamp       string `json:"stamp"`
	ActionBlock string `json:"actionBlock,omitempty"`
	sharedgoal.Preview
}

type goalStatusView struct {
	Stamp       string `json:"stamp"`
	ActionBlock string `json:"actionBlock,omitempty"`
	StopBlock   string `json:"stopBlock,omitempty"`
	sharedgoal.Status
}

type goalDriver struct {
	node, script, cli, root, path string
}

func (ws *workspace) goalDriver(ctx context.Context, p taskProgram, host string) (goalDriver, error) {
	var d goalDriver
	if runtime.GOOS == "windows" || ws.tools == nil || ws.tools.kit == nil || !p.bundled {
		return d, errors.New("此版本不支持共享 Goal，请使用手动接力。")
	}
	script, cli, err := ws.tools.kit.GoalDriver(ctx, host)
	if err != nil {
		return d, err
	}
	if cli != p.exe || !filepath.IsAbs(script) {
		return d, errGoalRequest
	}
	node, err := filepath.EvalSymlinks(ws.tools.node)
	if err != nil || !filepath.IsAbs(node) || !outsideGoalRoot(ws.path, node) || !outsideGoalRoot(ws.path, script) {
		return d, errors.New("共享 Goal 所需的 Node.js 或驱动不可用，请核实应用资源。")
	}
	info, err := os.Stat(node)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return d, errors.New("共享 Goal 需要可执行的 Node.js。")
	}
	return goalDriver{node, script, cli, ws.path, runner.ClientSearchPath(cli, ws.path)}, nil
}

func outsideGoalRoot(root, name string) bool {
	real, err := filepath.EvalSymlinks(name)
	if err != nil || !filepath.IsAbs(real) {
		return false
	}
	rel, err := filepath.Rel(root, real)
	return err != nil || !filepath.IsLocal(rel)
}

func (d goalDriver) command(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, d.node, append([]string{d.script}, args...)...)
	cmd.Dir = d.root
	specEnv(cmd, d.path)
	env := cmd.Env[:0]
	for _, entry := range cmd.Env {
		name, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(name) {
		case "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		env = append(env, entry)
	}
	cmd.Env = append(env, "SPECRUNE_BIN="+d.cli, "SPECRUNE_BIN_APP="+d.cli, "SPECRUNE_NO_UPDATE=1")
	return cmd
}

func (d goalDriver) query(ctx context.Context, args []string) ([]byte, error) {
	if len(args) == 0 || (args[0] != "preview" && args[0] != "status") {
		return nil, errGoalRequest
	}
	raw, diagnostic, _, err := boundedOutput(ctx, d.command(ctx, args), 4<<20)
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("共享 Goal 查询已取消或超时。")
		}
		return nil, sharedgoal.DriverError(diagnostic)
	}
	return raw, nil
}

func (ws *workspace) readGoal(ctx context.Context, r goalRequest, s goalSession, p taskProgram) (goalReply, error) {
	preview := r.Op == "preview"
	if err := ws.checkGoalOwner(ctx, p, s, preview); err != nil {
		return goalReply{}, err
	}
	var args []string
	var err error
	switch r.Op {
	case "preview":
		if r.Plan == nil {
			return goalReply{}, errGoalRequest
		}
		args, err = s.target.PreviewArgs(*r.Plan)
		if err == nil {
			f, problem := ws.taskFacts(ctx, s.task, p)
			if problem != nil {
				return goalReply{}, problem
			}
			if f.Unavailable != "" {
				return goalReply{}, errors.New(f.Unavailable)
			}
			if f.Block != "" {
				return goalReply{}, errors.New(f.Block)
			}
		}
	case "status":
		args, err = s.target.StatusArgs()
		if err == nil && r.run != "" {
			args = append(args, "--run="+r.run)
		}
	default:
		return goalReply{}, errGoalRequest
	}
	if err != nil {
		return goalReply{}, err
	}
	d, err := ws.goalDriver(ctx, p, s.target.Host)
	if err != nil {
		return goalReply{}, err
	}
	raw, err := d.query(ctx, args)
	if err != nil {
		return goalReply{}, err
	}
	if !s.current(ws, r) {
		return goalReply{}, errBinding
	}
	p, err = ws.taskProgram(ctx)
	if err != nil {
		return goalReply{}, err
	}
	owner, err := ws.verifiedGoalOwner(ctx, p, s, preview)
	if err != nil {
		return goalReply{}, err
	}
	if !s.current(ws, r) {
		return goalReply{}, errBinding
	}
	snapshot := &goalSnapshot{stamp: rand.Text(), session: r.Session, owner: owner, digest: sha256.Sum256(raw)}
	result := goalReply{snapshot: snapshot}
	if preview {
		view, err := s.target.ParsePreview(raw, *r.Plan)
		if err != nil {
			return goalReply{}, err
		}
		snapshot.materials, err = goalMaterials(ctx, ws.path, s.target.Task, view.Materials)
		if err != nil {
			return goalReply{}, err
		}
		snapshot.plan = r.Plan
		result.view = &goalPreviewView{Stamp: snapshot.stamp, Preview: view}
	} else {
		view, err := s.target.ParseStatus(raw)
		if err != nil {
			return goalReply{}, err
		}
		snapshot.status = &view
		result.view = &goalStatusView{Stamp: snapshot.stamp, Status: view}
	}
	return result, nil
}
