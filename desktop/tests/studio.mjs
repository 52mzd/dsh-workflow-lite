// Vite + disposable Chrome. Run after building runtime/workflow.mjs.
// WF_SHOTS=/tmp/wl node tests/studio.mjs 19572
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'
import { newTab } from './browser.mjs'

const runtime = fileURLToPath(new URL('../runtime/workflow.mjs', import.meta.url))
assert.ok(existsSync(runtime), '请先构建 desktop/runtime/workflow.mjs')
const temp = realpathSync(mkdtempSync(join(tmpdir(), 'wl-studio-')))
const root = join(temp, 'Orbital')
const home = join(temp, 'home')
const data = join(temp, 'data')
const name = '离线搜索交付'
const label = '检查索引结构'
const note = '首版交付流程'
const memory = '搜索约定'
const description = '只读取已建立的本地索引。'

// Exercise the shipped Node entry point. Never inherit a model credential,
// a user configuration directory or a real workspace from the parent.
function startHost() {
  for (const path of [home, root, data]) mkdirSync(path, { recursive: true })
  const child = spawn(process.execPath, [runtime], {
    cwd: root,
    env: {
      WF_DATA_DIR: data,
      HOME: home,
      USERPROFILE: home,
      XDG_CONFIG_HOME: home,
      XDG_DATA_HOME: home,
      TMPDIR: temp,
      PATH: process.env.PATH,
      SystemRoot: process.env.SystemRoot,
    },
    stdio: ['pipe', 'pipe', 'inherit'],
  })
  const pending = new Map()
  let next = 0
  const closed = new Promise((resolve) => child.once('close', resolve))
  closed.then(() => {
    for (const settle of pending.values()) settle({ error: '工作流服务已退出' })
  })
  createInterface({ input: child.stdout }).on('line', (line) => {
    const reply = JSON.parse(line)
    pending.get(reply.id)?.(reply)
  })
  function request(request) {
    const id = ++next
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => settle({ error: '工作流请求超时' }), 10000)
      const settle = ({ error, result }) => {
        clearTimeout(timer)
        pending.delete(id)
        if (error) reject(Error(String(error)))
        else resolve(result)
      }
      pending.set(id, settle)
      child.stdin.write(JSON.stringify({ ...request, id, root, roots: [root] }) + '\n')
    })
  }
  return {
    request,
    async rpc(target, args = {}) {
      const result = await request({ method: 'rpc', target, args })
      assert.equal(result.ok, true, JSON.stringify(result.error))
      return result.value
    },
    async close() {
      child.stdin.end()
      const timeout = setTimeout(() => child.kill(), 1500)
      await closed
      clearTimeout(timeout)
    },
  }
}

// Only workflow_request travels through CDP to the local host. Capture the
// final desktop dispatch synchronously, before either client can be started.
function fixture(root) {
  if (location.origin !== 'http://127.0.0.1:1420') return
  const pending = new Map()
  let next = 0
  window.reply = ({ id, error, result }) => {
    const promise = pending.get(id)
    pending.delete(id)
    if (error) promise.reject(Error(error))
    else promise.resolve(result)
  }
  const task = {
    id: 'search',
    title: '改进搜索索引',
    description: '',
    files: [],
    fileSizes: {},
    prd: '',
    status: 'in_progress',
    archived: false,
    stale: false,
    children: [],
    raw: { decompose_reason: '独立验证' },
    bindings: [],
  }
  window.plans = []
  window.isTauri = true
  window.__TAURI_INTERNALS__ = {
    async invoke(command, args) {
      switch (command) {
        case 'preferences':
          return {
            tools: { dsh: 'dsh', codex: 'codex', node: 'node', specrune: 'specrune' },
            recent: [root],
          }
        case 'task_detail':
          return task
        case 'scan_tasks':
          return [task]
        case 'live_runs':
          return [0, []]
        case 'workflow_clients':
          return
        case 'run_history':
          return []
        case 'workflow_request':
          return new Promise((resolve, reject) => {
            const id = ++next
            pending.set(id, { resolve, reject })
            window.workflowRpc(JSON.stringify({ id, args }))
          })
        case 'start_run':
          window.plans.push(args.plan)
          return 'intercepted-' + window.plans.length
        default:
          console.error('Unexpected desktop IPC ' + command)
          throw Error(command)
      }
    },
  }
}

