// With npm run dev and an isolated CDP browser: node tests/projects.mjs [port]
import assert from 'node:assert/strict'
import { newTab } from './browser.mjs'

const page = await newTab('projects')
const { send, click, evaluate, until, shot } = page
const url = new URL('/tests/projects.html', process.env.WF_DEV || 'http://127.0.0.1:1420').href
const grid = 'document.querySelector("[data-grid]")'
const items = `Array.from(${grid}.children, button => button.title)`
const sort = 'document.querySelector("[aria-label=项目排序]")'
const divider = 'document.querySelector("[role=separator]")'
const width = `Number(${divider}?.ariaValueNow)`
const columns = `getComputedStyle(${grid}).gridTemplateColumns.split(" ").length`
const firstTime = `${grid}.firstElementChild.querySelector("time")`
const noDates = `!${grid}.querySelector("time") && !${grid}.parentElement.dataset.date`
async function checkList() {
  assert.equal(await evaluate(columns), 1)
  assert.ok(
    await evaluate(`Array.from(${grid}.children).every(button =>
    button.scrollWidth <= button.clientWidth && button.offsetHeight <= 46 &&
    button.scrollHeight <= button.clientHeight)`),
  )
}
const ready = () =>
  until(`!window.reloadingProjects && ${grid}?.querySelector("button:enabled")?.title`)
const size = (width) =>
  send('Emulation.setDeviceMetricsOverride', {
    width,
    height: 765,
    deviceScaleFactor: 1,
    mobile: false,
  })
const key = async (key, modifiers = 0) => {
  for (const type of ['keyDown', 'keyUp'])
    await send('Input.dispatchKeyEvent', { type, key, modifiers })
}
const point = (expression) =>
  evaluate(
    `(()=>{const r=${expression}.getBoundingClientRect();return {x:r.left+r.width/2,y:r.top+r.height/2}})()`,
  )
const mouse = (type, point, clickCount = 1) =>
  send('Input.dispatchMouseEvent', { type, button: 'left', clickCount, ...point })
