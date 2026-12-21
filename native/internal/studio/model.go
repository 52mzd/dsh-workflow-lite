package studio

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/canvas"
	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

type session struct {
	viewport canvas.State
	history  workflow.History
}

type app struct {
	cx       *core.Scope
	colors   ui.Colors
	toasts   *ui.Toaster
	store    storage
	lib      library
	sessions map[string]*session
	current  *session
	runs     runState
	live     followState

	page, modal, selected, identity *core.Signal[string]
	revision, catalog               *core.Signal[int]
	dirty, failed, sidebar, right   *core.Signal[bool]
	compact                         *core.Memo[bool]
	lastEdit                        string
	lastKey                         time.Time
	cancelSave                      func() bool
}

func newApp(cx *core.Scope, store storage, l library) *app {
	a := &app{
		cx: cx, colors: ui.ColorsOf(cx), toasts: ui.NewToaster(cx), store: store, lib: l, sessions: map[string]*session{},
		page: core.NewSignal(cx, "editor"), modal: core.NewSignal(cx, ""), selected: core.NewSignal(cx, ""), identity: core.NewSignal(cx, l.Current),
		revision: core.NewSignal(cx, 0), catalog: core.NewSignal(cx, 0), dirty: core.NewSignal(cx, false),
		failed:  core.NewSignal(cx, false),
		sidebar: core.NewSignal(cx, true), right: core.NewSignal(cx, true),
		compact: core.NewMemo(cx, func() bool { return cx.Env().Window().Width < 960 }),
	}
	a.current = &session{}
	a.sessions[l.Current] = a.current
	a.initFollow()
	cx.Effect(func() {
		if cx.Env().Lifecycle() == core.LifecycleBackground {
			a.save(false)
		}
	})
	cx.Cleanup(func() {
		if a.dirty.GetUntracked() {
			_ = a.lib.save(a.store)
		}
	})
	return a
}

func (a *app) notify(message string) {
	a.toasts.Show(ui.ToastContent{Title: message, Duration: 2400 * time.Millisecond})
}
func (a *app) problem(err error) {
	if err != nil {
		a.cx.ShowAlert(core.AlertConfig{Title: "Workflow Lite", Message: err.Error()}, nil)
	}
}

func (a *app) doc() *workflow.Document { a.revision.Get(); return a.lib.doc() }

func bump(s *core.Signal[int]) { s.Update(func(i int) int { return i + 1 }) }

func (a *app) changed() {
	bump(a.revision)
	a.dirty.Set(true)
	if a.cancelSave != nil {
		a.cancelSave()
	}
	// Own the debounce at the window level, not on the transient field
	// that triggered the edit. Selecting another node can destroy that field.
	a.cx.Run(func() {
		a.cancelSave = a.cx.AfterFunc(380*time.Millisecond, func() { a.save(false) })
	})
}

func (a *app) flush() bool {
	return a.save(true)
}

func (a *app) save(explicit bool) bool {
	if !a.dirty.GetUntracked() {
		return true
	}
	if err := a.lib.save(a.store); err != nil {
		if explicit || !a.failed.GetUntracked() {
			a.problem(err)
		}
		a.failed.Set(true)
		return false
	}
	a.failed.Set(false)
	a.dirty.Set(false)
	return true
}

func (a *app) quitting(q *desktop.QuitRequest) {
	if q.Forced() {
		return
	}
	if !a.flush() {
		q.Cancel()
		return
	}
	if job := a.activeJob(); job != nil {
		done := q.Defer()
		a.cx.ShowAlert(core.AlertConfig{Title: "停止运行并退出？", Message: "退出会中断正在执行的步骤。", Cancelable: true, Actions: []core.AlertAction{
			{Label: "继续运行", Role: core.AlertCancel}, {Label: "停止并退出", Role: core.AlertDestructive},
		}}, func(i int) {
			if i != 1 {
				done(false)
				return
			}
			job.Cancel()
			go func() { <-job.Done(); a.cx.Post(func() { done(true) }) }()
		})
	}
}

// Viewport and undo history follow a document without entering its JSON.
func (a *app) open(id string) {
	if id != a.identity.GetUntracked() {
		a.lastEdit = ""
		a.selected.Set("")
		a.lib.Current = id
		if a.sessions[id] == nil {
			a.sessions[id] = &session{}
		}
		a.current = a.sessions[id]
		a.identity.Set(id)
		bump(a.revision)
		if a.dirty.GetUntracked() {
			a.flush()
		}
	}
	a.page.Set("editor")
	a.modal.Set("")
}

// Prepare additions and removals in a separate slice. A failed import
// (e.g. quota exhausted) must leave the current editor and undo stack intact.
func (a *app) replaceLibrary(next library) bool {
	if err := next.save(a.store); err != nil {
		a.problem(err)
		return false
	}
	a.lib = next
	a.dirty.Set(false)
	a.failed.Set(false)
	bump(a.catalog)
	a.open(next.Current)
	return true
}

