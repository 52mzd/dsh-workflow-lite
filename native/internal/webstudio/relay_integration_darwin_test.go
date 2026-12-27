//go:build darwin && !ios && integration

package webstudio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func changeRelayGuide(project string) error {
	path := filepath.Join(project, ".specrune/workflow.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return wkWrite(path, strings.Replace(string(raw), "#### 2.2 Review\n", "#### 2.2 Review\nReview the newly added tests.\n", 1))
}

func TestWKWebViewRelay(t *testing.T) {
	launchWKTest(t, "relay")
}

// Exercise the distributed editor up to the last reversible preview. The
// isolated CLI tests handle actual approval, binding and client protocols.
const exerciseRelay = `
	await wait(()=>document.querySelector('[data-testid=wl-welcome-new],.react-flow'))
	nsgo.postMessage('wk-test:tasks')
	const buttons=(text,root=document)=>Array.from(root.querySelectorAll("button")).filter(b=>b.innerText.trim()===text && b.getClientRects().length)
	const byName=(name,tag='button')=>document.querySelector(tag+'[aria-label="'+name+'"]')
	;(await wait(()=>document.querySelector('button strong[title="Alpha"]'))).closest('button').click()
	;(await wait(()=>buttons("多端接力")[0])).click()
	const picker="从 SpecRune 工作流选步骤"
	;(await wait(()=>byName(picker))).click()
	const dialog=await wait(()=>byName(picker,"dialog"))
	if(byName("接力任务","select").value!=="alpha")throw Error("lost task")
	byName("实现与审查").click()
	await wait(()=>dialog.querySelectorAll("ol li").length===2)
	byName("修复与复审").click()
	await wait(()=>dialog.querySelectorAll("ol li").length===4)
	byName("生成接力方案").click()
	const goal=await wait(()=>document.querySelector('input[placeholder*="不保存到方案"]'))
	Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set.call(goal,"test goal")
	goal.dispatchEvent(new Event("input",{bubbles:true}))
	const relay=byName("多端接力","section")
	if(!relay.innerText.includes("SpecRune 2.1") || byName("关联任务","select").value!=="alpha" || relay.querySelector("input[type=checkbox]").checked)throw Error("incorrect default handoff")
	const stages=Array.from(byName("接力步骤","section").querySelectorAll('li > button[aria-pressed]'))
	const hosts=["Codex","OpenCode","DSH","Pi"]
	if(stages.length!==hosts.length)throw Error("expected four stages")
	for(const [i,name] of hosts.entries()){
		stages[i].click()
		await wait(()=>stages[i].getAttribute("aria-pressed")==="true")
		const choices=document.querySelector('[role=group][aria-label="执行客户端"]')
		if(choices.querySelectorAll("button").length!==hosts.length)throw Error("wrong client count")
		buttons(name,choices)[0].click()
		await wait(()=>stages[i].innerText.includes(name))
	}
	buttons("预览计划",relay)[0].click()
	const preview=await wait(()=>byName("执行计划","dialog"))
	const prompts=Array.from(preview.querySelectorAll("article pre"),p=>p.innerText)
	const ids=prompts.map(text=>text.match(/^specrune context --mode phase --step (.*)$/m)?.[1])
	if(ids.join()!=="2.1,2.2,2.3,2.2" || !prompts.every(p=>p.includes("test goal")))throw Error(JSON.stringify(prompts))
	if(![...hosts,"Alpha","交接前逐步确认"].every(t=>preview.innerText.includes(t)))throw Error(preview.innerText)
	buttons("完成",preview)[0].click()
	await wait(()=>!document.querySelector("dialog[open]"))
	const library=JSON.parse(localStorage.getItem("workflow-lite.relay.v1"))
	const active=library.flows.find(f=>f.id===library.current)
	if(active.nodes.map(n=>n.host).join()!==hosts.join().toLowerCase())throw Error("client order not retained")
	if(JSON.stringify(library).includes("test goal") || JSON.stringify(library).includes("alpha"))throw Error("stored transient data")
	nsgo.postMessage("wk-test:change-guide")
	buttons("运行",relay)[0].click()
	await wait(()=>relay.innerText.includes("工作流已变更"))
	buttons("预览计划",relay)[0].click()
	const updated=await wait(()=>byName("执行计划","dialog"))
	updated.querySelector("summary")?.click()
	await wait(()=>updated.innerText.includes("Review the newly added tests."))
	buttons("完成",updated)[0].click()
	await wait(()=>!document.querySelector("dialog[open]"))
`
