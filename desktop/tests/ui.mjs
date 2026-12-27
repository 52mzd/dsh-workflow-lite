// Run only on the disposable Chrome profile from tests/lib/cdp-chrome-launch.mjs.
import assert from 'node:assert/strict'
import { openPage, waitFor } from '../../tests/lib/cdp-session.mjs'
import { writeFileSync } from 'node:fs'
import { installEvents } from './browser.mjs'
const p = await openPage('http://127.0.0.1:' + Number(process.argv[2]))
const { send, evaluate } = p
const url = 'http://127.0.0.1:1420/'
const fixture = () => {
  if (location.origin !== 'http://127.0.0.1:1420') return
  localStorage.removeItem('wl.flows.v1')
  localStorage.removeItem('wl.profile')
  localStorage.removeItem('wl.flow')
  const root = '/sample/Orbital'
  const task = {
    id: '04-18-index',
    title: '优化离线搜索索引',
    status: 'in_progress',
    priority: 'P1',
    description: '支持本地文档的增量索引，验证离线查找和排序。',
    updated: '2026-04-18T14:00:00Z',
    archived: false,
    stale: false,
    phase: 'execute',
    prd: '# 搜索索引',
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
  let run
  window.answers = []
  window.isTauri = true
  window.__TAURI_INTERNALS__ = {
    invoke: async (name, args) => {
      switch (name) {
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
          throw Error(endpoint)
        }
        case 'preferences':
          return { tools: { dsh: 'dsh', codex: 'codex', specrune: 'specrune' }, recent: [root] }
        case 'scan_tasks':
          return [task]
        case 'task_detail':
          return task
        case 'live_runs':
          return run?.status === 'waiting' ? [0, [run]] : [run ? 1 : 0, []]
        case 'workflow_clients':
          return
        case 'run_history':
          return run ? [run] : []
        case 'start_run':
          run = {
            id: '1',
            status: 'waiting',
            index: 0,
            plan: args.plan,
            started: Date.now(),
            question: {
              id: 'input',
              kind: 'input',
              items: [
                {
                  id: 'mode',
                  question: '选择索引策略',
                  options: [{ label: '增量更新' }, { label: '全量更新' }],
                },
                {
                  id: 'scope',
                  question: '搜索哪些内容？',
                  multiSelect: true,
                  isOther: true,
                  options: [{ label: '标题' }, { label: '正文' }],
                },
              ],
            },
            outputs: [
              { session: 'session-sample', text: '调研结果', activities: ['SpecRune · 1.2'] },
            ],
          }
          return '1'
        case 'answer_request':
          if (args.key === 'input' || args.key === 'follow-up') {
            window.answers.push(args.input)
            run.question =
              args.key === 'input'
                ? {
                    id: 'follow-up',
                    kind: 'input',
                    items: [{ id: 'extra', question: '还有补充吗？', isOther: true }],
                  }
                : { id: 'q', message: '允许测试操作？', kind: 'approval' }
            return
          }
          if (args.key !== 'q' || args.allow) throw Error('must decline')
          run.status = 'stopped'
          run.question = null
          return
        default:
          throw Error(name)
      }
    },
  }
}
const until = (expr) => waitFor(p, expr, { timeoutMs: 4000, intervalMs: 80 })
async function click(sel) {
  const el = 'document.querySelector(' + JSON.stringify(sel) + ')'
  await until('!!' + el)
  await evaluate(el + '.click()')
}
async function shot(name) {
  if (!process.env.WF_SHOTS) return
  await new Promise((resolve) => setTimeout(resolve, 270))
  const { data } = await send('Page.captureScreenshot', { format: 'png' })
  writeFileSync(process.env.WF_SHOTS + '/' + name + '.png', Buffer.from(data, 'base64'))
}
const { identifier } = await send('Page.addScriptToEvaluateOnNewDocument', {
  source: '(' + fixture.toString() + ')();(' + installEvents.toString() + ')()',
})
try {
  await send('Emulation.setDeviceMetricsOverride', {
    width: 1210,
    height: 784,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await send('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'light' }],
  })
  await p.navigate(url)
  await click('.nav button:nth-child(5)')
  await until('document.querySelectorAll(".node").length===3')
  await shot('workflow')
  await click('[title="复制步骤"]')
  await until('document.querySelectorAll(".node").length===4')
  await click('[title="删除步骤"]')
  await until('document.querySelectorAll(".node").length===3')
  await click('.bottom button.glass:last-child')
  await until('!!document.querySelector("dialog pre")')
  await click('dialog .icon')
  await click('.nav button:nth-child(2)')
  await until('document.querySelectorAll(".binding").length===2')
  await shot('monitor')
  await click('.document .primary')
  await until('document.querySelectorAll(".dispatch").length===3')
  await shot('launch')
  await click('dialog .primary')
  await until('document.querySelectorAll(".approval fieldset").length===2')
  assert.equal(await evaluate('document.querySelector(".approval .primary").disabled'), true)
  await click('.approval [type=radio]')
  await click('.approval [type=checkbox]')
  await evaluate('document.querySelector(".approval textarea").focus()')
  await send('Input.insertText', { text: '标签' })
  await until('!document.querySelector(".approval .primary").disabled')
  await shot('questions')
  await click('.approval .primary')
  await until('document.querySelectorAll(".approval fieldset").length===1')
  assert.equal(await evaluate('document.querySelector(".approval textarea").value'), '')
  assert.equal(await evaluate('document.querySelector(".approval .primary").disabled'), true)
  await click('.approval .secondary')
  await until('document.querySelector(".approval")?.textContent.includes("允许测试操作")')
  assert.deepEqual(await evaluate('window.answers'), [
    {
      kind: 'submit',
      answers: [
        { id: 'mode', selected: ['增量更新'] },
        { id: 'scope', selected: ['标题'], custom: '标签' },
      ],
    },
    { kind: 'cancel' },
  ])
  await shot('approval')
  await click('.approval .secondary')
  await until('!!document.querySelector(".status.stopped")')
  await click('.nav button:nth-child(4)')
  await until('document.querySelectorAll(".clientrow[data-kind=task]").length===2')
  await until('document.querySelectorAll(".clientrow[data-kind=run]").length===1')
  await click('.clientrow[data-kind=run]')
  await until('!!document.querySelector(".document .status.stopped")')
  await click('.nav button:nth-child(4)')
  await click('.clientrow[data-kind=task]')
  await until('!!document.querySelector(".milestone")')
  await click('.nav button:nth-child(5)')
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
  await shot('compact')
  assert.equal(await evaluate('document.body.scrollWidth'), 940)
  assert.deepEqual(p.errors, [])
  console.log('Desktop UI smoke passed')
} finally {
  await send('Page.removeScriptToEvaluateOnNewDocument', { identifier })
  p.close()
}
