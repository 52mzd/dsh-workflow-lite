import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { setTimeout as delay } from 'node:timers/promises'
import { zh } from '../../src/client/i18n/library.ts'
import { initialState, reduce } from '../../src/client/model/editor.ts'
import { tasksStarterGraph } from '../../src/client/model/library.ts'
import { fixture, test } from './fixture.mjs'

const card = (workspace, launch = {}, enabled = false) => ({
  id: 'timer',
  type: 'wfTrigger',
  data: {
    workspace,
    source: { kind: 'schedule', schedule: { kind: 'every', seconds: 3600 } },
    launch,
    enabled,
  },
})
const fire = (rpc, workflow = 'jobs') => rpc('trigger/fire', { workflow, node: 'timer' })
const last = async (rpc, workflow = 'jobs') => (await rpc('trigger/list', { workflow })).triggers[0]
const ofInstance = async (rpc, instance) =>
  (await rpc('trigger/of-instance', { instance })).fires[0]

// Seed only a queued item or the due time. The real scheduler prepares the
// instance, dispatches the prompt and settles the result in both cases.
async function automatic({ rpc, dir }, queuedId) {
  const { document } = await rpc('graph/load', { name: 'jobs' })
  if (queuedId) await rpc('trigger/pause', { paused: true })
  const previous = (await last(rpc)).last?.id
  const db = new DatabaseSync(join(dir('data'), 'workflow-lite.db'), { timeout: 5000 })
  try {
    if (queuedId) {
      db.prepare(
        `INSERT INTO trigger_fires (id,workflow,node,name,channel,at,outcome)
         VALUES (?,?,'timer','Timer','schedule',?,'queued')`,
      ).run(queuedId, document.workflowId, Date.now())
    } else {
      const due = db.prepare(
        `UPDATE trigger_runs SET data = json_set(data, '$.due', ?)
         WHERE workflow = ? AND node = 'timer' AND json_extract(data, '$.due') IS NOT NULL`,
      )
      for (let tries = 0; !due.run(Date.now() - 1, document.workflowId).changes; tries++) {
        assert.ok(tries < 100, 'scheduler did not set a due time')
        await delay(20)
      }
    }
  } finally {
    db.close()
  }
  await rpc('trigger/pause', { paused: false })
  for (let tries = 0; tries < 100; tries++) {
    const view = await last(rpc)
    if (view.last && view.last.id !== previous && view.last.outcome !== 'queued') {
      if (queuedId) assert.equal(view.last.id, queuedId)
      assert.equal(view.last.channel, 'schedule')
      assert.ok(view.last.instance)
      return view
    }
    await delay(20)
  }
  assert.fail('scheduler did not dispatch')
}

const reject = (request, row, extra = {}) =>
  request({
    method: 'lifecycle',
    args: { instance: row.instance, fire: row.id, event: 'failed', reason: '拒收', ...extra },
  })

test('native rejection reaches the caller, history and latest fire with or without tracking', () =>
  fixture(
    async ({ root, graph, rpc, events, restart }) => {
      for (const runState of [true, false]) {
        const workflow = runState ? 'tracked' : 'plain'
        await graph(workflow, [card(root)], { runState })
        const result = await fire(rpc, workflow)
        assert.equal(result.outcome, 'failed')
        assert.equal(result.reason, runState ? '工作区已占用' : '找不到客户端')
        assert.equal(result.instance, events.at(-1).instance)
        assert.ok(events.at(-1).delivery)
        for (const restarted of [false, true]) {
          if (restarted) await restart()
          const stored = await ofInstance(rpc, result.instance)
          assert.equal(stored.outcome, 'failed')
          assert.equal(stored.reason, result.reason)
          const view = await last(rpc, workflow)
          assert.deepEqual(view.last, stored)
          assert.equal(view.lastFailure, result.at)
          const run = await rpc('run/load', { id: result.instance })
          assert.equal(run.state?.status, runState ? 'failed' : undefined)
        }
      }
    },
    ({ workflow }) => (workflow === 'tracked' ? '工作区已占用' : '找不到客户端'),
  ))

