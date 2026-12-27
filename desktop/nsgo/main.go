package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	webui "github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const appName = "SpecRune"

type paths struct {
	host, resources, data, locks, project string
}

func locations() (paths, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return paths{}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return paths{}, err
	}
	dir := filepath.Dir(exe)
	p := paths{
		host:      filepath.Join(dir, "wl-host"),
		resources: filepath.Join(dir, "..", "Resources"),
		data:      filepath.Join(config, "app.workflowlite.nsgo"),
		locks:     filepath.Join(config, "app.workflowlite.desktop"),
	}
	if core.App().Development {
		// go run . from desktop/nsgo uses its own host build directory.
		p.resources, err = filepath.Abs("..")
		if err != nil {
			return paths{}, err
		}
		p.host = filepath.Join(p.resources, "src-tauri", "target", "nsgo", "debug", "workflow-lite")
	}
	if len(os.Args) > 1 && filepath.IsAbs(os.Args[1]) {
		p.project = os.Args[1]
	}
	return p, nil
}

type application struct {
	paths  paths
	bridge bridge
	view   core.Ref
}

func (a *application) start(cx *core.Scope) error {
	p := a.paths
	args := []string{p.data, p.resources, p.locks}
	if p.project != "" {
		args = append(args, p.project)
	}
	h, err := startHost(exec.Command(p.host, args...), cx.Post, nativeDialogs(cx))
	if err != nil {
		return err
	}
	a.bridge.host = h
	return nil
}

func (a *application) root(cx *core.Scope) core.Node {
	cx.SetTitle(appName)
	if err := a.start(cx); err != nil {
		return core.Text{Class: "p-6", Content: fmt.Sprintf("无法启动 %s。请检查应用是否完整。\n%v", appName, err)}
	}
	// Keep a single host for the lifetime of the window. Only the optional
	// full editor mounts a WebView, and only one editor ever owns the draft.
	logo, _ := os.ReadFile(filepath.Join(a.paths.resources, "src-tauri", "icons", "128x128.png"))
	canvas := core.NewSignal(cx, false)
	target := &a.bridge.location
	return core.Show{When: canvas.Get, Else: func(scope *core.Scope) core.Node {
		var w *workbench
		open := func(page string) {
			target.Page, target.Workflow, target.Host = page, "", w.engine.Get()
			if w.current != nil && w.page == edit {
				target.Workflow = w.current.Name
			}
			canvas.Set(true)
		}
		w = newWorkbench(scope, client{a.bridge.host}, func() { open("studio") })
		w.logo, w.openPage, w.preferred = logo, open, target.Workflow
		if target.Host != "" {
			w.engine.Set(target.Host)
		}
		return w.view()
	}, Then: func(scope *core.Scope) core.Node {
		web, err := a.editor(scope)
		// Only pass navigation hints to the embedded editor. It obtains data and
		// workspace access via the same host as the native workbench.
		hints, _ := json.Marshal(target)
		web.InjectedJavaScriptBeforeContent = "window.workflowEntry = " + string(hints)
		back := func() { canvas.Set(false) }
		if err != nil {
			return core.Box("p-8 gap-4", core.Text{Content: err.Error()}, ui.Button{Text: "返回工作台", OnPress: back})
		}
		button := ui.Button{Text: "返回工作台", Icon: lucide.ArrowLeft, Variant: ui.ButtonGhost, OnPress: func() {
			a.bridge.leave(scope, back)
		}}
		return core.Box("flex-1", core.Box("flex-row items-center px-3 py-1", button), web)
	}}
}

func (a *application) editor(cx *core.Scope) (core.WebView, error) {
	p := a.paths
	dist, err := os.OpenRoot(filepath.Join(p.resources, "dist"))
	if err != nil {
		return core.WebView{}, err
	}
	cx.Cleanup(func() { dist.Close() })
	if _, err := dist.Stat("index.html"); err != nil {
		return core.WebView{}, err
	}
	cx.ProvideAccess(webui.LocalAccess{})
	if err := cx.ServeSchemeRequest("workflow", webui.Assets(dist.FS())); err != nil {
		return core.WebView{}, err
	}

	a.bridge.web = webui.NewActions(cx)
	a.bridge.post = a.view.PostMessage
	desktop.OnQuitRequest(cx, func(q *desktop.QuitRequest) { a.bridge.onQuit(cx, q) })
	return core.WebView{
		Source: core.WebSrc(webui.StartPage), Ref: &a.view, Style: core.Style{FlexGrow: 1},
		MessageOrigins: []string{webui.Origin},
		Subresources:   &core.WebSubresources{Schemes: []string{"workflow", "data", "blob"}},
		OnMessage:      a.bridge.message,
		OnError: func(err error) {
			log.Print(err)
			cx.ShowAlert(core.AlertConfig{Title: "无法加载工作流界面", Message: err.Error()}, nil)
		},
	}, nil
}

func main() {
	p, err := locations()
	if err != nil {
		log.Fatal(err)
	}
	app := &application{paths: p}
	nsgo.Run(app.root, nsgo.WindowSize(1250, 790), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 940, MinHeight: 640}))
	if h := app.bridge.host; h != nil {
		h.close()
	}
}
