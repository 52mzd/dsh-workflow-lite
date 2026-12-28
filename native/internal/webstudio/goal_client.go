//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

var errGoalClient = errors.New("无法核实所选客户端的命令行程序。请检查安装和程序名称，再重新查询。")

// A shared driver calls a bare client name, unlike the desktop's direct
// launches. The chosen executable must actually be the one that will run.
type goalClient struct {
	host, exe, path string
	file            os.FileInfo
}

func resolveGoalClient(root, host string, c clientInfo) (goalClient, error) {
	if !c.Available || c.Host != host || c.Path == "" || filepath.Base(c.Path) != host {
		return goalClient{}, errGoalClient
	}
	exe, err := runner.ResolveForWorkspace(host, c.Path, root)
	if err != nil {
		return goalClient{}, errGoalClient
	}
	path := runner.ClientSearchPath(exe, root)
	dir, _, _ := strings.Cut(path, string(os.PathListSeparator))
	file, err := os.Stat(exe)
	if err != nil || filepath.Join(dir, host) != exe || !file.Mode().IsRegular() || file.Mode()&0111 == 0 {
		return goalClient{}, errGoalClient
	}
	return goalClient{host, exe, path, file}, nil
}

func (c goalClient) matches(current goalClient) bool {
	return c.file != nil && current.file != nil && c.host == current.host && c.exe == current.exe && c.path == current.path &&
		os.SameFile(c.file, current.file) && c.file.Size() == current.file.Size() && c.file.ModTime().Equal(current.file.ModTime())
}

func (c goalClient) configure(d *goalDriver) error {
	current, err := resolveGoalClient(d.root, c.host, clientInfo{Host: c.host, Path: c.exe, Available: true})
	if err != nil || !c.matches(current) {
		return errGoalClient
	}
	dir := filepath.Dir(d.cli)
	first, _, _ := strings.Cut(d.path, string(os.PathListSeparator))
	if dir != first {
		return errGoalClient
	}
	// The private, verified platform package supplies only specrune.
	if _, err := os.Lstat(filepath.Join(dir, c.host)); !os.IsNotExist(err) {
		return errGoalClient
	}
	d.path = dir + string(os.PathListSeparator) + c.path
	return nil
}

// Failure to launch a client does not take away status or revocation.
func (r goalReply) qualifyClient(c clientInfo) {
	s := r.snapshot
	if s == nil {
		return
	}
	var err error
	s.client, err = resolveGoalClient(s.owner.target.Root, s.owner.target.Host, c)
	if err != nil {
		r.blockGoal(err)
	}
}

func (r goalReply) blockGoal(err error) {
	switch v := r.view.(type) {
	case *goalPreviewView:
		v.ActionBlock = err.Error()
	case *goalStatusView:
		v.ActionBlock = err.Error()
	}
}
