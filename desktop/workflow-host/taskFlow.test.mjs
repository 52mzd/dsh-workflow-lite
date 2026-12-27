import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

const workflow = '任务文档'
const node = 'task-design'
const value = 'tasks/<task>/design.md'
const targets = [{ node, value }]

function task(root, id, content) {
  const folder = join(root, '.specrune', 'tasks', id)
  mkdirSync(folder, { recursive: true })
  writeFileSync(
    join(folder, 'task.json'),
    JSON.stringify({ title: '任务 ' + id, status: 'in_progress' }),
  )
  writeFileSync(
    join(root, '.specrune', 'workflow.md'),
    '#### 1.1 Plan\n#### 2.1 Work\n#### 2.2 Review\n',
  )
  if (content) writeFileSync(join(folder, 'design.md'), content)
  return folder
}

async function editable(rpc) {
  await rpc('graph/create', { name: workflow })
  const { hash } = await rpc('graph/load', { name: workflow })
  const document = {
    nodes: [
      { id: 'plan', data: { prompt: '按计划完善设计。' } },
      {
        id: node,
        type: 'wfResource',
        data: {
          label: '设计文档',
          items: [{ kind: 'file', value, note: '保留设计记录中的历史决策。' }],
          view: { item: 0, width: 360, height: 200 },
        },
      },
      { id: 'custom', type: 'wfResource', data: { items: [{ kind: 'file', value: 'notes.md' }] } },
    ],
    edges: [node, 'custom'].map((target) => ({ id: 'plan->' + target, source: 'plan', target })),
    settings: { runState: true },
  }
  await rpc('graph/save', { name: workflow, baseHash: hash, document })
  const saved = await rpc('graph/load', { name: workflow })
  assert.equal(saved.document.edges.length, 2)
}

test('selected task supplies real Markdown before launch, across task switches and restarts', () =>
  fixture(async ({ root, other, context, rpc, restart }) => {
    const alpha = task(root, 'alpha', '# 第一份设计')
    task(root, 'beta', '# 第二份设计')
    const empty = task(root, 'empty')
    task(other, 'alpha', '# 另一个项目')
    context.roots.push(other)
    await editable(rpc)
    const latest = async (linkedTask) => {
      const result = await rpc('run/latest', { workflow, linkedTask, targets })
      const hit = result.latest[0]
      if (!hit) return null
      assert.deepEqual(await rpc('run/history', { id: hit.instance, node, item: hit.item }), {
        versions: [],
        dropped: 0,
      })
      return (await rpc('run/file', { id: hit.instance, node, item: hit.item })).text
    }
    assert.equal(await latest('alpha'), '# 第一份设计')
    assert.equal(await latest('beta'), '# 第二份设计')
    assert.equal(await latest('empty'), null)
    writeFileSync(join(empty, 'design.md'), '# 新生成的设计')
    assert.equal(await latest('empty'), '# 新生成的设计')
    assert.equal(await latest(), null)
    writeFileSync(join(alpha, 'design.md'), '# 更新设计')
    assert.equal(await latest('alpha'), '# 更新设计')
    await restart()
    assert.equal(await latest('alpha'), '# 更新设计')
    context.root = other
    assert.equal(await latest('alpha'), '# 另一个项目')
    await assert.rejects(latest('beta'), /任务/)
  }))