test('out-of-order bindings update only the matching fire and preserve the latest session on restart', () =>
  fixture(async ({ root, graph, rpc, context, events, restart }) => {
    await graph('jobs', [card(root, { session: 'last' })])
    const first = await fire(rpc)
    const second = await fire(rpc)
    await rpc('run/bind', { id: second.instance, session: 'second' })
    await rpc('run/bind', { id: first.instance, session: 'first' })
    context.sessions = ['first', 'second'].map((id) => ({ id, cwd: root, host: 'codex' }))
    for (const restarted of [false, true]) {
      if (restarted) await restart()
      const { fires } = await rpc('trigger/history', { workflow: 'jobs' })
      assert.equal(fires.find((row) => row.id === first.id).session, 'first')
      assert.equal(fires.find((row) => row.id === second.id).session, 'second')
      assert.equal((await last(rpc)).last.session, 'second')
    }
    const third = await fire(rpc)
    assert.equal(events.at(-1).resume, 'second')
    await rpc('run/bind', { id: third.instance, session: 'second' })
    assert.equal((await ofInstance(rpc, third.instance)).session, 'second')
  }))

test('follow pause and resume reject native control errors', () =>
  fixture(
    async ({ root, dir, rpc, context, events }) => {
      const task = dir('我的项目/.specrune/tasks/demo')
      writeFileSync(
        join(task, 'task.json'),
        JSON.stringify({ title: 'Managed', status: 'in_progress' }),
      )
      writeFileSync(join(root, '.specrune/workflow.md'), '#### 1.1 Read\n')
      const session = {
        id: 'abc',
        cwd: root,
        host: 'codex',
        task: 'demo',
        controlledTask: 'demo',
        updated: 1,
        running: true,
        steps: ['1.1'],
      }
      context.sessions = [session]
      const workflow = (await rpc('graph/list')).workflows.find((entry) => entry.readonly).name
      const { sourceKey } = await rpc('graph/load', { name: workflow })
      await assert.rejects(
        rpc('follow/control', { workflow, sourceKey, action: 'pause' }),
        /运行已结束/,
      )
      session.running = false
      await assert.rejects(
        rpc('follow/control', { workflow, sourceKey, action: 'resume' }),
        /客户端不可用/,
      )
      assert.deepEqual(
        events.map((e) => e.event),
        ['stop', 'resume'],
      )
      assert.notEqual(events[0].delivery, events[1].delivery)
    },
    ({ event }) => (event === 'stop' ? '运行已结束' : '客户端不可用'),
  ))

test('queued deliveries keep their fire ID, apply the native result and bind the released instance', () => {
  let reason = '拒绝排队派发'
  return fixture(
    async ({ root, dir, graph, rpc, restart, events }) => {
      await graph('jobs', [card(root, { overlap: 'queue' }, true)])
      for (const id of ['f-20261219-180000-abcd', 'f-20261219-181000-abcd']) {
        const view = await automatic({ rpc, dir }, id)
        assert.equal(view.last.outcome, reason ? 'failed' : 'sent')
        assert.equal(view.last.reason, reason)
        assert.ok(view.last.instance)
        assert.equal(view.last.instance, events.at(-1).instance)
        assert.equal(view.failures, reason ? 1 : undefined)
        if (!reason) await rpc('run/bind', { id: view.last.instance, session: 'released' })
        await restart()
        const row = await ofInstance(rpc, view.last.instance)
        assert.equal(row.id, id)
        if (reason) assert.equal(row.reason, reason)
        else assert.equal(row.session, 'released')
        reason = undefined
      }
    },
    () => reason,
  )
})

test('only a matching rejection before client acceptance corrects a launched fire', () =>
  fixture(async ({ root, graph, rpc, request, restart }) => {
    await graph('jobs', [card(root)], {})
    const early = await fire(rpc)
    const late = await fire(rpc)
    const fail = (instance, fire, session) =>
      request({
        method: 'lifecycle',
        args: { instance, event: 'failed', reason: 'protocol error', fire, session },
      })
    await assert.rejects(fail(early.instance, early.id, 'foreign'), /会话/)
    assert.equal((await ofInstance(rpc, early.instance)).outcome, 'sent')
    await fail(early.instance, early.id)
    const rejected = await ofInstance(rpc, early.instance)
    assert.equal(rejected.outcome, 'failed')
    assert.equal(rejected.reason, 'protocol error')
    await rpc('run/bind', { id: late.instance, session: 'actual' })
    await fail(late.instance, undefined, 'actual')
    await restart()
    const delivered = await ofInstance(rpc, late.instance)
    assert.equal(delivered.outcome, 'sent')
    assert.equal(delivered.session, 'actual')
    assert.equal((await last(rpc)).last.id, late.id)
  }))

