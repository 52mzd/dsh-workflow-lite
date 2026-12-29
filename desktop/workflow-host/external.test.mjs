import assert from 'node:assert/strict'
import { mkdirSync, readdirSync, renameSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

const ref = '.specrune/tasks/host'
const call = (step, at) => ({
  tool: 'exec',
  command: 'specrune context --mode phase --step ' + step,
  at,
})

function task(root) {
  const dir = join(root, ref)
  mkdirSync(dir, { recursive: true })
  writeFileSync(join(dir, 'task.json'), JSON.stringify({ title: 'Build', status: 'in_progress' }))
  writeFileSync(
    join(root, '.specrune', 'workflow.md'),
    '#### 1.1 PRD\n#### 2.1 Work\n#### 2.2 Review\n#### 2.3 Fix\n',
  )
  const info = statSync(dir, { bigint: true })
  const generation = [info.dev, info.ino, info.birthtimeNs].join(':')
  return {
    id: 'view',
    cwd: root,
    host: 'codex',
    task: 'host',
    controlledTask: 'host',
    external: { ref, generation },
  }
}

function assertReturn(graph, target, taken = true) {
  const returns = graph.document.edges.filter(
    (edge) => edge.source === '2.3' && (edge.target === '2.1' || edge.target === '2.2'),
  )
  assert.deepEqual(
    returns.map((edge) => [edge.target, edge.data?.when]),
    [[target, 'pass']],
  )
  assert.equal(graph.progress.taken.includes(returns[0].id), taken)
}

function assertWaiting(graph) {
  assert.equal(graph.progress.nodes['2.3'].status, 'running')
  assert.ok(!graph.document.edges.some((e) => e.source === '2.3' && e.data?.when === 'pass'))
  assert.ok(graph.progress.taken.every((id) => graph.document.edges.some((e) => e.id === id)))
  assert.deepEqual(graph.problems, [])
  assert.deepEqual(graph.warnings ?? [], [])
}

test('browsing a task graph refreshes steps, traversed edges and repeat reviews in place', () =>
  fixture(async ({ root, context, rpc, dir }) => {
    const session = task(root)
    const at = Date.now()
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const graph = (view) => rpc('graph/load', { name, sourceKey, view })
    assert.equal((await graph()).progress, undefined)
    assert.deepEqual((await rpc('run/list')).instances, [])

    session.external.calls = [call('2.1', at)]
    context.sessions = [session]
    const first = await graph('progress')
    assert.ok(first.progress)
    assert.deepEqual(Object.keys(first.progress.nodes), ['2.1'])
    assert.equal(first.progress.nodes['2.1'].status, 'running')
    assert.deepEqual(Object.keys(first.progress.nodes['2.1']).sort(), ['round', 'status'])
    assert.deepEqual(first.progress.taken, [])
    session.external.calls.push(call('2.2', at + 10))
    const review = await graph()
    assert.equal(review.progress.nodes['2.1'].status, 'done')
    assert.equal(review.progress.nodes['2.2'].status, 'running')
    const edge = review.document.edges.find((e) => e.source === '2.1' && e.target === '2.2')
    assert.ok(review.progress.taken.includes(edge.id))
    session.external.calls.push(call('2.3', at + 20))
    const fix = await graph()
    assertWaiting(fix)
    const toFix = fix.document.edges.find((e) => e.source === '2.2' && e.target === '2.3')
    assert.ok(fix.progress.taken.includes(toFix.id))
    session.external.calls.push(call('2.2', at + 30))
    const repeat = await graph()
    assert.deepEqual(repeat.document.nodes, fix.document.nodes)
    assertReturn(repeat, '2.2')
    assert.ok(repeat.progress.taken.includes(toFix.id))
    assert.equal(repeat.progress.nodes['2.2'].status, 'running')
    assert.equal(repeat.progress.nodes['2.3'].status, 'done')
    assert.equal((await graph('definition')).progress, undefined)
    assertReturn(await graph(), '2.2')
    session.external.calls.push(call('2.3', at + 40))
    assertWaiting(await graph())
    session.external.calls.push(call('2.1', at + 50), call('2.2', at + 60))
    assertReturn(await graph(), '2.1')
    session.external.calls.push(call('2.3', at + 70), call('2.2', at + 80))
    assertReturn(await graph(), '2.2')
    session.external.detached = true
    assert.equal((await graph()).progress, undefined)
    assert.deepEqual(readdirSync(dir('data/projections')), [])
  }))

test('external observations refresh an upstream instance in memory without granting control', () =>
  fixture(async ({ root, dir, context, rpc, events }) => {
    const session = task(root)
    const base = Date.now()
    session.external.calls = [call('2.1', base)]
    context.sessions = [session]
    const graph = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    assert.equal(graph.workspace, root)
    assert(graph.sourceKey)
    const [item] = (await rpc('run/list')).instances
    assert.equal(item.cwd, root)
    assert.equal(item.sourceKey, graph.sourceKey)
    assert.equal(item.session, undefined)
    const view = () => rpc('run/load', { id: item.id })
    const first = await view()
    assert.equal(first.state.nodes['2.1'].status, 'running')
    assert.ok(first.summary.planId)
    assert.equal((await view()).summary.planId, first.summary.planId)
    session.external.calls.push(call('2.2', base + 50))
    const check = await view()
    assert.notEqual(check.summary.planId, first.summary.planId)
    assert.equal((await view()).summary.planId, check.summary.planId)
    assert.equal(check.state.nodes['2.1'].status, 'done')
    assert.equal(check.state.nodes['2.2'].status, 'running')
    const second = {
      ...session,
      host: 'dsh',
      id: 'plugin',
      external: {
        ...session.external,
        calls: undefined,
        steps: [{ id: '2.3', via: 'main', at: base + 100 }],
        cursor: '2.3',
        cursorAt: base + 100,
      },
    }
    context.sessions.push(second)
    assert.equal((await view()).state.nodes['2.3'].status, 'running')
    session.external.calls.push(call('2.1', base + 150))
    const loop = await view()
    assert.equal(loop.state.nodes['2.1'].status, 'running')
    assert.equal(loop.state.nodes['2.3'].status, 'done')
    assert.deepEqual((await view()).state.log, loop.state.log)
    await assert.rejects(
      rpc('follow/control', { workflow: graph.name, sourceKey: graph.sourceKey, action: 'resume' }),
    )
    assert.deepEqual(events, [])
    assert.deepEqual(readdirSync(dir('data/projections')), [])
    context.sessions = []
    assert.deepEqual((await rpc('run/list')).instances, [])
  }))

test('a native relay merges timed completions with earlier client calls and corrects cached proposals', () =>
  fixture(async ({ root, context, rpc, restart }) => {
    const session = task(root)
    const at = Date.now()
    session.external.calls = [
      call('2.1', at),
      call('2.2', at + 10),
      call('2.3', at + 20),
      call('2.1', at + 30),
    ]
    context.sessions = [session]
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const graph = () => rpc('graph/load', { name, sourceKey })
    assertReturn(await graph(), '2.1')
    // Native takeover retracts the last unconfirmed proposal. The new host
    // supplies the successful review, even though this card already exists.
    session.external.calls.pop()
    const phase = (id, offset) => ({ id, at: at + offset, via: 'main' })
    const managed = {
      ...session,
      id: 'managed:' + session.external.generation,
      host: 'dsh',
      external: {
        ref,
        generation: session.external.generation,
        steps: [phase('2.2', 40)],
        cursor: '2.2',
        cursorAt: at + 40,
      },
    }
    context.sessions.unshift(managed)
    assertReturn(await graph(), '2.2')
    context.sessions.reverse()
    assertReturn(await graph(), '2.2')
    // Two further rounds with duplicate completions and a later cursor.
    managed.external.steps.push(phase('2.3', 50))
    managed.external.cursor = '2.3'
    managed.external.cursorAt = at + 50
    assertWaiting(await graph())
    writeFileSync(join(root, ref, 'design.md'), 'new artifact')
    assertWaiting(await graph())
    managed.external.steps.push(phase('2.1', 60), phase('2.2', 70))
    managed.external.cursor = '2.2'
    managed.external.cursorAt = at + 70
    assertReturn(await graph(), '2.1')
    managed.external.steps.push(phase('2.3', 80), phase('2.2', 90), phase('2.2', 90))
    managed.external.cursorAt = at + 90
    assertReturn(await graph(), '2.2')
    writeFileSync(join(root, ref, 'review.md'), 'reviewed')
    const refreshed = await graph()
    assert.ok(refreshed.document.nodes.some((n) => n.id === 'task-review'))
    assertReturn(refreshed, '2.2')
    await restart()
    assertReturn(await graph(), '2.2')
    const run = await loadProgress(rpc)
    assert.deepEqual(run.document.edges, refreshed.document.edges)
    assert.equal(run.state.nodes['2.2'].verdict, undefined)
    assert.equal(run.state.nodes['2.3'].verdict, undefined)
  }))

test('only an unambiguous immediate phase transition can select the review loop', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    const at = Date.now()
    const calls = [call('2.1', at), call('2.2', at + 10), call('2.3', at + 20)]
    session.external.calls = calls
    context.sessions = [session]
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const graph = () => rpc('graph/load', { name, sourceKey })
    // A projection can carry real-looking timestamps and a live cursor,
    // but it contains deduplicated cards, including inferred steps.
    const steps = [{ id: '2.2', at: at + 30, via: 'main' }]
    Object.assign(session.external, {
      projection: { steps, savedAt: at + 32 },
      steps,
      cursor: '2.2',
      cursorAt: at + 32,
    })
    calls.push({ tool: 'specrune_check', at: at + 33 })
    calls.push({ tool: 'skill', skill: 'specrune-review', at: at + 34 })
    writeFileSync(join(root, ref, 'review.md'), 'reviewed')
    assertReturn(await graph(), '2.1', false)
    calls.push(call('2.2', at + 20), call('2.2', at + 40))
    assertReturn(await graph(), '2.1', false)
    calls.push(call('2.3', at + 50), call('2.2', at + 60), call('2.1', at + 60))
    assertReturn(await graph(), '2.1', false)
    calls.push(call('2.3', at + 70), call('1.1', at + 80), call('2.2', at + 90))
    assertReturn(await graph(), '2.1', false)
    // A shorter follow poll can complete a fix seen on the previous poll.
    calls.push(call('2.3', at + 100))
    assertWaiting(await graph())
    session.external.calls = [call('2.2', at + 110)]
    assertReturn(await graph(), '2.2')
    session.external.calls = [call('2.1', at + 120)]
    assertReturn(await graph(), '2.2')
  }))

