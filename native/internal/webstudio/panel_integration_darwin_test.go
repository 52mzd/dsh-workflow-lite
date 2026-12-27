//go:build darwin && !ios && integration

package webstudio

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestWKWebViewProjectPanel(t *testing.T) {
	if _, err := exec.LookPath("specrune"); err != nil {
		t.Skip("requires the SpecRune CLI")
	}
	home := launchWKTest(t, "project")
	for _, root := range []string{home, filepath.Join(home, "Project")} {
		for _, path := range []string{".agents/skills", ".codex/hooks.json", ".codex/agents", ".codex/skills/specrune-goal", ".codex/specrune-desktop-marketplace"} {
			if _, err := os.Stat(filepath.Join(root, path)); !os.IsNotExist(err) {
				t.Fatalf("预览或取消写入了 %s: %s (%v)", path, root, err)
			}
		}
	}
	doc, err := os.ReadFile(filepath.Join(home, "Other", ".specrune/tasks/archive/2026-12/alpha/prd.md"))
	if err != nil || string(doc) != "# Archive document" {
		t.Fatal(string(doc), err)
	}
}

func seedProjectPanel(cx *core.Scope, project string) error {
	other := filepath.Join(filepath.Dir(project), "Other")
	source := filepath.Join(other, "src", "cmd", "main.go")
	for file, body := range map[string]string{
		source: "package main",
		filepath.Join(project, ".specrune/tasks/alpha/prd.md"):                  "# Current document",
		filepath.Join(other, ".specrune/workflow.md"):                           "# Other guide",
		filepath.Join(other, ".specrune/tasks/archive/2026-12/alpha/task.json"): `{"title":"Archived alpha","status":"completed"}`,
		filepath.Join(other, ".specrune/tasks/archive/2026-12/alpha/prd.md"):    "# Archive document",
		filepath.Join(other, ".specrune/tasks/alpha/task.json"):                 `{"title":"Another alpha","status":"planning"}`,
	} {
		if err := wkWrite(file, body); err != nil {
			return err
		}
	}
	// Sorting by the directory itself would reverse the expected order.
	latest := time.Date(2099, 3, 4, 11, 23, 0, 0, time.UTC)
	if err := os.Chtimes(source, latest, latest); err != nil {
		return err
	}
	old := time.Date(2025, 3, 4, 11, 23, 0, 0, time.UTC)
	if err := os.Chtimes(other, old, old); err != nil {
		return err
	}
	recent, _ := json.Marshal([]string{project, other})
	return cx.Storage().SetItem(recentKey, string(recent))
}

