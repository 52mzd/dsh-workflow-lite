import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { fixture, test } from './fixture.mjs'

const call = (target, args = {}) => ({ method: 'rpc', target, args })
const create = call('graph/create', { name: '收尾测试' })

function checkShutdown(dir) {
  const data = dir('data')
  assert.ok(existsSync(join(data, 'workflows', '收尾测试.json')), 'queued graph was dropped')
  const db = new DatabaseSync(join(data, 'workflow-lite.db'), { readOnly: true })
  try {
    assert.deepEqual(db.prepare('SELECT pid FROM trigger_owner').all(), [])
  } finally {
    db.close()
  }
}

test('closing both pipes drains the workflow queue and releases the trigger owner', () =>
  fixture(async ({ dir, rpc, disconnect }) => {
    await rpc('graph/list')
    const exit = await disconnect([call('graph/list'), create, call('graph/list')])
    assert.equal(exit.code, 0, exit.diagnostics || exit.signal)
    checkShutdown(dir)
  }))

const trigger = { workflow: 'jobs', node: 'timer' }
const prepareTrigger = ({ root, graph }) =>
  graph('jobs', [
    {
      id: 'timer',
      type: 'wfTrigger',
      data: {
        workspace: root,
        source: { kind: 'schedule', schedule: { kind: 'every', seconds: 3600 } },
        launch: {},
        enabled: false,
      },
    },
  ])

async function checkDelivery({ dir, restart, rpc }) {
  checkShutdown(dir)
  await restart()
  const [fire] = (await rpc('trigger/history', { workflow: 'jobs' })).fires
  assert.equal(fire.outcome, 'failed')
  assert.match(fire.reason, /断开/)
  assert.equal((await rpc('run/load', { id: fire.instance })).state.status, 'failed')
}

test('a broken output pipe rejects pending delivery even while stdin stays open', () =>
  fixture(async (host) => {
    await prepareTrigger(host)
    const exit = await host.disconnect([call('trigger/fire', trigger), create], 'output')
    assert.equal(exit.code, 0, exit.diagnostics || exit.signal)
    await checkDelivery(host)
  }))

test('input EOF after dispatch still replies with failed delivery and drains writes', async () => {
  let disconnect, closed
  await fixture(
    async (host) => {
      await prepareTrigger(host)
      disconnect = host.disconnect
      const result = await host.rpc('trigger/fire', trigger)
      assert.equal(result.outcome, 'failed')
      assert.match(result.reason, /断开/)
      const exit = await closed
      assert.equal(exit.code, 0, exit.diagnostics || exit.signal)
      await checkDelivery(host)
    },
    () => {
      closed = disconnect([create], 'input')
    },
  )
})
