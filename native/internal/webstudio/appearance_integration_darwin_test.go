//go:build darwin && !ios && integration

package webstudio

import "testing"

func TestWKWebViewAppearance(t *testing.T) {
	launchWKTest(t, "appearance")
}

const exerciseAppearance = `
  const native = action=>nsgo.postMessage('wk-test:'+action)
  const exerciseHover = async portrait=>{
    const cels = [...portrait.querySelectorAll(':scope > span')]
    const bounds = portrait.getBoundingClientRect()
    if(cels.length!==8 || !bounds.height)throw Error('expected eight stacked mascot poses')
    const sample = ()=>{
      const frame = Number(portrait.dataset.frame)
      const visible = cels.filter(el=>getComputedStyle(el).visibility==='visible')
      if(visible.length!==1 || visible[0]!==cels[frame])throw Error('overlapping or missing pose '+frame)
      const rect = visible[0].getBoundingClientRect()
      if(['x','y','width','height'].some(key=>Math.abs(rect[key]-bounds[key])>1))
        throw Error('mascot moved at pose '+frame+' '+JSON.stringify(rect))
      return frame
    }
    const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
    const play = async (type, interrupt=false)=>{
      const entering = type==='pointerover'
      const arrived = frame=>interrupt ? frame>=3 && frame<7 : frame===(entering ? 7 : 0)
      // Record the commits even if WebKit coalesces refreshes. Also inspect
      // geometry on every repaint to catch interpolation between commits.
      const poses = [sample()]
      const record = ()=>{
        const next = Number(portrait.dataset.frame)
        if(next!==poses.at(-1))poses.push(next)
      }
      const observer = new MutationObserver(record)
      observer.observe(portrait,{attributes:true,attributeFilter:['data-frame']})
      try{
        portrait.dispatchEvent(new PointerEvent(type,{bubbles:true,pointerType:'mouse'}))
        for(const start=performance.now();performance.now()-start<3000;){
          await new Promise(requestAnimationFrame)
          if(arrived(sample()))break
        }
      }finally{
        observer.disconnect()
      }
      const step = entering ? 1 : -1
      const skipped = poses.some((n,i)=>i>0 && n-poses[i-1]!==step)
      if(!arrived(poses.at(-1)) || (reduced ? poses.length!==2 : skipped))
        throw Error('unexpected mascot sequence on '+type+': '+poses)
    }
    if(sample()!==0)throw Error('mascot is not idle')
    await play('pointerover')
    await play('pointerout')
    if(!reduced){
      await play('pointerover',true)
      await play('pointerout')
    }
  }
  const checkHome = async()=>{
    const portrait = await wait(()=>document.querySelector('[data-testid="workbench-mascot"]'))
    if(!portrait.getBoundingClientRect().width)throw Error('mascot not displayed')
    if(['::before','::after'].some(p=>getComputedStyle(portrait,p).content!=='none'))
      throw Error('unexpected frame around the mascot')
    const sheets = new Set()
    for(const cel of portrait.querySelectorAll('span')){
      const url = [null,'::before'].map(pseudo=>getComputedStyle(cel,pseudo).backgroundImage)
        .join(' ').match(/url\(["']?([^"')]+\.webp)["']?\)/)
      if(!url)throw Error('missing workbench artwork for '+cel.className)
      sheets.add(url[1])
    }
    if(!sheets.size)throw Error('missing workbench artwork')
    for(const url of sheets){
      const image = new Image()
      image.src = url
      await image.decode()
    }
    const shortcuts = document.querySelectorAll('[aria-label="常用入口"] button[data-kind]')
    if(Array.from(shortcuts, b=>b.dataset.kind).join()!=='studio,relay,tasks')throw Error('missing workbench shortcuts')
    if(document.querySelector('[data-studio-skin],[data-testid="astral-art"]'))throw Error('legacy studio skin applied')
    return portrait
  }
  await wait(()=>document.querySelector('[data-testid=wl-welcome-new],.react-flow'))
  const portrait = await checkHome()
  if(!sessionStorage.getItem('appearanceChecked')){
    await exerciseHover(portrait)
    native('settings')
    await wait(()=>document.querySelector('[aria-label="默认执行客户端"]'))
    if(document.querySelector('[data-skin]') || document.body.innerText.includes('星环'))throw Error('legacy skin picker still visible')
    native('home')
    await checkHome()
    sessionStorage.setItem('appearanceChecked','1')
    return 'reload'
  }
`
