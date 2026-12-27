//go:build darwin && integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// Run AppKit on the main thread in a fresh process with a private home. Neither
// the WebView store nor the native host should see the developer's workflows.
func TestMain(m *testing.M) {
	if dir := os.Getenv("WL_NSGO_TEST_HOME"); dir != "" {
		if err := exerciseEditor(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestMacEditor(t *testing.T) {
	for _, action := range []string{"close", "quit", "back"} {
		t.Run(action, func(t *testing.T) { checkEditor(t, action) })
	}
}

func checkEditor(t *testing.T, action string) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Orbital"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = []string{"WL_NSGO_TEST_HOME=" + dir, "WL_NSGO_EXIT=" + action, "HOME=" + dir, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + dir}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(out) > 0 {
		t.Logf("%s", out)
	}
	graph, err := os.ReadFile(filepath.Join(dir, "data", "workflows", "workflows", "NSGo验收.json"))
	var doc struct{ Nodes []json.RawMessage }
	if err != nil || json.Unmarshal(graph, &doc) != nil || len(doc.Nodes) != 18 {
		t.Fatalf("未保存完整的任务流 %v (%d 张卡片)", err, len(doc.Nodes))
	}
}

func exerciseEditor(dir string) error {
	p, err := locations()
	if err != nil {
		return err
	}
	p.project = filepath.Join(dir, "Orbital")
	p.data = filepath.Join(dir, "data")
	p.locks = filepath.Join(dir, "locks")
	app := &application{paths: p}
	var verified, closed bool
	var failure error
	nsgo.Run(func(cx *core.Scope) core.Node {
		if err := app.start(cx); err != nil {
			failure = err
			cx.Quit()
			return core.Text{}
		}
		web, err := app.editor(cx)
		fail := func(err error) { failure = err; cx.Quit() }
		if err != nil {
			fail(err)
			return core.Text{}
		}
		web.Incognito = true
		web.OnError = fail
		web.InjectedJavaScriptBeforeContent = `window.problems=[];
			addEventListener("error", e=>problems.push(e.message || e.target.src || e.target.href),true);
			addEventListener("unhandledrejection", e=>problems.push(String(e.reason)));
			addEventListener("securitypolicyviolation", e=>problems.push(e.violatedDirective+" "+e.blockedURI))`
		web.InjectedJavaScript = `(async()=>{
				const wait = async check => {
					for(let i=0;i<100;i++){
						const value=check()
						if(value)return value
						await new Promise(resolve=>setTimeout(resolve,80))
					}
					throw Error(check+" "+JSON.stringify(problems)+" "+[el("rename")?.value,el("switcher")?.textContent,document.body.innerText.slice(-250)])
				}
				const el = id=>document.querySelector('[data-testid="wl-'+id+'"]')
				if(!localStorage.getItem("nsgo-test")){
					(await wait(()=>el("welcome-new"))).click()
					const input=await wait(()=>el("rename"))
					input.focus(); input.value="NSGo验收"
					el("edit-confirm").click()
					await wait(()=>!el("rename") && document.body.textContent.includes("NSGo验收"))
					localStorage.setItem("nsgo-test","reload")
					return "reload"
				}
				await wait(()=>el("switcher")?.textContent.includes("NSGo验收") && el("lib-preset-scan"))
				const menu = await wait(()=>el("starter"))
				menu.click()
				const example = await wait(()=>el("starter-tasks"))
				example.click()
				await wait(()=>document.querySelectorAll(".react-flow__node").length===18)
				return "ready"
			})().then(value=>nsgo.postMessage("test:"+value),err=>nsgo.postMessage("test:"+err))`
		handle := web.OnMessage
		web.OnMessage = func(data string) {
			if result, ok := strings.CutPrefix(data, "test:"); ok {
				switch result {
				case "reload":
					app.view.Reload()
				case "ready":
					verified = true
					switch os.Getenv("WL_NSGO_EXIT") {
					case "close":
						desktop.CloseWindow(cx)
					case "back":
						app.bridge.leave(cx, func() {
							if app.bridge.location.Workflow != "NSGo验收" {
								fail(fmt.Errorf("画布返回的工作流不正确 %q", app.bridge.location.Workflow))
								return
							}
							cx.Quit()
						})
					default:
						desktop.RequestQuit(cx)
					}
				default:
					fail(fmt.Errorf("unexpected result %s", result))
				}
				return
			}
			var msg webRequest
			if json.Unmarshal([]byte(data), &msg) == nil && msg.Cmd == "workflow_close_result" {
				var ack struct{ Saved bool }
				closed = json.Unmarshal(msg.Args, &ack) == nil && ack.Saved
			}
			handle(data)
		}
		cx.AfterFunc(32*time.Second, func() { fail(fmt.Errorf("等待画布或退出超时 verified=%t closed=%t", verified, closed)) })
		return web
	}, nsgo.WindowSize(1320, 840), nsgo.InstanceKey(dir))
	if h := app.bridge.host; h != nil {
		h.close()
	}
	if failure != nil {
		return failure
	}
	if !verified || !closed {
		return fmt.Errorf("未收到重载或保存确认")
	}
	return nil
}
