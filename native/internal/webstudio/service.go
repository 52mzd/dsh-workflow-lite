//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
)

// The renderer may select a workflow RPC, never a private host method,
// session, project list, or path to authorize.
type rpcRequest struct {
	Root    string
	Request struct {
		Method       string
		Target, Args json.RawMessage
	}
}

type workspace struct {
	goals    goalQueries
	tools    *studioTools
	program  *taskProgram // guarded by mu, scoped to this workspace selection
	path     string
	identity os.FileInfo
	feed     taskFeed
	receipts receiptObserver
	life     context.Context
	stop     context.CancelFunc
	managed  managedHistory
	mu       sync.Mutex
	scanning *workspaceScan
}

type taskFeed interface {
	EntriesContext(context.Context, string, ...string) ([]follow.Entry, error)
	ReadContext(context.Context, string) ([]follow.Entry, []upstream.Session, error)
	ReceiptsCurrentBatch(context.Context, string, []follow.Entry, ...string) bool
}

type workspaceScan struct {
	done     chan struct{}
	entries  []follow.Entry
	sessions []upstream.Session
	err      error
}

func openWorkspace(path string) (*workspace, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("请选择项目根目录。")
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	info, err := projects.DirectoryInfo(path)
	if err != nil {
		return nil, errors.New("工作区已不可用，请重新选择。")
	}
	return &workspace{path: path, identity: info, feed: follow.NewObservedFeed(nil)}, nil
}
func (ws *workspace) context() context.Context {
	if ws.life != nil {
		return ws.life
	}
	return context.Background()
}

func (ws *workspace) check() error {
	if ws.context().Err() != nil {
		return errors.New("工作区已切换，请重试。")
	}
	if ws.path == "" {
		return nil
	}
	info, err := os.Lstat(ws.path)
	if err != nil || !info.IsDir() || !os.SameFile(ws.identity, info) {
		return errors.New("工作区目录已更换，请重新选择。")
	}
	return nil
}

func (ws *workspace) entries() ([]follow.Entry, error) {
	if ws.path == "" {
		return nil, nil
	}
	if err := ws.check(); err != nil {
		return nil, err
	}
	rows, err := ws.feed.EntriesContext(ws.context(), ws.path)
	if err != nil {
		return nil, err
	}
	if err := ws.validateRead(rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (ws *workspace) validateRead(entries []follow.Entry) error {
	if !ws.feed.ReceiptsCurrentBatch(ws.context(), ws.path, entries) {
		return errors.New("任务的工作流来源已变化，请刷新。")
	}
	return ws.check()
}

// Concurrent RPCs in the same workspace can share the same immutable scan.
// Detach it before waking waiters so the next poll always sees fresh evidence.
func (ws *workspace) snapshot() ([]follow.Entry, []upstream.Session, error) {
	if ws.path == "" {
		return nil, nil, nil
	}
	if err := ws.check(); err != nil {
		return nil, nil, err
	}
	ws.mu.Lock()
	scan := ws.scanning
	if scan == nil {
		scan = &workspaceScan{done: make(chan struct{})}
		ws.scanning = scan
		ws.mu.Unlock()
		scan.entries, scan.sessions, scan.err = ws.feed.ReadContext(ws.context(), ws.path)
		ws.mu.Lock()
		ws.scanning = nil
		close(scan.done)
		ws.mu.Unlock()
	} else {
		ws.mu.Unlock()
		<-scan.done
	}
	if err := ws.check(); err != nil {
		return nil, nil, err
	}
	return scan.entries, scan.sessions, scan.err
}

func (ws *workspace) rpc(raw json.RawMessage) (upstream.Request, error) {
	var input rpcRequest
	if json.Unmarshal(raw, &input) != nil || input.Request.Method != "rpc" || len(input.Request.Target) == 0 {
		return upstream.Request{}, errors.New("无效的工作流请求。")
	}
	if input.Root != ws.path {
		return upstream.Request{}, errors.New("工作区已切换，请重试。")
	}
	return upstream.Request{Method: "rpc", Target: input.Request.Target, Args: input.Request.Args}, nil
}

type service interface {
	Call(context.Context, upstream.Request) (json.RawMessage, error)
	Close() error
}

// Match the string and /api forms accepted by workflow-host/runtime.ts.
// Only reads using a derived graph or instance can become stale here.
// Never discard a write acknowledgement or replay the original request.
func readsProjection(req upstream.Request) bool {
	if req.Method != "rpc" {
		return false
	}
	var target string
	if json.Unmarshal(req.Target, &target) != nil {
		var api struct{ Channel, Endpoint string }
		if json.Unmarshal(req.Target, &api) != nil || api.Channel != "/api" {
			return false
		}
		target = api.Endpoint
	}
	switch strings.TrimPrefix(target, "workflow-lite/") {
	case "graph/list", "graph/load", "plan/build", "run/list", "run/load", "run/latest",
		"run/file", "run/lines", "run/image", "run/stat", "run/dir", "run/history":
		return true
	}
	return false
}

func (ws *workspace) request(ctx context.Context, h service, req upstream.Request) (json.RawMessage, error) {
	req.Root = ws.path
	if ws.path == "" {
		return h.Call(ctx, req)
	}
	req.Roots = []string{ws.path}
	entries, rows, err := ws.snapshot()
	if err != nil {
		return nil, err
	}
	req.Sessions, err = ws.managedSessions(entries, rows)
	if err != nil {
		return nil, err
	}
	result, err := h.Call(ctx, req)
	if err == nil && readsProjection(req) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := ws.validateRead(entries); err != nil {
			return nil, err
		}
	}
	return result, err
}