const test = (id) => '[data-testid="wl-' + id + '"]'
async function exercise(page, host) {
  const { evaluate, click, find, shot, until, send } = page
  const get = (id) => find(test(id))
  const tap = (id) => click(test(id))
  const gone = (id) => until('!' + get(id))
  async function fill(id, text) {
    await click(test(id))
    await evaluate(get(id) + '.select()')
    await send('Input.insertText', { text })
    await until(get(id) + '?.value===' + JSON.stringify(text))
  }
  async function key(key) {
    for (const type of ['keyDown', 'keyUp'])
      await send('Input.dispatchKeyEvent', { type, key, code: key })
  }
  await host.rpc('memory/create', { type: 'workflow', id: 'search', name: memory })
  await send('Runtime.addBinding', { name: 'workflowRpc' })
  if (process.argv.includes('--definition')) {
    const { exerciseDefinition } = await import('./taskDefinition.mjs')
    return exerciseDefinition(page, host, { root, data, name, test, fixture })
  }
  await page.visit(fixture, root)
  await until('!!' + get('welcome-new'))
  await shot('welcome')
  await tap('welcome-new')
  await fill('rename', name)
  await key('Enter')
  await gone('rename')
  // Use real pointer events. HTML5 synthetic drops can pass even when the
  // system WebView claims the drag and never delivers a drop to the canvas.
  const preset = get('lib-preset-scan')
  const from = await until(`(() => {
    const rect = ${preset}?.getBoundingClientRect()
    return rect?.width && {x: rect.x + 28, y: rect.y + rect.height / 2}
  })()`)
  const to = await until(`(() => {
    const rect = document.querySelector('[data-wl-drop-zone]')?.getBoundingClientRect()
    return rect?.width && {x: rect.x + rect.width * .6, y: rect.y + rect.height * .42}
  })()`)
  await send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...from })
  await send('Input.dispatchMouseEvent', {
    type: 'mousePressed',
    button: 'left',
    buttons: 1,
    clickCount: 1,
    ...from,
  })
  await send('Input.dispatchMouseEvent', { type: 'mouseMoved', button: 'left', buttons: 1, ...to })
  await until('!!document.querySelector(".step-ghost[data-accept]")')
  await send('Input.dispatchMouseEvent', {
    type: 'mouseReleased',
    button: 'left',
    buttons: 0,
    clickCount: 1,
    ...to,
  })
  await until(
    `document.querySelectorAll('.react-flow__node').length===2 && !document.querySelector('.step-ghost')`,
  )
  await tap('undo')
  await until("!document.querySelector('.react-flow__node')")
  await tap('lib-blank')
  await until('!!document.querySelector(".react-flow__node")')
  await key('Escape')
  await tap('undo')
  await until("!document.querySelector('.react-flow__node')")
  await tap('starter')
  const task = join(root, '.specrune', 'tasks', 'search')
  mkdirSync(task, { recursive: true })
  writeFileSync(
    join(task, 'task.json'),
    JSON.stringify({ title: '改进搜索索引', status: 'in_progress', decompose_reason: '单项验收' }),
  )
  writeFileSync(
    join(root, '.specrune', 'workflow.md'),
    '#### 1.1 Plan\n#### 2.1 Implement\n#### 2.2 Review\n',
  )
  if (process.argv.includes('--tasks')) {
    const { exerciseTaskFlow } = await import('./taskFlow.mjs')
    return exerciseTaskFlow(page, host, { root, task, name, test, key })
  }
  await tap('starter-default')
  const step = '.react-flow__node[data-id="scan"]'
  await click(step)
  await fill('ins-label', label)
  await evaluate("window.testNativeEvent('workflow-close', 'exit-with-edits')")
  await until("window.testCloseResult?.id==='exit-with-edits'")
  assert.equal(await evaluate('window.testCloseResult.saved'), true)
  assert.equal(
    JSON.parse(readFileSync(join(data, 'workflows', name + '.json'), 'utf8')).nodes.find(
      (n) => n.id === 'scan',
    )?.data.label,
    label,
  )
  await key('Enter')
  await until(get('status') + '?.dataset.tone==="saved"')
  const graph = (await host.rpc('graph/load', { name })).document
  assert.ok(graph.nodes.some((n) => n.id === 'scan' && n.data.label === label && n.data.prompt))
  assert.ok(graph.edges.some((e) => e.source === 'scan' && e.target === 'implement'))
  const stored = JSON.parse(readFileSync(join(data, 'workflows', name + '.json'), 'utf8'))
  assert.equal(stored.nodes.find((n) => n.id === 'scan')?.data.label, label)
  await shot('editor')
  await tap('preview')
  await until(get('plan-text') + '?.textContent.includes("state.yaml")')
  assert.ok(!(await evaluate(get('plan-text') + '.textContent')).includes('workflow_lite'))
  await click(test('plan') + ' button[aria-label="关闭"]')
  await gone('plan')

  await tap('versions-open')
  await fill('ver-note', note)
  await tap('ver-save')
  await until('!!' + get('ver-1'))
  const { versions } = await host.rpc('graph/versions', { name })
  assert.equal(versions.length, 1)
  assert.equal(versions[0].note, note)
  assert.equal(versions[0].current, true)
  await shot('versions')
  await click(test('versions-dialog') + ' header button[aria-label="关闭"]')
  await gone('versions-dialog')

  await tap('hub-open')
  await until(get('hub-wf-title') + '?.textContent===' + JSON.stringify(name))
  await shot('hub')
  await tap('hub-memories')
  await until(get('hub-mem-name') + '?.textContent===' + JSON.stringify(memory))
  await fill('hub-mem-desc', description)
  await tap('hub-mem-stats')
  await fill('memver-note', '首版记忆')
  await tap('memver-save')
  await until('!!' + get('memver-1'))
  const saved = await host.rpc('memory/versions', { id: 'search' })
  assert.equal(saved.versions[0].note, '首版记忆')
  await shot('memory')
  await click(test('hub') + ' header button[aria-label="关闭"]')
  await gone('hub')
  assert.equal((await host.rpc('memory/list')).memories[0].description, description)

  // A fresh renderer must open the saved graph from the sidecar, including
  // its revision. Drop a marker on this Window so we cannot inspect stale DOM.
  await evaluate('window.beforeReload=true')
  await send('Page.reload')
  await until(
    '!window.beforeReload && ' +
      find(step) +
      '?.textContent.includes(' +
      JSON.stringify(label) +
      ')',
  )
  await until(get('versions-open') + '?.dataset.pending==="false"')
  await until(get('switcher') + '?.textContent.includes(' + JSON.stringify(name) + ')')
  await tap('fit')
  await shot('reopened')
  await tap('canvas-mode-show')
  await until('!!document.querySelector(\'[data-testid="wl-show"][data-ready]\')')
  assert.deepEqual(
    await evaluate(
      '[...document.querySelectorAll(\'[data-testid="wl-show-step"]\')].map(el=>el.dataset.step).sort()',
    ),
    ['fix', 'implement', 'report', 'review', 'scan'],
  )
  await shot('show', 1200)
  await send('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'dark' }],
  })
  await until('document.documentElement.dataset.theme==="dark"')
  await shot('dark')
  await tap('canvas-mode-edit')
  await gone('show')

  for (const [index, client] of ['Codex', 'DSH'].entries()) {
    if (index) {
      await click('.nav button', '工作流')
      await until('document.querySelector(".studio-link select option[value=search]") !== null')
      await evaluate(
        '(()=>{const el=document.querySelector(".studio-link select");el.value="search";el.dispatchEvent(new Event("change",{bubbles:true}))})()',
      )
    }
    await click('.toolbar button', client)
    await until(get('run-start') + '?.getAttribute("aria-disabled")==="false"')
    await tap('run-start')
    const goal = '验证' + client + '的离线搜索'
    await fill('ask-text', goal)
    await shot(client.toLowerCase())
    await tap('ask-run')
    const plan = await until('window.plans[' + index + ']')
    assert.equal(plan.root, root)
    assert.equal(plan.task, index ? 'search' : null)
    assert.equal(plan.name, name)
    assert.equal(plan.stages.length, 1)
    assert.equal(plan.stages[0].host, client.toLowerCase())
    assert.ok(plan.stages[0].prompt.includes(goal))
    assert.ok(plan.instance)
    const state = join(root, '.workflow-lite', 'runs', plan.instance, 'state.yaml')
    assert.ok(existsSync(state), '缺少独立实例状态')
    assert.ok(plan.stages[0].prompt.includes(plan.instance))
    await until('document.querySelector(".nav .chosen")?.textContent.includes("运行记录")')
  }
  assert.equal(await evaluate('window.plans.length'), 2)
  assert.deepEqual(page.errors, [])
}

