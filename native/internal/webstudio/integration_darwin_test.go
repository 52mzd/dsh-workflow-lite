//go:build darwin && !ios && integration

package webstudio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// AppKit needs the main thread. Start an isolated copy of this test binary
// with its own application identity, WebKit store, project and workflow data.
func TestMain(m *testing.M) {
	if home := os.Getenv("WL_STUDIO_TEST_HOME"); home != "" {
		if err := runWKTest(home); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// Run make studio before go test -tags=integration ./internal/webstudio.
func TestWKWebViewEditor(t *testing.T) {
	home := launchWKTest(t, "editor")
	data, err := os.ReadFile(filepath.Join(home, "data", "workflows", "NSGo验收.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Nodes []json.RawMessage }
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Nodes) != 18 {
		t.Fatalf("原版工作流只保存了 %d 张卡片，应为 18 张", len(doc.Nodes))
	}
}

func wkScenarioTimeout(scenario string) time.Duration {
	if scenario == "follow" {
		// Several independent Codex and DSH polls plus two checks that the
		// graph stays pinned can exceed 35s even when every step is timely.
		return 55 * time.Second
	}
	return 35 * time.Second
}

func launchWKTest(t *testing.T, scenario string) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), wkScenarioTimeout(scenario)+10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable)
	cmd.Env = []string{
		"WL_STUDIO_TEST_SCENARIO=" + scenario,
		"CODEX_HOME=" + filepath.Join(home, ".codex"), "DSH_HOME=" + filepath.Join(home, ".dsh"),
		"WL_STUDIO_TEST_HOME=" + home, "HOME=" + home, "CFFIXED_USER_HOME=" + home,
		"TMPDIR=" + home, "PATH=" + os.Getenv("PATH"),
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("WKWebView: %v\n%s", err, out)
	}
	return home
}