test('an untimed or tied repair cursor keeps the historical branch until an active timed fix', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    const at = Date.now()
    session.external.calls = [call('2.1', at), call('2.2', at + 10)]
    session.external.steps = [{ id: '2.3', via: 'main' }]
    session.external.cursor = '2.3'
    session.external.cursorAt = at + 20
    context.sessions = [session]
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const graph = () => rpc('graph/load', { name, sourceKey })
    assertReturn(await graph(), '2.1', false)
    session.external.calls.push(call('2.2', at + 20), call('2.3', at + 20))
    const tied = await graph()
    assert.equal(tied.progress.nodes['2.3'].status, 'running')
    assertReturn(tied, '2.1', false)
    session.external.calls.push(call('2.3', at + 30))
    assertWaiting(await graph())
    session.external.detached = true
    const historical = await graph()
    assert.equal(historical.progress, undefined)
    assert.ok(historical.document.edges.some((e) => e.id === '2.3->2.1#pass'))
  }))

test('external signals cannot create progress from examples, wrong refs or an obsolete generation', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    const base = Date.now()
    session.external.calls = [
      { tool: 'exec', command: 'echo "specrune context --mode phase --step 2.1"', at: base },
    ]
    context.sessions = [session]
    const runs = async () => (await rpc('run/list')).instances
    assert.deepEqual(await runs(), [])
    session.external.calls.push({ tool: 'specrune_check', at: base + 40 })
    const [signal] = await runs()
    const report = await rpc('run/load', { id: signal.id })
    assert.equal(report.state.nodes['2.2'].status, 'done')
    assert.equal(report.state.nodes['2.1'], undefined)
    session.external.ref = '.specrune/tasks/other'
    assert.deepEqual(await runs(), [])
    session.external.ref = ref
    renameSync(join(root, ref), join(root, 'moved'))
    task(root)
    assert.deepEqual(await runs(), [])
  }))

test('a workspace switch keeps history without claiming a live cursor', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    const at = Date.now()
    session.external.calls = [call('2.1', at), call('2.2', at + 200)]
    context.sessions = [session]
    const live = await loadProgress(rpc)
    assert.equal(live.state.nodes['2.2'].status, 'running')
    session.external.detached = true
    const past = await loadProgress(rpc)
    assert.equal(past.summary.restored, true)
    assert.deepEqual(statuses(past), { 2.1: 'done', 2.2: 'done' })
    context.sessions.push({
      ...session,
      host: 'dsh',
      id: 'other',
      external: { ...session.external, detached: false, calls: [call('2.1', at + 100)] },
    })
    const other = await loadProgress(rpc)
    assert.equal(other.summary.restored, undefined)
    assert.equal(other.state.nodes['2.1'].status, 'running')
    context.sessions = [session]
    session.external.detached = false
    session.external.calls.push(call('2.3', at + 300))
    const back = await loadProgress(rpc)
    assert.equal(back.summary.restored, undefined)
    assert.equal(back.state.nodes['2.3'].status, 'running')
  }))

async function loadProgress(rpc) {
  const { instances } = await rpc('run/list', { all: true })
  assert.equal(instances.length, 1)
  return rpc('run/load', { id: instances[0].id })
}

function statuses(view) {
  return Object.fromEntries(Object.entries(view.state.nodes).map(([id, node]) => [id, node.status]))
}

for (const scoped of [true, false]) {
  test(`a second redacted start respects native task scoping (${scoped})`, () =>
    fixture(async ({ root, context, rpc, restart }) => {
      const session = task(root)
      const at = Date.now()
      const start = { tool: 'exec', command: 'specrune task start', at }
      if (scoped) session.external.scoped = true
      session.external.calls = [
        start,
        call('2.1', at + 1),
        { ...start, at: at + 2 },
        call('2.2', at + 3),
      ]
      context.sessions = [session]
      const expected = scoped ? { 2.1: 'done', 2.2: 'running' } : { 2.2: 'running' }
      assert.deepEqual(statuses(await loadProgress(rpc)), expected)
      await restart()
      assert.deepEqual(statuses(await loadProgress(rpc)), expected)
    }))
}

test('a repeat review can expire a cursor without changing first occurrence times or multiplying cards', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    const at = Date.now()
    const read = () => loadProgress(rpc)
    session.external.scoped = true
    session.external.calls = [call('2.1', at), call('2.2', at + 10), call('2.3', at + 20)]
    context.sessions = [session]
    const original = await read()
    assert.equal(original.state.nodes['2.3'].status, 'running')
    session.external.calls.push({ tool: 'specrune_check', at: at + 30 })
    const reviewed = await read()
    assert.deepEqual(statuses(reviewed), { 2.1: 'done', 2.2: 'done', 2.3: 'done' })
    assert.deepEqual(reviewed.state.nodes['2.2'], original.state.nodes['2.2'])
    session.external.calls.push(call('2.3', at + 40))
    assert.equal((await read()).state.nodes['2.3'].status, 'running')
    session.external.calls.push({ tool: 'skill', skill: 'specrune-review', at: at + 50 })
    assert.equal((await read()).state.nodes['2.3'].status, 'done')
    session.external.calls.push(call('2.3', at + 60), call('9.9', at + 70))
    const fixed = await read()
    assert.deepEqual(statuses(fixed), { 2.1: 'done', 2.2: 'done', 2.3: 'running' })
    assert.deepEqual((await read()).state.log, fixed.state.log)
  }))

