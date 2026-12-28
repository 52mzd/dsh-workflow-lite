//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/52mzd/dsh-workflow-lite/native/internal/projects"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
)

// The NSGo thread owns the open project and the picker reservations. Workers
// receive only immutable snapshots and never change the active workspace.
type projectState struct {
	openingProject bool
	cancelScan     context.CancelFunc
	cancelTimes    context.CancelFunc
}

const recentKey = "studio.recent"

func (w *Window) recentProjects() []string {
	var recent []string
	if raw, ok := w.cx.Storage().GetItem(recentKey); ok {
		if json.Unmarshal([]byte(raw), &recent) == nil && recent != nil {
			return recent
		}
	} else if root, ok := w.cx.Storage().GetItem("studio.root"); ok && root != "" {
		// Migrate the single-project preference on the next successful open.
		return []string{root}
	}
	return []string{}
}

func (w *Window) lastProject() string {
	if recent := w.recentProjects(); len(recent) != 0 {
		return recent[0]
	}
	return ""
}

func (w *Window) projectCommand(r web.Request, respond answer) bool {
	cx, store := w.cx, projects.New(w.data)
	switch r.Cmd {
	case "recent_projects":
		respond(w.recentProjects(), nil)
	case "project_folders":
		go func() {
			folders, err := store.List()
			cx.Post(func() { respond(folders, err) })
		}()
	case "project_times":
		var a struct{ Field projects.TimeField }
		if json.Unmarshal(r.Args, &a) != nil || (a.Field != projects.Created && a.Field != projects.Modified) {
			respond(nil, errors.New("请选择创建时间或修改时间。"))
			return true
		}
		w.projectTimes(store, a.Field, respond)
	case "cancel_project_times":
		if w.cancelTimes != nil {
			w.cancelTimes()
			w.cancelTimes = nil
		}
		respond(nil, nil)
	case "add_project_folder":
		w.scanProjects(store, "", respond)
	case "cancel_project_scan":
		if w.cancelScan != nil {
			w.cancelScan()
		}
		respond(nil, nil)
	case "choose_project":
		w.selectProject(store, "", respond)
	case "open_project", "refresh_project_folder", "remove_project_folder":
		var a struct{ Root string }
		if json.Unmarshal(r.Args, &a) != nil || a.Root == "" {
			respond(nil, errors.New("请选择项目或项目目录。"))
			return true
		}
		switch r.Cmd {
		case "open_project":
			w.selectProject(store, a.Root, respond)
		case "refresh_project_folder":
			w.scanProjects(store, a.Root, respond)
		case "remove_project_folder":
			ctx := cx.Context()
			go func() {
				err := store.Remove(ctx, a.Root)
				cx.Post(func() { respond(nil, err) })
			}()
		}
	default:
		return false
	}
	return true
}

func (w *Window) projectTimes(store projects.Store, field projects.TimeField, respond answer) {
	if w.cancelTimes != nil {
		w.cancelTimes()
	}
	cx, recent := w.cx, w.recentProjects()
	ctx, cancel := context.WithCancel(cx.Context())
	w.cancelTimes = cancel
	go func() {
		times := store.Times(ctx, recent, field)
		cx.Post(func() {
			// A new request may already own the cancellation handle.
			if err := ctx.Err(); err != nil {
				respond(nil, err)
				return
			}
			w.cancelTimes = nil
			cancel()
			respond(times, nil)
		})
	}()
}

// A nonempty path always came from the renderer. Only a native selection may
// supply a new path for either operation.
func projectPicker(cx *core.Scope, path, title string, write bool, next func(string, error)) {
	if path != "" {
		next(path, nil)
		return
	}
	cx.PickDirectories(core.PickDirectoriesOptions{Title: title, Write: write}, func(dirs []core.Directory, err error) {
		if err != nil || len(dirs) == 0 {
			next("", err)
			return
		}
		next(dirs[0].Path, nil)
	})
}

func (w *Window) scanProjects(store projects.Store, previous string, respond answer) {
	if w.cancelScan != nil {
		respond(nil, errors.New("正在扫描其他目录，请稍后重试。"))
		return
	}
	cx := w.cx
	ctx, cancel := context.WithCancel(cx.Context())
	w.cancelScan = cancel
	finish := func(result any, err error) {
		cancel()
		w.cancelScan = nil
		if errors.Is(err, context.Canceled) {
			err = errors.New("已取消扫描")
		}
		respond(result, err)
	}
	projectPicker(cx, previous, "添加项目目录", false, func(path string, err error) {
		if err != nil || path == "" {
			finish(nil, err)
			return
		}
		go func() {
			folder, err := store.Scan(ctx, path, previous != "")
			cx.Post(func() { finish(folder, err) })
		}()
	})
}

func (w *Window) selectProject(store projects.Store, requested string, respond answer) {
	if w.openingProject || w.executing() || w.launching || w.closing != nil {
		respond(nil, errors.New("请等待当前操作结束后再切换项目。"))
		return
	}
	w.openingProject = true
	cx, current, recent := w.cx, w.ws, w.recentProjects()
	allowed := recent
	if w.monitor != nil && slices.Contains(w.monitor.prefs.Roots, requested) {
		allowed = append(slices.Clone(recent), requested)
	}
	projectPicker(cx, requested, "选择项目工作区", true, func(path string, err error) {
		if err != nil || path == "" {
			w.openingProject = false
			respond(nil, err)
			return
		}
		go func() {
			next, err := prepareProject(store, path, allowed, requested == "")
			cx.Post(func() {
				w.openingProject = false
				if err != nil {
					respond(nil, err)
					return
				}
				if current != w.ws || w.executing() || w.launching || w.closing != nil {
					respond(nil, errors.New("工作区状态已变化，请重新选择。"))
					return
				}
				// One preference write commits both the current path and recency.
				data, err := json.Marshal(promote(recent, next.path))
				if err == nil {
					err = cx.Storage().SetItem(recentKey, string(data))
				}
				if err != nil {
					respond(nil, err)
					return
				}
				// Re-selecting the same workspace must not reset follow caches
				// or invalidate a pending studio_state poll.
				if next.path != current.path || !os.SameFile(current.identity, next.identity) {
					w.run = nil
					next.setHistoryDir(filepath.Join(w.data, "runs"))
					w.useWorkspace(next)
				}
				if w.monitor != nil {
					w.monitor.include(w, []string{next.path}, false)
				}
				respond(next.path, nil)
			})
		}()
	})
}

func promote(recent []string, path string) []string {
	return append([]string{path}, slices.DeleteFunc(recent, func(p string) bool { return p == path })...)
}

func prepareProject(store projects.Store, path string, recent []string, picked bool) (*workspace, error) {
	if !picked && !slices.Contains(recent, path) {
		if err := store.CheckListed(path); err != nil {
			return nil, err
		}
	}
	next, err := openWorkspace(path)
	if err == nil && !picked && next.path != path {
		return nil, errors.New("项目路径已变更，请重新选择。")
	}
	return next, err
}
