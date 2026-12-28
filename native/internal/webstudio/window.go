//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/52mzd/dsh-workflow-lite/native/internal/follow"
	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/upstream"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const appName = "SpecRune"

// UI state is confined to the NSGo event loop. Workers capture a workspace
// by reference, so a delayed response never gains access to the next folder.
type Window struct {
	monitor    *monitorWindow
	monitorDir string
	tray       *desktop.Tray
	ring       *ringReader
	spring     *springScreen
	splashOpen *core.Signal[bool]
	didSpring  bool
	projectState
	panelState
	tasks           []follow.Entry
	receiptSerial   uint64
	receiptVersions map[string]receiptRevision
	chrome          *core.Signal[chromeState]
	showSearch      func()
	cx              *core.Scope
	view            core.Ref
	actions         *web.Actions
	host            service
	tools           *studioTools
	receipts        receiptObserver
	ws              *workspace
	engine          string
	data            string
	closing         *closeAttempt
	job             *runner.Job
	goalLive        *goalHandoff
	launching       bool
	run             *output
}

type state struct {
	Cached bool         `json:"cached,omitempty"`
	Root   string       `json:"root"`
	Host   string       `json:"host"`
	Tasks  []studioTask `json:"tasks"`
	Run    *output      `json:"run,omitempty"`
}

type studioTask struct {
	follow.Entry
	ReceiptRevision uint64 `json:"receiptRevision,omitempty"`
}

type receiptRevision struct {
	version string
	serial  uint64
}

// The header names only one client. Invalidate a mixed graph when any
// contributor changes, without exposing its identity or fingerprint.
// Keep revisions only for active sources from the last studio snapshot.
func (w *Window) studioTasks(entries []follow.Entry) []studioTask {
	rows := make([]studioTask, len(entries))
	next := make(map[string]receiptRevision)
	for i, e := range entries {
		rows[i].Entry = e
		if e.ReceiptVersion == "" {
			continue
		}
		rev := w.receiptVersions[e.Generation]
		if rev.version != e.ReceiptVersion {
			w.receiptSerial++
			rev = receiptRevision{version: e.ReceiptVersion, serial: w.receiptSerial}
		}
		next[e.Generation] = rev
		rows[i].ReceiptRevision = rev.serial
	}
	w.receiptVersions = next
	return rows
}

func (w *Window) Root(cx *core.Scope) core.Node {
	cx.SetLocale("zh-Hans")
	cx.SetTitle(appName)
	p, err := locations()
	if err != nil {
		return loadError(err)
	}
	if err := prepareWebViews(cx.Env().OS()); err == nil {
		w.monitorDir = filepath.Join(filepath.Dir(p.ui), "monitor")
	} else {
		fmt.Fprintln(os.Stderr, "桌面监控无法启用透明 WebView2，使用原生绘制。", err)
	}
	w.prepareLauncher(cx)
	// Give the editor a sibling scope. Installing its WebView policy on
	// the root would also revoke the monitor's native click-through access.
	editor := core.Func(func(editor *core.Scope) core.Node {
		v, err := w.mount(editor, p)
		if err != nil {
			return loadError(err)
		}
		w.startLauncher(p)
		// NewTray needs the native owner, outside the editor's LocalAccess.
		cx.Run(func() { w.bindTray(cx) })
		return w.shell(editor, v)
	})
	if core.App().Development {
		return editor
	}
	// Mount after the editor, in a sibling scope. Only this native layer
	// needs to read the bundled movie outside the WebView's asset root.
	return core.Group{editor, core.Func(func(cx *core.Scope) core.Node { return w.springSplash(cx, p) })}
}

func loadError(err error) core.Node {
	return core.Text{Class: "p-6", Content: "无法加载 " + appName + "。" + err.Error()}
}