test('a task is resolved before preview and launch without redirecting unrelated outputs or editing the template', () =>
  fixture(async ({ root, rpc, dir, restart }) => {
    task(root, 'alpha', '# 方案')
    await editable(rpc)
    const source = join(dir('data/workflows'), workflow + '.json')
    const original = readFileSync(source, 'utf8')
    const linkedTask = 'alpha'
    const preview = await rpc('plan/build', { name: workflow, linkedTask })
    assert.match(preview.plan.replaceAll('\\', '/'), /\.specrune\/tasks\/alpha\/design\.md/u)
    assert.doesNotMatch(preview.plan, /<task>/)
    const { instance, prompt } = await rpc('run/start', {
      session: 'one',
      workflow,
      linkedTask,
      cwd: root,
    })
    assert.match(prompt.replaceAll('\\', '/'), /\.specrune\/tasks\/alpha\/design\.md/u)
    assert.doesNotMatch(prompt, /<task>/)
    await restart()
    const { document } = await rpc('run/load', { id: instance.id })
    assert.equal(document.nodes.find((n) => n.id === 'custom').data.items[0].value, 'notes.md')
    assert.equal(
      document.nodes.find((n) => n.id === node).data.items[0].note,
      '保留设计记录中的历史决策。',
    )
    assert.match(document.settings.outputRoot, /\/out$/)
    assert.equal((await rpc('run/file', { id: instance.id, node, item: 0 })).text, '# 方案')
    assert.equal(readFileSync(source, 'utf8'), original)
    assert.deepEqual((await rpc('run/latest', { workflow, targets })).latest, [null])
    for (const id of ['../alpha', 'missing', 'archive/alpha']) {
      await assert.rejects(rpc('run/start', { workflow, session: 'next', linkedTask: id }), /任务/)
    }
  }))

test('late artifacts keep the existing owner and the recorded client steps', () =>
  fixture(async ({ rpc, root, context }) => {
    const folder = task(root, 'active')
    context.sessions = [
      {
        cwd: root,
        id: 'owner',
        host: 'codex',
        task: 'active',
        controlledTask: 'active',
        steps: ['1.1', '2.1', '2.2'],
      },
    ]
    await editable(rpc)
    const args = { workflow, linkedTask: 'active', targets }
    assert.deepEqual((await rpc('run/latest', args)).latest, [null])
    writeFileSync(join(folder, 'design.md'), '# 补充设计')
    const { latest } = await rpc('run/latest', args)
    const { instances } = await rpc('run/list')
    const active = instances.find((row) => row.id === latest[0].instance)
    assert.equal(active.session, 'owner')
    const { document } = await rpc('run/load', { id: active.id })
    assert.deepEqual(
      document.nodes.map((n) => n.id),
      ['1.1', '2.1', '2.2', 'task-design'],
    )
  }))

test('without a linked task the example writes to its own output and can preview it later', () =>
  fixture(async ({ rpc, root }) => {
    await editable(rpc)
    const { instance, prompt } = await rpc('run/start', { session: 'one', workflow, cwd: root })
    assert.doesNotMatch(prompt, /<task>/)
    const { document } = await rpc('run/load', { id: instance.id })
    const out = join(root, document.settings.outputRoot)
    mkdirSync(out, { recursive: true })
    writeFileSync(join(out, 'design.md'), '# 独立产物')
    assert.equal((await rpc('run/latest', { workflow, targets })).latest[0]?.instance, instance.id)
    assert.equal((await rpc('run/file', { id: instance.id, node, item: 0 })).text, '# 独立产物')
  }))

test('a folder with the same placeholder never reads the linked or standalone document', () =>
  fixture(async ({ rpc, root }) => {
    task(root, 'alpha', '# 关联文档')
    await editable(rpc)
    const { document, hash } = await rpc('graph/load', { name: workflow })
    document.nodes
      .find((n) => n.id === node)
      .data.items.push({ kind: 'folder', value: 'assets' }, { kind: 'folder', value })
    await rpc('graph/save', { name: workflow, baseHash: hash, document })
    const { instance } = await rpc('run/start', { session: 'one', workflow, cwd: root })
    const loaded = await rpc('run/load', { id: instance.id })
    const out = join(root, loaded.document.settings.outputRoot)
    mkdirSync(join(out, 'assets'), { recursive: true })
    writeFileSync(join(out, 'assets', 'one.txt'), 'one')
    writeFileSync(join(out, 'design.md'), '# 独立文档')
    const folder = { node, value, kind: 'folder' }
    for (const linkedTask of ['alpha', undefined]) {
      const { latest } = await rpc('run/latest', {
        workflow,
        linkedTask,
        targets: [folder, ...targets, { ...folder, value: 'assets' }],
      })
      assert.equal(latest[0], null)
      const file = await rpc('run/file', { id: latest[1].instance, node, item: latest[1].item })
      assert.equal(file.text, linkedTask ? '# 关联文档' : '# 独立文档')
      assert.equal(latest[2].instance, instance.id)
      assert.equal(latest[2].item, 1)
    }
  }))