async function drag(from, to, cancel = false) {
  const a = await point(`${grid}.children[${from}]`)
  const b = await point(`${grid}.children[${to}]`)
  await mouse('mousePressed', a)
  await mouse('mouseMoved', b)
  await until(`${grid}.children[${to}].hasAttribute('data-drop')`)
  if (cancel) await key('Escape')
  await mouse('mouseReleased', b)
  await until('!document.querySelector("[data-dragging], [data-drop]")')
}
async function select(value) {
  await evaluate(
    `${sort}.value='${value}'; ${sort}.dispatchEvent(new Event('change',{bubbles:true}))`,
  )
}
try {
  await size(1150)
  await send('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'dark' }],
  })
  await send('Page.navigate', { url })
  await ready()
  const initial = await evaluate(items)
  assert.equal(initial.length, 34)
  await checkList()
  assert.ok(await evaluate(noDates))
  assert.deepEqual(await evaluate('window.timeRequests'), [])
  for (const [mode, first, missing] of [
    ['created-desc', 33, 4],
    ['created-asc', 0, 4],
    ['modified-asc', 33, 5],
    ['modified-desc', 0, 5],
  ]) {
    await select(mode)
    const created = mode.startsWith('created')
    const label = created ? '创建时间' : '修改时间'
    await until(`${firstTime}?.ariaLabel?.startsWith('${label}')`)
    await checkList()
    assert.equal(await evaluate(`${grid}.parentElement.scrollTop`), 0)
    assert.ok(
      await evaluate(
        `Array.from(${grid}.children).every(b => b.querySelectorAll('time').length <= 1)`,
      ),
    )
    assert.equal(await evaluate(`${grid}.querySelectorAll('time').length`), 33)
    assert.match(await evaluate(`${grid}.lastElementChild.innerText`), /—/)
    const active = await evaluate(`${grid}.querySelector('[aria-current=true] time').innerText`)
    assert.match(active, created ? /2026.11.01.*09:30/ : /2026.12.20.*16:55/)
    const ordered = await evaluate(items)
    assert.equal(ordered[0], initial[first])
    assert.equal(ordered.at(-1), initial[missing])
    assert.equal(await evaluate('document.querySelector("article h2").innerText'), 'Workflow Lite')
  }
  assert.deepEqual(await evaluate('window.timeRequests'), ['created', 'modified'])
  await shot('split')
  await click('[aria-label="隐藏项目详情"]')
  await checkList()
  assert.ok(await evaluate(`${grid}.children[15].getBoundingClientRect().bottom <= innerHeight`))
  await shot('list')
  await click('[aria-label="显示项目详情"]')
  // Returning from the editor during a long walk must also pick up the new edit.
  await evaluate('window.delayTimes = true')
  await click('[aria-label="刷新修改时间"]')
  await until('!!window.releaseTimes')
  assert.match(await evaluate(`${firstTime}.innerText`), /2026.12.20.*16:55/)
  await evaluate('window.edited = 2; window.dispatchEvent(new Event("focus"))')
  await until(`${items}[0] === ${JSON.stringify(initial[2])}`)
  assert.match(await evaluate(`${firstTime}.innerText`), /2026.12.21.*10:00/)
  await evaluate('window.edited = undefined; window.releaseTimes(); delete window.releaseTimes')
  await click('[aria-label="刷新修改时间"]')
  await until(`${items}[0] === ${JSON.stringify(initial[0])}`)
  // A slow response from a previous sort must not replace the current dates.
  await evaluate('window.delayTimes = true')
  await click('[aria-label="刷新修改时间"]')
  await until('!!window.releaseTimes')
  await select('created-asc')
  await until(`window.cancellations === 2 && ${firstTime}?.ariaLabel.startsWith("创建时间")`)
  await evaluate(
    'window.releaseTimes(); new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))',
  )
  assert.match(await evaluate(`${firstTime}.innerText`), /2026.11.01.*09:30/)
  await select('recent')
  assert.ok(await evaluate(noDates))
  await drag(0, 2, true)
  assert.deepEqual(await evaluate(items), initial)
  await drag(2, 0)
  await until(`${sort}.value === 'custom'`)
  const manual = [initial[2], initial[0], initial[1], ...initial.slice(3)]
  assert.deepEqual(await evaluate(items), manual)
  await select('name')
  assert.ok(await evaluate(noDates))
  assert.equal(await evaluate(`${items}.filter(p=>p.includes('Project'))[0]`), initial[2])
  assert.equal(await evaluate('document.querySelector("article h2").innerText'), 'Workflow Lite')
  await select('custom')
  assert.deepEqual(await evaluate(items), manual)

  const grip = await point(divider)
  const end = { ...grip, x: 660 }
  await mouse('mousePressed', grip)
  await mouse('mouseMoved', end)
  await mouse('mouseReleased', end)
  await until(`${width} === 660`)
  await checkList()
  await evaluate(`${divider}.focus()`)
  await key('ArrowLeft')
  const adjusted = await evaluate(width)
  assert.ok(adjusted < 660)
  // A resize can remove the captured separator before pointerup is delivered.
  await mouse('mousePressed', await point(divider))
  await mouse('mouseMoved', { ...end, x: 560 })
  await until(`${width} === 560`)
  await size(500)
  await until(`!${divider}`)
  await mouse('mouseReleased', { x: 495, y: end.y })
  await size(1150)
  await until(`${divider} !== null`)
  assert.equal(await evaluate(width), adjusted, 'interrupted drag must restore the saved width')
  await evaluate(`${divider}.focus()`)
  await key('ArrowLeft')
  assert.ok((await evaluate(width)) < adjusted)
  await key('ArrowRight')
  await click('[aria-label="隐藏项目详情"]')
  assert.equal(await evaluate('!!document.querySelector("article")'), false)
  const stride = await evaluate(columns)
  assert.equal(stride, 1)
  assert.ok(await evaluate(noDates))
  await click('[data-grid] button:first-child')
  await key('ArrowDown')
  assert.equal(await evaluate('document.activeElement.title'), manual[stride])
  await key('ArrowRight', 1)
  assert.equal(await evaluate(`${items}[${stride + 1}]`), manual[stride])
  assert.equal(await evaluate('document.activeElement.title'), manual[stride])
  await click('[aria-label="图标视图"]')
  assert.ok((await evaluate(columns)) > 2)
  assert.equal(await evaluate(`${grid}.querySelectorAll('time').length`), 0)
  await select('created-desc')
  await until(`${items}[0] === ${JSON.stringify(initial.at(-1))}`)
  assert.equal(await evaluate(`${grid}.querySelectorAll('time').length`), 0)
  await select('custom')
  await drag(0, 10)
  const moved = await evaluate(items)
  assert.equal(moved[10], manual[0])
  assert.deepEqual(await evaluate('window.opened'), [])
  await shot('grid')
  // Page.reload can return while the old grid is still interactive.
  await evaluate('window.reloadingProjects = true')
  await send('Page.reload')
  await ready()
  assert.equal(await evaluate(`${grid}.dataset.grid`), 'true')
  assert.equal(await evaluate('!!document.querySelector("article")'), false)
  assert.deepEqual(await evaluate(items), moved)
  await click('[aria-label="显示项目详情"]')
  await until(`${width} === ${adjusted}`)
  await click('[aria-label="列表视图"]')
  await select('modified-desc')
  await until(`${grid}.querySelector('time') !== null`)
  for (const [w, expected] of [
    [615, 265],
    [560, 210],
    [450, null],
    [1150, adjusted],
  ]) {
    await size(w)
    // ResizeObserver updates the split after the viewport has changed.
    await until(expected === null ? `!${divider}` : `${width} === ${expected}`)
    await until(
      `innerWidth === ${w} && document.body.scrollWidth === innerWidth && ${grid}.parentElement.scrollWidth === ${grid}.parentElement.clientWidth`,
    )
    await checkList()
  }
  await click('[aria-label="搜索项目"]')
  await send('Input.insertText', { text: 'Studio' })
  await until(`${items}.length === 28`)
  await key('Escape')
  await until(`${items}.length === 34`)
  assert.deepEqual(await evaluate('window.timeRequests'), ['modified'])
  await select('custom')
  await click('[aria-label="搜索项目"]')
  await send('Input.insertText', { text: '文档站' })
  await until(`${items}.length === 2`)
  await drag(1, 0)
  const filtered = await evaluate(items)
  await click('[aria-label="搜索项目"]')
  await key('Escape')
  await until(`${items}.length === 34`)
  const result = await evaluate(items)
  assert.deepEqual(
    result.filter((p) => p.endsWith('文档站')),
    filtered,
  )
  assert.deepEqual(
    result.filter((p) => !p.endsWith('文档站')),
    moved.filter((p) => !p.endsWith('文档站')),
  )
  assert.deepEqual(await evaluate('window.opened'), [])
  await click('[data-grid] button:first-child')
  await key('Enter')
  const first = await point(`${grid}.firstElementChild`)
  for (const n of [1, 2]) {
    await mouse('mousePressed', first, n)
    await mouse('mouseReleased', first, n)
  }
  assert.deepEqual(await evaluate('window.opened'), [result[0], result[0]])
  assert.deepEqual(page.errors, [])
  console.log('项目管理排序、拖动、分栏、键盘和偏好恢复通过')
} catch (e) {
  console.error(page.errors)
  await shot('failure')
  throw e
} finally {
  await page.close()
}
