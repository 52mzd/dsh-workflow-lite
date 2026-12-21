//go:build darwin && !ios && integration

package webstudio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	alpha        = `{"title":"Alpha","status":"in_progress"}`
	beta         = `{"title":"Beta","status":"in_progress"}`
	alphaBinding = `{"current_task":"alpha","last_seen_at":"2026-12-20T03:00:00Z"}`
)

func TestWKWebViewFollow(t *testing.T) {
	home := launchWKTest(t, "follow")
	for task, original := range map[string]string{"alpha": alpha, "beta": beta} {
		dir := filepath.Join(home, "Project", ".specrune", "tasks", task)
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 || files[0].Name() != "task.json" {
			t.Fatalf("跟随任务时出现额外文件 %q %v %v", task, files, err)
		}
		content, err := os.ReadFile(filepath.Join(dir, "task.json"))
		if err != nil || string(content) != original {
			t.Fatalf("跟随任务改变了任务文件 %q %s %v", task, content, err)
		}
	}
}

func TestWKWebViewSwitcher(t *testing.T) {
	launchWKTest(t, "switcher")
}

func wkWrite(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0600)
}

const codexLog = ".codex/sessions/2026/12/20/rollout-2026-12-20T03-00-00-example.jsonl"

func codexStep(project, id string, minute int) string {
	cmd := "export LANG=C; pwd && specrune context --mode phase --step " + id
	return fmt.Sprintf(`{"timestamp":"2026-12-20T03:%02d:00Z","type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","status":"completed","exit_code":0,"cwd":%q,"command":["/bin/zsh","-lc",%q]}}}`+"\n", minute, "file://"+project, cmd)
}

func seedFollow(home, project string) error {
	spec := filepath.Join(project, ".specrune")
	for file, text := range map[string]string{
		"workflow.md":                          "#### 1.1 Plan\n#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n#### 3.4 Finish\n",
		"tasks/alpha/task.json":                alpha,
		"tasks/beta/task.json":                 beta,
		".runtime/sessions/codex_example.json": alphaBinding,
	} {
		if err := wkWrite(filepath.Join(spec, file), text); err != nil {
			return err
		}
	}
	header := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"example","cwd":%q}}`+"\n", project)
	return wkWrite(filepath.Join(home, codexLog), header+codexStep(project, "2.1", 1))
}

func appendStep(path, line string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func dshLog(home, project string) string {
	// The test project lives under a plain ASCII macOS temporary path.
	key := "--" + strings.ReplaceAll(strings.Trim(project, "/"), "/", "-") + "--"
	return filepath.Join(home, ".dsh/sessions", key, "session-example/session.v4.jsonl")
}

func dshStep(id string) string {
	at := time.Now().UnixMilli()
	return fmt.Sprintf(`{"type":"tool/call","time":%d,"data":{"callId":"phase-%s","name":"exec","arguments":{"command":"specrune context --mode phase --step %s"}}}
{"type":"tool/result","time":%d,"data":{"message":{"role":"tool","toolCallId":"phase-%s","content":[]}}}
`, at, id, id, at+1, id)
}

func bindDSH(project string) error {
	binding := fmt.Sprintf(`{"current_task":"beta","last_seen_at":%q}`, time.Now().UTC().Format(time.RFC3339Nano))
	return wkWrite(filepath.Join(project, ".specrune/.runtime/sessions/dsh_example.json"), binding)
}

func activateDSH(home, project string) error {
	header := fmt.Sprintf(`{"type":"session","id":"session-example","cwd":%q,"version":4}`+"\n", project)
	if err := wkWrite(dshLog(home, project), header); err != nil {
		return err
	}
	proj := fmt.Sprintf(`{
		"task":{"repoRoot":%q,"taskRef":".specrune/tasks/beta"},
		"savedAt":%q,"session":"session-example","currentStep":"2.3",
		"steps":[{"id":"2.3","at":3000}],"cursor":{"seq":3,"time":3000},
		"document":{"nodes":[],"edges":[]}
	}`, project, time.Now().UTC().Format(time.RFC3339Nano))
	if err := wkWrite(filepath.Join(home, ".dsh/workflow-lite/projections/beta.json"), proj); err != nil {
		return err
	}
	return bindDSH(project)
}

func replaceBeta(home, project string) error {
	// The path, title, client and session stay the same. Only this new
	// directory and its next call can belong to the replacement task.
	dir := filepath.Join(project, ".specrune/tasks/beta")
	if err := os.Rename(dir, filepath.Join(home, "previous-beta")); err != nil {
		return err
	}
	if err := wkWrite(filepath.Join(dir, "task.json"), beta); err != nil {
		return err
	}
	if err := bindDSH(project); err != nil {
		return err
	}
	return appendStep(dshLog(home, project), dshStep("1.1"))
}

// The original editor's menu can open runs and workflows directly, without
// going through the task buttons on the desktop home screen.
const exerciseSwitcher = `
	const native=action=>nsgo.postMessage("wk-test:"+action)
	const get=id=>document.querySelector('[data-testid="wl-'+id+'"]')
	const browse=()=>get("root")?.dataset.mode==="template" && !document.querySelector('[data-follow="auto"]')
	await wait(()=>document.querySelector('[aria-label="工作台"]') && get("root"))
	native("tasks")
	;(await wait(()=>document.querySelector('[data-testid="follow-auto"]:enabled'))).click()
	await wait(()=>get("run-switcher") && get("run-panel"))
	get("run-switcher").click()
	const row=await wait(()=>Array.from(document.querySelectorAll('[data-testid="wl-wf-item"]')).find(b=>b.dataset.value.includes("Alpha")))
	row.click()
	await wait(()=>browse() && get("switcher")?.textContent.includes("Alpha"))
	await new Promise(resolve=>setTimeout(resolve,3100))
	if(!browse())throw Error("从下拉菜单选中工作流后跳回了实例")
	if(get("switcher").getAttribute("aria-expanded")!=="true")get("switcher").click()
	;(await wait(()=>get("run-item"))).click()
	await wait(()=>get("root")?.dataset.mode==="run" && get("run-panel"))
	// Click a different workflow a second time when the row is selected
	// but the graph/load response has not yet replaced the instance.
	if(get("run-switcher").getAttribute("aria-expanded")!=="true")get("run-switcher").click()
	const beta=await wait(()=>Array.from(document.querySelectorAll('[data-testid="wl-wf-item"]')).find(b=>b.dataset.value.includes("Beta")))
	let repeated=false
	const repeat=new MutationObserver(()=>{
		if(beta.getAttribute("aria-current")!=="true")return
		repeat.disconnect()
		repeated=get("root")?.dataset.mode==="run"
		beta.click()
	})
	repeat.observe(beta,{attributes:true,attributeFilter:["aria-current"]})
	beta.dispatchEvent(new PointerEvent("pointerdown",{button:0,pointerType:"mouse",bubbles:true}))
	await wait(()=>repeated && browse() && get("switcher")?.textContent.includes("Beta"))
	// DSH begins after selection. Repeating an existing step moves the
	// running marker without adding another card or changing views.
	const status=id=>document.querySelector('.react-flow__node[data-id="'+id+'"] [data-testid="wl-step"]')?.dataset.run
	native("handoff")
	await wait(()=>browse() && status("2.3")==="running")
	native("advance-dsh")
	await wait(()=>browse() && status("2.2")==="running" && status("2.3")==="done")
	native("fix-dsh")
	await wait(()=>browse() && status("2.3")==="running" && status("2.2")==="done")
	if(document.querySelectorAll('[data-testid="wl-step"]').length!==2)throw Error("重复执行产生了多余的卡片")