test('same-task restarts preserve review context across redacted native events', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      [
        '#### 1.3 Configure context',
        '#### 1.4 Activate task',
        '#### 2.1 Implement',
        '#### 2.2 Review',
        '#### 2.3 Fix',
      ].join('\n'),
    )
    const at = Date.now()
    session.external.scoped = true
    session.external.calls = [
      { tool: 'exec', command: 'specrune task add-context .', at },
      { tool: 'exec', command: 'specrune task start', at: at + 1 },
      { tool: 'specrune_check', at: at + 2 },
      { tool: 'exec', command: 'specrune task start', at: at + 3 },
      { tool: 'specrune_implement', at: at + 4 },
    ]
    context.sessions = [session]
    const view = await loadProgress(rpc)
    assert.deepEqual(statuses(view), { 1.3: 'done', 1.4: 'done', 2.2: 'done', 2.3: 'done' })
  }))

test('external changes update live progress without taking control or entering the managed projection', () =>
  fixture(async ({ root, context, rpc, events, restart }) => {
    const external = task(root)
    const at = Date.now()
    const managed = {
      ...external,
      id: 'owner',
      host: 'dsh',
      external: undefined,
      steps: ['2.1'],
      updated: at + 10,
    }
    external.external.calls = [call('1.1', at)]
    context.sessions = [external, managed]
    const initial = await loadProgress(rpc)
    assert.equal(initial.summary.session, 'owner')
    assert.deepEqual(statuses(initial), { 1.1: 'done', 2.1: 'running' })
    external.external.calls.push(call('2.2', at + 20))
    const next = await loadProgress(rpc)
    assert.deepEqual(statuses(next), { 1.1: 'done', 2.1: 'done', 2.2: 'running' })
    assert.equal(next.summary.session, 'owner')
    assert.deepEqual(
      next.state.log.slice(initial.state.log.length).map(({ node, event }) => [node, event]),
      [
        ['2.1', 'done'],
        ['2.2', 'start'],
      ],
    )
    // Another poll with an unchanged managed cursor must not replay it over
    // the newer external activity.
    external.external.calls.push(call('2.2', at + 25))
    assert.deepEqual((await loadProgress(rpc)).state.log, next.state.log)
    await rpc('follow/control', {
      workflow: next.summary.workflow,
      sourceKey: next.summary.sourceKey,
      action: 'resume',
    })
    assert.equal(events.shift().session, 'owner')
    managed.updated = at + 30
    managed.steps.push('2.3')
    const resumed = await loadProgress(rpc)
    assert.deepEqual(statuses(resumed), { 1.1: 'done', 2.1: 'done', 2.2: 'done', 2.3: 'running' })
    await restart()
    assert.deepEqual(statuses(await loadProgress(rpc)), statuses(resumed))
    context.sessions = [external]
    await restart()
    const detached = await loadProgress(rpc)
    assert.equal(detached.summary.session, undefined)
    assert.deepEqual(statuses(detached), { 1.1: 'done', 2.1: 'done', 2.2: 'running', 2.3: 'done' })
    context.sessions = []
    await restart()
    const saved = await loadProgress(rpc)
    assert.equal(saved.summary.session, undefined)
    assert.deepEqual(statuses(saved), { 2.1: 'done', 2.3: 'running' })
  }))

test('managed completions suppress proposals from the same session only, including on takeover', () =>
  fixture(async ({ root, context, rpc }) => {
    const proposed = task(root)
    proposed.id = 'external:dsh_peer'
    proposed.host = 'dsh'
    const at = Date.now()
    proposed.external.calls = [call('2.3', at + 30)]
    const other = {
      ...proposed,
      id: 'peer',
      host: 'codex',
      external: { ...proposed.external, calls: [call('2.2', at + 10)] },
    }
    context.sessions = [proposed, other]
    assert.equal((await loadProgress(rpc)).state.nodes['2.3'].status, 'running')
    const managed = {
      ...proposed,
      external: undefined,
      id: 'session-peer',
      steps: ['2.1'],
      updated: at + 20,
    }
    context.sessions.push(managed)
    const view = await loadProgress(rpc)
    assert.equal(view.summary.session, managed.id)
    assert.deepEqual(statuses(view), { 2.1: 'running', 2.2: 'done' })
    assert(!view.state.log.some(({ node }) => node === '2.3'))
    context.sessions = [{ ...managed, steps: [] }, proposed, other]
    const empty = await loadProgress(rpc)
    assert.equal(empty.summary.session, undefined)
    assert.equal(empty.state.nodes['2.3'], undefined)
  }))

const stepCards = (view) => view.document.nodes.filter((node) => node.type === 'wfNode')

test('workbench preserves a partial disk diagram and picks up a new research report without a new visit', () =>
  fixture(async ({ root, context, rpc, dir }) => {
    const session = task(root)
    const { generation } = session.external
    const at = Date.now()
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      '#### 1.0 创建任务\n#### 1.2调研\n#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix',
    )
    writeFileSync(
      join(dir('data/projections'), 'host.json'),
      JSON.stringify({
        task: { repoRoot: root, taskRef: ref },
        generation,
        cursor: { seq: 3, time: at },
        savedAt: new Date(at).toISOString(),
        document: {
          nodes: ['1.0', '2.1'].map((id) => ({ type: 'wfNode', id, data: { label: id } })),
          edges: [],
        },
        steps: [{ id: '2.1', at, via: 'subagent' }],
      }),
    )
    session.external.calls = [call('2.2', at + 100)]
    context.sessions = [session]
    const first = await loadProgress(rpc)
    assert.deepEqual(statuses(first), { '1.0': 'pending', 2.1: 'done', 2.2: 'running' })
    const research = join(root, ref, 'research')
    mkdirSync(research)
    writeFileSync(join(research, 'decision.md'), 'Report')
    const open = (view) =>
      rpc('graph/load', { name: 'Build', sourceKey: first.summary.sourceKey, view })
    const graph = await open('progress')
    assert.deepEqual(
      stepCards(graph).map((n) => n.id),
      ['1.0', '1.2', '2.1', '2.2'],
    )
    assert.match(stepCards(graph)[1].data.description, /文档推断/u)
    assert.equal(stepCards(graph)[1].data.taskPreset, 'research')
    assert.equal(stepCards(graph)[2].data.via, 'subagent')
    assert.equal(stepCards(await open('definition')).length, 5)
    const refreshed = await rpc('run/load', { id: first.summary.id })
    assert.deepEqual(statuses(refreshed), { ...statuses(first), 1.2: 'pending' })
    assert.deepEqual(refreshed.state.log, first.state.log)
    assert.deepEqual(stepCards(await open('progress')), stepCards(graph))
    writeFileSync(join(research, 'decision.md'), '')
    assert.deepEqual(
      stepCards(await open('progress')).map((n) => n.id),
      ['1.0', '2.1', '2.2'],
    )
    session.external.calls.unshift(call('1.2', at - 10))
    writeFileSync(join(research, 'decision.md'), 'Report')
    await open('progress')
    writeFileSync(join(research, 'decision.md'), '')
    const confirmed = await open('progress')
    assert.equal(confirmed.progress.nodes['1.2'].status, 'done')
    assert.doesNotMatch(stepCards(confirmed)[1].data.description, /文档推断/u)
  }))

