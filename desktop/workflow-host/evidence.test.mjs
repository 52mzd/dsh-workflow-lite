import assert from 'node:assert/strict'
import { mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

const workflow = 'Alpha'
const node = 'task-design'
const ref = join('.specrune', 'tasks', 'demo')
const report = (cwd, steps, updated = 1, host = 'dsh') => ({
  cwd,
  id: host + updated,
  host,
  updated,
  task: 'demo',
  controlledTask: 'demo',
  steps,
})

function task(root, status = 'in_progress') {
  const folder = join(root, ref)
  mkdirSync(folder, { recursive: true })
  writeFileSync(join(folder, 'task.json'), JSON.stringify({ title: workflow, status }))
  writeFileSync(
    join(root, '.specrune', 'workflow.md'),
    '#### 1.1 Explore\n#### 2.1 Work\n#### 2.2 Review\n#### 2.3 Fix\n#### 3.4 Finish\n',
  )
  return join(folder, 'design.md')
}

async function preview(rpc, text, linked = false) {
  const value = linked ? 'tasks/<task>/design.md' : join(ref, 'design.md')
  const { latest } = await rpc('run/latest', {
    workflow: linked ? 'Template' : workflow,
    ...(linked ? { linkedTask: 'demo', session: 'viewer' } : {}),
    targets: [{ node, value }],
  })
  if (text === null) {
    assert.deepEqual(latest, [null])
    return
  }
  const id = latest[0].instance
  const target = { node, item: latest[0].item }
  assert.equal((await rpc('run/file', { id, ...target })).text, text)
  assert.equal((await rpc('run/stat', { id, targets: [target] })).stats[0].exists, true)
  assert.deepEqual(await rpc('run/history', { id, ...target }), { versions: [], dropped: 0 })
  return id
}

async function view(rpc) {
  const { instances } = await rpc('run/list')
  assert.equal(instances.length, 1)
  return rpc('run/load', { id: instances[0].id })
}

function statuses({ state }) {
  return Object.fromEntries(Object.entries(state.nodes).map(([id, node]) => [id, node.status]))
}

for (const bound of [false, true]) {
  test(
    'document previews do not create runs ' +
      (bound ? 'with an empty report' : 'without a session'),
    () =>
      fixture(async ({ root, dir, context, rpc, restart, events }) => {
        const file = task(root)
        writeFileSync(file, '# Draft')
        const { sourceKey } = await rpc('graph/load', { name: workflow })
        assert.deepEqual((await rpc('run/list')).instances, [])
        if (bound) context.sessions = [report(root, [])]
        const id = await preview(rpc, '# Draft', bound)
        assert.deepEqual((await rpc('run/list')).instances, [])
        await assert.rejects(rpc('run/load', { id }))
        await assert.rejects(rpc('follow/control', { workflow, sourceKey, action: 'resume' }))
        rmSync(file)
        await preview(rpc, null, !bound)
        const long = 'd'.repeat(900)
        writeFileSync(file, long)
        assert.equal(await preview(rpc, long, !bound), id)
        await restart()
        assert.deepEqual((await rpc('run/list')).instances, [])
        assert.equal(await preview(rpc, long, bound), id)
        assert.deepEqual((await rpc('run/list')).instances, [])
        assert.deepEqual(readdirSync(dir('data/projections')), [])
        assert.deepEqual(events, [])
      }),
  )
}

test('preview followed by a real step keeps the owner and does not complete a placeholder', () =>
  fixture(async ({ root, context, rpc, events }) => {
    const file = task(root)
    writeFileSync(file, '# Draft')
    const id = await preview(rpc, '# Draft', true)
    context.sessions = [report(root, [])]
    assert.deepEqual((await rpc('run/list')).instances, [])
    context.sessions[0].steps.push('2.2')
    const live = await view(rpc)
    assert.equal(live.summary.id, id)
    assert.equal(live.summary.session, 'dsh1')
    assert.deepEqual(statuses(live), { 2.2: 'running' })
    rmSync(file)
    await preview(rpc, null)
    writeFileSync(file, 'd'.repeat(900))
    await preview(rpc, 'd'.repeat(900), true)
    const refreshed = await view(rpc)
    assert.deepEqual(refreshed.state.log, live.state.log)
    assert.equal(refreshed.state.nodes['2.2'].status, 'running')
    assert.equal(refreshed.summary.done, 0)
    const { sourceKey } = await rpc('graph/load', { name: workflow })
    await rpc('follow/control', { workflow, sourceKey, action: 'resume' })
    assert.equal(events.shift().session, 'dsh1')
  }))

test('a preview before restoring disk history cannot claim, progress or overwrite it', () =>
  fixture(async ({ root, dir, context, rpc, restart, events }) => {
    const file = task(root)
    context.sessions = [report(root, ['2.1', '2.3', '2.2'])]
    const { summary } = await view(rpc)
    const projections = dir('data/projections')
    const path = join(projections, readdirSync(projections)[0])
    const original = readFileSync(path, 'utf8')
    context.sessions = []
    await restart()
    writeFileSync(file, '# Design')
    assert.equal(await preview(rpc, '# Design', true), summary.id)
    const restored = await view(rpc)
    assert.equal(restored.summary.restored, true)
    assert.equal(restored.summary.session, undefined)
    assert.deepEqual(statuses(restored), { 2.1: 'done', 2.2: 'running', 2.3: 'done' })
    rmSync(file)
    await preview(rpc, null)
    writeFileSync(file, '# Updated')
    await preview(rpc, '# Updated')
    assert.deepEqual((await view(rpc)).state, restored.state)
    context.sessions = [report(root, [], 2, 'codex')]
    assert.equal((await view(rpc)).summary.restored, true)
    const { sourceKey } = await rpc('graph/load', { name: workflow })
    await assert.rejects(rpc('follow/control', { workflow, sourceKey, action: 'resume' }))
    assert.deepEqual(events, [])
    assert.equal(readFileSync(path, 'utf8'), original)
  }))

test('review and fix alternate without two live steps, duplicate starts or loss on restart', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    task(root)
    const steps = ['1.1', '2.1', '2.2', '2.3']
    context.sessions = [report(root, steps)]
    const initial = await view(rpc)
    const expected = { 1.1: 'done', 2.1: 'done', 2.2: 'done', 2.3: 'running' }
    assert.deepEqual(statuses(initial), expected)
    let log = initial.state.log
    for (const next of ['2.2', '2.3', '2.2']) {
      const previous = steps.at(-1)
      steps.splice(steps.indexOf(next), 1)
      steps.push(next)
      expected[previous] = 'done'
      expected[next] = 'running'
      const current = await view(rpc)
      assert.deepEqual(statuses(current), expected)
      assert.deepEqual(
        current.document.nodes.map((node) => node.id),
        Object.keys(expected),
      )
      assert.deepEqual(
        current.state.log.slice(log.length).map(({ node, event }) => [node, event]),
        [
          [previous, 'done'],
          [next, 'start'],
        ],
      )
      log = current.state.log
      assert.deepEqual((await view(rpc)).state.log, log)
    }
    await restart()
    assert.deepEqual(statuses(await view(rpc)), expected)
    context.sessions = []
    await restart()
    assert.deepEqual(statuses(await view(rpc)), expected)
    task(root, 'completed')
    const done = await view(rpc)
    assert.equal(done.summary.status, 'done')
    assert.equal(done.summary.done, 4)
    assert.deepEqual((await view(rpc)).state.log, done.state.log)
  }))

