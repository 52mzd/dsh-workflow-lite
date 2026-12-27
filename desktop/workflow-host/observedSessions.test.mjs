import assert from 'node:assert/strict'
import { readdirSync, renameSync, symlinkSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'
import { observation, ref, report, source } from './observedFixture.mjs'

for (const host of ['codex', 'dsh', 'pi', 'opencode']) {
  test(host + ' follows completed phases through a recheck on the same read-only run', () =>
    fixture(async ({ root, context, dir, rpc }) => {
      const row = observation(root, host)
      context.sessions = [row]
      const task = await source(rpc)
      const graph = () => rpc('graph/load', task)
      const list = async () => (await rpc('run/list')).instances
      assert.equal((await graph()).progress, undefined)
      assert.deepEqual(await list(), [])
      let instance
      const at = Date.now()
      for (const [i, step] of ['2.1', '2.2', '2.3', '2.2'].entries()) {
        report(row, step, at + i)
        const { progress } = await graph()
        assert.ok(progress, host + ' has only a static graph')
        assert.equal(progress.nodes[step].status, 'running')
        const runs = await list()
        assert.equal(runs.length, 1)
        instance ??= runs[0].id
        assert.equal(runs[0].id, instance)
        assert.equal(runs[0].sourceKey, task.sourceKey)
        assert.equal(runs[0].session, undefined)
      }
      const { progress, document } = await graph()
      assert.equal(progress.nodes['2.2'].round, 2)
      assert.equal(progress.nodes['2.3'].status, 'done')
      assert.deepEqual(
        document.edges
          .filter((e) => progress.taken.includes(e.id))
          .map((e) => [e.source, e.target])
          .sort(),
        [
          ['2.1', '2.2'],
          ['2.2', '2.3'],
          ['2.3', '2.2'],
        ],
      )
      const load = () => rpc('run/load', { id: instance })
      const run = await load()
      row.external.steps.push(...row.external.steps)
      row.external.steps.reverse()
      assert.deepEqual((await graph()).progress, progress)
      assert.deepEqual((await load()).state.log, run.state.log)
      assert.deepEqual(readdirSync(dir('data/projections')), [])
    }),
  )
}

for (const host of ['pi', 'opencode']) {
  test(host + ' accepts an exact native relay snapshot only as read-only progress', () =>
    fixture(async ({ root, context, rpc }) => {
      const row = observation(root, host)
      row.id = 'managed:' + row.external.generation
      const task = await source(rpc)
      report(row, '2.1', Date.now())
      const progress = async (record) => {
        context.sessions = [record]
        return (await rpc('graph/load', task)).progress
      }
      assert.equal(await progress(row), undefined)
      const snapshot = { ...row, relaySnapshot: true }
      assert.equal(await progress({ ...snapshot, id: row.id + '-old' }), undefined)
      assert.equal((await progress(snapshot)).nodes['2.1'].round, 1)
      await assert.rejects(rpc('host/prepareSession', { session: row.id }), /只读/)
    }),
  )

  test(host + ' needs authorized, current task identity and real receipts', () =>
    fixture(async ({ root, context, other, rpc, dir, restart }) => {
      const row = observation(root, host)
      const task = await source(rpc)
      const at = Date.now()
      report(row, '2.1', at)
      const { external } = row
      const step = external.steps[0]
      const alias = join(root, 'outside')
      symlinkSync(other, alias, 'dir')
      const invalid = [
        { id: '' },
        { host: 'unknown' },
        { id: 'managed:' + external.generation },
        { cwd: other },
        { cwd: alias },
        { task: undefined },
        { task: 42 },
        { task: '../host' },
        { task: 'neighbor' },
        { started: at + 1 },
        { external: undefined, controlledTask: row.task, steps: ['2.1'], running: true },
        { external: null },
        ...[
          { ref: '.specrune/tasks/neighbor' },
          { generation: undefined },
          { generation: 'wrong' },
          { detached: true },
          { steps: [] },
          {
            steps: undefined,
            calls: [{ tool: 'exec', command: 'specrune context --mode phase --step 2.1', at }],
          },
          { projection: { steps: [step] } },
          { steps: [{ ...step, id: '9.9' }] },
          { steps: [{ ...step, at: -1 }] },
          { steps: [{ ...step, via: undefined }] },
          { steps: [{ ...step, inferred: true }] },
          { steps: [{ ...step, unconfirmed: true }] },
        ].map((patch) => ({ external: { ...external, ...patch } })),
      ]
      for (const patch of invalid) {
        context.sessions = [{ ...row, ...patch }]
        assert.equal((await rpc('graph/load', task)).progress, undefined, JSON.stringify(patch))
        assert.deepEqual((await rpc('run/list')).instances, [])
      }
      context.sessions = [row]
      const [first] = (await rpc('run/list')).instances
      assert.equal(first.sourceKey, task.sourceKey)
      context.sessions = []
      assert.deepEqual((await rpc('run/list')).instances, [])
      context.sessions = [row]
      assert.equal((await rpc('run/list')).instances.length, 1)
      context.root = undefined
      context.roots = []
      assert.deepEqual((await rpc('run/list')).instances, [])
      context.root = root
      context.roots = [root]
      context.sessions = []
      assert.equal((await rpc('graph/load', task)).progress, undefined)
      context.sessions = [row]
      assert.equal((await rpc('run/list')).instances.length, 1)
      renameSync(join(root, ref), join(root, 'previous'))
      const next = observation(root, host)
      const replaced = await source(rpc)
      assert.notEqual(replaced.sourceKey, task.sourceKey)
      assert.equal((await rpc('graph/load', replaced)).progress, undefined)
      assert.deepEqual((await rpc('run/list')).instances, [])
      await assert.rejects(rpc('run/load', { id: first.id }))
      report(next, '2.3', at + 2)
      context.sessions = [next]
      const [second] = (await rpc('run/list')).instances
      assert.notEqual(first.id, second.id)
      assert.deepEqual(Object.keys((await rpc('run/load', { id: second.id })).state.nodes), ['2.3'])
      context.sessions = []
      await restart()
      assert.deepEqual((await rpc('run/list', { all: true })).instances, [])
      assert.deepEqual(readdirSync(dir('data/projections')), [])
    }),
  )
}

test('a shorter poll keeps its own evidence but a replacement session or run starts clean', () =>
  fixture(async ({ root, context, rpc }) => {
    const row = observation(root, 'pi')
    const at = Date.now()
    report(row, '2.1', at)
    context.sessions = [row]
    const task = await source(rpc)
    const progress = async () => (await rpc('graph/load', task)).progress
    assert.equal((await progress()).nodes['2.1'].status, 'running')
    row.external.steps = []
    report(row, '2.2', at + 10)
    const review = await progress()
    assert.equal(review.nodes['2.1'].status, 'done')
    const current = structuredClone(row.external)
    row.external.steps = []
    report(row, '2.1', at)
    assert.deepEqual(await progress(), review)
    row.external = current
    row.id = 'new-session'
    assert.deepEqual(Object.keys((await progress()).nodes), ['2.2'])
    report(row, '2.3', at + 20)
    assert.equal((await progress()).nodes['2.3'].status, 'running')
    row.started = at + 30
    row.external.steps = []
    report(row, '2.1', at + 40)
    assert.deepEqual(Object.keys((await progress()).nodes), ['2.1'])
    const peer = structuredClone(row)
    peer.host = 'opencode'
    peer.external.steps = []
    for (const [index, id] of ['2.2', '2.3', '2.2'].entries()) report(peer, id, at + 50 + index)
    context.sessions = [row, peer]
    assert.equal((await progress()).taken.length, 3)
    peer.external.detached = true
    const after = await progress()
    assert.deepEqual(Object.keys(after.nodes), ['2.1'])
    assert.deepEqual(after.taken, [])
    const [item] = (await rpc('run/list')).instances
    const run = await rpc('run/load', { id: item.id })
    assert.ok(run.state.log.every((entry) => entry.node === '2.1'))
    assert.deepEqual(Object.keys(run.state.nodes), ['2.1'])
    row.external.steps = []
    assert.equal(await progress(), undefined)
    report(row, '2.3', at + 60)
    assert.deepEqual(Object.keys((await progress()).nodes), ['2.3'])
  }))

test('an observation never grants control, even if a managed session has the same ID', () =>
  fixture(async ({ root, other, context, rpc, request, graph, events }) => {
    const row = observation(root, 'opencode')
    row.running = true
    row.controlledTask = row.task
    row.steps = ['2.3']
    report(row, '2.2', Date.now())
    const session = row.id
    const start = { session, workflow: 'local', cwd: root }
    await graph('local', [
      {
        id: 'fixed',
        type: 'wfTrigger',
        data: {
          workspace: root,
          source: { kind: 'http' },
          launch: { session: 'fixed', sessionId: session },
        },
      },
    ])
    const fire = () => rpc('trigger/fire', { workflow: 'local', node: 'fixed' })
    // An application-generated ID is usable while unregistered. The next
    // observation reserves it without becoming an executable address.
    const { instance } = await rpc('run/start', start)
    const id = instance.id
    const { instance: fresh } = await rpc('run/start', { ...start, session: 'new' })
    const { name: workflow, sourceKey } = await source(rpc)
    const control = (action) => rpc('follow/control', { workflow, sourceKey, session, action })
    context.sessions = [row]
    const task = (await rpc('run/list')).instances.find((item) => item.sourceKey === sourceKey)
    assert.equal(task.session, undefined)
    assert.deepEqual(Object.keys((await rpc('run/load', { id: task.id })).state.nodes), ['2.2'])
    await assert.rejects(control('pause'))
    await assert.rejects(control('resume'))
    await assert.rejects(rpc('run/start', start), /只读/)
    await assert.rejects(rpc('run/bind', { id: fresh.id, session }), /只读/)
    await assert.rejects(rpc('host/prepareSession', { session }), /只读/)
    await assert.rejects(rpc('run/save', { id, session, edits: [], note: 'send' }), /只读/)
    await assert.rejects(
      rpc('run/save', { id, edits: [{ path: ['status'], from: 'pending', to: 'cancelled' }] }),
      /只读/,
    )
    for (const [method, args] of [
      ['launch', start],
      ['launch', { instance: id }],
      ['launch', { instance: id, session, resume: true }],
      ['lifecycle', { instance: id, event: 'started', session }],
      ['lifecycle', { instance: id, event: 'returned' }],
      ['notice/ack', { instance: id, session, receipt: 'receipt' }],
      ['state', { instance: id, patch: { status: 'running' } }],
    ])
      await assert.rejects(request({ method, args }), /只读/, method)
    assert.equal((await rpc('run/load', { id })).state.status, 'pending')
    assert.equal((await rpc('run/load', { id: fresh.id })).summary.session, 'new')
    assert.equal((await fire()).outcome, 'failed')
    const managed = { id: session, host: 'codex', cwd: other, running: true }
    context.roots.push(other)
    context.sessions = [managed, row]
    await assert.rejects(rpc('run/start', start), /工作区/)
    await assert.rejects(rpc('run/bind', { id: fresh.id, session }), /工作区/)
    await assert.rejects(control('pause'))
    assert.equal((await fire()).outcome, 'failed')
    assert.deepEqual(events, [])
    Object.assign(managed, { cwd: root, task: row.task, controlledTask: row.task, steps: ['2.1'] })
    context.sessions.reverse()
    await control('pause')
    await control('resume')
    assert.equal((await fire()).outcome, 'sent')
    assert.deepEqual(
      events.map((e) => [e.event, e.host, e.root, e.session ?? e.resume]),
      ['stop', 'resume', 'dispatch'].map((event) => [event, 'codex', root, session]),
    )
    context.sessions = [row]
    await assert.rejects(control('pause'))
    await assert.rejects(control('resume'))
    assert.equal((await fire()).outcome, 'failed')
    // A temporary address from an earlier delivery must not route a newly
    // observed ID to the managed session it once pointed to.
    context.sessions = []
    await rpc('run/bind', { id, session: 'previous-client' })
    context.sessions = [row, { ...managed, id: 'previous-client' }]
    assert.equal((await fire()).outcome, 'failed')
    assert.equal(events.length, 3)
  }))