func (w *Window) mount(cx *core.Scope, p paths) (core.WebView, error) {
	dir, err := os.OpenRoot(p.ui)
	if err != nil {
		return core.WebView{}, err
	}
	cx.Cleanup(func() { dir.Close() })
	cx.ProvideAccess(web.LocalAccess{})
	if err := cx.ServeSchemeRequest("workflow", web.Assets(dir.FS())); err != nil {
		return core.WebView{}, err
	}
	h, err := upstream.Start(p.node, p.script, p.data)
	if err != nil {
		return core.WebView{}, err
	}
	w.host, w.data, w.cx, w.actions = h, p.data, cx, web.NewActions(cx)
	w.panel = panel.New(p.node, filepath.Join(filepath.Dir(p.ui), "panel", "host.mjs"), p.data)
	w.tools = newStudioTools(p)
	w.receipts = w.tools.receiptReader()
	w.ws = &workspace{}
	if path := w.lastProject(); path != "" {
		if ws, err := openWorkspace(path); err == nil && ws.path == path {
			w.useWorkspace(ws)
		}
	}
	w.ws.setHistoryDir(filepath.Join(w.data, "runs"))
	w.engine = "codex"
	if v, _ := cx.Storage().GetItem("studio.engine"); v == "dsh" {
		w.engine = v
	}
	desktop.OnQuitRequest(cx, w.onQuit)
	return core.WebView{
		Ref: &w.view, Source: core.WebSrc(web.StartPage), StyleFunc: func() core.Style { return editorStyle(cx) },
		MessageOrigins: []string{web.Origin},
		Subresources:   &core.WebSubresources{Schemes: []string{"workflow", "data", "blob"}},
		OnMessage:      w.receive, OnError: func(err error) {
			cx.ShowAlert(core.AlertConfig{Title: "画布加载失败", Message: err.Error()}, nil)
		},
	}, nil
}

func (w *Window) Close() {
	w.monitor.stop()
	w.stopRing()
	if w.ws != nil {
		w.ws.goals.reset()
	}
	if w.ws != nil && w.ws.stop != nil {
		w.ws.stop()
	}
	if w.receipts != nil {
		w.receipts.Close()
	}
	if h := w.goalLive; h != nil {
		h.stop()
		<-h.done
	}
	if w.job != nil {
		w.job.Cancel()
		<-w.job.Done()
	}
	if w.panel != nil {
		w.panel.Close()
	}
	if w.host != nil {
		w.host.Close()
	}
}

type answer func(any, error)
type response struct {
	ID     string `json:"id"`
	Result any    `json:"result"`
	Error  string `json:"error,omitempty"`
}

func (w *Window) receive(raw string) {
	var msg web.Request
	if json.Unmarshal([]byte(raw), &msg) != nil || msg.ID == "" {
		return
	}
	respond := func(result any, err error) {
		reply := response{ID: msg.ID, Result: result}
		if err != nil {
			reply.Error = err.Error()
		}
		data, err := json.Marshal(reply)
		if err == nil {
			w.view.PostMessage(string(data))
		}
	}
	w.handle(msg, respond)
}