test('a second client returning to review retains the earlier fix, even with partial reports', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    task(root)
    context.sessions = [report(root, ['2.2', '2.3'])]
    const initial = await view(rpc)
    assert.deepEqual(statuses(initial), { 2.2: 'done', 2.3: 'running' })
    context.sessions.unshift(report(root, ['2.2'], 2, 'codex'))
    const expected = { 2.2: 'running', 2.3: 'done' }
    const current = await view(rpc)
    assert.deepEqual(statuses(current), expected)
    assert.equal(current.summary.session, 'codex2')
    assert.deepEqual(current.state.log.slice(0, initial.state.log.length), initial.state.log)
    assert.deepEqual(
      current.state.log.slice(initial.state.log.length).map(({ node, event }) => [node, event]),
      [
        ['2.3', 'done'],
        ['2.2', 'start'],
      ],
    )
    context.sessions.forEach((session) => {
      session.controlledTask = null
    })
    const unbound = await view(rpc)
    assert.equal(unbound.summary.session, undefined)
    assert.deepEqual(unbound.state.log, current.state.log)
    context.sessions.pop()
    await restart()
    assert.deepEqual(statuses(await view(rpc)), expected)
    task(root, 'completed')
    const done = await view(rpc)
    assert.deepEqual(statuses(done), { 2.2: 'done', 2.3: 'done' })
    assert.equal(done.summary.session, undefined)
  }))

test('artifact evidence can add cards without becoming client activity on refresh or restart', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    const file = task(root)
    writeFileSync(file, 'd'.repeat(900))
    writeFileSync(join(root, ref, 'review.md'), '# Findings')
    context.sessions = [report(root, ['2.3'])]
    const expected = { 1.1: 'pending', 2.2: 'pending', 2.3: 'running' }
    const live = await view(rpc)
    assert.deepEqual(statuses(live), expected)
    assert.deepEqual(
      live.state.log.map(({ node }) => node),
      ['2.3'],
    )
    context.sessions = []
    await restart()
    assert.deepEqual(statuses(await view(rpc)), expected)
    context.sessions = [report(root, ['2.2'], 2, 'codex')]
    assert.deepEqual(statuses(await view(rpc)), { ...expected, 2.2: 'running', 2.3: 'done' })
    task(root, 'completed')
    const done = await view(rpc)
    assert.equal(done.summary.status, 'done')
    assert.equal(done.summary.done, 2)
    assert.equal(done.state.nodes['1.1'].status, 'pending')
    assert(!done.state.log.some(({ node }) => node === '1.1'))
  }))

test('neither an unknown report nor a legacy projection with only a task placeholder creates a run', () =>
  fixture(async ({ root, context, rpc, restart, dir }) => {
    const file = task(root)
    writeFileSync(file, '# Design')
    context.sessions = [report(root, ['9.9'])]
    await preview(rpc, '# Design')
    assert.deepEqual((await rpc('run/list')).instances, [])
    context.sessions = [report(root, ['2.1'])]
    await view(rpc)
    const projections = dir('data/projections')
    const path = join(projections, readdirSync(projections)[0])
    const legacy = JSON.parse(readFileSync(path, 'utf8'))
    delete legacy.currentStep
    legacy.version = 5
    legacy.steps = []
    legacy.document.nodes = [{ id: 'task', data: { label: workflow } }]
    writeFileSync(path, JSON.stringify(legacy))
    context.sessions = []
    await restart()
    await preview(rpc, '# Design')
    assert.deepEqual((await rpc('run/list')).instances, [])
  }))
