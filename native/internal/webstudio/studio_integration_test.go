//go:build integration && (windows || (darwin && !ios))

package webstudio

import (
	"os"
	"path/filepath"
)

// Exercise the packaged task reader and the original canvas with local
// history only. Neither a running client nor a user's project is needed.
func seedStudioTask(project string) error {
	dir := filepath.Join(project, ".specrune")
	if err := os.MkdirAll(filepath.Join(dir, "tasks", "studio"), 0700); err != nil {
		return err
	}
	for name, content := range map[string]string{
		"workflow.md":            "#### 1.0 Create task\n#### 1.1 Plan\n#### 2.1 Implement\n#### 2.2 Review\n",
		"tasks/studio/task.json": `{"title":"视图切换","status":"in_progress"}`,
		"tasks/studio/prd.md":    "# 任务文档验证\n\n验证星环画布与任务文档。\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			return err
		}
	}
	return nil
}

const watchPageErrors = `
			window.problems=[]
			addEventListener("error", e=>problems.push(e.message || e.target.src || e.target.href), true)
			addEventListener("unhandledrejection", e=>problems.push(String(e.reason)))
			addEventListener("securitypolicyviolation", e=>problems.push(e.violatedDirective+" "+e.blockedURI))`

// Decline just the ring's WebGL context, leaving the real 2D pipeline,
// fonts, animation clock and editor in the native WebView intact.
const withoutOrbitWebGL = `
;(() => {
  const get = HTMLCanvasElement.prototype.getContext
  HTMLCanvasElement.prototype.getContext = function(kind, ...args) {
    if (this.id==='gl' && kind.includes('webgl')) return null
    return get.call(this,kind,...args)
  }
  window.expectCanvasOrbit=true
})()`

// Waiting on the real DOM leaves both the upstream poller and the shell
// refresh loop untouched. Any page error or policy violation fails the test.
func webViewScript(check string) string {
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

// Run this exact sequence on WKWebView and WebView2. It is deliberately
// independent of the floating monitor and uses the shipped studio bundle.
const exerciseStudio = `
const phase = name => nsgo.postMessage("studio-phase:"+name)
const q = s => document.querySelector(s)
const host = () => q('#host-neural')
const shadow = s => host()?.shadowRoot?.querySelector(s)
const visible = node => node && node.getClientRects().length && getComputedStyle(node).visibility==='visible'
const available = s => Array.from(host()?.shadowRoot?.querySelectorAll(s) ?? []).find(visible)
const ready = () => host() && !q('#root').inert && !host().inert && !host().hasAttribute('data-checking')
const classic = () => !host() && !q('#root').inert && visible(q('[data-testid=home-ring]'))

phase('classic workbench and project')
await wait(()=>classic() && q('[aria-label="工作台"] h1')?.textContent==='Project' && visible(q('[data-testid=home-new]')))
if (q('[aria-label="常用入口"]')?.querySelectorAll('button[data-kind]').length!==3)
  throw Error('missing classic shortcuts')
q('[data-testid=home-ring]').click()
phase('enter full ring')
const ring = await wait(host)
const canvas = await wait(()=>shadow('#gl'))

// Read the actual surface in the same frame, before WebGL may discard it.
const backend = await wait(()=>canvas.dataset.renderer || (!shadow('#glFail')?.hidden && 'failed'))
if(!['canvas','webgl'].includes(backend) || (window.expectCanvasOrbit && backend!=='canvas'))
  throw Error('unexpected ring renderer: '+backend)
phase('first '+backend+' frame')
const sample = document.createElement('canvas')
sample.width=sample.height=48
const ctx = sample.getContext('2d')
const checkFrame = async () => {
  let drawn=false, queued=false
  await wait(()=>{
    if(!shadow('#glFail')?.hidden)throw Error('3D renderer unavailable')
    if(!queued && !drawn){
      queued=true
      requestAnimationFrame(()=>{
        queued=false
        if(!canvas.width || !canvas.height || !visible(canvas))return
        ctx.drawImage(canvas,0,0,48,48)
        const rgba=ctx.getImageData(0,0,48,48).data
        let bright=0
        for(let i=0; i<rgba.length; i+=4) if(rgba[i]+rgba[i+1]+rgba[i+2]>210)bright++
        drawn=bright>=6
      })
    }
    return drawn
  })
}
await checkFrame()
await wait(()=>ready() && available('[data-work=console]'))
if(!document.body.hasAttribute('data-ring-shell') || Math.abs(ring.getBoundingClientRect().width-innerWidth)>1)
  throw Error('ring does not fill the studio')

phase('compact studio controls')
const reachable = selector => {
  const el=available(selector)
  if(!el)return false
  const {x,y,width,height}=el.getBoundingClientRect()
  return height>=24 && width>=24 && el.contains(ring.shadowRoot.elementFromPoint(x+width/2,y+height/2))
}
ring.style.width='min(760px,100%)'
await wait(()=>ring.classList.contains('compact') && reachable('[data-work=console]') && reachable('[data-viewmode=classic]'))
ring.style.removeProperty('width')
await wait(()=>reachable('[data-work=console]') && Math.abs(ring.getBoundingClientRect().width-innerWidth)<1)

phase('task history, document and original workflow canvas')
shadow('#oldTab').click()
;(await wait(()=>shadow('#cls [data-project]'))).click()
;(await wait(()=>shadow('#cls [data-step]'))).click()
const selectedStep=await wait(()=>shadow('#stepCode').textContent)
shadow('[data-pane=docs]').click()
await wait(()=>q('.ring-task-pane')?.textContent.includes('任务文档验证'))
shadow('#lens').click()
await wait(()=>q('[data-workspace=task] .react-flow__node'))
// Regression: in compact + flat mode the hidden footer once consumed
// the entire canvas. Resizing only the host does not trigger the viewport
// media query, so apply the same hidden-footer state explicitly.
const footer=shadow('.mini > div:last-child')
footer.hidden=true
ring.style.width='min(680px,100%)'
ring.style.height='min(450px,100%)'
await wait(()=>ring.classList.contains('compact') && ring.style.getPropertyValue('--mini-foot')==='0px' && shadow('#flow').getBoundingClientRect().height>200)
footer.hidden=false
ring.style.removeProperty('width')
ring.style.removeProperty('height')
shadow('#lens').click()
await wait(()=>shadow('#flow').hidden && reachable('[data-work=console]'))

phase('project management')
available('[data-work=console]').click()
;(await wait(()=>q('dialog[data-ring-menu][open] [data-page=projects]'))).click()
await wait(()=>visible(q('[data-ring-console=projects] [aria-label="项目排序"]')))
if(host()!==ring || !ring.inert)throw Error('project panel lost or failed to suspend the ring')
// Leave the scene parked past the transient render target eviction delay.
await new Promise(resolve=>setTimeout(resolve,1750))
phase('workflow editor')
q('[data-ring-console=projects] [data-page=studio]').click()
await wait(()=>visible(q('[data-ring-console=studio] [data-testid=wl-welcome-new], [data-ring-console=studio] .react-flow')))
phase('return to ring')
q('[aria-label="返回星环"]').click()
await wait(()=>ready() && available('[data-viewmode=classic]'))
if(host()!==ring || shadow('#gl')!==canvas || q('[data-ring-console]'))throw Error('editor replaced the scene')
if(shadow('#stepCode').textContent!==selectedStep)throw Error('lost task selection')
await checkFrame()
phase('return to classic workbench')
available('[data-viewmode=classic]').click()
await wait(classic)
if(document.body.hasAttribute('data-ring-shell') || canvas.isConnected)throw Error('stale ring after exit')
`