test('a matched rejection survives a missing or corrupt state file and still reports that error', () =>
  fixture(async ({ root, other, context, graph, rpc, request, restart }) => {
    context.roots.push(other)
    await graph('jobs', [card(root)])
    for (const missing of [true, false]) {
      const row = await fire(rpc)
      await rpc('run/bind', { id: row.instance, session: 'starting' })
      const path = join(root, '.workflow-lite', 'runs', row.instance, 'state.yaml')
      if (missing) rmSync(path)
      else writeFileSync(path, 'status: [')
      context.root = other
      await assert.rejects(reject(request, row, { session: 'starting' }), /工作区/)
      context.root = root
      await assert.rejects(reject(request, row, { session: 'old' }), /会话/)
      assert.equal((await ofInstance(rpc, row.instance)).outcome, 'sent')
      // If "started" failed while binding, the desktop has not yet saved a session.
      await assert.rejects(reject(request, row, missing ? { session: 'starting' } : {}), /状态/)
      await restart()
      const stored = await ofInstance(rpc, row.instance)
      assert.equal(stored.outcome, 'failed')
      assert.equal(stored.reason, '拒收')
      assert.deepEqual((await last(rpc)).last, stored)
    }
  }))

test('mismatched and stale rejection receipts cannot change another run or a delivered fire', () =>
  fixture(async ({ root, graph, rpc, request, restart }) => {
    await graph('jobs', [card(root)])
    const first = await fire(rpc)
    const second = await fire(rpc)
    await assert.rejects(reject(request, first, { fire: second.id }), /触发/)
    assert.equal((await rpc('run/load', { id: first.instance })).state.status, 'pending')
    await rpc('run/bind', { id: first.instance, session: 'bound' })
    await rpc('run/bind', { id: first.instance, session: 'new-owner' })
    await assert.rejects(reject(request, first, { session: 'bound' }), /会话/)
    await assert.rejects(reject(request, first), /会话/)
    await assert.rejects(reject(request, first, { session: 'new-owner' }), /会话/)
    await rpc('run/bind', { id: second.instance, session: 'actual' })
    await request({
      method: 'lifecycle',
      args: { instance: second.instance, event: 'failed', session: 'actual', reason: '运行失败' },
    })
    await restart()
    await reject(request, second, { session: 'actual' })
    for (const row of [first, second])
      assert.equal((await ofInstance(rpc, row.instance)).outcome, 'sent')
  }))

for (const channel of ['now', 'queued']) {
  test(`the task example uses its own snapshot, plan and output on ${channel} dispatch`, () =>
    fixture(async (host) => {
      const { root, dir, rpc, request, events, restart } = host
      const selected = dir('我的项目/.specrune/tasks/selected')
      writeFileSync(
        join(selected, 'task.json'),
        JSON.stringify({ title: 'selected', status: 'planning' }),
      )
      writeFileSync(join(selected, 'design.md'), '# 选中任务')
      const doc = { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } }
      const { doc: document } = reduce(
        { ...initialState, phase: 'ready', doc },
        { type: 'addGraph', ...tasksStarterGraph((key) => zh[key]) },
      )
      document.nodes.push(card(root, { overlap: 'queue' }, true))
      const name = 'jobs'
      await rpc('graph/create', { name })
      const { hash } = await rpc('graph/load', { name })
      await rpc('graph/save', { name, document, baseHash: hash })
      const preview = await rpc('plan/build', { name, linkedTask: 'selected' })
      assert.match(preview.plan.replaceAll('\\', '/'), /selected\/design\.md/)
      const row =
        channel === 'now' ? await fire(rpc) : (await automatic(host, 'f-20261219-180000-dabc')).last
      assert.equal(row.outcome, 'sent')
      const id = row.instance
      const { document: snapshot, summary } = await rpc('run/load', { id })
      const node = 'task-design'
      const pathOf = (doc) => doc.nodes.find((n) => n.id === node).data.items[0].value
      assert.equal(pathOf(snapshot), 'design.md')
      const value = 'tasks/<task>/design.md'
      assert.equal(pathOf((await rpc('graph/load', { name })).document), value)
      const { prompt, instance } = events.at(-1)
      assert.equal(instance, id)
      assert.match(prompt, /design\.md/)
      assert.doesNotMatch(prompt, /<task>|\.specrune[/\\]tasks[/\\]selected/)
      const out = join(root, snapshot.settings.outputRoot)
      mkdirSync(out, { recursive: true })
      writeFileSync(join(out, 'design.md'), '# 本次触发')
      await restart()
      await request({
        method: 'launch',
        args: { instance: id, session: summary.session, resume: true },
      })
      const plan = join(root, '.workflow-lite', 'runs', id, 'tasks', 'workflow-plan.md')
      assert.equal(readFileSync(plan, 'utf8'), prompt)
      const { latest } = await rpc('run/latest', { workflow: name, targets: [{ node, value }] })
      assert.equal(latest[0]?.instance, id)
      assert.equal((await rpc('run/file', { id, node, item: latest[0].item })).text, '# 本次触发')
      assert.equal(readFileSync(join(selected, 'design.md'), 'utf8'), '# 选中任务')
    }))
}

