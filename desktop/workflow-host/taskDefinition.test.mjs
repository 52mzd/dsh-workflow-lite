import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

const standard = [
  '1.0',
  '1.1',
  '1.2',
  '1.3',
  '1.4',
  '1.5',
  '2.1',
  '2.2',
  '2.3',
  '2.4',
  '3.1',
  '3.2',
  '3.3',
  '3.4',
]
const docs = ['prd', 'design', 'implement', 'review']
function task(root, id = 'alpha', title = 'Shared', files = docs) {
  const folder = join(root, '.specrune', 'tasks', id)
  mkdirSync(folder, { recursive: true })
  writeFileSync(join(folder, 'task.json'), JSON.stringify({ title, status: 'in_progress' }))
  for (const file of files) writeFileSync(join(folder, file + '.md'), '# ' + id + ' ' + file)
  return folder
}
const workflow = (root, ids = standard) =>
  writeFileSync(
    join(root, '.specrune', 'workflow.md'),
    ids.map((id) => '#### ' + id + ' 标题' + id + ' [required]').join('\n'),
  )
const steps = (doc) => doc.nodes.filter((n) => n.type === 'wfNode').map((n) => n.id)
const design = (doc) => doc.nodes.find((n) => n.id === 'task-design')
const open = (rpc, graph) =>
  rpc('graph/load', { name: graph.name, sourceKey: graph.sourceKey, view: 'definition' })

function checkCard(node, id = 'alpha') {
  assert.equal(node.data.view?.look, 'card')
  assert.equal(node.data.view.width, 320)
  assert.equal(node.data.view.height, 200)
  assert.equal(node.data.label, '设计文档')
  assert.equal(node.data.items[0].value, join('.specrune', 'tasks', id, 'design.md'))
}

test('guide titles use Chinese presets only with matching IDs, keeping custom titles and raw session prompts', () =>
  fixture(async ({ root, context, rpc }) => {
    task(root, 'alpha', 'Shared', [])
    const guide = join(root, '.specrune', 'workflow.md')
    const markdown = [
      '#### 1.1 Requirement exploration `[required · once]`',
      '#### 1.2 Implement',
      '#### 1.3 配置上下文',
      '#### 2.1 Implement',
      '#### 2.2 Review — fresh check',
      '#### 2.3 Fix findings and re-review',
      '#### 2.4 Rollback policy',
      '#### 3.1 调试复盘需求',
      '#### 8.0 Review',
    ].join('\n')
    writeFileSync(guide, markdown)
    context.sessions = [
      {
        cwd: root,
        id: 'one',
        host: 'dsh',
        task: 'alpha',
        controlledTask: 'alpha',
        updated: 1,
        steps: ['1.1', '2.1', '2.2'],
      },
    ]
    const [entry] = (await rpc('graph/list')).workflows
    const [run] = (await rpc('run/list')).instances
    const full = await open(rpc, entry)
    const data = (view, id) => view.document.nodes.find((n) => n.id === id).data
    assert.equal(data(full, '1.2').label, '1.2 Implement')
    for (const id of ['1.2', '2.4', '3.1', '8.0'])
      assert.equal(data(full, id).taskPreset, undefined)
    assert.equal(data(full, '1.3').description, '挑规范与技能，定注入内容')
    assert.equal(data(full, '2.3').label, '2.3 修复')
    assert.equal(data(full, '2.4').label, '2.4 Rollback policy')
    assert.equal(data(full, '3.1').label, '3.1 调试复盘需求')
    assert.equal(data(full, '8.0').label, '8.0 Review')
    const live = await rpc('graph/load', { name: entry.name, sourceKey: entry.sourceKey })
    const instance = await rpc('run/load', { id: run.id })
    for (const view of [full, live, instance]) {
      assert.equal(data(view, '1.1').taskPreset, 'explore')
      assert.equal(data(view, '2.1').taskPreset, 'implement')
      assert.equal(data(view, '2.2').taskPreset, 'review')
      assert.equal(data(view, '1.1').label, '1.1 需求探索')
      assert.equal(data(view, '2.1').label, '2.1 实现')
      assert.equal(data(view, '2.2').label, '2.2 审查')
      assert.equal(data(view, '2.2').description, '独立检查，给出通过与否')
    }
    assert.match(data(instance, '2.2').prompt, /Review — fresh check/)
    assert.equal(readFileSync(guide, 'utf8'), markdown)
  }))

