import assert from 'node:assert/strict'
import { mkdirSync, renameSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

function task(root, title, name = 'demo', status = 'in_progress') {
  const path = join(root, '.specrune', 'tasks', name)
  mkdirSync(path, { recursive: true })
  writeFileSync(join(path, 'task.json'), JSON.stringify({ title, status }))
  writeFileSync(
    join(root, '.specrune', 'workflow.md'),
    '#### 1.1 Explore\n#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n#### 3.4 Finish\n',
  )
  return path
}

function row(cwd, id, host, updated, steps, task = 'demo') {
  return { cwd, id, host, updated, steps, task, controlledTask: task, running: false }
}

async function graph(rpc, title) {
  const { workflows } = await rpc('graph/list')
  const entry = workflows.find((item) => item.readonly && item.name === title)
  assert(entry, `Missing task ${title}`)
  const { document } = await rpc('graph/load', { name: entry.name })
  const steps = document.nodes.map((node) => node.id)
  assert.equal(entry.nodeCount, steps.length)
  return steps
}

async function instance(rpc, title) {
  const { instances } = await rpc('run/list')
  const entry = instances.find((item) => item.workflow === title)
  assert(entry, `Missing instance ${title}`)
  const { document } = await rpc('run/load', { id: entry.id })
  return { session: entry.session, steps: document.nodes.map((node) => node.id) }
}

test('same task reference in two projects stays isolated on switch and restart', () =>
  fixture(async ({ root, other, context, rpc, restart }) => {
    task(root, 'Alpha')
    task(other, 'Beta')
    context.roots.push(other)
    context.sessions = [row(root, 'earlier', 'dsh', 1, ['1.1', '2.1'])]
    assert.deepEqual(await graph(rpc, 'Alpha'), ['1.1', '2.1'])
    context.root = other
    assert.deepEqual(await graph(rpc, 'Beta'), ['2.1'])
    context.sessions.push(row(other, 'later', 'codex', 2, ['2.2']))
    assert.deepEqual(await graph(rpc, 'Beta'), ['2.2'])
    context.sessions = []
    context.roots.reverse()
    await restart()
    assert.deepEqual(await graph(rpc, 'Beta'), ['2.2'])
    context.root = root
    assert.deepEqual(await graph(rpc, 'Alpha'), ['1.1', '2.1'])
  }))

test('cold handoff replays all clients and turns, without borrowing another task’s steps', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    task(root, 'Replay')
    task(root, 'Other', 'other')
    context.sessions = [
      row(root, 'same', 'dsh', 1, ['1.1']),
      row(root, 'same', 'dsh', 2, ['2.1']),
      row(root, 'other', 'dsh', 3, ['2.3'], 'other'),
      row(root, 'latest', 'codex', 4, ['2.2']),
    ]
    const expected = { session: 'latest', steps: ['1.1', '2.1', '2.2'] }
    assert.deepEqual(await instance(rpc, 'Replay'), expected)
    assert.deepEqual(await graph(rpc, 'Other'), ['2.3'])
    context.sessions.reverse()
    await restart()
    assert.deepEqual(await instance(rpc, 'Replay'), expected)
    context.sessions = []
    await restart()
    assert.deepEqual(await graph(rpc, 'Replay'), expected.steps)
  }))

test('desktop graph list binds each source key to its directory generation across archive and reuse', () =>
  fixture(async ({ root, rpc, graph }) => {
    const generation = (path) => {
      const info = statSync(path, { bigint: true })
      return [info.dev, info.ino, info.birthtimeNs].join(':')
    }
    await graph('Editable')
    const path = task(root, 'Shared')
    const first = generation(path)
    const ref = '.specrune/tasks/demo'
    const entries = async () => (await rpc('graph/list')).workflows
    const initial = (await entries()).find((entry) => entry.sourceRef === ref)
    assert.equal(initial.sourceGeneration, first)
    const archive = '.specrune/tasks/archive/2026-12'
    mkdirSync(join(root, archive), { recursive: true })
    renameSync(path, join(root, archive, 'demo'))
    const second = generation(task(root, 'Shared'))
    assert.notEqual(second, first)
    const rows = await entries()
    const moved = rows.find((entry) => entry.sourceRef === archive + '/demo')
    const replacement = rows.find((entry) => entry.sourceRef === ref)
    assert.equal(moved.sourceGeneration, first)
    assert.equal(replacement.sourceGeneration, second)
    assert.notEqual(replacement.sourceKey, initial.sourceKey)
    assert.notEqual(moved.sourceKey, replacement.sourceKey)
    assert.equal(rows.find((entry) => entry.name === 'Editable').sourceGeneration, undefined)
    await assert.rejects(
      rpc('graph/load', { name: initial.name, sourceKey: initial.sourceKey }),
      /来源/,
    )
  }))