test('a rejected launch cannot become the next reusable session or rewrite an older fire', () =>
  fixture(async ({ root, graph, rpc, request, events, context, restart }) => {
    await graph('jobs', [card(root, { session: 'last' })])
    const first = await fire(rpc)
    await rpc('run/bind', { id: first.instance, session: 'ready' })
    const second = await fire(rpc)
    await rpc('run/bind', { id: second.instance, session: 'not-accepted' })
    await request({
      method: 'lifecycle',
      args: {
        instance: second.instance,
        event: 'failed',
        session: 'not-accepted',
        fire: second.id,
        reason: '客户端拒绝指令',
      },
    })
    context.sessions = ['ready', 'not-accepted'].map((id) => ({ id, cwd: root, host: 'dsh' }))
    await restart()
    assert.equal((await ofInstance(rpc, second.instance)).outcome, 'failed')
    await fire(rpc)
    assert.equal(events.at(-1).resume, 'ready')
    await rpc('run/bind', { id: first.instance, session: 'manual-transfer' })
    assert.equal((await ofInstance(rpc, first.instance)).session, 'ready')
  }))

test('a restart does not replay an unconfirmed delivery or leave it in the queue forever', () =>
  fixture(async ({ root, dir, graph, rpc, events, restart }) => {
    await graph('jobs', [card(root)])
    const result = await fire(rpc)
    // Simulate interruption between recording the prepared instance and receiving its receipt.
    const db = new DatabaseSync(join(dir('data'), 'workflow-lite.db'), { timeout: 5000 })
    try {
      db.prepare("UPDATE trigger_fires SET outcome = 'queued', at = ? WHERE id = ?").run(
        Date.now() - 120_000,
        result.id,
      )
    } finally {
      db.close()
    }
    await restart()
    const view = await last(rpc)
    assert.equal(view.last.outcome, 'failed')
    assert.match(view.last.reason, /确认超时/)
    assert.equal(view.queued, undefined)
    assert.equal(events.length, 1)
    const read = new DatabaseSync(join(dir('data'), 'workflow-lite.db'), { readOnly: true })
    try {
      const run = read.prepare('SELECT data FROM trigger_runs WHERE node = ?').get('timer')
      assert.equal(JSON.parse(run.data).pending, undefined)
    } finally {
      read.close()
    }
  }))

test('a rejected queue release stops at one failure even if state is missing, until reopened', () =>
  fixture(async (host) => {
    const { root, graph, rpc, request, restart } = host
    await graph('jobs', [card(root, { overlap: 'queue', maxFailures: 1 }, true)])
    const row = (await automatic(host, 'f-20261219-180000-ab01')).last
    assert.equal(row.outcome, 'sent')
    rmSync(join(root, '.workflow-lite', 'runs', row.instance, 'state.yaml'))
    await assert.rejects(reject(request, row), /状态/)
    for (const restarted of [false, true]) {
      if (restarted) await restart()
      const view = await last(rpc)
      assert.equal(view.state, 'stopped')
      assert.equal(view.next, undefined)
      assert.equal(view.enabled, true)
      assert.equal(view.failures, undefined)
      assert.equal(view.problem, '连续 1 次失败：拒收')
      assert.equal(view.last.outcome, 'failed')
    }
    const manual = await fire(rpc)
    await reject(request, manual)
    assert.equal((await last(rpc)).problem, '连续 1 次失败：拒收')
    await rpc('trigger/reopen', { workflow: 'jobs', node: 'timer' })
    const view = await last(rpc)
    assert.equal(view.state, 'waiting')
    assert.ok(view.next)
    assert.equal(view.failures, undefined)
  }))