test('archived DSH snapshot restores the same nine cards in the graph and the run after detaching', () =>
  fixture(async ({ root, context, rpc, restart, dir }) => {
    const session = task(root)
    const archive = '.specrune/tasks/archive/2026-12/host'
    const destination = join(root, archive)
    mkdirSync(join(destination, '..'), { recursive: true })
    renameSync(join(root, ref), destination)
    writeFileSync(
      join(destination, 'task.json'),
      JSON.stringify({ title: 'Build', status: 'completed' }),
    )
    writeFileSync(join(destination, 'prd.md'), 'A'.repeat(900))
    writeFileSync(join(destination, 'implement.jsonl'), '{}\n')
    writeFileSync(join(destination, 'review.md'), 'Passed')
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
    const titles = { 1.1: 'Explore', 2.2: 'Review — fresh check' }
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      standard.map((id) => `#### ${id} ${titles[id] ?? 'Custom title'}`).join('\n'),
    )
    const savedAt = Date.parse('2026-12-01T11:45:00.000Z')
    session.host = 'dsh'
    session.external.ref = archive
    session.external.projection = {
      savedAt,
      steps: [
        { id: '1.0' },
        { id: '1.3' },
        { id: '1.4', via: 'main' },
        { id: '1.5', inferred: true },
        { id: '2.1', via: 'subagent' },
        { id: '2.2', via: 'subagent' },
        { id: '3.3' },
        { id: '3.4' },
      ],
    }
    context.sessions = [session]
    const expected = ['1.0', '1.1', '1.3', '1.4', '1.5', '2.1', '2.2', '3.3', '3.4']
    for (const afterRestart of [false, true]) {
      if (afterRestart) await restart()
      const entry = (await rpc('graph/list')).workflows.find((row) => row.sourceRef === archive)
      assert.equal(entry.nodeCount, expected.length)
      // Test the graph before run/list has had a chance to restore any instances.
      const graph = await rpc('graph/load', {
        name: entry.name,
        sourceKey: entry.sourceKey,
        view: 'progress',
      })
      assert.equal(graph.progress, undefined)
      const run = await loadProgress(rpc)
      assert.equal(run.summary.session, undefined)
      assert.equal(run.summary.restored, true)
      assert.equal(run.summary.status, 'done')
      assert.equal(run.summary.total, expected.length)
      assert.equal(run.summary.done, 3)
      assert.equal(run.summary.updatedAt, new Date(savedAt).toISOString())
      assert.deepEqual(stepCards(run), stepCards(graph))
      const cards = stepCards(graph)
      assert.deepEqual(
        cards.map((node) => node.id),
        expected,
      )
      assert.match(cards.find((node) => node.id === '1.5').data.description, /（推断）/)
      assert.equal(cards.find((node) => node.id === '2.1').data.label, '2.1 Custom title')
      assert.equal(cards.find((node) => node.id === '2.2').data.label, '2.2 审查')
      assert.match(
        cards.find((node) => node.id === '2.2').data.description,
        /独立检查，给出通过与否/,
      )
      for (const id of ['2.1', '2.2']) {
        const node = cards.find((node) => node.id === id)
        assert.equal(node.data.via, 'subagent')
        assert.match(node.data.description, /子代理/)
      }
      for (const id of ['1.0', '1.1', '1.3', '1.5', '3.3', '3.4']) {
        assert.equal(run.state.nodes[id].status, 'pending')
        assert(!run.state.log.some((entry) => entry.node === id))
      }
      assert(run.state.log.every((entry) => Date.parse(entry.at) === savedAt))
    }
    assert.deepEqual(readdirSync(dir('data/projections')), [])
  }))

test('live evidence extends a partial snapshot without losing subagent provenance or treating savedAt as an event', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    session.host = 'dsh'
    const at = Date.now() - 10000
    session.external.projection = {
      savedAt: at + 5000,
      steps: [{ id: '1.1' }, { id: '2.1', via: 'subagent', at }, { id: '2.2', inferred: true }],
    }
    session.external.steps = [{ id: '2.1', via: 'main', at }]
    context.sessions = [session]
    const prior = await loadProgress(rpc)
    assert.equal(prior.summary.restored, true)
    assert.equal(prior.summary.createdAt, at)
    assert.equal(prior.state.nodes['2.2'].status, 'pending')
    session.external.calls = [call('2.2', at + 250)]
    const live = await loadProgress(rpc)
    assert.equal(live.summary.restored, undefined)
    assert.deepEqual(statuses(live), { 1.1: 'pending', 2.1: 'done', 2.2: 'running' })
    assert.equal(stepCards(live).find((node) => node.id === '2.1').data.via, 'subagent')
    assert.equal(live.state.nodes['2.2'].startedAt, new Date(at + 250).toISOString())
    session.external.projection.steps = [{ id: '2.3' }]
    const partial = await loadProgress(rpc)
    assert.deepEqual(statuses(partial), {
      1.1: 'pending',
      2.1: 'done',
      2.2: 'running',
      2.3: 'pending',
    })
    assert.deepEqual(partial.state.log, live.state.log)
  }))

test('a legacy document-only projection restores a read-only diagram without inventing an execution', () =>
  fixture(async ({ root, context, rpc }) => {
    const session = task(root)
    session.host = 'dsh'
    session.external.projection = { steps: [{ id: '1.1' }, { id: '2.2' }] }
    context.sessions = [session]
    const run = await loadProgress(rpc)
    assert.equal(run.summary.restored, true)
    assert.deepEqual(statuses(run), { 1.1: 'pending', 2.2: 'pending' })
    assert.deepEqual(run.state.log, [])
    assert.deepEqual(stepCards(await rpc('graph/load', { name: 'Build' })), stepCards(run))
    session.external.generation += '-different'
    assert.deepEqual((await rpc('run/list')).instances, [])
  }))

test('private launcher observes two roots, preserves real review order and cannot claim control', () =>
  fixture(async ({ root, other, request, context, rpc, events, dir }) => {
    const primary = task(root)
    const peer = task(other)
    peer.host = 'dsh'
    const at = Date.now()
    primary.external.calls = [call('1.1', at)]
    peer.external.calls = [call('2.1', at), call('2.2', at + 10), call('2.3', at + 20)]
    const observe = (row, sessions = [primary, peer]) =>
      request({
        method: 'launcher',
        root: row.cwd,
        roots: [row.cwd],
        sessions,
        args: { ref, generation: row.external.generation },
      })

    // A watcher alone must not start a run or install its own active session.
    const waiting = await observe(peer)
    assert.equal(waiting.host, 'dsh')
    assert.equal(waiting.current, '2.3')
    assert.deepEqual(
      waiting.steps.map((step) => step.title),
      ['Work', '审查', '修复'],
    )
    assert.ok(!waiting.edges.some((edge) => edge.from === '2.3'))
    assert.deepEqual((await rpc('run/list')).instances, [])

    context.sessions = [primary]
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const main = () => rpc('graph/load', { name, sourceKey, view: 'progress' })
    const before = await main()
    assert.equal((await observe(primary)).host, 'codex')
    const relay = {
      ...peer,
      id: 'managed:' + peer.external.generation,
      host: 'codex',
      external: {
        ref,
        generation: peer.external.generation,
        steps: [{ id: '2.2', via: 'main', at: at + 30 }],
        cursor: '2.2',
        cursorAt: at + 30,
      },
    }
    const graph = await observe(peer, [relay, primary, peer])
    assert.equal(graph.current, '2.2')
    assert.equal(graph.host, 'codex')
    assert.equal(graph.steps.find((step) => step.id === '2.3').status, 'done')
    assert.deepEqual(
      graph.recent.map((step) => step.id),
      ['2.1', '2.2', '2.3', '2.2'],
    )
    assert.deepEqual(graph.recentAt, [at, at + 10, at + 20, at + 30])
    assert.deepEqual(
      graph.recent.map(({ host, review }) => [host, review]),
      [
        ['dsh', undefined],
        ['dsh', 1],
        ['dsh', undefined],
        [undefined, 2],
      ],
    )
    assert.equal(graph.recent.at(-1).managed, 'only')
    assert.deepEqual(
      graph.recent.map((step) => step.title),
      ['Work', '审查', '修复', '审查'],
    )
    assert.deepEqual(
      graph.edges.filter((edge) => edge.from === '2.3'),
      [{ from: '2.3', to: '2.2', taken: true }],
    )
    assert.doesNotMatch(
      JSON.stringify(graph),
      /specrune context|task\.json|\.specrune|generation|command|prompt/u,
    )
    assert.deepEqual((await main()).progress, before.progress)
    assert.deepEqual(readdirSync(dir('data/projections')), [])
    assert.deepEqual(readdirSync(other), ['.specrune'])
    assert.deepEqual(readdirSync(join(other, ref)), ['task.json'])
    assert.deepEqual(events, [])
  }))