test('untitled steps keep their number through definition, progress and run loading', () =>
  fixture(async ({ root, context, rpc }) => {
    task(root, 'alpha', 'Shared', [])
    const guide = join(root, '.specrune', 'workflow.md')
    writeFileSync(guide, '#### 7.1\nCheck system\n#### 7.2 Integration\nCheck report')
    context.sessions = [
      {
        cwd: root,
        id: 'one',
        host: 'dsh',
        task: 'alpha',
        controlledTask: 'alpha',
        updated: 1,
        steps: ['7.1', '7.2'],
      },
    ]
    const [entry] = (await rpc('graph/list')).workflows
    const [run] = (await rpc('run/list')).instances
    const labels = (view) => view.document.nodes.map((node) => node.data.label)
    const expected = ['7.1', '7.2 Integration']
    assert.deepEqual(labels(await open(rpc, entry)), expected)
    const live = await rpc('graph/load', { name: entry.name, sourceKey: entry.sourceKey })
    assert.deepEqual(labels(live), expected)
    const instance = await rpc('run/load', { id: run.id })
    assert.deepEqual(labels(instance), expected)
    writeFileSync(guide, '#### 7.1\nCheck system\n#### 7.2 [optional]\nCheck report')
    const refreshed = await rpc('run/load', { id: run.id })
    assert.deepEqual(labels(refreshed), ['7.1', '7.2'])
    assert.notEqual(refreshed.summary.planId, instance.summary.planId)
    assert.deepEqual(labels(await open(rpc, entry)), ['7.1', '7.2'])
  }))

test('a full definition uses the project steps, the review loop and only existing files without creating history', () =>
  fixture(async ({ root, rpc, dir, restart, events }) => {
    const folder = task(root)
    workflow(root)
    const guide = join(root, '.specrune', 'workflow.md')
    writeFileSync(guide, readFileSync(guide, 'utf8').replace('标题2.2', 'Review'))
    const progress = await rpc('graph/load', { name: 'Shared' })
    assert.deepEqual(steps(progress.document), ['2.1', '2.2'])
    const preview = (id) => progress.document.nodes.find((node) => node.id === id).data
    assert.equal(preview('2.1').label, '2.1 标题2.1')
    assert.match(preview('2.1').description, /阶段预览/)
    assert.match(preview('2.2').description, /文档推断/)
    const full = await open(rpc, progress)
    assert.deepEqual(steps(full.document), standard)
    assert.equal(full.document.nodes.length, 18)
    assert.equal(full.readonly, true)
    assert.equal(full.view, 'definition')
    assert.equal(full.sourceKey, progress.sourceKey)
    assert.equal(progress.view, 'progress')
    checkCard(design(full.document))
    assert.equal(full.document.nodes.find((n) => n.id === '1.0').data.label, '1.0 标题1.0')
    const edges = full.document.edges
    const branch = (id) =>
      edges
        .filter((edge) => edge.source === id && standard.includes(edge.target))
        .map((edge) => [edge.target, edge.data?.when])
    assert.deepEqual(branch('2.2'), [
      ['2.3', 'fail'],
      ['3.1', 'pass'],
    ])
    assert.deepEqual(branch('2.3'), [
      ['2.2', 'pass'],
      ['2.4', 'fail'],
    ])
    assert.deepEqual(branch('2.4'), [])
    assert.equal(
      new Set(full.document.nodes.filter((n) => standard.includes(n.id)).map((n) => n.position.x))
        .size,
      2,
    )
    assert(!JSON.stringify(full.document).includes('tasks/<task>'))
    assert.deepEqual(
      steps((await rpc('graph/load', { name: 'Shared', sourceKey: progress.sourceKey })).document),
      ['2.1', '2.2'],
    )
    assert.deepEqual((await rpc('run/list')).instances, [])
    assert.deepEqual(readdirSync(dir('data/workflows')), [])
    assert.deepEqual(readdirSync(dir('data/projections')), [])
    assert.deepEqual(readdirSync(dir('data/layouts')), [])
    assert.deepEqual(events, [])
    rmSync(join(folder, 'review.md'))
    await restart()
    const edited = await open(rpc, progress)
    assert.equal(edited.document.nodes.length, 17)
    assert(
      !edited.document.edges.some(({ source, target }) => [source, target].includes('task-review')),
    )
    assert.deepEqual((await rpc('run/list')).instances, [])
  }))

test('desktop follow cards have borders, while the saved layout and user appearance survive comparison', () =>
  fixture(async ({ root, rpc }) => {
    task(root)
    workflow(root)
    const progress = await rpc('graph/load', { name: 'Shared' })
    const card = design(progress.document)
    checkCard(card)
    card.data.view = { item: 0, look: 'bare', width: 408, height: 168 }
    card.position.x = 800
    await rpc('graph/save', {
      name: progress.name,
      document: progress.document,
      baseHash: progress.hash,
      sourceKey: progress.sourceKey,
    })
    await open(rpc, progress)
    const returned = await rpc('graph/load', { name: 'Shared' })
    assert.deepEqual(design(returned.document), card)
  }))

