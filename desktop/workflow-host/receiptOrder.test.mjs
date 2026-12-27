import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'
import { observation, ref, source } from './observedFixture.mjs'

test('one v1 clock tick retains ordered visits and decisions across clients and restarts', () =>
  fixture(async ({ root, rpc, request, context, restart }) => {
    const pi = observation(root, 'pi')
    const oc = observation(root, 'opencode')
    const dsh = observation(root, 'dsh')
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      '#### 1.1 Plan\n#### 2.1 Work\n#### 2.2 Review\n#### 2.3 Fix\n',
    )
    const at = Date.now() - 1000
    const phase = (id, order, verdict) => ({ id, at, order, verdict, via: 'main' })
    const work = phase('2.1', 1)
    const review = phase('2.2', 2, 'red')
    const fix = phase('2.3', 3)
    const recheck = phase('2.2', 4, 'green')
    const window = { scoped: true, receiptWindow: 'a'.repeat(24) }
    Object.assign(pi.external, window, { receipt: 'succeeded', steps: [fix, work, fix] })
    Object.assign(oc.external, window, { receipt: 'review-green', steps: [recheck, review] })
    context.sessions = [pi, oc]
    const task = await source(rpc)
    const { generation } = pi.external
    const graph = async () => (await rpc('graph/load', task)).progress
    const monitor = (ring) =>
      request({ method: 'launcher', args: { ref, generation, ring, diagram: true, live: true } })
    const [run] = (await rpc('run/list')).instances
    const load = async () => (await rpc('run/load', { id: run.id })).state
    const ids = ['2.1', '2.2', '2.3', '2.2']
    const check = async () => {
      const { nodes, log } = await load()
      assert.deepEqual(
        log
          .filter((entry) => entry.event === 'start' && entry.node !== '1.1')
          .map((entry) => entry.node),
        ids,
      )
      assert.deepEqual(
        log.filter((e) => e.event === 'done' && e.node === '2.2').map((e) => e.verdict),
        ['fail', 'pass'],
      )
      assert.ok(log.every((entry) => Date.parse(entry.at) === at))
      assert.equal(nodes['2.2'].round, 2)
      assert.equal(nodes['2.2'].verdict, 'pass')
      assert.ok(Object.values(nodes).every((step) => step.status !== 'running'))
      return log
    }
    const initial = await check()
    assert.equal((await graph()).taken.length, 3)
    for (const ring of [false, true]) {
      const m = await monitor(ring)
      assert.equal(m.current, undefined)
      assert.deepEqual(
        m.recentAt,
        ids.map(() => at),
      )
      assert.deepEqual(
        m.recent.map((s) => s.id),
        ids,
      )
      assert.deepEqual(
        m.recent.map((s) => s.host),
        ['pi', 'opencode', 'pi', 'opencode'],
      )
      assert.deepEqual(
        m.recent.map((s) => s.review),
        [undefined, 1, undefined, 2],
      )
      assert.equal(m.edges.filter((edge) => edge.taken).length, 3)
      if (ring) {
        assert.deepEqual(
          m.visits.map((v) => v.id),
          ids,
        )
        assert.ok(m.visits.every((v) => v.at === at && !v.tied))
        assert.equal(m.canvas.progress.nodes['2.2'].round, 2)
      } else assert.equal(m.diagram.rounds['2.2'], 2)
    }
    context.sessions.reverse()
    await restart()
    assert.deepEqual(await check(), initial)
    context.sessions.push(structuredClone(oc))
    assert.deepEqual(await check(), initial)
    context.sessions.pop()
    dsh.external.steps = [phase('1.1', 5)]
    context.sessions.push(dsh)
    await check()
    const tied = await monitor(true)
    assert.equal(tied.current, undefined)
    assert.ok(tied.visits.every((v) => v.tied && v.at === at))
    assert.equal(tied.visits.filter((v) => v.id === '2.2').length, 2)
    assert.deepEqual(tied.recent, [])
    const proven = ['2.1->2.2', '2.2->2.3#fail', '2.3->2.2#pass']
    assert.deepEqual((await graph()).taken.toSorted(), proven)
    assert.deepEqual(tied.canvas.progress.taken.toSorted(), proven)
    const classic = await monitor(false)
    assert.deepEqual(
      classic.edges
        .filter((e) => e.taken)
        .map((e) => e.from + '->' + e.to)
        .sort(),
      proven.map((edge) => edge.split('#')[0]),
    )
    context.sessions = [pi, oc]
    Object.assign(oc.external, { receipt: 'review-red', steps: [review] })
    assert.equal((await graph()).nodes['2.3'].status, 'running')
    for (const ring of [true, false]) assert.equal((await monitor(ring)).current, '2.3')
    context.sessions = [oc]
    oc.external.steps = [recheck]
    oc.external.receipt = 'review-green'
    assert.equal((await load()).nodes['2.2'].round, 1)
    context.sessions = [pi]
    pi.external.steps = [work, fix, phase('2.1', 4)]
    assert.deepEqual(
      (await load()).log.filter((e) => e.event === 'start').map((e) => e.node),
      ['2.1', '2.3', '2.1'],
    )
  }))

test('a receipt position is comparable only inside one verified window', () =>
  fixture(async ({ root, rpc, context, request }) => {
    const pi = observation(root, 'pi')
    const oc = observation(root, 'opencode')
    const at = Date.now()
    const common = { scoped: true, receipt: 'succeeded', receiptWindow: 'a'.repeat(24) }
    const work = { at, id: '2.1', order: 1, via: 'main' }
    const fix = { at, id: '2.3', order: 2, via: 'main' }
    Object.assign(pi.external, common, { steps: [work] })
    Object.assign(oc.external, common, { steps: [fix] })
    context.sessions = [pi, oc]
    const task = await source(rpc)
    const graph = async () => (await rpc('graph/load', task)).progress
    const ring = () =>
      request({
        method: 'launcher',
        args: { ref, generation: pi.external.generation, ring: true, live: true },
      })
    for (let repeat = 0; repeat < 2; repeat++) {
      assert.equal((await graph()).nodes['2.3'].status, 'running')
      assert.equal((await ring()).current, '2.3')
      oc.external.receiptWindow = 'b'.repeat(24)
      assert.ok(Object.values((await graph()).nodes).every((step) => step.status !== 'running'))
      assert.ok((await ring()).visits.every((v) => v.tied))
      oc.external.receiptWindow = common.receiptWindow
      context.sessions.reverse()
    }
    // A coincident DSH call cannot borrow a position or advance the cursor.
    oc.host = 'dsh'
    Object.assign(oc.external, { cursor: fix.id, cursorAt: at })
    assert.equal((await ring()).current, undefined)
    assert.ok((await ring()).visits.every((v) => v.tied))
  }))