test('refresh sees in-place edits, completion and archiving without restarting', () =>
  fixture(async ({ root, rpc, context }) => {
    const path = task(root, 'Initial', 'demo', 'planning')
    context.sessions = [row(root, 'demo-session', 'dsh', 1, ['1.1', '2.1'])]
    const list = async () =>
      (await rpc('graph/list')).workflows
        .filter((item) => item.readonly)
        .map((item) => [item.name, item.status, item.sourceRef])
    assert.deepEqual(await list(), [['Initial', 'planning', '.specrune/tasks/demo']])
    writeFileSync(
      join(path, 'task.json'),
      JSON.stringify({ title: 'Updated', status: 'completed' }),
    )
    assert.deepEqual(await list(), [['Updated', 'completed', '.specrune/tasks/demo']])
    const archive = join(root, '.specrune', 'tasks', 'archive', '2026-12')
    mkdirSync(archive, { recursive: true })
    renameSync(path, join(archive, 'demo'))
    assert.deepEqual(await list(), [
      ['Updated', 'completed', '.specrune/tasks/archive/2026-12/demo'],
    ])
    assert.deepEqual(await graph(rpc, 'Updated'), ['1.1', '2.1'])
  }))

test('disk-only recovery keeps matching task names separate and grants no control', () =>
  fixture(async ({ root, other, context, rpc, restart, events }) => {
    task(root, 'Alpha')
    task(other, 'Beta')
    context.roots.push(other)
    context.sessions = [
      row(root, 'shared', 'dsh', 12, ['1.1']),
      row(other, 'shared', 'codex', 13, ['2.2']),
    ]
    assert.deepEqual(await graph(rpc, 'Alpha'), ['1.1'])
    context.root = other
    assert.deepEqual(await graph(rpc, 'Beta'), ['2.2'])
    context.sessions = []
    await restart()
    assert.deepEqual(await instance(rpc, 'Beta'), { session: undefined, steps: ['2.2'] })
    await assert.rejects(rpc('follow/control', { workflow: 'Beta', action: 'resume' }), /会话/)
    context.root = root
    assert.deepEqual(await instance(rpc, 'Alpha'), { session: undefined, steps: ['1.1'] })
    assert.deepEqual(events, [])
  }))

test('a reused session never transfers past steps between tasks', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    task(root, 'Original')
    task(root, 'Current', 'new')
    context.sessions = [
      { ...row(root, 'one', 'codex', 9, ['1.1']), controlledTask: 'new' },
      { ...row(root, 'one', 'codex', 10, ['2.2'], 'new'), controlledTask: 'new' },
    ]
    assert.deepEqual(await instance(rpc, 'Original'), { session: undefined, steps: ['1.1'] })
    assert.deepEqual(await instance(rpc, 'Current'), { session: 'one', steps: ['2.2'] })
    context.sessions.push({
      ...row(root, 'one', 'codex', 11, ['2.3'], 'new'),
      controlledTask: 'new',
    })
    assert.deepEqual(await graph(rpc, 'Current'), ['2.2', '2.3'])
    await restart()
    assert.deepEqual(await graph(rpc, 'Original'), ['1.1'])
    assert.deepEqual(await graph(rpc, 'Current'), ['2.2', '2.3'])
  }))

