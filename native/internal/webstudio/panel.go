//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
)

type panelState struct {
	panel  *panel.Service
	grants []string // Native picker selections, scoped to this window.
}

func (w *Window) panelCommand(r web.Request, respond answer) bool {
	switch r.Cmd {
	case "panel_folder":
		projectPicker(w.cx, "", "选择项目或父目录", true, func(path string, err error) {
			if err != nil || path == "" {
				respond(nil, err)
				return
			}
			ws, err := openWorkspace(path)
			if err != nil {
				respond(nil, err)
				return
			}
			if !slices.Contains(w.grants, ws.path) {
				w.grants = append(w.grants, ws.path)
			}
			respond(ws.path, nil)
		})
	case "panel_request":
		var input struct{ Active, Method, Path string }
		if json.Unmarshal(r.Args, &input) != nil {
			respond(nil, errors.New("项目已切换，请重新打开项目管理。"))
			return true
		}
		u, err := panel.Parse(input.Method, input.Path)
		if err != nil {
			respond(nil, err)
			return true
		}
		// Project inspectors may read a registered project's documents
		// without switching the running editor or its active session.
		if input.Active != w.ws.path && !(input.Method == "GET" && (u.Path == "/specrune/task" || u.Path == "/specrune/spec") && u.Query().Get("repo") == input.Active && slices.Contains(w.recentProjects(), input.Active)) {
			respond(nil, errors.New("项目已切换，请重新打开项目管理。"))
			return true
		}
		req := panel.Request{Method: input.Method, Path: input.Path, Active: w.ws.path}
		w.dispatchPanel(req, u, respond)
	case "studio_workflow_doc", "studio_project_tasks":
		var input struct {
			Root         string
			WithRevision bool
		}
		if json.Unmarshal(r.Args, &input) != nil || input.Root == "" {
			respond(nil, errTaskGone)
			return true
		}
		ws, err := w.panelProject(input.Root)
		if err != nil {
			respond(nil, err)
			return true
		}
		editor, cx := w.ws, w.cx
		go func() {
			var result any
			var err error
			if r.Cmd == "studio_project_tasks" {
				result, err = ws.entries()
			} else if input.WithRevision {
				result, err = ws.relayGuide()
			} else {
				result, err = ws.workflowGuide()
			}
			cx.Post(func() {
				if editor != w.ws {
					respond(nil, errTaskGone)
					return
				}
				respond(result, err)
			})
		}()
	case "studio_archive":
		w.confirmArchive(r.Args, respond)
	default:
		return false
	}
	return true
}

// Scanned directories are shortcuts. Only a previously opened or explicitly
// registered project may be inspected or changed from the project browser.
func (w *Window) panelProject(path string) (*workspace, error) {
	if path == "" {
		return nil, errTaskGone
	}
	if path == w.ws.path {
		return w.ws, nil
	}
	if slices.Contains(w.recentProjects(), path) {
		if ws, err := openWorkspace(path); err == nil && ws.path == path {
			ws.tools = w.tools
			return ws, nil
		}
	}
	return nil, errors.New("项目未登记或路径已变化，请重新选择。")
}

// A project write and a workflow launch share the same reservation, including
// the time the native confirmation is visible. UI preferences do not take it.
func (w *Window) reserveWrite(respond answer) (answer, bool) {
	if w.launching || w.openingProject || w.closing != nil || w.executing() {
		respond(nil, errors.New("请等待当前操作结束后再试。"))
		return nil, false
	}
	w.launching = true
	return func(value any, err error) { w.launching = false; respond(value, err) }, true
}