func runWKTest(home string) error {
	node, err := exec.LookPath("node")
	if err != nil {
		return err
	}
	assets, err := filepath.Abs("../../.studio")
	if err != nil {
		return err
	}
	p := paths{
		node: node, script: filepath.Join(assets, "runtime", "workflow.mjs"),
		ui: filepath.Join(assets, "ui"), data: filepath.Join(home, "data"),
	}
	project := filepath.Join(home, "Project")
	if err := os.Mkdir(project, 0700); err != nil {
		return err
	}
	scenario := os.Getenv("WL_STUDIO_TEST_SCENARIO")
	if scenario == "ring-live" || scenario == "ring-history" {
		if err := seedRingLive(home, project); err != nil {
			return err
		}
	}
	if scenario == "ring-history" {
		if err := seedRingHistory(project); err != nil {
			return err
		}
	}
	if scenario == "ring" || scenario == "follow" || scenario == "switcher" || scenario == "project" || scenario == "relay" || scenario == "sessions" {
		if err := seedFollow(home, project); err != nil {
			return err
		}
	}
	if scenario == "archive-follow" {
		if err := seedArchiveFollow(home, project); err != nil {
			return err
		}
	}
	ws, err := openWorkspace(project)
	if err != nil {
		return err
	}
	if scenario == "sessions" {
		if err := seedSessionRecord(home, p.data, ws); err != nil {
			return err
		}
	}
	if scenario == "launcher" {
		if err := seedFollow(home, filepath.Join(home, "Other")); err != nil {
			return err
		}
	}
	w := &Window{}
	var verified, saved bool
	var failure error
	nsgo.Run(func(cx *core.Scope) core.Node {
		fail := func(err error) { failure = err; cx.Quit() }
		cx.SetTitle(appName + " · WKWebView 集成测试")
		if scenario == "launcher" {
			w.prepareLauncher(cx)
		}
		if scenario == "appearance" {
			if err := cx.Storage().SetItem(legacySkinKey, "astral"); err != nil {
				fail(err)
				return core.Text{}
			}
		}
		v, err := w.mount(cx, p)
		if err != nil {
			fail(err)
			return core.Text{}
		}
		w.ws = ws
		if scenario == "project" || scenario == "ring" {
			if err := seedProjectPanel(cx, ws.path); err != nil {
				fail(err)
				return core.Text{}
			}
		}
		if scenario == "ring" {
			if err := wkWrite(filepath.Join(home, "Other", ".specrune", "workflow.md"), archiveWorkflow); err != nil {
				fail(err)
				return core.Text{}
			}
		}
		v.Incognito = true
		v.OnError = fail
		v.InjectedJavaScriptBeforeContent = `
			window.problems=[]
			addEventListener("error", e=>problems.push(e.message || e.target.src || e.target.href), true)
			addEventListener("unhandledrejection", e=>problems.push(String(e.reason)))
			addEventListener("securitypolicyviolation", e=>problems.push(e.violatedDirective+" "+e.blockedURI))`
		check := exerciseWorkflowView
		if scenario == "ring" {
			desktop.SetWindowLevel(cx, desktop.WindowLevelFloating)
			check = exerciseRing
		}
		if scenario == "ring-live" || scenario == "ring-history" {
			desktop.SetWindowLevel(cx, desktop.WindowLevelFloating)
			check = exerciseRingLive
			if scenario == "ring-history" {
				check = exerciseRingHistory
			}
		}
		if scenario == "launcher" {
			if w.monitor == nil {
				fail(errors.New("missing launcher"))
				return core.Text{}
			}
			w.startLauncher(p)
			check = exerciseLauncher
		}
		if scenario == "appearance" {
			// The workspace stops polling when WebKit considers it fully occluded.
			desktop.SetWindowLevel(cx, desktop.WindowLevelFloating)
			check = exerciseAppearance
		}
		if scenario == "project" {
			check = exerciseProjectPanel
		}
		if scenario == "follow" || scenario == "switcher" || scenario == "archive-follow" {
			// WKWebView reports a fully occluded window as hidden. Both
			// production pollers deliberately pause while hidden.
			desktop.SetWindowLevel(cx, desktop.WindowLevelFloating)
			check = exerciseFollowing
			if scenario == "switcher" {
				check = exerciseSwitcher
			}
			if scenario == "archive-follow" {
				check = exerciseArchiveFollow
			}
		}
		if scenario == "sessions" {
			check = exerciseSessions
		}
		if scenario == "relay" {
			check = exerciseRelay
		}
		v.InjectedJavaScript = wkScript(check)
		handle := v.OnMessage
		v.OnMessage = func(data string) {
			if result, ok := strings.CutPrefix(data, "wk-test:"); ok {
				switch result {
				case "home", "add-project", "hosting", "guide", "relay", "sessions", "tasks", "projects", "runs", "settings", "studio", "definition", "progress":
					w.send(result, "")
				case "monitor-projects":
					exerciseLauncherWindow(w, home, fail)
				case "monitor-same":
					w.launcherAction("open", filepath.Join(home, "Other"))
				case "monitor-sessions":
					entries, err := ws.entries()
					if err != nil {
						fail(err)
						return
					}
					for _, entry := range entries {
						if entry.ID == "alpha" {
							value, _ := json.Marshal(map[string]string{"path": ws.path, "ref": entry.Ref, "generation": entry.Generation})
							w.send("launcher-sessions", string(value))
							return
						}
					}
					fail(errors.New("missing alpha task"))
				case "advance":
					if err := appendStep(filepath.Join(home, codexLog), codexStep(project, "2.2", 2)); err != nil {
						fail(err)
					}
				case "fix-findings":
					if err := appendStep(filepath.Join(home, codexLog), codexStep(project, "2.3", 3)); err != nil {
						fail(err)
					}
				case "change-guide":
					if err := changeRelayGuide(project); err != nil {
						fail(err)
					}
				case "detach-codex":
					if err := os.Remove(filepath.Join(project, ".specrune/.runtime/sessions/codex_example.json")); err != nil {
						fail(err)
					}
				case "handoff":
					if err := activateDSH(home, project); err != nil {
						fail(err)
					}
				case "advance-dsh":
					if err := appendStep(dshLog(home, project), dshStep("2.2")); err != nil {
						fail(err)
					}
				case "fix-dsh":
					if err := appendStep(dshLog(home, project), dshStep("2.3")); err != nil {
						fail(err)
					}
				case "replace-beta":
					if err := replaceBeta(home, project); err != nil {
						fail(err)
					}
				case "restore-codex":
					if err := wkWrite(filepath.Join(project, ".specrune/.runtime/sessions/codex_example.json"), alphaBinding); err != nil {
						fail(err)
					}
				case "ring-end":
					if err := appendStep(filepath.Join(home, codexLog), launcherCodexTurn("task_complete", "live")); err != nil {
						fail(err)
					}
				case "ring-restart":
					if err := appendStep(filepath.Join(home, codexLog), launcherCodexTurn("task_started", "next")); err != nil {
						fail(err)
					}
				case "ring-revoke":
					// Drop the second project's only authorization while the ring is hidden.
					if err := cx.Storage().SetItem(recentKey, "[]"); err != nil {
						fail(err)
					}
					w.send("home", "")
				case "reload":
					w.view.Reload()
				case "verified":
					verified = true
					desktop.RequestQuit(cx)
				default:
					fail(errors.New(result))
				}
				return
			}
			var request web.Request
			_ = json.Unmarshal([]byte(data), &request)
			if request.Cmd == "studio_relay" || request.Cmd == "studio_continue" {
				fail(fmt.Errorf("unexpected client launch during preview: %s", request.Cmd))
				return
			}
			if request.Cmd == "workflow_close_result" {
				var ack struct {
					ID    string
					Saved bool
				}
				saved = json.Unmarshal(request.Args, &ack) == nil && ack.Saved && w.closing != nil && w.closing.id == ack.ID
			}
			handle(data)
		}
		cx.AfterFunc(wkScenarioTimeout(scenario), func() {
			fail(fmt.Errorf("等待工作流画布或退出超时，verified=%t saved=%t", verified, saved))
		})
		return w.shell(cx, v)
	}, nsgo.WindowSize(1320, 840), nsgo.InstanceKey(home))
	w.Close()
	if failure != nil {
		return failure
	}
	if !verified || !saved {
		return errors.New("未完成画布验收或未收到退出前的保存确认")
	}
	return nil
}

