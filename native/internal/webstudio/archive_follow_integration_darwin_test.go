//go:build darwin && !ios && integration

package webstudio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const archiveRef = ".specrune/tasks/archive/2026-12/12-01-demo"
const archiveProjection = ".dsh/workflow-lite/projections/12-01-demo.json"

const archiveWorkflow = `#### 1.0 Create task [required · once]
#### 1.1 Requirement exploration [required · repeatable]
#### 1.2 Research [optional · repeatable]
#### 1.3 Configure context [required · once]
#### 1.4 Activate task [required · once]
#### 1.5 Completion criteria
#### 2.1 Implement [required · repeatable]
#### 2.2 Review — fresh check [required · repeatable]
#### 2.3 Fix findings and re-review [required · repeatable]
#### 2.4 Rollback [on demand]
#### 3.1 Debug retrospective [on demand]
#### 3.2 Spec update [required · once]
#### 3.3 Commit changes [required · once]
#### 3.4 Wrap-up reminder
`

// A restored archive has a newer filesystem birth time than the old DSH
// projection. There is no binding, generation, per-step timestamp or saved graph.
func legacyArchiveProjection(project string) string {
	return fmt.Sprintf(`{
		"task":{"repoRoot":%q,"taskDir":%q,"taskRef":%q,"title":"归档搜索","status":"completed","phase":"finish"},
		"savedAt":"2026-12-03T17:16:15.360Z","session":"session-demo",
		"cursor":{"seq":37,"time":1796318175360},
		"steps":[
			{"id":"1.0","title":"Create task"},
			{"id":"1.3","title":"Configure context"},
			{"id":"1.4","title":"Activate task"},
			{"id":"1.5","title":"Completion criteria","inferred":true},
			{"id":"2.1","title":"Implement","via":"subagent"},
			{"id":"2.2","title":"Review — fresh check","via":"subagent"},
			{"id":"3.3","title":"Commit changes"},
			{"id":"3.4","title":"Wrap-up reminder"}
		],
		"document":{"nodes":[],"edges":[]}
	}`, project, filepath.Join(project, archiveRef), archiveRef)
}

func seedArchiveFollow(home, project string) error {
	if err := wkWrite(filepath.Join(project, ".specrune/workflow.md"), archiveWorkflow); err != nil {
		return err
	}
	for file, text := range map[string]string{
		"task.json":       `{"title":"归档搜索","status":"completed","createdAt":"2026-12-01","completedAt":"2026-12-01"}`,
		"prd.md":          "# 搜索需求\n\n" + strings.Repeat("离线时也可以搜索历史任务的标题和正文。\n", 20),
		"design.md":       "# 本地索引设计\n",
		"implement.md":    "# 建库清单\n",
		"review.md":       "# 搜索复查结果\n",
		"implement.jsonl": "{\"file\":\"design.md\"}\n",
		"check.jsonl":     "{\"file\":\"prd.md\"}\n",
	} {
		if err := wkWrite(filepath.Join(project, archiveRef, file), text); err != nil {
			return err
		}
	}
	return wkWrite(filepath.Join(home, archiveProjection), legacyArchiveProjection(project))
}

func TestWKWebViewArchiveFollow(t *testing.T) {
	home := launchWKTest(t, "archive-follow")
	got, err := os.ReadFile(filepath.Join(home, archiveProjection))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != legacyArchiveProjection(filepath.Join(home, "Project")) {
		t.Fatal("查看归档任务不应修改 DSH 投影")
	}
}

const exerciseArchiveFollow = `
	const q=selector=>document.querySelector(selector)
	await wait(()=>q('[aria-label="工作台"]') && q(".react-flow,[data-testid=wl-welcome-new]"))
	nsgo.postMessage("wk-test:tasks")
	const tabs=await wait(()=>q('[aria-label="任务范围"]'))
	Array.from(tabs.querySelectorAll('button')).find(b=>b.innerText.includes('已归档')).click()
	;(await wait(()=>q('button[aria-label="查看任务流 · 归档搜索"]:enabled'))).click()

	// Eight historical steps, plus the step supported by the PRD.
	const names={
		"1.0":"创建任务", "1.1":"需求探索", "1.3":"配置上下文", "1.4":"激活任务",
		"1.5":"完成标准", "2.1":"实现", "2.2":"审查", "3.3":"提交", "3.4":"汇总"
	}
	const node=id=>q('.react-flow__node[data-id="'+id+'"]')
	const step=id=>node(id)?.querySelector('[data-testid="wl-step"]')
	await wait(()=>step("3.4") && q('[data-view="progress"]:not([hidden])'))
	const cards=Array.from(document.querySelectorAll('.react-flow__node [data-testid="wl-step"]'))
	if(cards.length!==9 || !Object.entries(names).every(([id,name])=>step(id)?.textContent.includes(id+' '+name)))
		throw Error("归档步骤不符 "+JSON.stringify(cards.map(c=>c.textContent)))
	if(cards.some(c=>c.dataset.run))throw Error("历史流程不显示待执行或运行标记")
	if(!step("1.5").textContent.includes("推断") || !["2.1","2.2"].every(id=>step(id).textContent.includes("子代理")))throw Error("丢失归档步骤来源")
	const docs={
		"task-prd":["任务 PRD","搜索需求"], "task-design":["设计文档","本地索引设计"],
		"task-implement":["实施计划","建库清单"], "task-review":["审查报告","搜索复查结果"]
	}
	await wait(()=>document.querySelectorAll('.react-flow__node [data-testid="wl-resource"]').length===4 &&
		Object.entries(docs).every(([id,[name,heading]])=>{
			const card=node(id)
			return card?.textContent.includes(name) && card.textContent.includes(heading)
		}))

	const ids=Object.keys(names)
	const chain=ids.slice(1).map((to,i)=>ids[i]+"->"+to)
	const files=["task-prd","task-design","task-implement"].flatMap(id=>["1.1->"+id,id+"->2.1"])
	const expected=[...chain,...files,"2.2->task-review"]
	const edges=()=>Array.from(document.querySelectorAll('.react-flow__edge[data-id]'),e=>e.dataset.id)
	await wait(()=>edges().length>=expected.length)
	const actual=edges()
	if(actual.length!==expected.length || !expected.every(id=>actual.includes(id)))
		throw Error("归档连线不符 "+JSON.stringify(actual))
`
