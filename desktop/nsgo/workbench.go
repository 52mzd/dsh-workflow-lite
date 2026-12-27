package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

type page int

const (
	loading page = iota
	create
	edit
	monitor
	settings
)

type preferences struct {
	Recent []string
	Tools  map[string]string
}

// Structural changes replace the visible pane. Text edits update only their
// bindings so that an active native input keeps its selection and IME session.
type workbench struct {
	cx              *core.Scope
	api             client
	colors          ui.Colors
	canvas          func()
	openPage        func(string)
	logo            []byte
	viewport        boardViewport
	inspector       bool
	libraryHidden   bool
	sidebarHidden   bool
	root            string
	prefs           preferences
	preferred       string
	entries         []graphEntry
	current         *graph
	selected        int
	page            page
	revision, edits *core.Signal[int]
	busy, dirty     *core.Signal[bool]
	engine          *core.Signal[string]
	runs            []nativeRun
	runID           string
	pollID          int
	completed       uint64
	runVersion      *core.Signal[int]
}

func newWorkbench(cx *core.Scope, api client, canvas func()) *workbench {
	w := &workbench{cx: cx, api: api, colors: ui.ColorsOf(cx), canvas: canvas,
		revision: core.NewSignal(cx, 0), edits: core.NewSignal(cx, 0),
		busy: core.NewSignal(cx, false), dirty: core.NewSignal(cx, false),
		engine: core.NewSignal(cx, "codex"), runVersion: core.NewSignal(cx, 0)}
	cx.OnKey("mod+,", func() { w.navigate(settings) })
	cx.OnKey("mod+s", func() { w.save(nil) })
	cx.OnKey("mod+o", w.pick)
	cx.OnKey("mod+n", func() { w.navigate(create) })
	desktop.OnQuitRequest(cx, w.onQuit)
	w.refresh()
	return w
}

func (w *workbench) refresh() {
	w.busy.Set(true)
	w.api.call("preferences", nil, &w.prefs, func(err error) {
		if w.cx.Disposed() {
			return
		}
		if err != nil {
			w.complete(err)
			w.show(settings)
			return
		}
		w.root = ""
		if len(w.prefs.Recent) > 0 {
			w.root = w.prefs.Recent[0]
		}
		w.api.listGraphs(w.root, func(entries []graphEntry, err error) {
			if w.cx.Disposed() {
				return
			}
			w.entries = entries
			if err != nil || len(entries) == 0 {
				w.complete(err)
				w.show(create)
				return
			}
			// Reopen only workflows that the local service lists as editable.
			for _, entry := range entries {
				if entry.Name == w.preferred {
					w.load(entry.Name)
					return
				}
			}
			w.load(entries[0].Name)
		})
	})
}

func (w *workbench) complete(err error) bool {
	if w.cx.Disposed() {
		return false
	}
	w.busy.Set(false)
	if err != nil {
		w.alert(err)
	}
	return err == nil
}

func (w *workbench) alert(err error) {
	w.cx.ShowAlert(core.AlertConfig{Title: appName, Message: err.Error()}, nil)
}

func (w *workbench) confirm(title, detail, action string, yes func()) {
	w.cx.ShowAlert(core.AlertConfig{Title: title, Message: detail, Cancelable: true, Actions: []core.AlertAction{
		{Label: action}, {Label: "取消", Role: core.AlertCancel},
	}}, func(i int) {
		if i == 0 && !w.cx.Disposed() {
			yes()
		}
	})
}

func (w *workbench) redraw() { w.revision.Update(func(n int) int { return n + 1 }) }
func (w *workbench) show(p page) {
	w.page = p
	w.pollID++
	w.redraw()
	if p == monitor {
		w.fetchRuns(true)
	}
}
func (w *workbench) navigate(p page) { w.save(func() { w.show(p) }) }
func (w *workbench) pick()           { w.openWorkspace("") }
func (w *workbench) openWorkspace(path string) {
	w.save(func() {
		w.busy.Set(true)
		var root string
		cmd := "choose_project"
		var args any
		if path != "" {
			cmd, args = "open_project", map[string]string{"root": path}
		}
		w.api.call(cmd, args, &root, func(err error) {
			if w.complete(err) && root != "" {
				w.root = root
				w.prefs.Recent = append([]string{root}, slices.DeleteFunc(w.prefs.Recent, func(s string) bool { return s == root })...)
				w.runID = ""
				w.show(w.page)
			}
		})
	})
}

func (w *workbench) load(name string) {
	w.busy.Set(true)
	w.api.loadGraph(w.root, name, func(g *graph, err error) {
		if w.complete(err) {
			w.viewport = boardViewport{}
			w.inspector = false
			w.current = g
			w.selected = 0
			w.dirty.Set(false)
			w.show(edit)
		} else if w.page == loading {
			w.show(create)
		}
	})
}

func (w *workbench) createGraph(name string, starter bool) {
	name = strings.TrimSpace(name)
	if name == "" || w.busy.Get() {
		return
	}
	w.busy.Set(true)
	w.api.createGraph(w.root, name, func(g *graph, err error) {
		if !w.complete(err) {
			return
		}
		w.viewport = boardViewport{}
		w.inspector = false
		w.current = g
		w.selected = 0
		w.entries = append([]graphEntry{{Name: g.Name}}, w.entries...)
		w.show(edit)
		if starter {
			for _, step := range reviewSteps {
				if err := g.Append(step.Label, step.Prompt); err != nil {
					w.alert(err)
					return
				}
			}
			w.changed()
			w.save(nil)
		}
	})
}

func (w *workbench) changed() {
	w.dirty.Set(true)
	w.edits.Update(func(n int) int { return n + 1 })
}

