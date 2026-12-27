import assert from 'node:assert/strict'
import {
  chmodSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  rmdirSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

function change(view, prompt, note) {
  const { document, summary } = view
  document.nodes.find((node) => node.id === 'work').data.prompt = prompt
  return {
    id: summary.id,
    edits: [],
    graph: { base: summary.planId, document },
    notify: note !== undefined,
    note,
  }
}

const read = (path) => readFileSync(path, 'utf8')
const planPath = (id) => `.workflow-lite/runs/${id}/tasks/workflow-plan.md`

// Real directory permissions exercise atomic renames without adding a fault
// injection switch to the service. Windows and root ignore POSIX mode bits.
if (process.platform !== 'win32' && process.getuid() !== 0) {
  for (const failure of ['plan', 'state', 'index']) {
    test(`failed ${failure} write preserves plan, snapshot, state and index for retry`, () =>
      fixture(async ({ dir, root, rpc, request, graph, restart }) => {
        await graph('daily')
        const { instance, prompt } = await rpc('run/start', {
          workflow: 'daily',
          session: 'one',
          cwd: root,
        })
        const { id, statePath } = instance
        const data = dir('data')
        const run = join(root, '.workflow-lite', 'runs', id)
        const tasks = join(run, 'tasks')
        mkdirSync(tasks, { recursive: true })
        const plan = join(root, planPath(id))
        writeFileSync(plan, prompt)
        const files = [
          plan,
          join(data, 'runs', id, 'graph.json'),
          statePath,
          join(data, 'instances.json'),
        ]
        const before = files.map(read)
        const args = change(await rpc('run/load', { id }), 'new step', 'requested revision')
        const blocked = { plan: tasks, state: run, index: data }[failure]
        const mode = statSync(blocked).mode
        chmodSync(blocked, 0o555)
        try {
          const saved = await request({ method: 'rpc', target: 'run/save', args })
          assert.equal(saved.ok, false, 'failed publication must reject the save')
          assert.equal(saved.error.code, 'io_error')
          assert.match(saved.error.message, /重试/)
          assert.deepEqual(files.map(read), before)
          assert.deepEqual(readdirSync(tasks), ['workflow-plan.md'])
        } finally {
          chmodSync(blocked, mode)
        }
        await restart()
        const retried = await rpc('run/save', args)
        assert.notEqual(retried.planId, instance.planId)
        const loaded = await rpc('run/load', { id })
        assert.equal(loaded.summary.planId, retried.planId)
        assert.equal(loaded.state.plan, retried.planId)
        assert.equal(loaded.document.nodes[0].data.prompt, 'new step')
        assert(read(plan).includes(retried.planId))
        assert.match(read(plan), /new step/)
        assert.equal(
          JSON.parse(read(files[3])).instances[0].pendingNotice.match(/requested revision/g).length,
          1,
        )
      }))
  }
}

for (const tracked of [false, true]) {
  for (const large of [false, true]) {
    test(`resume retries pending edits and acknowledges only the delivered text (tracked=${tracked}, large=${large})`, () =>
      fixture(async ({ root, other, context, rpc, request, graph, events, restart }) => {
        await graph('flow', [], { runState: tracked })
        const session = 'actual-session'
        const { instance, prompt } = await rpc('run/start', {
          workflow: 'flow',
          session,
          cwd: root,
        })
        const { id } = instance
        const path = planPath(id)
        const save = (text, note) =>
          rpc('run/load', { id }).then((view) => rpc('run/save', change(view, text, note)))
        const saved = await save('updated ' + (large ? '字'.repeat(45000) : ''), 'first reminder')
        assert.equal(saved.notified, false)
        assert.equal(events.length, 0)
        const args = { instance: id, session }
        const resume = (extra) =>
          request({ method: 'launch', args: { ...args, resume: true }, ...extra })
        const ack = (receipt, extra) =>
          request({ method: 'notice/ack', args: { ...args, receipt }, ...extra })
        const first = await resume()
        assert.match(first.prompt, /first reminder/)
        assert(first.prompt.includes(path))
        assert.equal(first.prompt.includes('state.yaml'), tracked)
        assert(!first.prompt.includes('workflow_lite'))
        assert(prompt.includes(path))
        assert(first.receipt)
        assert(read(join(root, path)).includes(saved.planId))
        assert.match(read(join(root, path)), /updated/)
        if (large) assert(Buffer.byteLength(first.prompt) < 128 * 1024)
        await request({ method: 'lifecycle', args: { ...args, event: 'failed' } })
        await restart()
        context.roots.push(other)
        await assert.rejects(resume({ root: other }), /工作区/)
        await assert.rejects(resume({ args: { ...args, resume: true, session: 'other' } }), /会话/)
        const retry = await resume()
        assert.match(retry.prompt, /first reminder/)
        await assert.rejects(ack(retry.receipt, { root: other }), /工作区/)
        await assert.rejects(
          ack(retry.receipt, { args: { ...args, session: 'other', receipt: retry.receipt } }),
          /会话/,
        )
        await save('last revision', 'second reminder')
        await ack(retry.receipt)
        const pending = await resume()
        assert(!pending.prompt.includes('first reminder'))
        assert.match(pending.prompt, /second reminder/)
        await ack(pending.receipt)
        await restart()
        const done = await resume()
        assert(!done.prompt.includes('reminder'))
        assert.equal(done.receipt, undefined)
        assert(done.prompt.includes(path))
        assert.match(read(join(root, path)), /last revision/)
        assert.equal(events.length, 0)
      }))
  }
}

test('untracked resume repairs stale plan files but refuses a snapshot with the wrong ID', () =>
  fixture(async ({ root, dir, graph, rpc, request, restart }) => {
    await graph('plain', [], {})
    const session = 'one'
    const { instance } = await rpc('run/start', { workflow: 'plain', cwd: root, session })
    const { id } = instance
    const snapshot = join(dir('data'), 'runs', id, 'graph.json')
    const path = join(root, planPath(id))
    const before = read(snapshot)
    const edit = change(await rpc('run/load', { id }), 'quiet revision')
    // An existing directory blocks atomic file replacement on every platform.
    mkdirSync(path, { recursive: true })
    await assert.rejects(rpc('run/save', edit), /重试/)
    assert.equal(read(snapshot), before)
    assert.equal((await rpc('run/load', { id })).summary.planId, instance.planId)
    rmdirSync(path)
    const saved = await rpc('run/save', edit)
    assert.equal(saved.quiet, true)
    const committed = read(snapshot)
    const resume = () =>
      request({ method: 'launch', args: { instance: id, session, resume: true } })
    writeFileSync(snapshot, before)
    await restart()
    await assert.rejects(resume(), /快照与计划编号不一致/)
    writeFileSync(snapshot, committed)
    writeFileSync(path, 'old plan')
    const repaired = await resume()
    assert.equal(repaired.receipt, undefined)
    assert(read(path).includes(saved.planId))
    assert.match(read(path), /quiet revision/)
  }))

test('status-only notices stay with their instance when two runs share a session', () =>
  fixture(async ({ root, graph, rpc, request, restart }) => {
    await graph('tracked')
    const session = 'same'
    const start = async () =>
      (await rpc('run/start', { workflow: 'tracked', cwd: root, session })).instance.id
    const first = await start()
    const second = await start()
    for (const id of [first, second]) {
      await rpc('run/save', {
        id,
        edits: [{ path: ['status'], from: 'pending', to: 'waiting' }],
        note: 'reminder for ' + id,
        notify: true,
      })
    }
    const resume = (instance) =>
      request({ method: 'launch', args: { instance, session, resume: true } })
    await restart()
    const firstNotice = await resume(first)
    assert(firstNotice.prompt.includes('reminder for ' + first))
    assert(!firstNotice.prompt.includes('reminder for ' + second))
    assert.match(read(join(root, planPath(first))), /用铅笔/)
    const ack = (instance) =>
      request({ method: 'notice/ack', args: { instance, session, receipt: firstNotice.receipt } })
    await assert.rejects(ack(second), /回执/)
    await ack(first)
    assert.equal((await resume(first)).receipt, undefined)
    assert((await resume(second)).prompt.includes('reminder for ' + second))
  }))