// Waiting on the real DOM leaves both the upstream poller and the shell
// refresh loop untouched. Any page error or policy violation fails the test.
func wkScript(check string) string {
	return `(async()=>{
	const wait=async predicate=>{
		for(let start=Date.now();Date.now()-start<13000;){
			const value=predicate()
			if(value)return value
			await new Promise(resolve=>setTimeout(resolve,80))
		}
		const info = {
			visibility: document.visibilityState,
			auto: !!document.querySelector('[data-follow="auto"]:not([hidden])'),
			view: document.querySelector('[data-view]:not([hidden])')?.dataset.view,
			steps: Array.from(document.querySelectorAll('[data-testid="wl-show-step"]'), n=>[n.dataset.step,n.dataset.run]),
			cards: Array.from(document.querySelectorAll('[data-testid="wl-step"]'), n=>[n.closest(".react-flow__node")?.dataset.id,n.dataset.run]),
			edges: document.querySelectorAll(".react-flow__edge").length,
		}
		throw Error([String(predicate),JSON.stringify(info),JSON.stringify(problems),document.body.innerText.slice(-500)].join(" "))
	}
	` + check + `
	if(problems.length)throw Error(JSON.stringify(problems))
	return "verified"
})().then(value=>nsgo.postMessage("wk-test:"+value),err=>nsgo.postMessage("wk-test:"+err))`
}

// Exercise the actual distributed bundle. Reload after creation to verify
// persistence, then quit as soon as the upstream starter inserts the cards.
const exerciseWorkflowView = `
	const el = id=>document.querySelector('[data-testid="wl-'+id+'"]')
	if(!sessionStorage.getItem("created")){
		(await wait(()=>el("welcome-new"))).click()
		const input=await wait(()=>el("rename"))
		input.focus()
		input.value="NSGo验收"
		el("edit-confirm").click()
		await wait(()=>!el("rename") && document.body.textContent.includes("NSGo验收"))
		sessionStorage.setItem("created","1")
		return "reload"
	}
	await wait(()=>el("switcher")?.textContent.includes("NSGo验收"))
	;(await wait(()=>el("starter"))).click()
	;(await wait(()=>el("starter-tasks"))).click()
	await wait(()=>document.querySelectorAll(".react-flow__node").length===18)
	nsgo.postMessage("wk-test:home")
	const recent=await wait(()=>Array.from(document.querySelectorAll('button[data-kind=studio]')).find(b=>b.innerText.includes("NSGo验收")))
	recent.click()
	await wait(()=>el("switcher")?.getClientRects().length && document.querySelectorAll(".react-flow__node").length===18)
`