// Only continue navigation or launch after the repository accepted the edit.
func (w *workbench) save(next func()) {
	if w.busy.Get() {
		return
	}
	if !w.dirty.Get() {
		if next != nil {
			next()
		}
		return
	}
	w.write(func(ok bool) {
		if ok && next != nil {
			next()
		}
	})
}

func (w *workbench) write(done func(bool)) {
	w.busy.Set(true)
	// An accepted merge can reorder or remove the selected step.
	var selectedID string
	if len(w.current.Steps) > 0 {
		selectedID = w.current.Steps[w.selected].ID
	}
	w.api.saveGraph(w.root, w.current, func(err error) {
		if w.complete(err) {
			w.selected = 0
			for i, step := range w.current.Steps {
				if step.ID == selectedID {
					w.selected = i
					break
				}
			}
			w.inspector = w.inspector && len(w.current.Steps) > 0
			w.dirty.Set(false)
			for i, e := range w.entries {
				if e.Name == w.current.Name {
					w.entries[i].NodeCount = w.current.NodeCount
				}
			}
			w.redraw()
			done(true)
		} else {
			done(false)
		}
	})
}

func (w *workbench) onQuit(q *desktop.QuitRequest) {
	if q.Forced() {
		return
	}
	if w.busy.Get() {
		q.Cancel()
		return
	}
	done := q.Defer()
	prepare := func(ok bool) {
		if !ok {
			done(false)
			return
		}
		if w.api.host.pending == nil {
			done(true)
			return
		}
		w.busy.Set(true)
		var ready bool
		w.api.call("prepare_quit", nil, &ready, func(err error) { done(w.complete(err) && ready) })
	}
	if w.dirty.Get() {
		w.write(prepare)
	} else {
		prepare(true)
	}
}

func (w *workbench) chooseTool(tool string, reset bool) {
	if w.busy.Get() {
		return
	}
	w.busy.Set(true)
	var prefs preferences
	w.api.call("choose_tool", map[string]any{"tool": tool, "reset": reset}, &prefs, func(err error) {
		if w.complete(err) {
			w.prefs = prefs
			w.redraw()
		}
	})
}

func (w *workbench) run() {
	if w.root == "" {
		w.pick()
		return
	}
	w.save(func() {
		g, root, engine := w.current, w.root, w.engine.Get()
		actual, err := g.launchHost(engine)
		if err != nil {
			w.alert(err)
			return
		}
		if w.prefs.Tools[actual] == "" {
			w.alert(fmt.Errorf("未找到 %s。请在「设置」中选择可执行文件。", engineName(actual)))
			return
		}
		w.confirm("执行「"+g.Name+"」？", fmt.Sprintf("将通过 %s 在以下工作区新建会话。执行可能修改项目文件并产生模型费用。\n%s", engineName(actual), root), "执行", func() {
			w.busy.Set(true)
			w.api.launch(root, g, engine, func(id string, err error) {
				if w.complete(err) {
					w.runID = id
					w.show(monitor)
				}
			})
		})
	})
}

func engineName(host string) string {
	if host == "dsh" {
		return "DSH"
	}
	if host == "codex" {
		return "Codex"
	}
	return host
}

// Ignore late replies after switching projects or leaving the monitor.
func (w *workbench) fetchRuns(history bool) {
	if w.root == "" {
		w.runs = nil
		return
	}
	w.pollID++
	id := w.pollID
	var previous *uint64
	if !history {
		previous = &w.completed
	}
	w.api.runs(w.root, previous, func(revision uint64, records []nativeRun, err error) {
		if w.cx.Disposed() || id != w.pollID {
			return
		}
		if err != nil {
			w.alert(err)
			return
		}
		history = history || revision != w.completed
		w.completed = revision
		active := false
		for _, row := range records {
			active = active || row.active()
		}
		if !history {
			seen := make(map[string]bool)
			for _, row := range records {
				seen[row.ID] = true
			}
			for _, old := range w.runs {
				if seen[old.ID] {
					continue
				}
				if old.active() {
					w.fetchRuns(true)
					return
				}
				records = append(records, old)
			}
		}
		w.runs = records
		if active || history {
			w.refreshRuns()
		}
		delay := 2 * time.Second
		if active {
			delay = 750 * time.Millisecond
		}
		w.cx.AfterFunc(delay, func() {
			if !w.cx.Disposed() && id == w.pollID {
				w.fetchRuns(false)
			}
		})
	})
}

func (w *workbench) refreshRuns() {
	w.runVersion.Update(func(n int) int { return n + 1 })
}

func (w *workbench) modify(change func() error, index int) {
	if w.busy.Get() {
		return
	}
	if err := change(); err != nil {
		w.alert(err)
		return
	}
	w.inspector = len(w.current.Steps) > 0
	w.selected = max(0, min(index, len(w.current.Steps)-1))
	w.changed()
	w.redraw()
}

func (w *workbench) reload() {
	if w.busy.Get() {
		return
	}
	if w.current == nil {
		w.refresh()
		return
	}
	load := func() { w.load(w.current.Name) }
	if w.dirty.Get() {
		w.confirm("重新载入工作流？", "将放弃未保存的编辑，重新读取磁盘上的版本。", "重新载入", load)
	} else {
		load()
	}
}

func (w *workbench) selectStep(index int) {
	if w.busy.Get() || index >= len(w.current.Steps) || (index < 0 && !w.inspector) {
		return
	}
	w.inspector = index >= 0
	if w.inspector {
		w.selected = index
	}
	w.redraw()
}

func (w *workbench) toggleLibrary() {
	w.libraryHidden = !w.libraryHidden
	w.redraw()
}

func (w *workbench) toggleSidebar() {
	w.sidebarHidden = !w.sidebarHidden
	w.redraw()
}