test('launcher diagram follows only verified step links and keeps review paths separate', () =>
  fixture(async ({ root, request, rpc, events, dir }) => {
    const row = task(root)
    row.id = 'private-session'
    for (const file of ['prd', 'design', 'implement', 'review'])
      writeFileSync(join(root, ref, file + '.md'), 'private-document')
    const read = (args = {}) =>
      request({
        method: 'launcher',
        sessions: [row],
        args: { ref, generation: row.external.generation, ...args },
      })
    assert.deepEqual(await read({ diagram: true }), { steps: [], edges: [], recent: [] })
    const at = Date.now()
    row.external.calls = [call('2.1', at)]
    const pending = await read({ diagram: true })
    assert.deepEqual(pending.edges, [{ from: '2.1', to: '2.2', taken: false }])
    assert.ok(pending.diagram.wires[0].length > 0)
    assert.equal(pending.diagram.wires[0].samples, undefined)

    row.external.calls.push(call('2.2', at + 10), call('2.3', at + 20), call('2.2', at + 30))
    const original = await read()
    assert.ok(!('diagram' in original))
    for (const diagram of [false, 1, 'true']) assert.deepEqual(await read({ diagram }), original)
    const { diagram, ...rest } = await read({ diagram: true })
    assert.deepEqual(rest, original)
    assert.deepEqual(await read({ ring: true, diagram: true }), await read({ ring: true }))
    assert.equal(diagram.width, 438)
    assert.equal(diagram.height, 440)
    assert.deepEqual(
      diagram.boxes,
      original.steps.map(({ id }, i) => ({ id, x: 50, y: 12 + 165 * i, w: 310, h: 86 })),
    )
    const { wires } = diagram
    assert.deepEqual(
      wires.map(({ from, to }) => [from, to]),
      original.edges.map(({ from, to }) => [from, to]),
    )
    assert.deepEqual(
      wires.map((wire) => wire.when),
      [undefined, 'fail', 'pass'],
    )
    assert.notEqual(wires[1].labelX, wires[2].labelX)
    assert.notEqual(wires[1].labelY, wires[2].labelY)
    const y = (id) => diagram.boxes.find((box) => box.id === id).y + 43
    for (const { path, from, to, length, samples } of wires) {
      assert.ok(path.startsWith('M 360 ' + y(from) + ' ') && path.includes(' Q '))
      assert.ok(path.endsWith(' L 42 ' + y(to)))
      assert.ok(length > 600)
      assert.equal(samples.length, 72)
      assert.deepEqual(samples[0].slice(0, 2), [360, y(from)])
      assert.deepEqual(samples.at(-1).slice(0, 2), [42, y(to)])
      assert.ok(samples.every((point) => point.length === 3 && point.every(Number.isFinite)))
      assert.ok(samples.some(([, , angle]) => Math.abs(angle) > 3))
    }
    const json = JSON.stringify(diagram)
    assert.ok(!json.includes(root))
    assert.doesNotMatch(
      json,
      /private-|task-|\.specrune|\.md|specrune context|Work|审查|修复|prompt|description|generation/u,
    )
    assert.deepEqual((await rpc('run/list')).instances, [])
    assert.deepEqual(readdirSync(dir('data/projections')), [])
    assert.deepEqual(events, [])
  }))

test('large launcher tasks keep review links and rounds without sampling routes', () =>
  fixture(async ({ root, request }) => {
    const row = task(root)
    const rest = Array.from({ length: 62 }, (_, i) => '9.' + (i + 1))
    const ids = ['2.1', '2.2', '2.3', ...rest]
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      ids.map((id) => '#### ' + id + ' Work').join('\n'),
    )
    const at = Date.now()
    row.external.calls = ['2.1', '2.2', '2.3', '2.2', ...rest].map((id, i) => call(id, at + i))
    const read = (diagram) =>
      request({ method: 'launcher', sessions: [row], args: { ...row.external, diagram } })
    const { diagram, ...graph } = await read(true)
    assert.deepEqual(
      graph.steps.map(({ id }) => id),
      ids,
    )
    assert.deepEqual(graph, await read(false))
    assert.ok(diagram, 'missing display metadata for a 65-step graph')
    assert.deepEqual(Object.keys(diagram).sort(), ['rounds', 'wires'])
    assert.deepEqual(Object.keys(diagram.rounds), ids)
    assert.deepEqual(
      diagram.wires.map(({ from, to }) => ({ from, to })),
      graph.edges.map(({ from, to }) => ({ from, to })),
    )
    assert.deepEqual(
      diagram.wires.filter((wire) => wire.when),
      [
        { from: '2.2', to: '2.3', when: 'fail' },
        { from: '2.3', to: '2.2', when: 'pass' },
        { from: '2.3', to: '9.1', when: 'fail' },
      ],
    )
    assert.doesNotMatch(JSON.stringify(diagram), /samples|path|length|Work|prompt|command/u)
    row.external.calls.pop()
    assert.equal((await read(true)).diagram.boxes.length, 64)
  }))

const implement = (at) => ({ tool: 'specrune_implement', at })
const check = (at) => ({ tool: 'specrune_check', at })

for (const host of ['codex', 'dsh']) {
  test(`delegated review loop follows ${host} dispatches in the graph and launcher`, () =>
    fixture(async ({ root, context, rpc, request, restart }) => {
      const row = task(root)
      const at = Date.now()
      const calls = [implement(at), check(at + 10), implement(at + 20)]
      const external = { ...row.external, calls }
      context.sessions = [{ ...row, host, external }]
      const { name, sourceKey } = (await rpc('graph/list')).workflows.find(
        (g) => g.sourceRef === ref,
      )
      const graph = () => rpc('graph/load', { name, sourceKey, view: 'progress' })
      const launcher = () => request({ method: 'launcher', args: row.external })

      const fixing = await graph()
      const toFix = fixing.document.edges.find((e) => e.source === '2.2' && e.target === '2.3')
      assert.ok(fixing.progress.taken.includes(toFix.id))
      assert.ok(!fixing.document.edges.some((e) => e.source === '2.3' && e.data?.when === 'pass'))
      const waiting = await launcher()
      assert.ok(waiting.edges.some((e) => e.from === '2.2' && e.to === '2.3' && e.taken))
      assert.ok(!waiting.edges.some((e) => e.from === '2.3'))
      assert.equal(waiting.current, undefined)

      calls.push(check(at + 30), check(at + 30))
      const repeat = await graph()
      assertReturn(repeat, '2.2')
      assert.ok(repeat.progress.taken.includes(toFix.id))
      const rechecked = await launcher()
      assert.deepEqual(
        rechecked.recent.map((step) => step.id),
        ['2.1', '2.2', '2.3', '2.2'],
      )
      assert.deepEqual(
        rechecked.edges.filter((e) => e.from === '2.3'),
        [{ from: '2.3', to: '2.2', taken: true }],
      )
      assert.equal(rechecked.current, undefined)
      const run = await loadProgress(rpc)
      assert.deepEqual(statuses(run), { 2.1: 'done', 2.2: 'done', 2.3: 'done' })
      assert.equal(run.state.nodes['2.2'].verdict, undefined)
      assert.equal(run.state.nodes['2.3'].verdict, undefined)
      await restart()
      assertReturn(await graph(), '2.2')
      assert.deepEqual((await launcher()).recent, rechecked.recent)
    }))
}

