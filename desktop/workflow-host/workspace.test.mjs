import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

const mismatch = /工作区|项目/

test('a registered neighbor cannot read, mutate, relaunch or delete a project run', () =>
  fixture(async ({ root, other, context, request, rpc, graph, restart }) => {
    await graph('shared')
    const {
      instance: { id, statePath },
    } = await rpc('run/start', { session: 'first', workflow: 'shared', cwd: root })
    const bytes = readFileSync(statePath)
    context.roots.push(other)
    context.root = other
    assert.deepEqual((await rpc('run/list')).instances, [])
    for (const [target, args] of [
      ['run/load', { id }],
      ['run/start', { workflow: 'shared', session: 'second', cwd: root }],
      ['run/file', { id, path: 'test.md' }],
      ['run/stat', { id, targets: [] }],
      ['run/bind', { id, session: 'second' }],
      [
        'run/save',
        { id, edits: [{ path: ['status'], from: 'pending', to: 'cancelled' }], notify: false },
      ],
      ['run/delete', { id, withState: true }],
      ['trigger/of-instance', { instance: id }],
    ])
      await assert.rejects(rpc(target, args), mismatch, target)
    for (const method of ['state', 'launch', 'lifecycle']) {
      await assert.rejects(
        request({
          method,
          args: { instance: id, event: 'started', patch: { status: 'cancelled' } },
        }),
        mismatch,
      )
    }
    await restart()
    await assert.rejects(rpc('run/load', { id }), mismatch)
    context.root = ''
    await assert.rejects(rpc('run/load', { id }), mismatch)
    context.root = root
    assert.equal((await rpc('run/load', { id })).summary.session, 'first')
    assert.deepEqual(readFileSync(statePath), bytes)
    assert.equal((await rpc('run/list')).instances.length, 1)
  }))

test('bulk run cleanup and statistics stay in the selected workspace', () =>
  fixture(async ({ root, other, context, rpc, graph }) => {
    await graph('shared')
    context.roots.push(other)
    async function ended(cwd, session) {
      context.root = cwd
      const {
        instance: { id },
      } = await rpc('run/start', { session, workflow: 'shared', cwd })
      await rpc('run/save', {
        id,
        edits: [{ path: ['status'], from: 'pending', to: 'cancelled' }],
        notify: false,
      })
      return id
    }
    const first = await ended(root, 'first')
    await ended(other, 'second')
    assert.equal((await rpc('run/storage')).finished, 1)
    assert.equal((await rpc('run/storage', { action: 'clearFinished' })).cleared, 1)
    assert.deepEqual((await rpc('run/list')).instances, [])
    context.root = root
    assert.equal((await rpc('run/load', { id: first })).state.status, 'cancelled')
  }))

test('derived runs and their graph cannot bypass the current project by name or id', () =>
  fixture(async ({ root, other, context, dir, rpc }) => {
    const task = dir('我的项目/.specrune/tasks/demo')
    writeFileSync(
      join(task, 'task.json'),
      JSON.stringify({ title: 'Managed plan', status: 'in_progress' }),
    )
    writeFileSync(join(root, '.specrune/workflow.md'), '#### 1.1 Read\n#### 2.1 Implement\n')
    context.sessions = [
      {
        id: 'client',
        cwd: root,
        host: 'codex',
        task: 'demo',
        controlledTask: 'demo',
        steps: ['1.1'],
        running: true,
      },
    ]
    context.roots.push(other)
    const { id, workflow } = (await rpc('run/list')).instances[0]
    context.root = other
    await assert.rejects(rpc('run/load', { id }), mismatch)
    await assert.rejects(rpc('run/delete', { id }), mismatch)
    await assert.rejects(rpc('graph/load', { name: workflow }), mismatch)
    await assert.rejects(rpc('plan/build', { name: workflow }), mismatch)
    await assert.rejects(rpc('run/latest', { workflow, targets: [] }), mismatch)
    await assert.rejects(rpc('follow/control', { action: 'pause', workflow }), mismatch)
    context.root = root
    assert.equal((await rpc('run/load', { id })).summary.cwd, root)
  }))
