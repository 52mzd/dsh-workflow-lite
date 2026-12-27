//go:build darwin && !ios && integration

package webstudio

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWKWebViewRingLive(t *testing.T) {
	launchWKTest(t, "ring-live")
}

func seedRingLive(home, project string) error {
	if err := seedFollow(home, project); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(project, ".specrune/.runtime/sessions/codex_example.json")); err != nil {
		return err
	}
	event := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"item_completed","turn_id":"live","item":{"type":"CommandExecution","status":"completed","exit_code":0,"cwd":%q,"command":["/bin/zsh","-lc","specrune task current"]}}}`+"\n",
		time.Now().UTC().Format(time.RFC3339Nano), "file://"+project)
	return appendStep(filepath.Join(home, codexLog), launcherCodexTurn("task_started", "live")+event)
}

// One running turn can issue SpecRune commands, bind a task, then finish
// that task before the conversation ends. No reload or tab switch is needed.
const exerciseRingLive = `
Object.defineProperty(document,'hidden',{get:()=>false})
` + openRingFromHome + `
const text=s=>shadow(s)?.textContent
const row='#cls [data-project]'
const unbound=()=>host()?.dataset.view==='live' && text(row)?.includes('查询任务') && text('#bOut')==='0'
const native=action=>nsgo.postMessage('wk-test:'+action)
await wait(unbound)
if(text('#liveTab')!=='活跃 1' || text('#cwR')!=='0' || !text(row).includes('对话中'))throw Error('conversation counted as task or step')
shadow(row).click()
await wait(()=>text('#notice')?.includes('自动跟随'))
native('restore-codex')
await wait(()=>text(row)?.includes('Alpha') && text('#bOut')==='1')
if(text('#liveTab')!=='活跃 1')throw Error('duplicate project on binding')
shadow(row).click()
await wait(()=>shadow('#cls [data-step="2.1"]'))
shadow('#exitTask').click()
native('detach-codex')
await wait(unbound)
native('ring-end')
await wait(()=>text('#liveTab')==='活跃 0' && !shadow(row))
`