let page, host
const trace = []
try {
  host = startHost()
  page = await newTab('studio', async ({ name, payload, executionContextId }) => {
    assert.equal(name, 'workflowRpc')
    const { id, args } = JSON.parse(payload)
    assert.equal(args.root, root)
    assert.equal(args.request.method, 'rpc')
    const target = args.request.target.endpoint
    const reply = { id }
    try {
      reply.result = await host.request(args.request)
      trace.push([target, reply.result.ok || reply.result.error])
    } catch (error) {
      reply.error = error.message
      trace.push([target, reply.error])
    }
    await page.send('Runtime.evaluate', {
      contextId: executionContextId,
      expression: 'window.reply(' + JSON.stringify(reply) + ')',
    })
  })
  await exercise(page, host)
  assert.deepEqual(
    trace.filter(([, ok]) => ok !== true),
    [],
  )
  if (process.argv.includes('--definition')) {
    console.log('Original editor · first selection, task progress and full definition passed')
  } else
    console.log(
      process.argv.includes('--tasks')
        ? 'Original editor · task template, document, preview and instance passed'
        : 'Studio UI smoke passed · Codex and DSH intercepted',
    )
} catch (error) {
  if (page) {
    console.error(
      await page.evaluate('document.body.innerText.slice(-1600)'),
      page.errors,
      trace.slice(-24),
    )
    await page.shot('failure')
  }
  throw error
} finally {
  try {
    await page?.close()
  } finally {
    await host?.close()
    rmSync(temp, { recursive: true, force: true })
  }
}