test('automatic rejections survive restart, ignore duplicates and manual runs, and stop at two', () =>
  fixture(async (host) => {
    const { root, graph, rpc, request, restart } = host
    await graph('jobs', [card(root, { overlap: 'parallel', maxFailures: 2 }, true)], {})
    const first = (await automatic(host)).last
    await reject(request, first)
    assert.equal((await last(rpc)).failures, 1)
    await reject(request, first, { reason: '重复' })
    assert.equal((await last(rpc)).last.reason, '拒收')
    await reject(request, await fire(rpc))
    const manual = await fire(rpc)
    await request({ method: 'lifecycle', args: { instance: manual.instance, event: 'returned' } })
    assert.equal((await last(rpc)).failures, 1)
    const accepted = (await automatic(host)).last
    await rpc('run/bind', { id: accepted.instance, session: 'accepted' })
    await request({
      method: 'lifecycle',
      args: {
        instance: accepted.instance,
        event: 'failed',
        session: 'accepted',
        reason: '执行失败',
      },
    })
    assert.equal((await ofInstance(rpc, accepted.instance)).outcome, 'sent')
    assert.equal((await last(rpc)).failures, undefined)
    await reject(request, (await automatic(host)).last)
    assert.equal((await last(rpc)).failures, 1)
    const second = (await automatic(host)).last
    await restart()
    await reject(request, second, { event: 'cancelled' })
    const view = await last(rpc)
    assert.equal(view.state, 'stopped')
    assert.equal(view.problem, '连续 2 次失败：拒收')
    assert.equal(view.next, undefined)
  }))

test('out-of-order rejections count in dispatch order, respect newer success and leave stopped cards alone', () =>
  fixture(async (host) => {
    const { root, graph, rpc, request } = host
    await graph('jobs', [card(root, { overlap: 'parallel', maxFailures: 2 }, true)])
    const old = (await automatic(host)).last
    const success = (await automatic(host)).last
    await request({ method: 'lifecycle', args: { instance: success.instance, event: 'returned' } })
    await reject(request, old)
    assert.equal((await ofInstance(rpc, old.instance)).outcome, 'failed')
    assert.equal((await last(rpc)).last.id, success.id)
    assert.equal((await last(rpc)).failures, undefined)
    const pending = (await automatic(host)).last
    const second = (await automatic(host)).last
    const third = (await automatic(host)).last
    await reject(request, third, { reason: '第三次' })
    assert.equal((await last(rpc)).failures, 1)
    await reject(request, second)
    assert.equal((await last(rpc)).problem, '连续 2 次失败：第三次')
    await reject(request, pending)
    assert.equal((await last(rpc)).problem, '连续 2 次失败：第三次')
    assert.equal((await last(rpc)).failures, undefined)
  }))

test('immediate and delayed automatic failures share one limit and use the latest automatic reason', () => {
  let nativeError
  return fixture(
    async (host) => {
      const { root, graph, rpc, request } = host
      await graph('jobs', [card(root, { overlap: 'parallel', maxFailures: 3 }, true)])
      const first = (await automatic(host)).last
      const second = (await automatic(host)).last
      await reject(request, first)
      nativeError = '工作区已占用'
      assert.equal((await automatic(host)).failures, 1)
      nativeError = '手动派发失败'
      assert.equal((await fire(rpc)).outcome, 'failed')
      await reject(request, second)
      assert.equal((await last(rpc)).problem, '连续 3 次失败：工作区已占用')
    },
    () => nativeError,
  )
})

test('disabling clears pending counts, late failures stay in history and zero never stops a card', () =>
  fixture(async (host) => {
    const { root, graph, rpc, request, restart } = host
    await graph('jobs', [card(root, { overlap: 'parallel', maxFailures: 1 }, true)])
    const old = (await automatic(host)).last
    const save = async (enabled) => {
      const { hash, document } = await rpc('graph/load', { name: 'jobs' })
      const node = document.nodes.find((entry) => entry.id === 'timer')
      node.data.enabled = enabled
      node.data.launch.maxFailures = 0
      await rpc('graph/save', { name: 'jobs', baseHash: hash, document })
    }
    await save(false)
    await restart()
    assert.equal((await last(rpc)).state, 'off')
    await reject(request, old)
    assert.equal((await ofInstance(rpc, old.instance)).outcome, 'failed')
    await save(true)
    const row = (await automatic(host)).last
    await reject(request, row)
    assert.equal((await last(rpc)).failures, 1)
    assert.equal((await last(rpc)).state, 'waiting')
  }))