func (w *Window) handle(r web.Request, respond answer) {
	if w.panelCommand(r, respond) || w.dshPluginCommand(r, respond) ||
		w.projectCommand(r, respond) || w.clientCommand(r, respond) || w.executionCommand(r, respond) {
		return
	}
	ws, cx := w.ws, w.cx
	switch r.Cmd {
	case "studio_monitor":
		w.showLauncher()
		respond(true, nil)
	case "studio_search":
		w.showSearch()
		respond(true, nil)
	case "studio_goal":
		w.queryGoal(r.Args, respond)
	case "studio_goal_action":
		w.actGoal(r.Args, openGoalTicket, respond)
	case "studio_goal_release":
		respond(w.ws.releaseGoal(r.Args), nil)
	case "studio_ring":
		w.readRing(r.Args, respond)
	case "studio_chrome":
		var state chromeState
		if json.Unmarshal(r.Args, &state) != nil || state.Root != ws.path || w.chrome == nil {
			respond(false, nil)
			return
		}
		w.chrome.Set(state)
		if w.spring != nil {
			w.spring.hasChrome = true
		}
		respond(true, nil)
	case "studio_state":
		var cursor struct {
			ID       string
			Revision uint64
		}
		_ = json.Unmarshal(r.Args, &cursor)
		s := state{Root: ws.path, Host: w.engine}
		go func() {
			rows, err := ws.entries()
			cx.Post(func() {
				if ws != w.ws {
					respond(nil, errors.New("工作区已切换。"))
					return
				}
				w.tasks = rows
				s.Tasks = w.studioTasks(rows)
				// The renderer already owns this immutable snapshot. Avoid
				// serializing every previous stage on every task list refresh.
				if w.run != nil && cursor.Revision != 0 && w.run.ID == cursor.ID && w.run.Revision == cursor.Revision {
					s.Cached = true
				} else {
					s.Run = w.run
				}
				respond(s, err)
			})
		}()
	case "workflow_request":
		req, err := ws.rpc(r.Args)
		if err != nil {
			respond(nil, err)
			return
		}
		ctx := cx.Context()
		go func() {
			result, err := ws.request(ctx, w.host, req)
			cx.Post(func() {
				if ws != w.ws {
					respond(nil, errors.New("工作区已切换，请重试。"))
					return
				}
				respond(result, err)
			})
		}()
	case "set_host":
		if w.executing() || w.launching {
			respond(nil, errors.New("请在执行结束后切换客户端。"))
			return
		}
		var a struct{ Host string }
		if json.Unmarshal(r.Args, &a) != nil || (a.Host != "codex" && a.Host != "dsh") {
			respond(nil, errors.New("未知客户端。"))
			return
		}
		if err := cx.Storage().SetItem("studio.engine", a.Host); err != nil {
			respond(nil, err)
			return
		}
		w.engine = a.Host
		respond(true, nil)
	case "studio_launch":
		w.launch(r.Args, respond)
	case "studio_stop":
		var a struct{ ID string }
		if json.Unmarshal(r.Args, &a) != nil || a.ID == "" || w.job == nil || w.job.ID() != a.ID {
			respond(nil, errors.New("运行已结束或切换，请刷新记录。"))
			return
		}
		w.job.Cancel()
		respond(true, nil)
	case "workflow_close_result":
		w.acknowledge(r.Args, respond)
	case "workflow_save":
		var save struct {
			Name string
			Data []byte
		}
		if json.Unmarshal(r.Args, &save) != nil || save.Name == "" || filepath.Base(save.Name) != save.Name {
			respond(nil, errors.New("无效的导出文件。"))
			return
		}
		cx.SaveFile(core.SaveOptions{Name: save.Name, Data: save.Data}, func(ok bool, path string, err error) {
			if !ok {
				respond(nil, err)
				return
			}
			respond(path, err)
		})
	case "workflow_file":
		w.file(r.Args, respond)
	case "open_external", "pick_import", "read_import":
		w.actions.Handle(r, func(value json.RawMessage, reason string) {
			if reason != "" {
				respond(nil, errors.New(reason))
				return
			}
			respond(value, nil)
		})
	default:
		respond(nil, fmt.Errorf("不支持的窗口命令 %q", r.Cmd))
	}
}

func (w *Window) file(raw json.RawMessage, respond answer) {
	var a struct{ Action, Path string }
	if json.Unmarshal(raw, &a) != nil || w.ws.path == "" || (a.Action != "open" && a.Action != "reveal") {
		respond(nil, errors.New("无法打开该文件。"))
		return
	}
	if !filepath.IsAbs(a.Path) {
		a.Path = filepath.Join(w.ws.path, a.Path)
	}
	file, err := filepath.EvalSymlinks(a.Path)
	rel, relErr := filepath.Rel(w.ws.path, file)
	if err != nil || relErr != nil || !filepath.IsLocal(rel) || w.ws.check() != nil {
		respond(nil, errors.New("文件不可用或不在当前工作区。"))
		return
	}
	if a.Action == "reveal" {
		desktop.RevealFile(w.cx, file, func(err error) { respond(err == nil, err) })
		return
	}
	w.cx.ShowAlert(core.AlertConfig{Title: "使用系统默认程序打开文件？", Message: file, Cancelable: true, Actions: []core.AlertAction{{Label: "打开"}, {Label: "取消", Role: core.AlertCancel}}}, func(i int) {
		if i != 0 {
			respond(false, nil)
			return
		}
		w.cx.OpenFile(core.SharedFile{Path: file}, func(ok bool, err error) { respond(ok, err) })
	})
}