test('a completed task can recover a cold handoff after an archive move', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    const path = task(root, 'Archived', 'demo', 'completed')
    const archive = join(root, '.specrune', 'tasks', 'archive', '2026-12')
    mkdirSync(archive, { recursive: true })
    renameSync(path, join(archive, 'demo'))
    context.sessions = [
      { ...row(root, 'old', 'dsh', 1, ['1.1']), controlledTask: null },
      { ...row(root, 'new', 'codex', 2, ['2.1']), controlledTask: null },
    ]
    assert.deepEqual(await graph(rpc, 'Archived'), ['1.1', '2.1'])
    context.sessions = []
    task(root, 'Active')
    await restart()
    assert.deepEqual(await graph(rpc, 'Archived'), ['1.1', '2.1'])
    assert.deepEqual(await graph(rpc, 'Active'), ['2.1'])
  }))

test('project-only and archived tasks open the current design file after restart', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    const folder = task(root, 'Design')
    const design = 'task-design'
    const assertDesign = async (path, text) => {
      const { document } = await rpc('graph/load', { name: 'Design' })
      const card = document.nodes.find((node) => node.id === design)
      assert(card)
      assert.equal(card.data.items[0].value, path)
      const { latest } = await rpc('run/latest', {
        workflow: 'Design',
        targets: [{ node: design, value: path }],
      })
      const value = await rpc('run/file', { id: latest[0].instance, node: design, item: 0 })
      assert.equal(value.text, text)
    }
    writeFileSync(join(folder, 'design.md'), '# Draft')
    await restart()
    await assertDesign(join('.specrune', 'tasks', 'demo', 'design.md'), '# Draft')
    context.sessions = [row(root, 'old', 'dsh', 1, ['1.1', '2.1'])]
    await rpc('graph/list')
    context.sessions = []
    const archive = join(root, '.specrune', 'tasks', 'archive', '2026-12')
    mkdirSync(archive, { recursive: true })
    renameSync(folder, join(archive, 'demo'))
    writeFileSync(join(archive, 'demo', 'design.md'), '# Published')
    await restart()
    const [restored] = (await rpc('run/list')).instances
    assert.equal(restored.restored, true)
    await assertDesign(
      join('.specrune', 'tasks', 'archive', '2026-12', 'demo', 'design.md'),
      '# Published',
    )
    writeFileSync(join(archive, 'demo', 'design.md'), '# Updated')
    await assertDesign(
      join('.specrune', 'tasks', 'archive', '2026-12', 'demo', 'design.md'),
      '# Updated',
    )
  }))

function sameTitles(root, context) {
  const a = task(root, 'Shared', 'alpha')
  const b = task(root, 'Shared', 'beta')
  writeFileSync(join(a, 'design.md'), 'A design')
  writeFileSync(join(b, 'design.md'), 'B design')
  context.sessions = [
    row(root, 'a', 'dsh', 1, ['1.1'], 'alpha'),
    row(root, 'b', 'codex', 2, ['2.2'], 'beta'),
  ]
}

const designItem = { node: 'task-design', item: 0 }
const designTarget = (id) => ({
  node: 'task-design',
  value: join('.specrune', 'tasks', id, 'design.md'),
})

for (const action of ['resume', 'pause']) {
  test('reassigned title cannot ' + action + ' a different task from the old canvas', () =>
    fixture(async ({ root, context, rpc, events, restart }) => {
      sameTitles(root, context)
      for (const session of context.sessions) session.running = action === 'pause'
      const workflow = 'Shared'
      const old = await rpc('graph/load', { name: workflow })
      const control = (graph) =>
        rpc('follow/control', { action, workflow, sourceKey: graph.sourceKey })
      task(root, 'Renamed', 'alpha')
      await assert.rejects(control(old), /任务|失效/)
      await rpc('graph/list')
      await assert.rejects(control(old), /任务|失效/)
      await restart()
      await assert.rejects(control(old), /任务|失效/)
      assert.deepEqual(events, [])
      const current = await rpc('graph/load', { name: workflow })
      assert(current.sourceKey)
      assert.notEqual(current.sourceKey, old.sourceKey)
      await control(current)
      assert.equal(events[0].session, 'b')
      assert.equal(events[0].event, action === 'pause' ? 'stop' : 'resume')
      if (action === 'resume') assert.match(events[0].prompt, /tasks\/beta/)
    }),
  )
}