test('delegated review loop rejects tied dispatches and unrelated evidence', () =>
  fixture(async ({ root, request }) => {
    const session = task(root)
    const at = Date.now()
    const observe = (calls, ...others) =>
      request({
        method: 'launcher',
        args: session.external,
        sessions: [{ ...session, external: { ...session.external, calls } }, ...others],
      })
    const tied = await observe([implement(at), check(at + 10), implement(at + 10)])
    assert.ok(!tied.edges.some((e) => e.from === '2.2' && e.to === '2.3' && e.taken))

    const repairs = [implement(at), check(at + 10), implement(at + 20)]
    const peer = {
      ...session,
      id: 'peer',
      external: { ...session.external, calls: [check(at + 30)] },
    }
    const separate = await observe(repairs, peer)
    assert.ok(!separate.edges.some((e) => e.from === '2.3' && e.taken))
    const inferred = await observe([
      ...repairs,
      { tool: 'write', path: join(root, ref, 'review.md'), at: at + 30 },
      { tool: 'skill', skill: 'specrune-review', at: at + 40 },
    ])
    assert.ok(!inferred.edges.some((e) => e.from === '2.3' && e.taken))
    const interrupted = await observe([...repairs, call('1.1', at + 25), check(at + 30)])
    assert.ok(!interrupted.edges.some((e) => e.from === '2.3' && e.taken))
  }))

test('an immediate explicit step decides where a delegated repair returns', () =>
  fixture(async ({ root, context, rpc, request }) => {
    const row = task(root)
    const at = Date.now()
    const calls = [implement(at), check(at + 10), implement(at + 20)]
    row.external.calls = calls
    context.sessions = [row]
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    for (const target of ['2.2', '2.1']) {
      calls[3] = call(target, at + 30)
      const graph = await rpc('graph/load', { name, sourceKey, view: 'progress' })
      assertReturn(graph, target)
      assert.equal(graph.progress.nodes[target].status, 'running')
      const launcher = await request({ method: 'launcher', args: row.external })
      assert.deepEqual(
        launcher.edges.filter((e) => e.from === '2.3'),
        [{ from: '2.3', to: target, taken: true }],
      )
      assert.deepEqual(
        launcher.recent.map((step) => step.id),
        ['2.1', '2.2', '2.3', target],
      )
    }
  }))

test('delegated review loop uses dispatch time across repeated repairs and corrected logs', () =>
  fixture(async ({ root, context, rpc, request }) => {
    const row = task(root)
    const at = Date.now()
    const calls = [check(at + 10), implement(at)]
    Object.assign(row.external, { calls, scoped: true })
    context.sessions = [row]
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const graph = () => rpc('graph/load', { name, sourceKey, view: 'progress' })
    const launcher = () => request({ method: 'launcher', args: row.external })
    const recent = async () => (await launcher()).recent.map((s) => s.id)
    assert.deepEqual(await recent(), ['2.1', '2.2'])
    calls.push(check(at + 30), implement(at + 20))
    assertReturn(await graph(), '2.2')
    calls.push(implement(at + 40))
    assert.ok(
      !(await graph()).document.edges.some((e) => e.source === '2.3' && e.data?.when === 'pass'),
    )
    calls.push(check(at + 50))
    assert.deepEqual(await recent(), ['2.1', '2.2', '2.3', '2.2', '2.3', '2.2'])
    assertReturn(await graph(), '2.2')
    // A later completion can retract a failed dispatch from the native log.
    calls.pop()
    assert.ok(
      !(await graph()).document.edges.some((e) => e.source === '2.3' && e.data?.when === 'pass'),
    )
  }))

test('launcher ignores stale generations, proposals without external evidence and ambiguous ordering', () =>
  fixture(async ({ root, other, request }) => {
    const row = task(root)
    const peer = task(other)
    const at = Date.now()
    const observe = (sessions, args = row.external) =>
      request({ method: 'launcher', args, sessions })
    await assert.rejects(observe([], peer.external), /失效/u)
    const stale = { ...row, external: { ...peer.external, calls: [call('2.2', at)] } }
    const untrusted = { ...row, external: undefined, steps: ['2.1'] }
    assert.deepEqual(await observe([stale, untrusted]), { steps: [], edges: [], recent: [] })
    row.external.calls = [
      call('2.1', at),
      call('2.2', at),
      call('2.3', at + 10),
      call('2.3', at + 10),
    ]
    const graph = await observe([row])
    assert.deepEqual(
      graph.recent.map((step) => step.id),
      ['2.3'],
    )
    writeFileSync(
      join(root, ref, 'task.json'),
      JSON.stringify({ title: 'Build', status: 'completed' }),
    )
    const done = await observe([row])
    assert.equal(done.current, undefined)
    assert.ok(done.steps.every((step) => step.status === 'done'))
  }))

for (const host of ['codex', 'dsh']) {
  test('launcher shows task commands before an explicit phase for ' + host, () =>
    fixture(async ({ root, request }) => {
      const row = task(root)
      row.host = host
      writeFileSync(
        join(root, '.specrune', 'workflow.md'),
        '#### 1.0 Create task\n#### 1.1 PRD\n#### 1.4 Activate task\n#### 2.1 Work\n',
      )
      writeFileSync(join(root, ref, 'prd.md'), 'Goal')
      const at = Date.now()
      row.external.scoped = true
      row.external.calls = [
        { tool: 'exec', command: 'specrune task create --slug host --no-start Build', at },
        { tool: 'exec', command: 'specrune task start host', at: at + 2 },
      ]
      const read = () => request({ method: 'launcher', args: row.external, sessions: [row] })
      const graph = await read()
      assert.deepEqual(
        graph.recent.map((s) => s.id),
        ['1.0', '1.4'],
      )
      assert.equal(graph.current, undefined)
      row.external.calls.push(call('2.1', at + 3))
      const next = await read()
      assert.deepEqual(
        next.recent.map((s) => s.id),
        ['1.0', '1.4', '2.1'],
      )
      assert.equal(next.current, '2.1')
    }),
  )
}

