//go:build darwin && !ios && integration

package webstudio

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

func TestWKWebViewSessions(t *testing.T) {
	launchWKTest(t, "sessions")
}

func seedSessionRecord(home, data string, ws *workspace) error {
	for id, name := range map[string]string{"alpha": "Alpha", "beta": "Beta"} {
		task := fmt.Sprintf(`{"title":%q,"status":"in_progress","decompose_reason":"fixture"}`, name)
		if err := wkWrite(filepath.Join(ws.path, ".specrune/tasks", id, "task.json"), task); err != nil {
			return err
		}
	}
	if err := wkWrite(filepath.Join(ws.path, ".specrune/.runtime/sessions/codex_example.json"), `{"current_task":"alpha"}`); err != nil {
		return err
	}
	if err := activateDSH(home, ws.path); err != nil {
		return err
	}
	for _, key := range []string{"dsh_one", "codex_original"} {
		if err := wkWrite(filepath.Join(ws.path, ".specrune/.runtime/sessions", key+".json"), `{"current_task":"beta"}`); err != nil {
			return err
		}
	}
	entries, err := ws.entries()
	if err != nil {
		return err
	}
	r := runner.Run{
		ID: "run-preview", Name: "交付验收", Engine: "dsh", Workspace: ws.path,
		WorkspaceID: workspaceGeneration(ws), Status: "finished", Index: 1, Started: 3, Updated: 4,
		Steps: []runner.Result{
			{Host: "dsh", Role: "research", Session: "session-one", Name: "分析", Status: "finished", Output: "first reply"},
			{Host: "codex", Role: "check", Session: "original", Name: "审查", Status: "finished", Output: "last reply"},
		},
	}
	for _, task := range entries {
		if task.ID == "beta" {
			r.Task, r.Generation = task.ID, task.Generation
		}
	}
	// A client can fail before it allocates an ID. Keep it in recent history
	// without adding another resumable entry to either session list.
	failed := runner.Run{
		ID: "run-launch", Name: "启动检查", Engine: "codex", Workspace: ws.path,
		WorkspaceID: workspaceGeneration(ws), Status: "failed", Started: 1, Updated: 2,
		Error: "测试客户端未启动",
		Steps: []runner.Result{{Host: "codex", Name: "准备", Status: "failed", Output: "launch failed"}},
	}
	for _, record := range []runner.Run{r, failed} {
		raw, err := json.Marshal(record)
		if err != nil {
			return err
		}
		if err := wkWrite(filepath.Join(data, "runs", record.ID+".json"), string(raw)); err != nil {
			return err
		}
	}
	return nil
}