test('derived runs have bordered Markdown cards and their original evidence after viewing the definition', () =>
  fixture(async ({ root, context, rpc, dir }) => {
    task(root, 'alpha', 'Shared', ['design'])
    workflow(root)
    context.sessions = [
      {
        cwd: root,
        id: 'one',
        host: 'dsh',
        task: 'alpha',
        controlledTask: 'alpha',
        updated: 1,
        steps: ['1.1', '2.1'],
      },
    ]
    const [entry] = (await rpc('graph/list')).workflows
    const [run] = (await rpc('run/list')).instances
    const before = await rpc('run/load', { id: run.id })
    checkCard(design(before.document))
    const work = before.document.nodes.find((node) => node.id === '2.1')
    assert.equal(work.data.label, '2.1 标题2.1')
    assert.match(work.data.description, /会话记录/)
    const current = await rpc('graph/load', { name: entry.name, sourceKey: entry.sourceKey })
    assert.deepEqual(current.document.nodes.find((node) => node.id === '2.1').data, work.data)
    assert(entry.sourceKey)
    assert.equal(entry.sourceKey, run.sourceKey)
    assert.equal(before.summary.sourceKey, entry.sourceKey)
    const projections = dir('data/projections')
    const contents = () =>
      readdirSync(projections).map((file) => readFileSync(join(projections, file), 'utf8'))
    const saved = contents()
    const full = await open(rpc, entry)
    assert.deepEqual(steps(full.document), standard)
    const after = await rpc('run/load', { id: run.id })
    assert.deepEqual(after.state, before.state)
    assert.deepEqual(steps(after.document), ['1.1', '2.1'])
    assert.deepEqual(contents(), saved)
  }))

test('a live return to implementation leaves the standard definition and its review loop intact', () =>
  fixture(async ({ root, context, rpc }) => {
    const folder = task(root)
    workflow(root)
    const info = statSync(folder, { bigint: true })
    const generation = [info.dev, info.ino, info.birthtimeNs].join(':')
    const at = Date.now()
    const steps = ['2.1', '2.2', '2.3', '2.1'].map((id, i) => ({ id, via: 'main', at: at + i }))
    context.sessions = [
      {
        cwd: root,
        id: 'managed:' + generation,
        host: 'codex',
        task: 'alpha',
        external: {
          ref: '.specrune/tasks/alpha',
          generation,
          steps,
          cursor: '2.1',
          cursorAt: at + 3,
        },
      },
    ]
    const live = await rpc('graph/load', { name: 'Shared' })
    const target = (graph) =>
      graph.document.edges.find((edge) => edge.source === '2.3' && edge.data?.when === 'pass')
        ?.target
    assert.equal(target(live), '2.1')
    const full = await open(rpc, live)
    assert.equal(target(full), '2.2')
    assert.equal(full.progress, undefined)
    assert.deepEqual(await rpc('graph/load', { name: 'Shared' }), live)
  }))

test('custom workflow definitions retain their own titles and order and reject stale or missing sources', () =>
  fixture(async ({ root, other, context, rpc, restart, events }) => {
    task(root, 'alpha', 'Shared', ['design'])
    task(root, 'beta', 'Shared', ['design'])
    task(other, 'alpha', 'Other')
    context.roots.push(other)
    const custom = ['5.1', '1.1', '7.5']
    workflow(root, custom)
    const progress = await rpc('graph/load', { name: 'Shared' })
    const full = await open(rpc, progress)
    assert.deepEqual(steps(full.document), custom)
    assert.equal(full.document.nodes.length, 4)
    assert.equal(full.document.nodes[1].data.label, '1.1 标题1.1')
    assert.deepEqual(
      full.document.edges.filter((e) => custom.includes(e.target)).map((e) => [e.source, e.target]),
      [
        ['5.1', '1.1'],
        ['1.1', '7.5'],
      ],
    )
    checkCard(design(full.document))
    task(root, 'alpha', 'Renamed', ['design'])
    await assert.rejects(open(rpc, progress), /来源/)
    await restart()
    const renamed = (await rpc('graph/list')).workflows.find(
      (entry) => entry.sourceKey === progress.sourceKey,
    )
    assert.equal(renamed.name, 'Renamed')
    checkCard(design((await open(rpc, renamed)).document))
    context.root = other
    await assert.rejects(open(rpc, renamed), /工作区/)
    context.root = root
    workflow(root, [])
    await assert.rejects(open(rpc, renamed), /workflow.md/)
    await assert.rejects(open(rpc, { name: 'Shared' }), /来源/)
    assert.deepEqual(events, [])
  }))