for (const host of ['codex', 'dsh']) {
  test('launcher keeps the order inside a confirmed ' + host + ' shell command', () =>
    fixture(async ({ root, context, rpc, request }) => {
      const row = task(root)
      row.host = host
      context.sessions = [row]
      writeFileSync(
        join(root, '.specrune', 'workflow.md'),
        [
          '#### 1.0 Create task',
          '#### 1.1 Explore',
          '#### 1.3 Configure context',
          '#### 1.4 Activate task',
          '#### 1.5 Completion criteria',
          '#### 2.1 Implement',
          '#### 2.2 Review',
          '#### 3.4 Finish',
        ].join('\n'),
      )
      writeFileSync(join(root, ref, 'prd.md'), '## Acceptance Criteria\n- [ ] Ready\n')
      writeFileSync(join(root, ref, 'implement.jsonl'), '{}\n')
      writeFileSync(join(root, ref, 'check.jsonl'), '{}\n')
      const at = Date.now()
      const calls = [
        { tool: 'exec', command: 'specrune task create' },
        ...['prd.md', 'implement.jsonl', 'check.jsonl'].map((name) => ({
          tool: 'write',
          path: ref + '/' + name,
        })),
        { tool: 'exec', command: 'specrune task start' },
        call('2.1', at),
      ].map((part) => ({ ...part, at, batch: 1 }))
      Object.assign(row.external, { scoped: true, calls })
      const read = () => request({ method: 'launcher', args: row.external })
      const work = await read()
      assert.deepEqual(
        work.recent.map((s) => s.id),
        ['1.0', '1.4', '2.1'],
      )
      assert.equal(work.updated, at)
      assert.equal(work.current, '2.1')
      calls.push(call('2.2', at + 10))
      const review = await read()
      assert.deepEqual(
        review.recent.map((s) => s.id),
        ['1.0', '1.4', '2.1', '2.2'],
      )
      assert.equal(review.current, '2.2')
      assert.equal(review.updated, at + 10)
      assert.ok(review.steps.some((s) => s.id === '1.5' && s.status === 'pending'))
      assert.doesNotMatch(JSON.stringify(review), /batch|command|\.specrune/u)
      const { state } = await loadProgress(rpc)
      for (const id of ['1.0', '1.4', '2.1'])
        assert.equal(Date.parse(state.nodes[id].startedAt), at)

      for (const action of ['finish', 'archive'])
        calls.push({ tool: 'exec', command: 'specrune task ' + action, at: at + 20, batch: 2 })
      const finished = await read()
      assert.deepEqual(
        finished.recent.map((s) => s.id),
        ['1.0', '1.4', '2.1', '2.2', '3.4'],
      )
      assert.equal(finished.current, undefined)
    }),
  )
}

test('monitor separates managed receipts from simultaneous external clients', () =>
  fixture(async ({ root, request }) => {
    const row = task(root)
    const at = Date.now()
    const managed = {
      ...row,
      id: 'managed:' + row.external.generation,
      host: 'dsh',
      external: {
        ...row.external,
        steps: ['2.2', '2.3', '2.2'].map((id, i) => ({ id, at: at + i, via: 'main' })),
      },
    }
    const other = (host) => ({
      ...row,
      id: 'external:' + host + '_private',
      host,
      external: { ...row.external, calls: [call('2.2', at)] },
    })
    const recent = async (...sessions) => {
      const graph = await request({ method: 'launcher', args: row.external, sessions })
      assert.doesNotMatch(JSON.stringify(graph), /private|managed:|generation/u)
      return graph.recent.map(({ host, managed }) => [host, managed])
    }
    assert.deepEqual(await recent(managed), Array(3).fill([undefined, 'only']))
    for (const host of ['dsh', 'codex']) {
      assert.deepEqual((await recent(managed, other(host)))[0], [host, 'mixed'])
      assert.deepEqual((await recent(other(host), managed))[0], [host, 'mixed'])
    }
    assert.deepEqual((await recent(other('codex'), managed, other('dsh')))[0], [undefined, 'mixed'])
  }))

test('monitor labels survive clipping and never guess a client from a tied timestamp', () =>
  fixture(async ({ root, request }) => {
    const row = task(root)
    const at = Date.now()
    const source = (host, calls) => ({
      ...row,
      host,
      external: { ...row.external, calls, scoped: true },
    })
    const recent = async (...sessions) =>
      (await request({ method: 'launcher', args: row.external, sessions })).recent
    const clipped = await recent(
      source(
        'codex',
        Array.from({ length: 14 }, (_, i) => call('2.2', at + i)),
      ),
    )
    assert.equal(clipped.length, 12)
    assert.equal(clipped[0].review, 3)
    assert.equal(clipped.at(-1).review, 14)
    const [duplicate] = await recent(
      source('codex', [call('2.2', at)]),
      source('dsh', [call('2.2', at)]),
    )
    assert.equal(duplicate.id, '2.2')
    assert.equal(duplicate.host, undefined)
    const afterGap = await recent(
      source('codex', [call('2.2', at), call('2.2', at + 1), call('2.2', at + 2)]),
      source('dsh', [call('2.1', at)]),
    )
    assert.equal(afterGap.length, 2)
    assert.ok(afterGap.every((v) => v.host === 'codex' && v.review === undefined))
  }))

test('launcher accepts a tie only within one scoped command in one observation', () =>
  fixture(async ({ root, request }) => {
    const row = task(root)
    const at = Date.now()
    const source = (calls, scoped = true) => ({
      ...row,
      external: { ...row.external, calls, scoped },
    })
    const recent = async (...sessions) => {
      const graph = await request({ method: 'launcher', args: row.external, sessions })
      return graph.recent.map((s) => s.id)
    }
    const first = { ...call('2.1', at), batch: 1 }
    const next = { ...call('2.2', at), batch: 1 }
    const tail = call('2.3', at + 1)
    const ordered = [call('1.1', at - 1), first, next, tail]
    assert.deepEqual(await recent(source(ordered)), ['1.1', '2.1', '2.2', '2.3'])
    assert.deepEqual(await recent(source(ordered, false)), ['2.3'])
    for (const batch of [undefined, 0, -1, 1.5, '1', 2])
      assert.deepEqual(await recent(source([first, { ...next, batch }, tail])), ['2.3'])
    for (const batch of [0, -1, 1.5, '1', Number.MAX_SAFE_INTEGER + 1])
      assert.deepEqual(await recent(source([{ ...first, batch }, { ...next, batch }, tail])), [
        '2.3',
      ])
    // Even two observations with the same session key have local batch numbers.
    const other = source([next])
    assert.deepEqual(await recent(source([first, tail]), other), ['2.3'])
    other.host = 'dsh'
    assert.deepEqual(await recent(other, source([first, tail])), ['2.3'])
    assert.deepEqual(await recent(source(ordered), other), ['2.3'])
    assert.deepEqual(await recent(source([next, tail]), other), ['2.2', '2.3'])
    const relay = source([])
    relay.external.steps = [{ id: '2.2', at, via: 'main' }]
    assert.deepEqual(await recent(source(ordered), relay), ['2.3'])
    const mixed = source(ordered)
    mixed.external.steps = relay.external.steps
    assert.deepEqual(await recent(mixed), ['2.3'])
  }))

test('launcher keeps ordered revisits without breaking ties for review branches', () =>
  fixture(async ({ root, request }) => {
    const row = task(root)
    const at = Date.now()
    const steps = ['2.2', '2.3', '2.2']
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      '#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n#### 3.4 Wrap up\n',
    )
    const calls = steps.map((id) => ({ ...call(id, at), batch: 1 }))
    Object.assign(row.external, { scoped: true, calls })
    const read = () => request({ method: 'launcher', args: row.external, sessions: [row] })
    const graph = await read()
    assert.deepEqual(
      graph.recent.map((s) => s.id),
      steps,
    )
    assert.ok(!graph.edges.some((e) => e.from === '2.3' && e.to === '2.2' && e.taken))
    row.external.calls = [
      call('2.2', at),
      call('2.3', at + 1),
      { ...call('2.2', at + 2), batch: 1 },
      { tool: 'exec', command: 'specrune task finish', at: at + 2, batch: 1 },
    ]
    const tiedExit = await read()
    assert.deepEqual(
      tiedExit.recent.map((s) => s.id),
      [...steps, '3.4'],
    )
    assert.ok(!tiedExit.edges.some((e) => e.from === '2.2' && e.to === '3.4' && e.taken))
    const longer = Array.from({ length: 15 }, (_, i) => (i % 2 ? '2.1' : '2.2'))
    row.external.calls = longer.map((id) => ({ ...call(id, at), batch: 2 }))
    assert.deepEqual(
      (await read()).recent.map((s) => s.id),
      longer.slice(-12),
    )
  }))