// A deep link to the first session must not default to the report's final stage.
const exerciseSessions = `
	await wait(()=>document.querySelector('[data-testid=wl-welcome-new],.react-flow'))
	const buttons=(label,root=document)=>Array.from(root.querySelectorAll("button")).filter(b=>b.innerText.trim()===label && b.getClientRects().length)
	const recent=title=>Array.from(document.querySelectorAll('button[data-kind="runs"]')).find(b=>b.querySelector("strong")?.innerText===title)
	const filters=await wait(()=>document.querySelector('[aria-label="筛选最近使用"]'))
	buttons("运行",filters)[0].click()
	const failed=await wait(()=>recent("启动检查"))
	if(!failed.innerText.includes("执行失败"))throw Error("首页未标识启动失败")
	failed.click()
	await wait(()=>document.querySelector('article [role="alert"]')?.innerText.includes("测试客户端未启动"))
	await wait(()=>document.body.innerText.includes("launch failed"))
	if(buttons("继续会话").length)throw Error("启动失败时没有会话可继续")
	nsgo.postMessage('wk-test:home')
	;(await wait(()=>recent("交付验收"))).click()
	await wait(()=>document.body.innerText.includes("last reply"))
	nsgo.postMessage('wk-test:monitor-sessions')
	await wait(()=>buttons("查看全部会话").length===1 && buttons("接管会话").length===1 && document.body.innerText.includes("Alpha"))
	if(buttons("查看记录").length || document.querySelector("dialog[open]"))throw Error("监控入口未限定任务或直接打开了发送对话框")
	buttons("查看全部会话")[0].click()
	await wait(()=>buttons("接管会话").length===2)
	nsgo.postMessage('wk-test:tasks')
	;(await wait(()=>document.querySelector('button strong[title="Alpha"]'))).closest('button').click()
	;(await wait(()=>buttons("查看会话")[0])).click()
	const all=await wait(()=>buttons("查看全部会话")[0])
	await wait(()=>buttons("接管会话").length===1 && document.body.innerText.includes("Alpha"))
	if(buttons("查看记录").length)throw Error("unrelated local steps shown")
	;(await wait(()=>buttons("会话托管").find(b=>b.closest("li")?.innerText.includes("Codex")))).click()
	const managed=await wait(()=>document.querySelector('dialog[open]'))
	const role=name=>managed.querySelector('select[aria-label="'+name+'"]')
	await wait(()=>role("原会话")?.value==="codex:example" && !role("实现与回修").disabled)
	if(role("实现与回修").value!=="codex:example" || role("独立审查").value!=="new:dsh")
	    throw Error("托管未保留原会话和独立审查")
	if(!buttons("开始托管",managed)[0].disabled || !buttons("复制 /goal",managed)[0].disabled)
	    throw Error("未填写目标时允许托管")
	const goal=managed.querySelector('textarea')
	Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value").set.call(goal,"隔离验收")
	goal.dispatchEvent(new Event("input",{bubbles:true}))
	await wait(()=>!buttons("开始托管",managed)[0].disabled && !buttons("复制 /goal",managed)[0].disabled)
	buttons("0 次",managed)[0].click()
	await wait(()=>managed.innerText.includes("最多审查 1 轮"))
	buttons("取消",managed)[0].click()
	await wait(()=>!document.querySelector("dialog[open]"))
	all.click()
	await wait(()=>buttons("接管会话").length===2)
	for(const [host,id,task] of [["Codex","example","Alpha"],["DSH","session-example","Beta"]]){
		const entry=await wait(()=>buttons("接管会话").find(b=>!b.disabled && b.closest('li').innerText.includes(host)))
		entry.click()
		const compose=await wait(()=>document.querySelector('dialog[open]'))
		await wait(()=>[host,id,task,"外部绑定","原客户端"].every(t=>compose.innerText.includes(t)))
		if(!buttons("发送到原会话",compose)[0].disabled)throw Error("empty prompt allowed")
		buttons("取消",compose)[0].click()
		await wait(()=>!document.querySelector('dialog[open]'))
	}
	;(await wait(()=>buttons("刷新").find(b=>!b.disabled))).click()
	await wait(()=>buttons("查看记录").length===2)
	buttons("查看记录")[1].click()
	await wait(()=>document.body.innerText.includes("first reply"))
	;(await wait(()=>buttons("继续会话").find(b=>!b.disabled))).click()
	const dialog=await wait(()=>document.querySelector("dialog[open]"))
	await wait(()=>["session-one","DSH","Beta","本机运行"].every(t=>dialog.innerText.includes(t)))
	buttons("取消",dialog)[0].click()
	await wait(()=>!document.querySelector("dialog[open]"))
	// Revisiting the report from the sidebar must release the session link
	// even when both actions target the same, still-mounted report.
	nsgo.postMessage("wk-test:runs")
	await wait(()=>document.querySelector('[aria-label="接力步骤"] [aria-current=true]')?.title==="审查" && document.body.innerText.includes("last reply"))
	;(await wait(()=>buttons("查看任务流")[0])).click()
	await wait(()=>document.querySelector('[data-testid=wl-root]')?.dataset.mode==="template" && document.querySelector('[data-testid=wl-switcher]')?.textContent.includes('Beta'))
	if(document.querySelector('[data-follow="auto"]'))throw Error("运行记录跳入了自动跟随")
`
