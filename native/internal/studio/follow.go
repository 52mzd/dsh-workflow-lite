package studio

import (
	"cmp"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/canvas"
	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type followState struct {
	requests chan follow.Request
	request  follow.Request
	snapshot *core.Signal[*follow.Snapshot]
	selected *core.Signal[string]
	right    *core.Signal[bool]
	viewport *canvas.State
	board    *core.Signal[string]
}

func (a *app) initFollow() {
	cx := a.cx
	s := &a.live
	s.snapshot = core.NewSignal[*follow.Snapshot](cx, nil)
	s.selected = core.NewSignal(cx, "")
	s.board = core.NewSignal(cx, "")
	s.viewport = &canvas.State{}
	s.right = core.NewSignal(cx, true)
	if !runner.Available() {
		return
	}
	// The worker belongs to the window, not to a particular toolbar button.
	ctx := cx.Context()
	folder := core.NewMemo(cx, func() string { a.revision.Get(); return a.lib.Folder })
	cx.Effect(func() {
		visible := a.page.Get() == "follow"
		if visible && s.requests == nil {
			s.requests = make(chan follow.Request, 1)
			go follow.Watch(ctx, s.requests, func(serial uint64, snapshot *follow.Snapshot) {
				cx.Post(func() {
					if ctx.Err() == nil && serial == s.request.Serial && a.page.GetUntracked() == "follow" {
						cx.Batch(func() { s.apply(snapshot) })
					}
				})
			})
		}
		if s.requests == nil {
			return
		}
		workspace := folder.Get()
		if workspace != s.request.Folder {
			s.request = follow.Request{Folder: workspace, Serial: s.request.Serial}
			s.apply(nil)
		}
		s.enqueue(visible)
	})
}

func (s *followState) enqueue(visible bool) {
	s.request.Serial++
	req := s.request
	if !visible {
		req.Folder = ""
	}
	select {
	case <-s.requests:
	default:
	}
	s.requests <- req
}

func (s *followState) apply(next *follow.Snapshot) {
	key := ""
	if next != nil && next.Doc != nil {
		key = next.Doc.ID
	}
	reset := s.board.GetUntracked() != key
	prev := s.snapshot.GetUntracked()
	if reset {
		s.viewport = &canvas.State{}
		s.board.Set(key)
	}
	if reset || next == nil || next.Doc == nil || next.Doc.Node(s.selected.GetUntracked()) == nil {
		s.selected.Set("")
	}
	s.snapshot.Set(next)
	if next != nil && next.Cursor != "" && (reset || prev == nil || next.Cursor != prev.Cursor) && s.selected.GetUntracked() == "" {
		s.viewport.FocusNode(next.Cursor)
	}
}

func (a *app) openFollow(id string) {
	a.dismiss()
	if a.page.Get() != "follow" {
		a.page.Set("follow")
		return
	}
	task, _ := strings.CutPrefix(id, "task/")
	if id == "follow" {
		task = ""
	}
	a.track(task, "")
}
func (a *app) track(task, session string) {
	s := &a.live
	s.request.Selection.Task, s.request.Selection.Session = task, session
	s.selected.Set("")
	s.enqueue(true)
}

func clientName(host string) string {
	if host == "dsh" {
		return "DSH"
	}
	return "Codex"
}

func taskStatus(t follow.Task) string {
	if t.Archived {
		return "已归档"
	}
	switch t.Status {
	case "completed":
		return "已完成"
	case "planning":
		return "规划中"
	case "in_progress":
		return "进行中"
	}
	return cmp.Or(t.Status, "状态未知")
}

func clientList(data *follow.Snapshot, id string) string {
	hosts := map[string]bool{}
	for _, b := range data.Sessions {
		if b.Task == id {
			hosts[b.Host] = true
		}
	}
	var names []string
	for _, h := range []string{"dsh", "codex"} {
		if hosts[h] {
			names = append(names, clientName(h))
		}
	}
	return strings.Join(names, " · ")
}

func (a *app) taskSections(query string) []ui.SidebarSection {
	data := a.live.snapshot.Get()
	if data == nil {
		return nil
	}
	active := ui.SidebarSection{Title: "项目任务", Collapsible: true}
	archived := ui.SidebarSection{Title: "已归档", Collapsible: true, DefaultClosed: true}
	for _, task := range data.Tasks {
		if !strings.Contains(strings.ToLower(task.Title+" "+task.ID), query) {
			continue
		}
		group := &active
		if task.Archived {
			group = &archived
		}
		icon, tint := lucide.CircleDot, a.colors.Muted
		sub := taskStatus(task)
		if task.Phase == "finish" {
			icon, tint = lucide.CircleCheck, a.colors.Up
		}
		if names := clientList(data, task.Key); names != "" {
			sub += " · " + names
			icon, tint = lucide.Radio, a.colors.Accent
		}
		group.Items = append(group.Items, ui.SidebarItem{ID: "task/" + task.Key, Text: task.Title, Subtitle: sub, Icon: icon, IconTint: tint, TestID: "task-" + task.ID})
	}
	var groups []ui.SidebarSection
	for _, group := range []ui.SidebarSection{active, archived} {
		if len(group.Items) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

func (a *app) followTitle() core.Node {
	return core.Box("flex-1 gap-[1px] justify-center", oneLine(ui.Textf(func() string {
		if d := a.live.snapshot.Get(); d != nil && d.Current != nil {
			return d.Current.Title
		}
		return "SpecRune 任务"
	}, 15, ui.Semibold, a.colors.Text)), oneLine(ui.Textf(func() string {
		d := a.live.snapshot.Get()
		if d == nil || d.Current == nil {
			return "实时跟随 · 只读"
		}
		label := taskStatus(*d.Current)
		if d.Cursor != "" {
			label += " · " + d.Cursor
		}
		if clients := clientList(d, d.Current.Key); clients != "" {
			label += " · " + clients
		}
		return label + " · 只读"
	}, 11, ui.Regular, a.colors.Muted)))
}

func (a *app) followBoard() core.Node {
	s := &a.live
	return core.Dynamic(func(*core.Scope) core.Node {
		if s.board.Get() == "" {
			hint := "选择有 .specrune 目录的项目，即可跟随 DSH 和 Codex。"
			if d := s.snapshot.Get(); d != nil {
				hint = d.Issue
			} else if a.lib.Folder != "" {
				hint = "正在读取项目任务…"
			}
			return core.Box("flex-1 p-5 gap-3 items-center justify-center",
				ui.Icon(lucide.Orbit, 42, a.colors.Accent), a.heading("跟随 SpecRune 任务"), a.caption(hint),
				ui.Button{Text: "选择工作区", TestID: "follow-folder", Icon: lucide.FolderOpen, OnPress: func() { a.chooseFolder(nil) }})
		}
		return canvas.View{
			State: s.viewport, ReadOnly: true,
			Document: func() *workflow.Document {
				if data := s.snapshot.Get(); data != nil {
					return data.Doc
				}
				return nil
			},
			Status: func(id string) string {
				if data := s.snapshot.Get(); data != nil {
					return data.Status[id]
				}
				return ""
			},
			EdgeKind: func(from, to string) string {
				if data := s.snapshot.Get(); data != nil {
					return data.Conditions[workflow.Edge{From: from, To: to}]
				}
				return ""
			},
			Selected: s.selected.Get, OnSelect: func(id string) {
				s.selected.Set(id)
				if id != "" {
					a.showTaskPanel()
				}
			},
		}
	})
}
func (a *app) showTaskPanel() {
	if a.compact.Get() {
		a.modal.Set("follow-panel")
	} else {
		a.live.right.Set(true)
	}
}
