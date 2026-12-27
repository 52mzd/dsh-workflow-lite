//go:build darwin && !ios && integration

package webstudio

import "testing"

func TestWKWebViewRing(t *testing.T) {
	launchWKTest(t, "ring")
}

// Home can accept a click while its background editor is still starting.
// Wait for the initial layout, then hit-test the button before switching modes.
const openRingFromHome = `
const host = () => document.querySelector('#host-neural')
const shadow = s => host()?.shadowRoot?.querySelector(s)
const entry = await wait(()=>{
  if (host()) throw Error('ring should be lazy')
  const canvas=document.querySelector('[data-testid=wl-root]:not([data-booting]) :is(.react-flow,[data-testid=wl-welcome-new])')
  if (!canvas?.clientWidth || !canvas.clientHeight) return false
  const button=document.querySelector('button[data-testid=home-ring]:enabled')
  if (!button || button.closest('[inert]')) return false
  const {x,y,width,height}=button.getBoundingClientRect()
  return width>0 && height>0 && button.contains(document.elementFromPoint(x+width/2,y+height/2)) && button
})
entry.click()
`

// WebKit can occlude the CI window even when it is floating. Drive visibility
// explicitly, while keeping the native web bridge, registry, and reader real.
const exerciseRing = `
let occluded=false
Object.defineProperties(document,{
 hidden:{get:()=>occluded},
 visibilityState:{get:()=>occluded?'hidden':'visible'}
})
const visibility = hidden => {
 occluded=hidden
 document.dispatchEvent(new Event('visibilitychange'))
}
` + openRingFromHome + `
const btn = s=>document.querySelector(s)
const switching = () => btn('#root').inert
const click = async s => {const node=shadow(s);if(!node)throw Error('Missing '+s+' in '+shadow('#taskName')?.textContent);node.click()}
const home=()=>nsgo.postMessage('wk-test:home')
const ready=()=>host() && !host().inert && !host().hidden && !host().hasAttribute('data-checking')
await wait(()=>shadow('#oldTab') && !switching())
if (!document.body.hasAttribute('data-ring-shell'))throw Error('missing immersive mode')
const ring=host()
const width=innerWidth
if(Math.abs(ring.getBoundingClientRect().width-width)>1)throw Error('ring is inset')
await click('.tools [data-work=console]')
await wait(()=>btn('dialog[data-ring-menu][open]'))
btn('dialog [data-page=settings]').click()
await wait(()=>btn('[data-ring-console=settings] [data-command=hosting]'))
btn('[aria-label="返回星环"]').click()
await wait(ready)
await click('#oldTab')
const alpha=await wait(()=>Array.from(host().shadowRoot.querySelectorAll('#cls [data-project]')).find(n=>n.textContent.includes('Alpha')))
const geometry = () => JSON.stringify(['#gl','.lt','.hd','.tools','.bs'].map(s=>shadow(s)?.getBoundingClientRect()))
const original=geometry()
alpha.click()
await wait(()=>shadow('#cls [data-step="2.1"]'))
await click('#cls [data-step="2.1"]')
await wait(()=>shadow('#stepCode').textContent==='2.1')
if(original!==geometry()) throw Error('task moved ring')
await click('[data-pane=docs]')
await wait(()=>btn('.ring-task-pane')?.innerText.includes('Current document'))
await click('#lens')
await wait(()=>btn('[data-workspace=task] .react-flow__node'))
await click('#lens')
await wait(()=>shadow('#flow').hidden)
visibility(true)
if (!host().hasAttribute('data-checking')) throw Error('hidden scene did not pause')
visibility(false)
await wait(ready)
await click('#manageTab')
await wait(()=>btn('[aria-label="项目管理"] [aria-label="项目排序"]'))
if (!host().inert || host().hidden || host()!==ring || original!==geometry())throw Error('project library replaced the ring')
if(!btn('[data-ring-console=projects] [data-command=choose]'))throw Error('shared project toolbar missing')
;(await wait(()=>btn('button[aria-label="宿主安装"]'))).click()
const hostDialog=await wait(()=>btn('dialog[aria-label="宿主安装"][open]'))
Array.from(hostDialog.querySelectorAll('[aria-label="安装范围"] button')).find(b=>b.innerText.trim()==="全局").click()
const source=()=>hostDialog.querySelector('[aria-label="安装来源"] [aria-pressed=true]')?.innerText.trim()
await wait(()=>source()==="本地安装")
hostDialog.querySelector('[aria-label="安装来源"] button:last-child').click()
await wait(()=>source()==="在线安装")
if(!host().inert || host().hidden || host()!==ring || original!==geometry())throw Error('hosting replaced the ring')
hostDialog.querySelector('[aria-label="关闭宿主安装"]').click()
await wait(()=>!btn('dialog[aria-label="宿主安装"][open]'))
btn('[data-ring-console=projects] [data-command=add-project]').click()
await wait(()=>btn('dialog[aria-label="添加项目"][open]'))
const setup=btn('dialog[aria-label="添加项目"]')
setup.dispatchEvent(new Event('cancel',{cancelable:true}))
await wait(()=>!btn('dialog[aria-label="添加项目"][open]'))
// A project switch recreates the editor and its storage scope. The scene
// should only reload the reader if the selected task loses authorization.
for (const name of ['Other','Project']) {
  const row=await wait(()=>btn('button[title$="/'+name+'"][aria-current="false"]:enabled'))
  row.dispatchEvent(new MouseEvent('dblclick',{bubbles:true}))
  await wait(()=>btn('[data-ring-console=studio]'))
  if(host()!==ring)throw Error('workspace switch discarded the ring')
  btn('[data-page=projects]').click()
  await wait(()=>btn('button[title$="/'+name+'"][aria-current="true"]'))
}
btn('[aria-label="返回星环"]').click()
await wait(()=>ready() && shadow('#stepCode').textContent==='2.1')
await click('.tools [data-work=flows]')
await wait(()=>host().inert && btn('[data-ring-console=studio] .original-studio:not([hidden])'))
if (host()!==ring || host().hidden || original!==geometry())throw Error('editor replaced ring')
home()
await wait(ready)
await click('#exitTask')
await wait(()=>shadow('#cls [data-project]'))
const list=shadow('#roots')
const other=await wait(()=>[...list.options].find(option=>option.text.includes('Other')))
list.value=other.value
list.dispatchEvent(new Event('change'))
const archived=await wait(()=>Array.from(host().shadowRoot.querySelectorAll('#cls [data-project]')).find(n=>n.textContent.includes('Archived alpha')))
archived.click()
await wait(()=>shadow('#taskName').textContent==='Archived alpha')
await click('#cls [data-step]')
await click('[data-pane=docs]')
// Archived tasks can lack a verified attachment on the selected step.
const files=await wait(()=>btn('.ring-task-pane select'))
const prd=[...files.options].find(o=>o.value.includes('prd.md'))
if (!prd) throw Error('PRD missing: '+files.textContent)
files.value=prd.value
files.dispatchEvent(new Event('change',{bubbles:true}))
await wait(()=>btn('.ring-task-pane')?.innerText.includes('Archive document'))
await click('#lens')
await wait(()=>btn('[data-workspace=task] .react-flow__node'))
await click('#manageTab')
await wait(()=>host().inert && btn('[data-ring-console=projects]'))
nsgo.postMessage('wk-test:ring-revoke')
await wait(()=>ready() && host().dataset.view==='history')
await wait(()=>!btn('.ring-task-pane')?.textContent.includes('Archive document'))
if(shadow('#taskName').textContent || btn('[data-workspace=task] .react-flow__node') || !shadow('#dialogue').hidden)throw Error('revoked content retained')
await click('.tools [data-viewmode=classic]')
await wait(()=>!host() && btn('[data-testid=home-ring]') && !switching())
if (document.body.hasAttribute('data-ring-shell') || btn('[data-ring-console]')) throw Error('ring chrome still present')
`
