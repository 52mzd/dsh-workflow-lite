//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/nsgo-dev/nsgo/core"
)

func (ws *workspace) workflowGuide() (string, error) {
	if err := ws.check(); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(ws.path)
	if err != nil {
		return "", err
	}
	defer root.Close()
	const guide = ".specrune/workflow.md"
	if spec, err := root.Lstat(".specrune"); err != nil || !spec.IsDir() {
		return "", errors.New("请先在「项目管理」中初始化 SpecRune。")
	}
	info, err := root.Lstat(guide)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("未找到可读取的 .specrune/workflow.md。")
	}
	file, err := root.Open(guide)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if st, err := file.Stat(); err != nil || !os.SameFile(st, info) {
		return "", errors.New("工作流指南已变化，请重新打开。")
	}
	data, err := io.ReadAll(io.LimitReader(file, 2<<20+1))
	if err != nil {
		return "", err
	}
	if len(data) > 2<<20 {
		return "", errors.New("工作流指南超过 2 MiB，请在编辑器中打开。")
	}
	return string(data), ws.check()
}

func (w *Window) confirmArchive(raw json.RawMessage, respond answer) {
	var input struct{ Root, Ref, Generation string }
	if json.Unmarshal(raw, &input) != nil || input.Root == "" || input.Generation == "" {
		respond(nil, errTaskGone)
		return
	}
	ws, err := w.panelProject(input.Root)
	if err != nil {
		respond(nil, err)
		return
	}
	id, ok := strings.CutPrefix(input.Ref, ".specrune/tasks/")
	if !ok {
		respond(nil, errTaskGone)
		return
	}
	respond, ok = w.reserveWrite(respond)
	if !ok {
		return
	}
	cx, ctx := w.cx, w.cx.Context()
	go func() {
		task, _, err := ws.readCurrentTask(id, input.Generation, false)
		if err == nil {
			_, err = ws.taskProgram(ctx)
		}
		cx.Post(func() {
			if err != nil {
				respond(nil, err)
				return
			}
			w.askArchive(ws, task, ctx, respond)
		})
	}()
}

func (w *Window) askArchive(ws *workspace, task follow.Entry, ctx context.Context, respond answer) {
	cx := w.cx
	msg := fmt.Sprintf("「%s」将移入按月归档的目录，并解除会话绑定和子任务关联。未取消的任务会标为已完成。不会自动提交 Git。\n\n%s", task.Title, filepath.Join(ws.path, task.Ref))
	cx.ShowAlert(core.AlertConfig{Title: "归档这项任务？", Message: msg, Cancelable: true, Actions: []core.AlertAction{{Label: "取消", Role: core.AlertCancel}, {Label: "归档"}}}, func(index int) {
		if index != 1 {
			respond(false, nil)
			return
		}
		go func() {
			warnings, err := ws.archive(ctx, task)
			cx.Post(func() {
				if len(warnings) != 0 {
					cx.ShowAlert(core.AlertConfig{Title: "SpecRune 归档提示", Message: strings.Join(warnings, "\n")}, nil)
				}
				respond(err == nil, err)
			})
		}()
	})
}

// SpecRune owns the move, branch validation, child links, current-session
// cleanup and task status. Never synthesize a directory move in the UI.
func (ws *workspace) archive(ctx context.Context, task follow.Entry) ([]string, error) {
	lock, err := lockWorkspace(ws.path)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	t, _, err := ws.readCurrentTask(task.ID, task.Generation, false)
	if err != nil {
		return nil, err
	}
	if task.Archived || task.Ref != t.Ref || task.Status != t.Status || task.Title != t.Title {
		return nil, errTaskGone
	}
	if err := ws.checkArchivePaths(t.ID); err != nil {
		return nil, err
	}
	var out struct {
		DirName, ArchivedRef, Month string
		Committed                   bool
		Warnings                    []string
	}
	if err := ws.runSpec(ctx, &out, "task", "archive", "--repo", ".", "--json", "--no-commit", t.Ref); err != nil {
		return nil, err
	}
	if out.DirName != t.ID || out.Committed || filepath.ToSlash(out.ArchivedRef) != ".specrune/tasks/archive/"+out.Month+"/"+t.ID {
		return out.Warnings, errors.New("未能核实 SpecRune 的归档结果，请刷新任务列表。")
	}
	return out.Warnings, nil
}

func (ws *workspace) checkArchivePaths(id string) error {
	project, err := os.OpenRoot(ws.path)
	if err != nil {
		return err
	}
	defer project.Close()
	const archive = ".specrune/tasks/archive"
	// The CLI also writes child metadata, session pointers and its body cache.
	// Do not allow a redirect through an already existing parent or month.
	for _, name := range []string{archive, archive + "/" + time.Now().Format("2006-01"), ".specrune/.runtime", ".specrune/.runtime/sessions", ".specrune/.runtime/tasks", ".specrune/.runtime/tasks/" + id} {
		st, err := project.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !st.IsDir() {
			return fmt.Errorf("无法归档，目录无效或包含链接：%s", name)
		}
	}
	return ws.check()
}