`

// Only select the source once. The test-side messages append a tool call
// or change a pointer on disk, without refreshing the client in any way.
const exerciseFollowing = `
	const steps=()=>document.querySelectorAll('.react-flow__node,[data-testid="wl-show-step"]')
	const state=id=>document.querySelector('[data-testid="wl-show-step"][data-step="'+id+'"]')?.dataset.run
	const native=action=>nsgo.postMessage("wk-test:"+action)
	const following=()=>document.querySelector('[data-follow="auto"]:not([hidden])')
	const browsing=()=>!following() && document.querySelector('[data-view="progress"]:not([hidden]) [data-testid="wl-root"][data-mode="template"]')
	const card=id=>document.querySelector('.react-flow__node[data-id="'+id+'"] [data-testid="wl-step"]')
	const staysOnGraph=async id=>{
		await wait(()=>browsing() && card(id))
		// Cross the desktop's 2.4 s probe, including a possible delayed run/list.
		await new Promise(resolve=>setTimeout(resolve,3100))
		if(!browsing() || !card(id))throw Error("查看工作流后自动切换到了实例 "+id)
	}
	await wait(()=>document.querySelector(".react-flow,[data-testid=wl-welcome-new]"))
	const home=await wait(()=>document.querySelector('[aria-label="工作台"]'))
	const canvas=document.querySelector('[data-testid="wl-root"]').closest('[inert]')
	if(!canvas?.clientWidth || getComputedStyle(canvas).opacity!=="0") throw Error("后台画布必须保留尺寸并整层隐藏")
	await wait(()=>home.innerText.includes("Alpha"))
	const recentKind=kind=>Array.from(document.querySelectorAll('button[data-kind]')).filter(btn=>btn.dataset.kind===kind && !btn.closest("nav"))
	const filter=title=>Array.from(home.querySelectorAll('[aria-label="筛选最近使用"] button')).find(b=>b.innerText===title).click()
	filter("工作流")
	await wait(()=>recentKind("tasks").length===0)
	filter("任务")
	const recentTask=await wait(()=>recentKind("tasks").find(b=>b.innerText.includes("Alpha")))
	recentTask.click()
	await wait(()=>!home.isConnected && document.querySelector('[data-testid="wl-root"]')?.closest('[inert]')===null)
	await wait(()=>browsing() && card("2.1")?.dataset.run==="running")
	if(card("2.1").querySelector("button[data-testid=wl-run-chip]"))throw Error("预览图不应允许编辑运行状态")
	native("projects")
	await wait(()=>document.querySelector('input[aria-label="搜索项目"]'))
	native("settings")
	await wait(()=>document.body.innerText.includes("默认执行客户端"))
	native("runs")
	await wait(()=>document.body.innerText.includes("还没有运行记录"))
	native("relay")
	await wait(()=>document.querySelector('input[aria-label="方案名称"]')?.value==="需求交付")
	const button=caption=>Array.from(document.querySelectorAll("button")).find(b=>b.innerText.trim()===caption)
	const menu=document.querySelector('button[aria-label="方案操作"]')
	menu.click()
	await wait(()=>button("复制方案"))
	button("复制方案").click()
	await wait(()=>document.querySelector('input[aria-label="方案名称"]')?.value==="需求交付 副本")
	document.querySelector('button[title="选择下一步"]').click()
	await wait(()=>document.querySelector('input[aria-label="步骤名称"]')?.value==="实现功能")
	button("预览计划").click()
	await wait(()=>document.querySelector("dialog[open]")?.innerText.includes("实现功能"))
	document.querySelector('dialog[open] button[aria-label="关闭"]').click()
	await wait(()=>!document.querySelector('dialog[open]'))
	native("sessions")
	await wait(()=>document.querySelector('input[aria-label="搜索会话"]'))
	native("tasks")
	;(await wait(()=>document.querySelector('[data-testid="follow-auto"]'))).click()
	await wait(()=>state("2.1")==="running" && following())
	native("advance")
	await wait(()=>steps().length===2 && state("2.2")==="running" && state("2.1")==="done")
	// Returning to this same workflow explicitly stops automatic following.
	;(await wait(()=>document.querySelector('[data-testid="wl-run-open-template"]:enabled'))).click()
	await staysOnGraph("2.2")
	native("tasks")
	;(await wait(()=>document.querySelector('[data-testid="follow-auto"]'))).click()
	await wait(()=>state("2.2")==="running" && following())
	native("definition")
	await wait(()=>steps().length===5 && document.querySelector('[data-view="definition"]'))
	native("progress")
	await wait(()=>steps().length===2 && state("2.2")==="running" && following())
	native("detach-codex")
	await wait(()=>following() && document.querySelector('[data-view="progress"]') && !state("2.2"))
	native("handoff")
	await wait(()=>steps().length===1 && state("2.3")==="running" && following())
	native("advance-dsh")
	await wait(()=>steps().length===2 && state("2.2")==="running" && state("2.3")==="done" && following())
	native("replace-beta")
	await wait(()=>steps().length===1 && state("1.1")==="running" && following())

	// Manually picking Alpha pins it even though Beta remains the latest binding.
	native("home")
	;(await wait(()=>recentKind("tasks").find(b=>b.innerText.includes("Alpha")))).click()
	await wait(()=>!following() && document.querySelector('[data-view="progress"]:not([hidden])'))
	native("restore-codex")
	await staysOnGraph("2.2")
	native("fix-findings")
	await wait(()=>browsing() && card("2.3")?.dataset.run==="running" && card("2.2")?.dataset.run==="done" && card("2.1")?.dataset.run==="done")
	await wait(()=>document.querySelectorAll(".react-flow__edge").length>=2)
	// Explicitly following the selected task must not switch to active Beta.
	native("definition")
	await wait(()=>steps().length===5 && document.querySelector('[data-view="definition"]'))
	native("progress")
	await wait(()=>!following() && steps().length===3 && state("2.3")==="running" && state("2.2")==="done")
	// A growing review loop has no exit until the next phase. Its newest
	// step must stay in the visible area beside the inspector.
	await wait(()=>document.querySelector('[data-testid="wl-issues"]')?.dataset.tone==="ok")
	await wait(()=>{
		const inspector=document.querySelector('[data-testid="wl-run-panel"]')?.getBoundingClientRect()
		return inspector?.width && Array.from(steps()).every(step=>step.getBoundingClientRect().right<inspector.left)
	})
`