const exerciseProjectPanel = `
 const native=id=>nsgo.postMessage("wk-test:"+id)
 const q=selector=>document.querySelector(selector)
 const byText=(text,root=document)=>Array.from(root.querySelectorAll("button")).find(b=>b.innerText.trim().startsWith(text))
 const click=async selector=>(await wait(()=>q(selector))).click()
 const close=async()=>{await click('dialog[open] button[aria-label^="关闭"]');await wait(()=>!q('dialog[open]'))}
 const read=async(title,body)=>{
    await click('button[aria-label="任务文档 · '+title+'"]')
    await wait(()=>q('dialog[open] .srp-markdown h1')?.innerText===body)
    await close()
 }
 await wait(()=>q('[data-testid="home-new"]'))
 native("projects")
 await wait(()=>q('[aria-label="项目详情"]'))
 if(q('.sp-page') || q('.wl-panel'))throw Error("Unexpected second project manager")
 const order=()=>q('[aria-label="项目排序"]')
 const sortBy=value=>{
    order().value=value
    order().dispatchEvent(new Event("change",{bubbles:true}))
 }
 const first=()=>q('[data-grid] button:enabled')
 const projects=()=>Array.from(document.querySelectorAll('[data-grid="false"] button:enabled'))
 const checkList=()=>{
    const [a,b]=projects().map(row=>row.getBoundingClientRect())
    if(!a || !b || !a.height || a.left!==b.left || b.top<a.bottom)throw Error("列表应逐行排列")
    if(!q('[aria-label="项目详情"]') && Math.max(a.height,b.height)>46)throw Error("宽列表行高超限")
 }
 const singleTime=()=>projects().length===2 && projects().every(row=>row.querySelectorAll('time[datetime]').length===1)
 const width=()=>Number(q('[role="separator"]')?.getAttribute('aria-valuenow'))
 await wait(()=>first() && width()>0)
 if(q('[data-grid] time'))throw Error("最近打开排序不应显示时间")
 // Both layouts should keep the active workspace distinct from a preview.
 const checkFolders=()=>{
    const active=q('[data-grid] button[aria-current="true"]')
    const other=q('[data-grid] button[aria-current="false"]')
    const mark=b=>b.querySelector('[aria-hidden="true"] svg')
    const current=mark(active), regular=mark(other)
    if(!current || !regular || current.innerHTML===regular.innerHTML)throw Error("当前项目图标无法区分")
    for(const image of [current,regular]){
       const box=image.getBoundingClientRect()
       if(!box.width || !box.height || box.height>image.closest("button").clientHeight)
          throw Error("项目图标缺失或超出所在行")
    }
    return current.innerHTML
 }
 const originalMark=checkFolders()
 await click('[aria-label="图标视图"]')
 await wait(()=>q('[data-grid="true"]'))
 checkFolders()
 await click('[aria-label="列表视图"]')
 await wait(()=>q('[data-grid="false"]'))
 sortBy("modified-desc")
 await wait(()=>singleTime() && first()?.title.endsWith("/Other"))
 const latest="2099-03-04T11:23:00.000Z"
 if(first().querySelector("time").dateTime!==latest)throw Error("未显示子目录中文件的最新修改时间")
 checkList()
 sortBy("modified-asc")
 await wait(()=>singleTime() && first()?.title.endsWith("/Project"))
 sortBy("created-desc")
 await wait(()=>singleTime() && projects().every(row=>row.querySelector("time").dateTime!==latest))
 sortBy("name")
 await wait(()=>first()?.title.endsWith("/Other") && !q('[data-grid] time'))
 if(q('[aria-label="项目详情"] h2').innerText!=="Project")throw Error("排序切换了预览")
 first().dispatchEvent(new KeyboardEvent("keydown",{key:"ArrowRight",altKey:true,bubbles:true}))
 await wait(()=>order().value==="custom" && first()?.title.endsWith("/Project"))
 const before=width()
 q('[role="separator"]').dispatchEvent(new KeyboardEvent("keydown",{key:"ArrowRight",bubbles:true}))
 const adjusted=await wait(()=>width()>before && width())
 await click('[aria-label="隐藏项目详情"]')
 await wait(()=>!q('[aria-label="项目详情"]'))
 checkList()
 native("home")
 await wait(()=>q('[data-testid="home-new"]'))
 native("projects")
 await wait(()=>first() && order().value==="custom" && q('[aria-label="显示项目详情"]'))
 await click('[aria-label="显示项目详情"]')
 await wait(()=>width()===adjusted && q('[aria-label="项目详情"] h2')?.innerText==="Project")
 await read("Alpha","Current document")
 native("add-project")
 await wait(()=>q('dialog[aria-label="添加项目"] [aria-label="项目来源"]'))
 await close()
 ;(await wait(()=>byText("宿主安装",q('[aria-label="项目详情"]')))).click()
 const hostSheet=await wait(()=>q('dialog[aria-label="宿主安装"]'))
 const checkSkills=()=>{
    if(!hostSheet.innerText.includes("自动安装全局 Skills"))throw Error("未说明 Skills 自动全局安装")
    if(hostSheet.querySelector('[aria-label="安装宿主时的 Skills"]') || byText("仅当前项目",hostSheet) || byText("只装宿主",hostSheet))throw Error("不应提供 Skills 安装范围选项")
 }
 const globalTab=()=>byText("全局",hostSheet.querySelector('[aria-label="安装范围"]')).click()
 const rows=()=>Array.from(hostSheet.querySelectorAll('ul[aria-label="平台"] li'))
 const skillsButton=name=>hostSheet.querySelector('button[aria-label="更新 '+name+' 全局 Skills"]')
 const onProject=()=>hostSheet.querySelector('ul[data-scope="project"]')
 const install=name=>hostSheet.querySelector('button[aria-label="安装 '+name+'"]')
 const allChecked=()=>rows().length===3 && rows().every(row=>row.getAttribute('aria-busy')==="false")
 checkSkills()
 await wait(allChecked)
 if(hostSheet.innerText.includes("Claude Code"))throw Error("出现已移除的宿主")
 if(byText("仅检查 Codex",hostSheet) || !byText("重新检查",hostSheet) || !hostSheet.innerText.includes("0.18.0"))throw Error("各宿主应自动本地检查并显示版本")
 const log=hostSheet.querySelector("details")
 log.querySelector("summary").click()
 const content=await wait(()=>log.open && log.querySelector('[aria-label="操作日志内容"]'))
 if(!byText("复制日志",log) || !["Codex","OpenCode","Pi"].every(name=>content.innerText.includes(name)))throw Error("缺少自动检查日志")
 log.querySelector("summary").click()
 if(!onProject() || byText("更新 Skills",hostSheet) || hostSheet.querySelector('[aria-label="安装来源"]'))throw Error("项目页不应提供独立技能安装")
 globalTab()
 await wait(()=>skillsButton("Codex"))
 checkSkills()
 const selectedSource=()=>hostSheet.querySelector('[aria-label="安装来源"] [aria-pressed=true]')?.innerText.trim()
 if(selectedSource()!=="本地安装")throw Error("默认应使用内置资源")
 byText("在线安装",hostSheet).click()
 await wait(()=>selectedSource()==="在线安装" && hostSheet.innerText.includes("npm 官方源"))
 byText("本地安装",hostSheet).click()
 await wait(()=>selectedSource()==="本地安装")
 if(rows().length!==3 || hostSheet.querySelector('select') || byText("前往项目",hostSheet))throw Error("全局平台列表不一致")
 for(const [index,name] of ["Codex","OpenCode","Pi"].entries()){
    const host=rows()[index].querySelector('button[aria-label="安装 '+name+'"]')
    if(!host || host.disabled || host.innerText.trim()!=="安装宿主")throw Error(name+" 自动检查后未开放宿主安装")
    const button=skillsButton(name)
    if(!button || button.disabled || !rows()[index].contains(button) || button.innerText.trim()!=="更新 Skills")throw Error(name+" 缺少行内 Skills 更新操作")
 }
 byText("项目",hostSheet.querySelector('[aria-label="安装范围"]')).click()
 await wait(()=>onProject() && !skillsButton("Codex"))
 await wait(()=>install("Codex") && !install("Codex").disabled)
 if(install("Pi").disabled || hostSheet.innerText.includes("检查失败"))throw Error("项目宿主未自动完成检查")
 install("Codex").click()
 await wait(()=>hostSheet.querySelector("pre")?.innerText.includes("specrune-goal"))
 if(!hostSheet.innerText.includes("应用内置") || !hostSheet.innerText.includes("PreToolUse · Bash"))throw Error("项目安装预览缺少内置 Codex 插件信息")
 byText("取消",hostSheet).click()
 await wait(onProject)
 globalTab()
 ;(await wait(()=>skillsButton("Codex"))).click()
 await wait(()=>hostSheet.querySelector("pre")?.innerText.includes(".agents/skills"))
 if(!hostSheet.innerText.includes("不更改") || !byText("确认更新",hostSheet))throw Error("独立更新不应修改宿主")
 byText("取消",hostSheet).click()
 await wait(()=>skillsButton("OpenCode"))
 const checksLogged=()=>hostSheet.querySelectorAll('[aria-label="操作日志内容"] [data-result]').length
 const countBeforeRefresh=checksLogged()
 byText("重新检查",hostSheet).click()
 await wait(()=>checksLogged()>=countBeforeRefresh+3 && allChecked() && install("Pi") && !install("Pi").disabled)
 if(rows().some(row=>row.innerText.includes("检查失败")))throw Error("离线检查失败")
 install("Pi").click()
 await wait(()=>hostSheet.querySelector("pre")?.innerText.includes(".pi"))
 if(!hostSheet.innerText.includes("应用内置 · specrune-pi"))throw Error("内置宿主预览缺少来源")
 byText("取消",hostSheet).click()
 ;(await wait(()=>skillsButton("OpenCode"))).click()
 await wait(()=>hostSheet.querySelector("pre")?.innerText.includes(".agents/skills"))
 if(!hostSheet.querySelector("h3")?.innerText.includes("OpenCode"))throw Error("预览与平台不一致")
 byText("取消",hostSheet).click()
 await wait(()=>skillsButton("Codex"))
 byText("项目",hostSheet.querySelector('[aria-label="安装范围"]')).click()
 await wait(onProject)
 ;(await wait(()=>byText("DSH 配置"))).click()
 await wait(()=>q('.wl-dsh-plugin')?.innerText.includes("未初始化"))
 if(selectedSource()!=="本地安装")throw Error("DSH 缺少安装来源")
 byText("桌面版",hostSheet).click()
 await wait(()=>q('.wl-dsh-plugin')?.innerText.includes("DeepSeek Harness Desktop"))
 if(q('.wl-dsh-plugin').innerText.includes("插件页管理此配置"))throw Error("不应锁定桌面配置")
 byText("在线安装",hostSheet).click()
 await wait(()=>selectedSource()==="在线安装")
 await close()
 ;(await wait(()=>Array.from(document.querySelectorAll('button[title]')).find(b=>b.title.endsWith('/Other')))).click()
 await wait(()=>q('[aria-label="项目详情"] h2')?.innerText==="Other")
 if(checkFolders()!==originalMark || !q('[data-grid] [aria-current="false"][aria-pressed="true"]'))
    throw Error("预览其他项目时当前工作区标记发生了变化")
 ;(await wait(()=>byText("工作流指南",q('[aria-label="项目详情"]')))).click()
 await wait(()=>q('dialog[open] .srp-markdown h1')?.innerText==="Other guide")
 await close()
 await click('[aria-label="项目工作流"] button:nth-child(2)')
 await read("Archived alpha","Archive document")
 await click('[aria-label="查看任务详情 · Archived alpha"]')
 await wait(()=>q('[aria-label="任务详情"] h2')?.innerText==="Archived alpha")
 await wait(()=>q('[aria-label="任务详情"]')?.innerText.includes("archive/2026-12/alpha"))
 // Opening a second workspace must honor the requested destination even
 // when Home is the remembered landing page and the editor is preloaded.
 native("projects")
 ;(await wait(()=>q('button[title$="/Project"][aria-current="false"]:enabled'))).click()
 await wait(()=>q('[aria-label="项目详情"] h2')?.innerText==="Project")
 ;(await wait(()=>byText("打开画布",q('[aria-label="项目详情"]')))).click()
 await wait(()=>{
    const editor=q('[data-testid=wl-welcome-new],.react-flow')
    return editor?.getClientRects().length && !editor.closest('[hidden],[inert]')
 })
 native("home")
 await wait(()=>q('[aria-label="工作台"] h1')?.innerText==="Project")
`
