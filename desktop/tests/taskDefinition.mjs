// node --experimental-strip-types tests/studio.mjs <port> --definition
import assert from 'node:assert/strict'
import {
  existsSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  utimesSync,
  writeFileSync,
} from 'node:fs'
import { join } from 'node:path'
import { zh } from '../../src/client/i18n.ts'
import { initialState, reduce } from '../../src/client/model/editor.ts'
import { legacyTasksStarterGraph } from '../../src/client/model/library.ts'
import { SPECRUNE_STEP_PRESETS } from '../../src/sources/specrune/projection.ts'

const steps = [
  '1.0 Create task',
  '1.1 Requirement exploration',
  '1.2 Research',
  '1.3 Configure context',
  '1.4 Activate task',
  '1.5 Completion criteria',
  '2.1 Implement',
  '2.2 Review — fresh check',
  '2.3 Fix findings and re-review',
  '2.4 Rollback',
  '3.1 Debug retrospective',
  '3.2 Spec update',
  '3.3 Commit changes',
  '3.4 Wrap-up reminder',
]
const labels = Object.entries(SPECRUNE_STEP_PRESETS).map(([id, preset]) => id + ' ' + preset.label)

async function seed(host, root, name) {
  const empty = { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } }
  const { doc } = reduce(
    { ...initialState, phase: 'ready', doc: empty },
    { type: 'addGraph', ...legacyTasksStarterGraph((key) => zh[key]) },
  )
  await host.rpc('graph/create', { name })
  const { hash } = await host.rpc('graph/load', { name })
  await host.rpc('graph/save', { name, document: doc, baseHash: hash })

  const task = join(root, '.specrune', 'tasks', 'search')
  mkdirSync(task, { recursive: true })
  writeFileSync(join(root, '.specrune', 'workflow.md'), steps.map((s) => '#### ' + s).join('\n'))
  const file = join(task, 'task.json')
  writeFileSync(file, JSON.stringify({ title: '改进搜索索引', status: 'in_progress' }))
  utimesSync(file, new Date(), new Date(Date.now() + 5000))
  for (const key of ['prd', 'design', 'implement', 'review']) {
    writeFileSync(join(task, key + '.md'), '# 正文 · ' + key)
  }
  const { workflows } = await host.rpc('graph/list')
  assert.ok(
    workflows.find((w) => w.readonly).updatedAt > workflows.find((w) => w.name === name).updatedAt,
  )
}