test('launcher preserves a confirmed implementation before an explicit review in its own session', () =>
  fixture(async ({ root, request }) => {
    const row = task(root)
    const at = Date.now()
    const review = call('2.2', at + 1)
    Object.assign(row.external, { scoped: true, calls: [implement(at), review] })
    const read = (...peers) =>
      request({ method: 'launcher', args: row.external, sessions: [row, ...peers] })
    const graph = await read()
    assert.deepEqual(
      graph.recent.map((s) => s.id),
      ['2.1', '2.2'],
    )
    assert.equal(graph.current, '2.2')
    row.external.calls = [implement(at)]
    const peer = { ...row, id: 'peer', external: { ...row.external, calls: [review] } }
    assert.deepEqual(
      (await read(peer)).recent.map((s) => s.id),
      ['2.2'],
    )
    peer.external.calls = [check(at + 1)]
    assert.deepEqual((await read(peer)).recent, [])
  }))

test('other observations cannot hide a local hand-off or order a simultaneous dispatch', () =>
  fixture(async ({ root, request }) => {
    const row = task(root)
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      '#### 1.0 Create\n#### 1.4 Start\n#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n',
    )
    const at = Date.now()
    const start = { tool: 'exec', command: 'specrune task start', at }
    const review = call('2.2', at + 10)
    const handoff = [implement(at), review]
    const recent = async (a, b) => {
      const sessions = [a, b].map((calls, i) => ({
        ...row,
        id: 'client-' + i,
        external: { ...row.external, scoped: true, calls },
      }))
      const graph = await request({ method: 'launcher', args: row.external, sessions })
      return graph.recent.map((s) => s.id)
    }
    assert.deepEqual(await recent(handoff, [{ ...start, at: at - 10 }]), ['1.4', '2.1', '2.2'])
    assert.deepEqual(await recent([review], handoff), ['2.1', '2.2'])
    const parallel = [
      { tool: 'exec', command: 'specrune task create', at, batch: 1 },
      { ...start, batch: 1 },
      call('2.3', at + 20),
    ]
    assert.deepEqual(await recent(handoff, parallel), ['2.2', '2.3'])
    assert.deepEqual(await recent(parallel, handoff), ['2.2', '2.3'])
    assert.deepEqual(await recent(parallel, [implement(at)]), ['2.3'])
  }))

for (const host of ['codex', 'dsh']) {
  test('a legacy ' + host + ' dispatch without a receipt cannot enter the launcher trail', () =>
    fixture(async ({ root, request }) => {
      const row = task(root)
      row.host = host
      const at = Date.now()
      const read = (calls) =>
        request({
          method: 'launcher',
          args: row.external,
          sessions: [{ ...row, external: { ...row.external, scoped: true, calls } }],
        })
      const requestOnly = { ...implement(at), unconfirmed: true }
      const review = call('2.2', at + 10)
      const pending = await read([requestOnly, review])
      const confirmed = await read([implement(at), review])
      assert.deepEqual(
        pending.recent.map((s) => s.id),
        ['2.2'],
      )
      assert.deepEqual(
        confirmed.recent.map((s) => s.id),
        ['2.1', '2.2'],
      )
      assert.deepEqual(confirmed.recentAt, [at, at + 10])
      assert.deepEqual(pending, { ...confirmed, recent: pending.recent, recentAt: [at + 10] })
      assert.deepEqual((await read([requestOnly])).recent, [])
      // A request and a confirmed dispatch may share the same clock tick.
      const simultaneous = await read([requestOnly, check(at)])
      assert.deepEqual(
        simultaneous.recent.map((s) => s.id),
        ['2.2'],
      )
      const commands = ['2.1', '2.2'].map((id) => ({ ...call(id, at), batch: 1 }))
      const batch = await read([requestOnly, ...commands])
      assert.deepEqual(
        batch.recent.map((s) => s.id),
        ['2.1', '2.2'],
      )
      const fix = implement(at + 20)
      const repairing = await read([fix, check(at + 10), requestOnly])
      assert.deepEqual(
        repairing.recent.map((s) => s.id),
        ['2.2', '2.3'],
      )
      const prior = await read([fix, check(at + 10), implement(at)])
      assert.deepEqual(prior.recentAt, [at, at + 10, at + 20])
      assert.deepEqual(repairing, {
        ...prior,
        recent: repairing.recent,
        recentAt: [at + 10, at + 20],
      })
    }),
  )
}

test('direct wrap-up after recheck exits from the actual reviewer on the canvas and monitor', () =>
  fixture(async ({ root, context, rpc, request }) => {
    const row = task(root)
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      '#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n#### 3.4 Record and archive on the branch\n',
    )
    const at = Date.now()
    const calls = ['2.1', '2.2', '2.3', '2.2', '3.4'].map((id, i) => call(id, at + i))
    row.external.calls = calls
    context.sessions = [row]
    const launcher = () => request({ method: 'launcher', args: row.external, sessions: [row] })
    const monitor = await launcher()
    assert.deepEqual(
      monitor.edges.filter((e) => e.to === '3.4'),
      [{ from: '2.2', to: '3.4', taken: true }],
    )
    assert.equal(monitor.recent.at(-1).title, '汇总')
    const { name, sourceKey } = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const graph = await rpc('graph/load', { name, sourceKey, view: 'progress' })
    const exit = graph.document.edges.find((e) => e.target === '3.4')
    assert.equal(exit.source, '2.2')
    assert.equal(exit.data.when, 'pass')
    assert.ok(graph.progress.taken.includes(exit.id))
    assertReturn(graph, '2.2')
    assert.deepEqual(graph.problems, [])
    assert.deepEqual(graph.warnings ?? [], [])
    row.external.calls = [...calls, call('2.1', at + 4)]
    assert.ok(!(await launcher()).edges.some((e) => e.from === '2.2' && e.to === '3.4' && e.taken))
  }))

for (const [name, sequence] of [
  ['finish command', ['2.1', '2.2', '2.3', '2.2', 'finish']],
  ['repeat recheck', ['2.1', '2.2', '2.3', '2.2', '2.2', '3.4']],
  ['earlier spec update', ['3.2', '2.1', '2.2', '2.3', '2.2', '3.4']],
]) {
  test('confirmed hand-back follows the recheck with ' + name, () =>
    fixture(async ({ root, context, rpc, request }) => {
      const row = task(root)
      writeFileSync(
        join(root, '.specrune', 'workflow.md'),
        '#### 2.1 Implement\n#### 2.2 Review\n#### 2.3 Fix\n#### 3.2 Spec update\n#### 3.4 Finish\n',
      )
      const at = Date.now()
      row.external.calls = sequence.map((id, i) =>
        id === 'finish'
          ? { tool: 'exec', command: 'specrune task finish', at: at + i }
          : call(id, at + i),
      )
      context.sessions = [row]
      const launcher = await request({ method: 'launcher', args: row.external, sessions: [row] })
      assert.deepEqual(
        launcher.recent.slice(-2).map((s) => s.id),
        ['2.2', '3.4'],
      )
      assert.deepEqual(
        launcher.edges.filter((e) => e.to === '3.4'),
        [{ from: '2.2', to: '3.4', taken: true }],
      )
      const { name: workflow, sourceKey } = (await rpc('graph/list')).workflows.find(
        (g) => g.sourceRef === ref,
      )
      const graph = await rpc('graph/load', { name: workflow, sourceKey, view: 'progress' })
      assert.deepEqual(graph.problems, [])
      assert.deepEqual(graph.warnings ?? [], [])
      assertReturn(graph, '2.2')
      const exit = graph.document.edges.find((e) => e.target === '3.4')
      assert.equal(exit.source, '2.2')
      assert.ok(graph.progress.taken.includes(exit.id))
    }),
  )
}