test('a derived ID stays with its source when a different task inherits its old title', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    sameTitles(root, context)
    const workflow = 'Shared'
    const old = await rpc('graph/load', { name: workflow })
    const { latest } = await rpc('run/latest', {
      workflow,
      sourceKey: old.sourceKey,
      targets: [designTarget('alpha')],
    })
    const id = latest[0].instance
    const design = async () => (await rpc('run/file', { id, ...designItem })).text
    assert.equal(await design(), 'A design')
    task(root, 'Renamed', 'alpha')
    await rpc('graph/list')
    assert.equal(await design(), 'A design')
    assert.equal((await rpc('run/load', { id })).summary.session, 'a')
    assert.equal(
      (await rpc('run/file', { id, path: designTarget('alpha').value })).text,
      'A design',
    )
    await assert.rejects(rpc('run/file', { id, path: designTarget('beta').value }), /任务/)
    await assert.rejects(
      rpc('run/latest', { workflow, sourceKey: old.sourceKey, targets: [designTarget('beta')] }),
    )
    await restart()
    assert.equal(await design(), 'A design')
    const current = await rpc('graph/load', { name: workflow })
    const result = await rpc('run/latest', {
      workflow,
      sourceKey: current.sourceKey,
      targets: [designTarget('beta')],
    })
    assert.notEqual(result.latest[0].instance, id)
    assert.equal(
      (await rpc('run/file', { id: result.latest[0].instance, ...designItem })).text,
      'B design',
    )
  }))

test('new same-title task sorts ahead while the previous canvas and project are still open', () =>
  fixture(async ({ root, other, context, rpc, restart, events }) => {
    const workflow = 'Shared'
    task(root, workflow, 'beta')
    context.sessions = [row(root, 'b', 'codex', 1, ['2.2'], 'beta')]
    const { sourceKey } = await rpc('graph/load', { name: workflow })
    const [before] = (await rpc('run/list')).instances
    task(root, workflow, 'alpha')
    context.sessions.push(row(root, 'a', 'dsh', 2, ['2.1'], 'alpha'))
    const control = (name, key) =>
      rpc('follow/control', { workflow: name, sourceKey: key, action: 'resume' })
    await assert.rejects(control(workflow, sourceKey))
    await assert.rejects(control(workflow))
    await assert.rejects(rpc('graph/load', { name: workflow, sourceKey }))
    await assert.rejects(rpc('plan/build', { name: workflow, sourceKey }))
    assert.deepEqual(events, [])
    const { summary } = await rpc('run/load', { id: before.id })
    assert.equal(summary.session, 'b')
    assert.notEqual(summary.workflow, workflow)
    await control(summary.workflow, sourceKey)
    assert.equal(events.shift().session, 'b')
    task(other, workflow, 'beta')
    context.sessions = [row(other, 'other', 'dsh', 3, ['2.3'], 'beta')]
    context.root = other
    context.roots = [other]
    await restart()
    await assert.rejects(control(workflow, sourceKey))
    await assert.rejects(rpc('run/load', { id: before.id }))
    assert.deepEqual(events, [])
    await control(workflow, (await rpc('graph/load', { name: workflow })).sourceKey)
    assert.equal(events.shift().session, 'other')
  }))

function archiveTask(root, folder) {
  const archive = join(root, '.specrune', 'tasks', 'archive', '2026-12')
  mkdirSync(archive, { recursive: true })
  renameSync(folder, join(archive, 'demo'))
}

