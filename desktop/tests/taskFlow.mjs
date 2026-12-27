// Run via node tests/studio.mjs <port> --tasks. Use the original editor,
// real snapshots and a temporary task directory. Intercept only the final client launch.
import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'

export async function exerciseTaskFlow(page, host, { root, task, name, test, key }) {
  const { evaluate, click, send, find, shot, until } = page
  const get = (id) => find(test(id))
  const tap = (id) => click(test(id))
  const gone = (id) => until('!' + get(id))
  writeFileSync(
    join(root, '.specrune', 'workflow.md'),
    '#### 1.0 创建任务\n#### 1.1 需求探索\n#### 1.2 调研\n#### 1.3 配置上下文\n#### 1.4 激活任务\n#### 1.5 完成标准\n#### 2.1 实现\n#### 2.2 审查\n#### 2.3 修复\n#### 2.4 回滚\n#### 3.1 调试复盘\n#### 3.2 更新规范\n#### 3.3 提交\n#### 3.4 汇总\n',
  )
  writeFileSync(
    join(task, 'prd.md'),
    '# 离线搜索\n\n离线时也可以查阅已建立的本地索引。\n\n- 从工作区标题和正文搜索\n- 前 20 条结果按相关度排序\n- 支持键盘打开结果',
  )
  writeFileSync(
    join(task, 'design.md'),
    '# 设计方案\n\n采用增量索引。只同步有变更的文档。\n\n| 层级 | 职责 |\n|---|---|\n| 索引 | 提取标题与正文 |\n| 查询 | 匹配、排序与分页 |\n| 展示 | 高亮命中内容 |\n\n' +
      '正文示例，每次更新只处理新增段落。\n\n'.repeat(22) +
      '最后一段 · 完整性检查',
  )
  writeFileSync(
    join(task, 'implement.md'),
    '# 实施清单\n\n- [x] 设计本地数据结构\n- [x] 增量写入索引\n- [ ] 对照样本验证召回率',
  )
  writeFileSync(
    join(task, 'review.md'),
    '# 审查记录\n\n**待复核**\n\n大文件分词的峰值内存仍需复测。',
  )
  await host.rpc('graph/list')
  const selectTask = async (id) =>
    evaluate(
      '(()=>{const el=document.querySelector(".studio-link select");el.value=' +
        JSON.stringify(id) +
        ';el.dispatchEvent(new Event("change",{bubbles:true}))})()',
    )
  const isReading =
    'document.querySelector(\'.react-flow__node[data-id="task-design"]\')?.textContent.includes("增量索引")'

  const design = '.react-flow__node[data-id="task-design"]'
  await tap('starter-tasks')
  await until("document.querySelectorAll('.react-flow__node').length===18")
  await until(get('status') + '?.dataset.tone==="saved"')
  const { document: template } = await host.rpc('graph/load', { name })
  const cards = template.nodes.filter((n) => n.id.startsWith('task-'))
  assert.equal(cards.length, 4)
  for (const {
    data: { view },
  } of cards) {
    assert.equal(view.width, 320)
    assert.equal(view.height, 200)
    assert.equal(view.look, 'card')
  }
  const steps = template.nodes.filter((n) => !n.id.startsWith('task-')).map((n) => n.id)
  assert.equal(steps.length, 14)
  const edges = template.edges.filter((e) => steps.includes(e.source) && steps.includes(e.target))
  assert.deepEqual(
    steps.filter((id) => !edges.some((e) => e.target === id)),
    ['1.0'],
  )
  const reachable = new Set(['1.0'])
  for (const step of reachable)
    for (const edge of edges) if (edge.source === step) reachable.add(edge.target)
  assert.deepEqual(reachable, new Set(steps))
  await selectTask('search')
  await until(isReading)
  await selectTask('')
  await until('!(' + isReading + ')')
  await selectTask('search')
  await until(isReading)
  const metrics = async () =>
    await evaluate(`(()=>{const buttons=[...document.querySelectorAll('button')].map(e=>[e,e.getBoundingClientRect()]).filter(([e,r])=>r.height&&r.y>60&&r.y<115&&getComputedStyle(e).visibility==='visible'&&!e.closest('[inert]')&&!e.disabled)
  const off=buttons.filter(([e,r])=>r.right>innerWidth||!e.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2))).map(([e])=>e.dataset.testid||e.textContent.slice(0,8))
  const nodes=[...document.querySelectorAll('.react-flow__node,[data-testid=wl-show-step],[data-testid=wl-show-board]')].map(e=>e.getBoundingClientRect())
  const over=nodes.filter(r=>r.y<117||r.bottom>innerHeight-52||r.right>innerWidth||r.x<201).length
  const labels=[...document.querySelectorAll('[data-testid=wl-show-step] span')].filter(el=>el.textContent.match(/^[123]\\.\\d /)&&el.scrollWidth>el.clientWidth).map(e=>e.textContent)
  const wires=[...document.querySelectorAll('path.react-flow__edge-path')].map(p=>p.getBoundingClientRect()).filter(r=>r.right>innerWidth||r.y<115||r.bottom>innerHeight).length
  return {off,labels,over,wires}
  })()`)

  const sizes = async (stage) => {
    for (const [width, height] of [
      [1320, 840],
      [1160, 700],
      [1030, 640],
      [940, 640],
    ]) {
      await send('Emulation.setDeviceMetricsOverride', {
        width,
        height,
        deviceScaleFactor: 1,
        mobile: false,
      })
      // Wait for the desktop resize debounce and the original camera easing.
      await new Promise((resolve) => setTimeout(resolve, 620))
      assert.deepEqual(
        await metrics(),
        { off: [], labels: [], over: 0, wires: 0 },
        stage + ' at ' + width,
      )
      if (width === 940 || width === 1320) await shot('task-' + stage + '-' + width, 140)
    }
  }
  await sizes('editor')
  await send('Emulation.setDeviceMetricsOverride', {
    width: 1320,
    height: 840,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await until(find(design) + '.getBoundingClientRect().width>185')
  const hover = async (selector) =>
    send('Input.dispatchMouseEvent', {
      type: 'mouseMoved',
      ...(await evaluate(
        `(()=>{const r=document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+8}})()`,
      )),
    })
  await hover(design)
  await click(design + ' ' + test('display-open'))
  const dialog = find('[role="dialog"]')
  await until(dialog + '?.innerText.includes("最后一段")')
  assert.equal(await evaluate(dialog + '.querySelectorAll("tr").length'), 4)
  await shot('task-document')
  await evaluate(dialog + '.querySelector("p:last-child")?.scrollIntoView({block:"center"})')
  await until(`(()=>{const lines=${dialog}.querySelectorAll('p')
    const last=lines[lines.length-1]
    const r=last.getBoundingClientRect()
    return last.textContent.includes('最后一段') && last.contains(document.elementFromPoint(r.x+6,r.y+r.height/2))})()`)
  await key('Escape')
  await until('!' + dialog)
  await tap('preview')
  await until(get('plan-text') + '?.textContent.includes("design.md")')
  const preview = await evaluate(get('plan-text') + '.textContent')
  assert.ok(preview.replaceAll('\\', '/').includes('.specrune/tasks/search/design.md'))
  assert.doesNotMatch(preview, /<task>/)
  await click(test('plan') + ' button[aria-label="关闭"]')
  await gone('plan')
  await tap('run-start')
  const plan = await until('window.plans[0]')
  assert.equal(plan.task, 'search')
  assert.ok(plan.instance)
  assert.ok(
    plan.stages[0].prompt.replaceAll('\\', '/').includes('.specrune/tasks/search/design.md'),
  )
  await click('.nav button', '工作流')
  await tap('switcher')
  await click(test('run-item') + '[data-id="' + plan.instance + '"]')
  await until('!!' + get('run-switcher'))
  await until(
    find(test('show-board') + '[data-id="task-design"]') + '?.textContent.includes("增量索引")',
  )
  assert.equal(await evaluate('document.querySelectorAll("[data-testid=wl-show-board]").length'), 4)
  // WKWebView does not reliably support the CSS d property. Exercise the
  // active number badge in both shapes, including the actual SVG geometry.
  const badges = () =>
    evaluate(`[...document.querySelectorAll('[data-testid=wl-show-step-num] svg path')]
    .filter(path => getComputedStyle(path).display !== 'none')
    .filter(path => path.hasAttribute('d') && path.getTotalLength() > 0)
    .map(path => path.getAttribute('d').includes('A'))`)
  assert.deepEqual(await badges(), Array(14).fill(true))
  await evaluate(get('root') + '.setAttribute("data-look","swiss")')
  assert.deepEqual(await badges(), Array(14).fill(false))
  await evaluate(get('root') + '.removeAttribute("data-look")')
  assert.deepEqual(
    await evaluate(
      '[...document.querySelectorAll("[data-testid=wl-show-step]")].map(el=>el.dataset.step).sort()',
    ),
    steps.sort(),
  )
  await sizes('show')
  await tap('canvas-mode-edit')
  await gone('show')
  await until(isReading)
  await sizes('instance')
  // Resize while the editor is unmounted. Returning to edit must not reuse
  // the wide-window zoom, which would leave 3.3/3.4 below the toolbar.
  await send('Emulation.setDeviceMetricsOverride', {
    width: 1320,
    height: 840,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await new Promise((resolve) => setTimeout(resolve, 680))
  await tap('canvas-mode-show')
  await until('!!' + get('show') + ' && !document.querySelector(".react-flow__node")')
  await send('Emulation.setDeviceMetricsOverride', {
    width: 940,
    height: 640,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await new Promise((resolve) => setTimeout(resolve, 680))
  await tap('canvas-mode-edit')
  await gone('show')
  await until(isReading)
  assert.deepEqual(
    await metrics(),
    { off: [], labels: [], over: 0, wires: 0 },
    'return to narrow editor',
  )
  const cardWidth = () => evaluate(find(design) + '.getBoundingClientRect().width')
  const fitted = await cardWidth()
  await click('button[aria-label="放大"]')
  await new Promise((resolve) => setTimeout(resolve, 600))
  const zoomed = await cardWidth()
  assert.ok(zoomed > fitted + 2)
  await send('Emulation.setDeviceMetricsOverride', {
    width: 1320,
    height: 840,
    deviceScaleFactor: 1,
    mobile: false,
  })
  await new Promise((resolve) => setTimeout(resolve, 650))
  assert.ok(Math.abs((await cardWidth()) - zoomed) < 1, 'preserve manual zoom on resize')
  await tap('fit')
  await new Promise((resolve) => setTimeout(resolve, 700))
  assert.deepEqual(await metrics(), { off: [], labels: [], over: 0, wires: 0 }, 'manual fit')
  await evaluate('window.beforeReload=true')
  await send('Page.reload')
  await until("!window.beforeReload && document.querySelectorAll('.react-flow__node').length===18")
  await until('!!' + get('run-switcher'))
  await until(isReading)
  assert.equal(await evaluate('window.plans.length'), 0)
  assert.deepEqual(page.errors, [])
}