func (a *app) insert(d workflow.Document) bool {
	next := a.lib
	next.insert(d)
	if !a.replaceLibrary(next) {
		return false
	}
	a.right.Set(true)
	return true
}

func (a *app) rename(name string) {
	d := a.lib.doc()
	if d == nil || name == d.Name {
		return
	}
	name = a.lib.freeName(name, d.ID)
	a.edit("", func(d *workflow.Document) { d.Name = name })
	bump(a.catalog)
}

func (a *app) removeDocument() {
	d := a.lib.doc()
	if d == nil {
		return
	}
	id := d.ID
	a.cx.ShowAlert(core.AlertConfig{Title: "删除「" + d.Name + "」？", Message: "本机的工作流会被移除，已有运行记录会保留。", Cancelable: true, Actions: []core.AlertAction{
		{Label: "取消", Role: core.AlertCancel}, {Label: "删除工作流", Role: core.AlertDestructive},
	}}, func(index int) {
		if index != 1 || id != a.lib.Current {
			return
		}
		next := a.lib
		next.Documents = slices.DeleteFunc(slices.Clone(next.Documents), func(d workflow.Document) bool { return d.ID == id })
		next.Current = ""
		if len(next.Documents) > 0 {
			next.Current = next.Documents[0].ID
		}
		if a.replaceLibrary(next) {
			delete(a.sessions, id)
		}
	})
}

// A drag is one edit. Coalesce keystrokes in the same field until a pause
// or a change of focus so undo doesn't walk back through individual runes.
func (a *app) edit(key string, apply func(*workflow.Document)) {
	d := a.lib.doc()
	if d == nil {
		return
	}
	if key == "" || key != a.lastEdit || time.Since(a.lastKey) > time.Second {
		a.current.history.Push(*d)
	}
	a.lastEdit, a.lastKey = key, time.Now()
	apply(d)
	a.changed()
}

func (a *app) restore(redo bool) {
	d := a.lib.doc()
	if d == nil || a.page.Get() != "editor" || a.modal.Get() != "" {
		return
	}
	h := &a.current.history
	fn := h.Undo
	if redo {
		fn = h.Redo
	}
	if fn(d) {
		a.lastEdit = ""
		d.Name = a.lib.freeName(d.Name, d.ID)
		if d.Node(a.selected.Get()) == nil {
			a.selected.Set("")
		}
		a.changed()
		bump(a.catalog)
	}
}

func (a *app) selectNode(id string) {
	a.lastEdit = ""
	a.selected.Set(id)
	if id != "" {
		a.showRight()
	}
}

func (a *app) showRight() {
	if a.compact.Get() {
		a.modal.Set("panel")
	} else {
		a.right.Set(true)
	}
}

func (a *app) deleteNode() {
	if a.page.Get() != "editor" {
		return
	}
	if a.current.viewport.DisconnectSelected() {
		return
	}
	id := a.selected.Get()
	if id == "" {
		return
	}
	a.edit("", func(d *workflow.Document) { d.Remove(id) })
	a.selected.Set("")
}

func (a *app) connect(from, to string) {
	d := a.lib.doc()
	if d == nil {
		return
	}
	next := d.Clone()
	if err := next.Connect(from, to); err != nil {
		a.problem(err)
		return
	}
	a.edit("", func(d *workflow.Document) { *d = next })
}

func (a *app) disconnect(from, to string) {
	a.edit("", func(d *workflow.Document) { d.Disconnect(from, to) })
}

func (a *app) board() core.Node {
	a.identity.Get()
	if a.lib.doc() == nil {
		return a.emptyLibrary()
	}
	return canvas.View{State: &a.current.viewport, Document: a.doc, Selected: a.selected.Get, OnSelect: a.selectNode,
		OnMove: func(id string, x, y float64) {
			a.edit("", func(d *workflow.Document) {
				if n := d.Node(id); n != nil {
					n.X = x
					n.Y = y
				}
			})
		},
		OnConnect: a.connect, OnDisconnect: a.disconnect, OnDrop: a.add,
	}
}

func (a *app) chooseFolder(done func()) {
	a.cx.PickDirectories(core.PickDirectoriesOptions{Title: "选择项目工作区"}, func(dirs []core.Directory, err error) {
		if err != nil {
			a.problem(err)
			return
		}
		if len(dirs) == 0 {
			return
		}
		if strings.TrimSpace(dirs[0].Path) == "" {
			a.problem(errors.New("此平台不能提供本机目录。"))
			return
		}
		a.lib.Folder = dirs[0].Path
		a.changed()
		if done != nil {
			done()
		}
	})
}