test('cold replay assigns the original launch to the archive even after a late report update', () =>
  fixture(async ({ root, context, rpc, restart, events }) => {
    const folder = task(root, 'Previous', 'demo', 'completed')
    const first = Math.floor(statSync(folder).birthtimeMs) + 1
    archiveTask(root, folder)
    // No request yet, so neither generation has a projection.
    await restart()
    const current = task(root, 'Replacement')
    const next = Math.floor(statSync(current).birthtimeMs) + 1
    context.sessions = [
      { ...row(root, 'first', 'dsh', next + 1, ['2.2']), started: first },
      { ...row(root, 'second', 'codex', next, ['2.3']), started: next },
      row(root, 'unknown', 'dsh', next + 2, ['1.1']),
    ]
    assert.deepEqual(await instance(rpc, 'Previous'), { session: undefined, steps: ['2.2'] })
    assert.deepEqual(await instance(rpc, 'Replacement'), { session: 'second', steps: ['2.3'] })
    const { sourceKey } = await rpc('graph/load', { name: 'Replacement' })
    await rpc('follow/control', { workflow: 'Replacement', sourceKey, action: 'resume' })
    assert.equal(events.shift().session, 'second')
  }))

test('archive and reuse without refreshing cannot redirect a file or an open canvas', () =>
  fixture(async ({ root, rpc, context, events }) => {
    const workflow = 'Same'
    const folder = task(root, workflow)
    writeFileSync(join(folder, 'design.md'), 'first design')
    context.sessions = [row(root, 'first', 'dsh', 1, ['2.2'])]
    const { sourceKey } = await rpc('graph/load', { name: workflow })
    const latest = (key) =>
      rpc('run/latest', { workflow, sourceKey: key, targets: [designTarget('demo')] })
    const id = (await latest(sourceKey)).latest[0].instance
    archiveTask(root, folder)
    const replacement = task(root, workflow)
    writeFileSync(join(replacement, 'design.md'), 'second design')
    await assert.rejects(rpc('run/file', { id, ...designItem }))
    await assert.rejects(latest(sourceKey))
    await assert.rejects(rpc('follow/control', { workflow, sourceKey, action: 'resume' }))
    assert.deepEqual(events, [])
    const current = await rpc('graph/load', { name: workflow })
    assert.notEqual(current.sourceKey, sourceKey)
    const next = (await latest(current.sourceKey)).latest[0].instance
    assert.notEqual(next, id)
    assert.equal((await rpc('run/file', { id: next, ...designItem })).text, 'second design')
  }))

for (const keepSessions of [false, true]) {
  test(
    'reused directory isolates archived progress ' +
      (keepSessions ? 'with' : 'without') +
      ' the old session',
    () =>
      fixture(async ({ root, context, rpc, restart, events }) => {
        const folder = task(root, 'Old', 'demo', 'completed')
        const steps = ['1.1', '2.1', '2.2']
        context.sessions = [row(root, 'old', 'dsh', 1, steps)]
        assert.deepEqual(await graph(rpc, 'Old'), steps)
        archiveTask(root, folder)
        if (!keepSessions) {
          await rpc('graph/list')
          context.sessions = []
        }
        task(root, 'New', 'demo', 'planning')
        await restart()
        const { instances } = await rpc('run/list')
        assert.deepEqual(
          instances.map((item) => item.workflow),
          ['Old'],
        )
        assert.deepEqual(await graph(rpc, 'New'), ['1.1'])
        assert.deepEqual(await graph(rpc, 'Old'), steps)
        const workflow = 'New'
        const { sourceKey } = await rpc('graph/load', { name: workflow })
        const control = () => rpc('follow/control', { workflow, sourceKey, action: 'resume' })
        await assert.rejects(control())
        assert.deepEqual(events, [])
        const started = Date.now() + 1
        context.sessions.push({ ...row(root, 'fresh', 'codex', started, ['2.3']), started })
        assert.deepEqual(await instance(rpc, 'New'), { session: 'fresh', steps: ['2.3'] })
        await control()
        assert.equal(events.shift().session, 'fresh')
        context.sessions = []
        await restart()
        assert.deepEqual(await instance(rpc, 'New'), { session: undefined, steps: ['2.3'] })
        assert.deepEqual(await instance(rpc, 'Old'), { session: undefined, steps })
      }),
  )
}
