//go:build darwin && !ios && integration

package webstudio

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWKWebViewRingHistory(t *testing.T) {
	launchWKTest(t, "ring-history")
}

// "Alp" matches two full pages with the live task on the second page.
func seedRingHistory(project string) error {
	tasks := filepath.Join(project, ".specrune/tasks")
	for i := range 23 {
		name := fmt.Sprintf("alpine-%02d", i)
		if err := wkWrite(filepath.Join(tasks, name, "task.json"), fmt.Sprintf(`{"title":"Alpine %d","status":"planning"}`, i)); err != nil {
			return err
		}
	}
	older := time.Now().Add(-time.Hour)
	return os.Chtimes(filepath.Join(tasks, "alpha/task.json"), older, older)
}

// Keep the manually opened list and search selection in place across a
// stop and a new turn on the same session. Only the normal live poll runs.
const exerciseRingHistory = `
Object.defineProperty(document,'hidden',{get:()=>false})
` + openRingFromHome + `
const native=action=>nsgo.postMessage('wk-test:'+action)
await wait(()=>shadow('#cls [data-project]')?.textContent.includes('对话中'))
native('restore-codex')
await wait(()=>shadow('#cls [data-project]')?.textContent.includes('Alpha'))
shadow('#oldTab').click()
const alpha=()=>Array.from(host().shadowRoot.querySelectorAll('#cls [data-project]')).find(n=>n.textContent.includes('Alpha'))
await wait(()=>host().dataset.view==='history' && shadow('#pagebar button'))
const root=shadow('#roots').value
const find=shadow('#find')
find.value='Alp'
find.dispatchEvent(new Event('input'))
shadow('#pagebar button:last-child').click()
find.focus()
find.setSelectionRange(1,2)
const row=alpha()
if(!row?.textContent.includes('跟随中'))throw Error('expected initial live history row')
for(const [action,count,label] of [['ring-end',0,'未完成'],['ring-restart',1,'跟随中']]){
  native(action)
  await wait(()=>shadow('#liveTab').textContent==='活跃 '+count)
  if(!row.textContent.includes(label) || !row.title.includes(label))throw Error(action+' expected '+label+' on '+row.textContent)
  if(host().dataset.view!=='history' || shadow('#roots').value!==root || alpha()!==row || shadow('#pagebar span').textContent!=='2 / 2' ||
      host().shadowRoot.activeElement!==find || find.value!=='Alp' || find.selectionStart!==1 || find.selectionEnd!==2)
    throw Error('activity refresh reset history selection')
}
// Unbinding leaves the conversation active. The count stays at one even
// though the archive row and its copy in the drawer must change together.
shadow('.m-btns [data-act=list]').click()
const drawer=shadow('#drawer')
const copy=Array.from(drawer.querySelectorAll('.item')).find(n=>n.textContent.includes('Alpha'))
const input=drawer.querySelector('input')
// Wait for WebKit to present the selection, then the user scroll, before
// testing whether a later poll preserves both. Neither is reapplied.
let selected=false, scrolled=false
input.addEventListener('selectionchange',()=>{selected=true},{once:true})
input.focus({preventScroll:true})
input.setSelectionRange(0,2)
await wait(()=>selected && host().shadowRoot.activeElement===input && input.selectionStart===0 && input.selectionEnd===2)
drawer.addEventListener('scroll',()=>{scrolled=true},{once:true})
drawer.scrollTop=drawer.scrollHeight
const scroll=drawer.scrollTop
if(!scroll || !copy)throw Error('expected a scrollable history drawer')
await wait(()=>scrolled)
if(drawer.scrollTop!==scroll)throw Error('drawer scrolled before unbinding')
for(const [action,label] of [['detach-codex','未完成'],['restore-codex','跟随中']]){
  native(action)
  await wait(()=>row.textContent.includes(label))
  if(shadow('#liveTab').textContent!=='活跃 1' || !copy.querySelector('em').textContent.includes(label) ||
      !copy.querySelector('span').textContent.includes(label) || drawer.scrollTop!==scroll || host().shadowRoot.activeElement!==input ||
      input.value!=='Alp' || input.selectionStart!==0 || input.selectionEnd!==2)
    throw Error([action,shadow('#liveTab').textContent,copy.textContent,scroll,drawer.scrollTop,host().shadowRoot.activeElement===input,
      input.value,input.selectionStart,input.selectionEnd].join(' / '))
}
`
