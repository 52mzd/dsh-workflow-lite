// Run against a disposable headless Chrome only. The isolated browser context
// owns its storage and tab. No Tauri command or real project is touched.
// WF_SHOTS=/tmp/wl node tests/panel.mjs 19572
import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'
import { newTab } from './browser.mjs'

function fixture() {
  if (location.origin !== 'http://127.0.0.1:1420') return
  const root = '/sample/Orbital'
  const tree = root + '/.worktrees/feature-search'
  const id = '04-18-index'
  const title = '优化离线搜索索引'
  const description = '支持本地文档的增量索引，验证离线查找和排序。'
  const prd =
    '# 离线搜索\n\n' +
    description +
    '\n\n## 验收条件\n\n- 离线查询返回最近的变更\n- 重复导入不会创建重复条目\n\n| 场景 | 期望 |\n| --- | --- |\n| 文档更新 | 只重建变化的条目 |\n| 断网搜索 | 仍能读取本地索引 |'
  const task = {
    id,
    title,
    description,
    status: 'in_progress',
    priority: 'P1',
    updated: '2026-04-18T14:00:00Z',
    archived: false,
    stale: false,
    phase: 'execute',
    prd,
    raw: { decompose_reason: '独立验证' },
    files: ['prd.md', 'implement.jsonl'],
    fileSizes: { 'prd.md': 2000, 'implement.jsonl': 400 },
    dependsOn: [],
    children: [],
    bindings: [
      { host: 'dsh', session: 'session-sample', lastSeen: '2026-04-18T13:40:00Z' },
      { host: 'codex', session: 'example-thread', lastSeen: '2026-04-18T14:00:00Z' },
    ],
  }
  const panelTask = {
    dir: id,
    title,
    status: 'in_progress',
    priority: 'P1',
    createdAt: '2026-04-18',
    worktreePath: tree,
    implDone: 1,
    implTotal: 3,
  }
  const planned = {
    dir: '04-17-export',
    title: '导出搜索结果',
    status: 'planning',
    createdAt: '2026-04-17',
  }
  const project = {
    dir: root,
    title: 'Orbital',
    hasSpecrune: true,
    platforms: { pi: true },
    version: 'v0.18.0',
  }
  const calls = (window.panelCalls = [])
  const unexpected = (window.unexpected = [])
  function reject(name) {
    unexpected.push(name)
    throw Error('Unexpected IPC ' + name)
  }
  function panel({ active, path, method }) {
    const { pathname, searchParams: q } = new URL(path, location.origin)
    const route = method + ' ' + pathname
    calls.push({ route, active, query: Object.fromEntries(q) })
    switch (route) {
      case 'GET /specrune/projects':
        return { projects: [project], active: root }
      case 'GET /specrune/version':
        return { panel: '0.3.0', cli: 'v0.18.0', project: 'v0.18.0' }
      case 'GET /specrune/ui-state':
        return {}
      case 'POST /specrune/ui-state':
        return { ok: true }
      case 'GET /specrune/refs':
        return { refs: ['main', 'feature/search'] }
      case 'GET /specrune/worktrees':
        return {
          worktrees: [
            { path: root, branch: 'main', main: true, dirty: false, lastCommit: '合并文档更新' },
            {
              path: tree,
              branch: 'feature/search',
              dirty: true,
              lastCommit: '构建增量索引',
              ahead: 3,
              behind: 0,
            },
          ],
          bases: { 'feature/search': 'main' },
        }
      case 'GET /specrune/tasks':
        return { tasks: q.get('repo') === root ? [panelTask, planned] : [], archive: [] }
      case 'GET /specrune/task':
        if (q.get('ref') !== id || q.get('repo') !== root) return reject(path)
        return {
          ...panelTask,
          docs: {
            prd: { content: prd },
            implement: { content: '- [x] 读取文档\n- [ ] 更新索引\n- [ ] 验证搜索' },
          },
          context: { implement: [{ file: 'src/index.ts', reason: '索引入口' }] },
        }
      case 'GET /specrune/project/update-check':
        return { status: 'latest' }
      case 'GET /specrune/project/inspect':
        return { isGit: true, hasSpecrune: false, platforms: {} }
      case 'GET /specrune/hosts':
        if (q.get('dir') !== root) return reject(path)
        return {
          hosts: ['pi', 'opencode', 'codex'].map((host) => ({
            host,
            manageable: true,
            dir: host === 'codex' ? root : '',
            installed: host === 'pi',
          })),
        }
      case 'POST /specrune/host':
        if (
          q.get('host') !== 'codex' ||
          q.get('verb') !== 'install' ||
          q.get('dry') !== '1' ||
          q.get('dir') !== root
        )
          return reject(path)
        return {
          ok: true,
          out: '预览将新增的项目文件\n.codex/agents/specrune-implement.toml\n.codex/agents/specrune-check.toml',
        }
      default:
        return reject(route)
    }
  }
  window.isTauri = true
  window.__TAURI_INTERNALS__ = {
    invoke: async (name, args) => {
      switch (name) {
        case 'preferences':
          return {
            tools: { dsh: 'dsh', codex: 'codex', node: 'node', specrune: 'specrune' },
            recent: [root],
          }
        case 'scan_tasks':
          return [{ ...task, ...planned, id: planned.dir, bindings: [] }, task]
        case 'task_detail':
          return args.id === id ? task : reject(name)
        case 'open_project':
          return args.root === root ? root : reject(name)
        case 'live_runs':
          return [0, []]
        case 'workflow_clients':
          return
        case 'run_history':
          return []
        case 'dsh_plugin_status':
          return {
            profile: args.profile,
            initialized: true,
            available: true,
            declared: true,
            selected: true,
            desktop: false,
          }
        case 'panel_folder':
          return '/sample/Atlas'
        case 'panel_request':
          return panel(args)
        case 'workflow_request': {
          const endpoint = args.request.target.endpoint.replace(/^workflow-lite\//, '')
          if (endpoint === 'graph/list')
            return {
              ok: true,
              value: {
                workflows: [],
                templates: { nodes: [] },
                warnings: [],
                tagColors: {},
                limits: { maxNodes: 200, saveDebounceMs: 500 },
              },
            }
          if (endpoint === 'run/list') return { ok: true, value: { instances: [] } }
          if (endpoint === 'trigger/all')
            return { ok: true, value: { triggers: [], hookOrigin: '' } }
          if (endpoint === 'memory/list') return { ok: true, value: { memories: [] } }
          return reject(endpoint)
        }
        default:
          return reject(name)
      }
    },
  }
}

const page = await newTab('panel')
const { send, evaluate, click, until, find, shot } = page

try {
  await page.visit(fixture)
  await until('document.querySelector(".crumb")?.title==="/sample/Orbital"')
  await click('.nav button', '项目管理')
  await until('!!document.querySelector(".sp-welcomeRune")')
  if (process.env.WF_SHOTS) {
    await delay(3100)
    await shot('intro')
  }
  await click('.sp-welcome')
  await until('!document.querySelector(".sp-welcome")')
  await until(
    'document.querySelectorAll(".sp-wtrow").length===2 && document.querySelectorAll("[data-sp-task]").length===2',
  )
  assert.match(
    await evaluate('document.querySelector(".sp-wtrow:not(.main)").innerText'),
    /feature\/search/,
  )
  assert.equal(await evaluate('window.panelCalls.some(c=>c.route==="GET /specrune/hosts")'), false)
  const frost =
    'getComputedStyle(document.querySelector(".sp-cards")).getPropertyValue("--sp-frost-head")'
  const lightHeader = await evaluate(frost)
  assert.ok(lightHeader)
  await shot('projects')
  await click('[data-sp-task="04-18-index"] .sp-wtbadge')
  await until(
    'document.querySelector(".sp-wtrow.hl .sp-wtbranch")?.innerText.includes("feature/search")',
  )
  await click('.sp-wtrow.hl button', '＋子分支')
  await until('document.querySelector(".sp-wtcBase")?.innerText.includes("feature/search")')
  await click('.sp-wtcType')
  await click('.srp-menu button', 'bugfix')
  await until('document.querySelector(".sp-wtcType")?.innerText.includes("bugfix")')
  await click('.sp-wtcName input')
  await send('Input.insertText', { text: 'offline-cache' })
  await until('document.querySelector(".sp-wtcResult")?.innerText.includes("bugfix/offline-cache")')
  await shot('branch')
  await click('.sp-wtcModal button', '取消')
  await click('.sp-headAdd')
  await click('.sp-wizModal .srp-segments button', '新建项目')
  await click('.sp-wizModal .srp-segments button', '本地目录')
  await click('.sp-wizModal .sp-fieldBrowse')
  await until('document.querySelector(".sp-wizModal input")?.value==="/sample/Atlas"')
  assert.equal(
    await evaluate('document.querySelector(".sp-wizModal").innerText.includes("Claude Code")'),
    false,
  )
  await click('.sp-wizModal .srp-pill', 'Codex')
  await until(
    'document.querySelector(".sp-wizModal .srp-pill[aria-pressed=true]")?.innerText==="Codex"',
  )
  await shot('wizard')
  await click('.sp-wizModal .srp-dismiss')
  await click('[data-sp-task="04-18-index"]')
  await until('document.querySelector(".sp-dheadTitle")?.innerText==="优化离线搜索索引"')
  await click('#sp-detail-tab button', 'PRD')
  await until('document.querySelector(".srp-markdown h1")?.innerText==="离线搜索"')
  await shot('prd')
  await click('.wl-enter-task', '查看绑定与编排')
  await until(
    'document.querySelectorAll(".binding").length===2 && document.querySelector(".document h1")?.innerText==="优化离线搜索索引"',
  )
  await shot('bindings')
  await click('.nav button', '项目管理')
  await click('.toolbar button', '宿主安装')
  await click('.wl-hosts button', '检查适配')
  await until('document.querySelectorAll(".wl-host").length===3')
  await shot('hosts')
  const install = '.wl-hosts .wl-host:last-of-type button'
  assert.equal(
    await evaluate(find(install) + '.closest(".wl-host").querySelector("strong").innerText'),
    'Codex',
  )
  await click(install, '安装')
  await until('document.querySelector(".wl-hosts pre")?.innerText.includes("specrune-check.toml")')
  await shot('preview')
  await click('.wl-hosts footer button', '取消')
  await click('dialog[open] .icon[title="关闭"]')
  await until('!document.querySelector("dialog[open]")')
  await send('Emulation.setDeviceMetricsOverride', {
    width: 940,
    height: 640,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await send('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'dark' }],
  })
  await until('document.documentElement.dataset.theme==="dark"')
  assert.notEqual(await evaluate(frost), lightHeader)
  await shot('compact')
  assert.equal(await evaluate('document.body.scrollWidth'), 940)
  assert.deepEqual(await evaluate('window.panelCalls.filter(c=>c.route==="POST /specrune/host")'), [
    {
      route: 'POST /specrune/host',
      active: '/sample/Orbital',
      query: { host: 'codex', verb: 'install', dir: '/sample/Orbital', dry: '1' },
    },
  ])
  assert.deepEqual(await evaluate('window.unexpected'), [])
  assert.deepEqual(page.errors, [])
  console.log('SpecRune panel UI smoke passed')
} catch (error) {
  console.error(
    await evaluate('({text:document.body.innerText.slice(-1100), unexpected:window.unexpected})'),
    page.errors,
  )
  throw error
} finally {
  await page.close()
}