func (w *Window) dispatchPanel(req panel.Request, u *url.URL, respond answer) {
	write := req.Method == "POST" && u.Path != "/specrune/ui-state" && !panel.InstallPreview(u)
	if write {
		var ok bool
		respond, ok = w.reserveWrite(respond)
		if !ok {
			return
		}
	}
	cx, ws, ctx := w.cx, w.ws, w.cx.Context()
	run := func() {
		req.Roots = w.recentProjects()
		// Removing an open project only forgets its registry entry. It remains
		// open for the editor and document reader until the next workspace switch.
		switch u.Path {
		case "/specrune/task", "/specrune/spec", "/specrune/project/inspect", "/specrune/hosts", "/specrune/host":
			if ws.path != "" && !slices.Contains(req.Roots, ws.path) {
				req.Roots = append(req.Roots, ws.path)
			}
		}
		req.Grants = slices.Clone(w.grants)
		// Reading local manifests needs no running client or executable lookup.
		if u.Path == "/specrune/host" && u.Query().Get("host") == "codex" {
			if client := w.client("codex"); client.Available {
				req.Codex = client.Path
			}
		}
		go func() {
			reply, err := w.sendPanel(ctx, ws, req, u, write)
			cx.Post(func() {
				if ws != w.ws {
					respond(nil, errors.New("项目已切换。"))
					return
				}
				if err == nil && (len(reply.Add) > 0 || len(reply.Remove) > 0) {
					paths := mergeRegistry(w.recentProjects(), reply)
					data, _ := json.Marshal(paths)
					err = cx.Storage().SetItem(recentKey, string(data))
					if err == nil {
						w.grants = slices.DeleteFunc(w.grants, func(p string) bool { return slices.Contains(reply.Remove, p) || slices.Contains(reply.Add, p) })
					}
				}
				respond(reply.Result, err)
			})
		}()
	}
	if write {
		if title, message := panel.Confirmation(u); title != "" {
			cx.ShowAlert(core.AlertConfig{Title: title, Message: message, Cancelable: true, Actions: []core.AlertAction{{Label: "取消", Role: core.AlertCancel}, {Label: "继续"}}}, func(i int) {
				if i != 1 {
					respond(nil, errors.New("操作已取消。"))
					return
				}
				run()
			})
			return
		}
	}
	run()
}

func mergeRegistry(paths []string, reply panel.Reply) []string {
	out := slices.DeleteFunc(paths, func(path string) bool { return slices.Contains(reply.Remove, path) })
	for _, dir := range reply.Add {
		if !slices.Contains(out, dir) {
			out = append(out, dir)
		}
	}
	return out
}

// Re-check paths saved in preferences. A folder replaced by a symlink must
// not silently authorize a different project in the Cordis registry.
func trustedDirs(dirs []string) []string {
	return slices.DeleteFunc(dirs, func(dir string) bool {
		ws, err := openWorkspace(dir)
		return err != nil || ws.path != dir
	})
}

func panelWriterRoot(u *url.URL, req panel.Request, fallback string) string {
	q := u.Query()
	target := strings.TrimSpace(q.Get("repo") + q.Get("dir") + q.Get("parent"))
	var longest string
	for _, base := range [][]string{req.Roots, req.Grants} {
		for _, root := range base {
			if rel, err := filepath.Rel(root, target); err == nil && filepath.IsLocal(rel) && len(root) > len(longest) {
				longest = root
			}
		}
	}
	if longest != "" {
		return longest
	}
	return fallback
}

func (w *Window) sendPanel(ctx context.Context, ws *workspace, req panel.Request, u *url.URL, write bool) (panel.Reply, error) {
	if err := ws.check(); err != nil {
		return panel.Reply{}, err
	}
	req.Roots = trustedDirs(req.Roots)
	req.Grants = trustedDirs(req.Grants)
	if !write {
		return w.panel.Request(ctx, req)
	}
	// Match panel.rs. Lock the user scope before the project so mixed
	// installations also exclude standalone writes from other windows.
	if panel.WritesGlobal(u) {
		global, err := lockWorkspace("specrune-global")
		if err != nil {
			return panel.Reply{}, err
		}
		defer global.Close()
	}
	lock, err := lockWorkspace(panelWriterRoot(u, req, w.data))
	if err != nil {
		return panel.Reply{}, err
	}
	reply, err := w.panel.Request(ctx, req)
	var job struct{ RunID string }
	if err == nil && u.Path == "/specrune/project/update" && json.Unmarshal(reply.Result, &job) == nil && job.RunID != "" {
		// Updating the templates returns a log handle while the CLI is still
		// writing. Changing pages must not release the cross-desktop writer.
		go w.watchUpgrade(ctx, lock, req, job.RunID)
	} else {
		lock.Close()
	}
	return reply, err
}

func (w *Window) watchUpgrade(parent context.Context, lock *os.File, req panel.Request, id string) {
	defer lock.Close()
	ctx, cancel := context.WithTimeout(parent, 30*time.Minute)
	defer cancel()
	req.Method, req.Grants = "GET", nil
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	offset := "0"
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			req.Path = "/specrune/project/update-status?runId=" + url.QueryEscape(id) + "&offset=" + offset
			reply, err := w.panel.Request(ctx, req)
			var progress struct {
				Done   *bool
				Offset json.Number
			}
			if err != nil || json.Unmarshal(reply.Result, &progress) != nil || progress.Done == nil || *progress.Done {
				return
			}
			if progress.Offset != "" {
				offset = progress.Offset.String()
			}
		}
	}
}