export async function exerciseDefinition(page, host, { root, data, name, test, fixture }) {
  const { click, evaluate, find, send, shot, until } = page
  await seed(host, root, name)
  const original = join(data, 'workflows', name + '.json')
  const before = readFileSync(original, 'utf8')
  const segment = 'header.toolbar .segment button'
  const selected = (label) => find(segment, label) + '?.getAttribute("aria-pressed")==="true"'
  const editor = '.react-flow__node'
  const cards = (show = false) =>
    until(
      `(() => {
    const cards = [...document.querySelectorAll(` +
        JSON.stringify(
          show ? test('show-board') + ' [data-display]' : test('resource') + '[data-display]',
        ) +
        `)]
    return cards.length === 4 && cards.every(card => {
      const style = getComputedStyle(card)
      return !card.dataset.boardLook && !card.dataset.hideTitle && style.borderTopStyle === 'solid' && parseFloat(style.borderTopWidth)>0 && card.innerText.includes("正文 · ")
    }) && cards.some(card=>card.innerText.includes("设计文档") && card.innerText.includes("正文 · design"))
  })()`,
    )
  const assertSteps = async (ids, show = false) => {
    const selector = show ? test('show-step') : editor + ':not([data-id^="task-"])'
    const all =
      'Array.from(document.querySelectorAll(' +
      JSON.stringify(selector) +
      '),el=>el.dataset.step||el.dataset.id)'
    await until(all + '.length===' + ids.length)
    assert.deepEqual((await evaluate(all)).sort(), [...ids].sort())
    await cards(show)
  }
  const progress = async () => {
    await until(selected('跟随进度'))
    await assertSteps(['2.1', '2.2'])
    assert.deepEqual(
      (await evaluate(`${titleElements('step')}.map(el => el.textContent)`)).sort(),
      ['2.1 实现', '2.2 审查'],
    )
    await until('!!' + find(test('follow-controls')))
  }
  const complete = async (show = false) => {
    await until(selected('完整流程'))
    await assertSteps(
      steps.map((s) => s.slice(0, 3)),
      show,
    )
    assert.equal(await evaluate('!!' + find(test('launch'))), false)
  }
  const titleElements = (kind) =>
    `Array.from(document.querySelectorAll(${JSON.stringify(test(kind) + ' span')}))
      .filter(el => /^[1-3]\\.\\d /.test(el.textContent))`
  const clipped = async (kind) => {
    const titles = await evaluate(`${titleElements(kind)}.map(el => {
      const step = el.closest('[data-testid=wl-show-step]')
      const badge = step?.querySelector('[data-testid=wl-show-step-num]').getBoundingClientRect()
      const text = document.createRange()
      text.selectNodeContents(el)
      const covered = badge && [...text.getClientRects()].some(r => r.right > badge.left && r.top < badge.bottom)
      return [el.textContent, covered || !el.clientWidth || !el.clientHeight ||
        el.scrollWidth > el.clientWidth || el.scrollHeight > el.clientHeight]
    })`)
    assert.deepEqual(titles.map(([title]) => title).sort(), [...labels].sort())
    return titles.filter(([, clipped]) => clipped).map(([title]) => title)
  }
  await page.visit(fixture, root)
  await until('!!' + find(test('run-start')))
  await until('document.querySelectorAll(".react-flow__node").length===18')
  assert.ok(
    await evaluate(find(test('switcher')) + '.innerText.includes(' + JSON.stringify(name) + ')'),
  )
  await shot('definition-initial')
  await click('.nav button:has(svg.tasks)')
  await click('.task-actions button', '查看任务流')
  await progress()
  await shot('definition-progress')
  await click(segment, '完整流程')
  await complete()
  await shot('definition-complete')
  const clippedEditor = await clipped('step')
  const review = find(test('step') + ' span', '2.2 审查')
  assert.equal(await evaluate(review + '.dataset.wlTip'), '2.2 审查')
  assert.match(
    await evaluate(review + '.closest("[data-testid=wl-step]").textContent'),
    /独立检查，给出通过与否/,
  )
  await send('Emulation.setDeviceMetricsOverride', {
    width: 940,
    height: 640,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await click(test('canvas-mode-show'))
  await complete(true)
  await shot('definition-show-narrow')
  // Some Linux system fonts need more room than the default Chromium font.
  // Exercise the same two-line clamp with wider glyphs, then restore the theme.
  const setTitleFont = (font) =>
    evaluate(
      `${titleElements('show-step')}.forEach(el => el.style.fontFamily = ${JSON.stringify(font)})`,
    )
  await setTitleFont('monospace')
  const wide = await clipped('show-step')
  await shot('definition-show-wide-font')
  await setTitleFont('')
  assert.deepEqual(
    { editor: clippedEditor, show: await clipped('show-step'), wide },
    { editor: [], show: [], wide: [] },
  )
  await click(test('show-step') + '[data-step="2.2"]')
  await until(find(test('show-card')) + '?.textContent.includes("2.2 审查")')
  assert.match(
    await evaluate(find(test('show-card-prompt')) + '.textContent'),
    /项目工作流定义 · 2.2 审查/,
  )
  await shot('definition-review')
  await click(test('canvas-mode-edit'))
  await complete()
  await evaluate('window.beforeReload=true')
  await send('Page.reload')
  await until('!window.beforeReload')
  await complete()
  await shot('definition-reopened-narrow')
  await click(segment, '跟随进度')
  await progress()
  assert.equal(await evaluate('window.plans.length'), 0)
  assert.deepEqual((await host.rpc('run/list')).instances, [])
  assert.equal(readFileSync(original, 'utf8'), before)
  for (const folder of ['layouts', 'projections']) {
    const path = join(data, folder)
    if (existsSync(path)) assert.deepEqual(readdirSync(path), [])
  }
  assert.equal((await host.rpc('graph/list')).workflows.length, 2)
  assert.deepEqual(page.errors, [])
}
