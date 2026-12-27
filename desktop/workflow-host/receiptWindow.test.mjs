import assert from 'node:assert/strict'
import { fixture, test } from './fixture.mjs'
import { observation, ref, source } from './observedFixture.mjs'

for (const host of ['pi', 'opencode']) {
  test(host + ' accepts decisions only from the current verified receipt window', () =>
    fixture(async ({ root, context, rpc, request }) => {
      const row = observation(root, host)
      context.sessions = [row]
      const { generation } = row.external
      const at = Date.now() - 1200
      const work = { id: '2.1', via: 'main', at }
      const review = { id: '2.2', via: 'main', at: at + 10, verdict: 'red' }
      const repair = { id: '2.3', via: 'main', at: at + 20 }
      const recheck = { ...review, at: at + 30, verdict: 'green' }
      const task = await source(rpc)
      const read = (receipt, ...steps) => {
        Object.assign(row.external, { receipt, steps })
        return rpc('graph/load', task)
      }
      const monitor = (ring) =>
        request({ method: 'launcher', args: { ref, generation, diagram: true, live: true, ring } })
      await read('review-green', work, review, repair, recheck)
      const [run] = (await rpc('run/list')).instances
      const load = async () => (await rpc('run/load', { id: run.id })).state
      const confirmed = await load()
      assert.equal(confirmed.nodes['2.2'].round, 2)
      assert.equal(confirmed.nodes['2.2'].status, 'done')
      assert.equal(
        confirmed.log.find((e) => e.node === '2.2' && e.event === 'done')?.verdict,
        'fail',
      )
      assert.equal((await monitor(false)).diagram.rounds['2.2'], 2)
      assert.equal((await monitor(true)).canvas.progress.nodes['2.2'].round, 2)
      await read('review-green', recheck)
      const clipped = await load()
      assert.equal(clipped.nodes['2.2'].round, 1)
      assert.equal(clipped.nodes['2.3']?.round ?? 0, 0)
      assert.ok(!clipped.log.some((e) => e.node === '2.3'))
      await read('review-green', work, review, repair, recheck)
      assert.deepEqual((await load()).log, confirmed.log)
      // The v1 sample has two ledger decisions with no visible repair.
      // A repeated notification of the first decision counts only once.
      await read('review-green', review, review, recheck)
      const adjacent = await load()
      assert.equal(adjacent.nodes['2.2'].round, 2)
      assert.ok(!adjacent.log.some((e) => e.node === '2.3'))
      assert.equal((await monitor(false)).diagram.rounds['2.2'], 2)
      assert.equal((await monitor(true)).canvas.progress.nodes['2.2'].round, 2)
      await read('failed', work)
      assert.equal((await load()).nodes['2.1'].status, 'done')
      assert.ok(!(await load()).log.some((e) => e.node === '2.2'))
      assert.equal((await monitor(true)).current, undefined)
      await read('review-green', { ...review, verdict: undefined })
      assert.equal((await rpc('run/list')).instances.length, 0)
      await read('review-green', review)
      assert.equal((await rpc('run/list')).instances.length, 0)
      await read('corrupt', work)
      assert.equal((await rpc('run/list')).instances.length, 0)
    }),
  )
}
