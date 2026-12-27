import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'
import { observation, ref, source } from './observedFixture.mjs'

const tddGuide = [
  '2.1 Red — write the failing test',
  '2.2 Green — implement to pass',
  '2.3 Refactor within green',
  '2.4 Review — fresh check',
  '2.5 Fix findings and re-review',
  '3.1 Spec update',
  '3.2 Commit and open the PR',
  '3.3 Record and archive on the branch',
]

async function observations({ root, context, rpc, request }, host, guide) {
  const row = observation(root, host)
  context.sessions = [row]
  if (guide)
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      guide.map((text) => '#### ' + text + ' [required]').join('\n'),
    )
  const { generation } = row.external
  const task = await source(rpc)
  const graph = () => rpc('graph/load', task)
  const apply = async (receipt, ...steps) => {
    Object.assign(row.external, { receipt, steps })
    const view = await graph()
    const [run] = (await rpc('run/list')).instances
    assert.ok(run, 'confirmed work lost the derived run')
    return { view, run: await rpc('run/load', { id: run.id }) }
  }
  const monitor = (ring) =>
    request({ method: 'launcher', args: { ref, generation, ring, live: true, diagram: true } })
  const base = Date.now() - 500
  const phase = (id, index, verdict) => ({ id, at: base + index, via: 'main', verdict })
  return { apply, graph, monitor, phase }
}

for (const host of ['pi', 'opencode']) {
  test(host + ' keeps independent ledger rounds across simultaneous phases', () =>
    fixture(async (env) => {
      const { apply, graph, monitor, phase } = await observations(env, host, tddGuide)
      const [row] = env.context.sessions
      const { generation } = row.external
      const first = phase('2.4', 3, 'red')
      const repair = phase('2.5', 4)
      const refactor = phase('2.3', 6)
      const peer = {
        ...row,
        id: 'peer',
        host: 'pi',
        external: { ref, generation, receipt: 'review-red', steps: [first] },
      }
      const split = host === 'opencode'
      const last = phase('2.4', 7, split ? 'red' : 'green')
      const visits = [...(split ? [] : [first]), repair, refactor, last]
      for (const tie of [refactor, repair, first, last]) {
        const other = {
          ...row,
          id: 'client',
          host: 'dsh',
          external: { ref, generation, steps: [{ id: '2.2', via: 'main', at: tie.at }] },
        }
        env.context.sessions = [row, other, ...(split ? [peer] : [])]
        const receipt = 'review-' + last.verdict
        const { run, view } = await apply(receipt, ...visits)
        const { nodes, log } = run.state
        assert.equal(nodes['2.4'].round, 2, 'a simultaneous phase erased a ledger round')
        assert.equal(nodes['2.4'].verdict, split ? 'fail' : 'pass')
        assert.deepEqual(
          log
            .filter((e) => e.node === '2.4' && e.event === 'done')
            .map((e) => [Date.parse(e.at), e.round, e.verdict]),
          [
            [first.at, 1, 'fail'],
            [last.at, 2, split ? 'fail' : 'pass'],
          ],
        )
        const times = log.map((e) => Date.parse(e.at))
        assert.deepEqual(
          times,
          times.toSorted((a, b) => a - b),
        )
        assert.equal(nodes['2.2'].startedAt, new Date(tie.at).toISOString())
        const classic = await monitor(false)
        const ring = await monitor(true)
        assert.equal(view.progress.nodes['2.4'].round, 2)
        assert.equal(classic.diagram.rounds['2.4'], 2)
        assert.equal(ring.canvas.progress.nodes['2.4'].round, 2)
        assert.equal(ring.visits.filter((v) => v.at === tie.at && v.tied).length, 2)
        for (const m of [classic, ring]) {
          assert.equal(m.current, undefined)
          assert.ok(m.recentAt.every((at) => at > tie.at))
          if (tie !== last) assert.equal(m.recent.at(-1).review, 2)
          assert.ok(!m.edges.some((e) => e.from === '2.2' && e.taken))
        }
        env.context.sessions.reverse()
        assert.deepEqual((await apply(receipt, ...visits.toReversed(), last)).run.state.log, log)
        env.context.sessions = []
        await graph()
      }
    }),
  )

  for (const [name, tail] of [
    ['refactor after repair', ['2.5', '2.3']],
    ['reimplement and refactor after repair', ['2.5', '2.2', '2.3']],
    ['refactor before repair', ['2.3', '2.5']],
    ['three reviews', ['2.5', '2.4', '2.5']],
    ['refactor after a second repair', ['2.5', '2.4', '2.5', '2.3']],
    ['a window with no repair', ['2.3']],
  ]) {
    test(host + ' replays ledger decisions across ' + name, () =>
      fixture(async (env) => {
        const { apply, monitor, phase } = await observations(env, host, tddGuide)
        const ids = ['2.2', '2.3', '2.4', ...tail, '2.4']
        const visits = ids.map((id, i) =>
          phase(id, i, id === '2.4' ? (i === ids.length - 1 ? 'green' : 'red') : undefined),
        )
        const decisions = visits.filter((v) => v.verdict)
        const rounds = decisions.length
        const initial = await apply('review-red', ...visits.slice(0, 3))
        const { run, view } = await apply('review-green', ...visits)
        const { log, nodes } = run.state
        assert.equal(run.summary.id, initial.run.summary.id)
        assert.equal(nodes['2.4'].round, rounds, 'lost an independent review')
        assert.equal(nodes['2.4'].verdict, 'pass', 'latest decision must survive a partial graph')
        assert.equal(nodes['2.4'].status, 'done')
        assert.deepEqual(
          log.filter((e) => e.event === 'start').map((e) => [e.node, Date.parse(e.at)]),
          visits.map((v) => [v.id, v.at]),
        )
        assert.deepEqual(
          log
            .filter((e) => e.event === 'done' && e.node === '2.4')
            .map((e) => [e.round, e.verdict]),
          decisions.map((v, i) => [i + 1, v.verdict === 'green' ? 'pass' : 'fail']),
        )
        const classic = await monitor(false)
        const ring = await monitor(true)
        assert.equal(view.progress.nodes['2.4'].round, rounds)
        assert.equal(classic.diagram.rounds['2.4'], rounds)
        assert.equal(ring.canvas.progress.nodes['2.4'].round, rounds)
        assert.deepEqual(
          ring.visits.map((step) => step.id),
          ids,
        )
        assert.deepEqual(
          classic.recent.map((step) => step.id),
          ids,
        )
        assert.ok(!view.document.edges.some((e) => e.source === '2.4' && e.data?.when === 'pass'))
        for (const m of [classic, ring]) {
          assert.equal(m.current, undefined)
          assert.ok(!m.edges.some((e) => e.from === '2.4' && e.to === '3.1' && e.taken))
        }
        await env.restart()
        const cold = await apply('review-green', ...visits.toReversed(), visits[2])
        assert.deepEqual(cold.run.state.log, log)
        const clipped = await apply('review-green', visits.at(-1))
        assert.equal(clipped.run.state.nodes['2.4'].round, 1)
        assert.equal(clipped.run.state.nodes['2.4'].verdict, 'pass')
        assert.deepEqual(
          clipped.run.state.log.map((e) => e.node),
          ['2.4', '2.4'],
        )
        assert.equal(clipped.run.state.log.at(-1).verdict, 'pass')
      }),
    )
  }

  test(
    host + ' follows the TDD guide through the implementation, ledger decisions and repair',
    () =>
      fixture(async (env) => {
        const { apply, graph, monitor, phase } = await observations(env, host, tddGuide)
        const work = phase('2.2', 1)
        const review = phase('2.4', 2, 'red')
        const fix = phase('2.5', 3)
        const recheck = phase('2.4', 4, 'green')
        const first = await apply('succeeded', work)
        assert.equal(first.run.state.nodes['2.2'].status, 'running')
        const checked = await apply('review-red', work, review)
        assert.equal(checked.run.state.nodes['2.4'].round, 1)
        assert.equal(checked.run.state.nodes['2.4'].status, 'done')
        const repair = await apply('succeeded', work, review, fix)
        assert.equal(repair.run.state.nodes['2.5'].status, 'running')
        const { run, view } = await apply('review-green', work, review, fix, recheck, recheck)
        assert.equal(run.summary.id, first.run.summary.id)
        assert.equal(run.state.nodes['2.4'].status, 'done')
        assert.equal(run.state.nodes['2.4'].round, 2)
        assert.equal(run.state.nodes['2.2'].round, 1)
        assert.deepEqual(
          run.state.log.filter((e) => e.event === 'start').map((e) => e.node),
          ['2.2', '2.4', '2.5', '2.4'],
        )
        assert.equal(
          run.state.log.find((e) => e.event === 'done' && e.node === '2.4').verdict,
          'fail',
        )
        assert.equal(view.progress.nodes['2.4'].round, 2)
        const classic = await monitor(false)
        const ring = await monitor(true)
        assert.deepEqual(
          classic.recent.map((s) => s.review),
          [undefined, 1, undefined, 2],
        )
        assert.equal(classic.diagram.rounds['2.4'], 2)
        assert.equal(ring.canvas.progress.nodes['2.4'].round, 2)
        assert.ok(
          ring.edges.some(
            (e) => e.from === '2.4' && e.to === '2.5' && e.when === 'fail' && e.taken,
          ),
        )
        assert.ok(ring.edges.some((e) => e.from === '2.5' && e.to === '2.4' && e.taken))
        assert.doesNotMatch(
          ring.canvas.document.nodes.find((n) => n.id === '2.4').data.label,
          /回滚|Rollback/u,
        )
        writeFileSync(join(env.root, ref, 'review.md'), '# Decisions')
        const refreshed = await graph()
        assert.equal(refreshed.progress.nodes['2.4'].round, 2)
        assert.ok(refreshed.document.edges.some((e) => e.source === '2.5' && e.target === '2.4'))
        await env.restart()
        assert.deepEqual(
          (await apply('review-green', work, review, fix, recheck)).run.state.log,
          run.state.log,
        )
        const finished = await apply('succeeded', work, review, fix, recheck, phase('3.1', 5))
        assert.ok(
          finished.view.document.edges.some(
            (e) => e.source === '2.4' && e.target === '3.1' && e.data?.when === 'pass',
          ),
        )
      }),
  )

  test(host + ' ignores ordinary tool completions on the TDD review step', () =>
    fixture(async (env) => {
      const { apply, monitor, phase } = await observations(env, host, tddGuide)
      const { run } = await apply('succeeded', phase('2.4', 1), phase('2.5', 2))
      assert.equal(run.state.nodes['2.4']?.round ?? 0, 0, 'ordinary tool invented a review')
      assert.equal(run.state.nodes['2.5'].status, 'running')
      assert.ok(!run.state.log.some((e) => e.node === '2.4'))
      assert.deepEqual(
        (await monitor(false)).recent.map((step) => step.id),
        ['2.5'],
      )
      assert.deepEqual(
        (await monitor(true)).visits.map((step) => step.id),
        ['2.5'],
      )
    }),
  )

  test(host + ' never reopens a completed phase on a later unscoped success', () =>
    fixture(async (env) => {
      const { apply, monitor, phase } = await observations(env, host)
      const work = phase('2.1', 1)
      const first = await apply('succeeded', work)
      assert.equal(first.run.state.nodes['2.1'].status, 'running')
      for (const state of ['failed', 'active', 'pending', 'active']) {
        const { view, run } = await apply(state, work)
        assert.equal(run.summary.id, first.run.summary.id)
        assert.equal(run.state.nodes['2.1'].status, 'done', state + ' restored an old cursor')
        assert.equal(run.state.nodes['2.1'].round, 1)
        assert.equal(view.progress.nodes['2.1'].status, 'done')
        const classic = await monitor(false)
        const ring = await monitor(true)
        assert.equal(classic.current, undefined)
        assert.equal(ring.current, undefined)
        assert.equal(ring.canvas.progress.nodes['2.1'].status, 'done')
        assert.deepEqual(
          classic.recent.map((step) => step.id),
          ['2.1'],
        )
        assert.deepEqual(
          ring.visits.map((step) => step.id),
          ['2.1'],
        )
      }
    }),
  )
}

test('a tied relay prefix cannot erase a later ordered ledger or duplicate the same review', () =>
  fixture(async (env) => {
    const { apply, monitor, phase } = await observations(env, 'pi', tddGuide)
    const [row] = env.context.sessions
    const generation = row.external.generation
    const relay = {
      ...row,
      id: 'managed:' + generation,
      host: 'opencode',
      relaySnapshot: true,
      external: { ref, generation, steps: [phase('2.1', 0), phase('2.4', 3)] },
    }
    const legacy = {
      ...row,
      id: 'client',
      host: 'dsh',
      external: { ref, generation, steps: [phase('2.2', 0)] },
    }
    const visits = [
      phase('2.2', 1),
      phase('2.3', 2),
      phase('2.4', 3, 'red'),
      phase('2.5', 4),
      phase('2.3', 5),
      phase('2.4', 6, 'green'),
    ]
    env.context.sessions.push(relay, legacy)
    for (let i = 0; i < 2; i++) {
      const { run } = await apply('review-green', ...visits)
      assert.equal(run.state.nodes['2.4'].round, 2, 'earlier conflict erased ordered reviews')
      assert.equal(run.state.nodes['2.4'].verdict, 'pass')
      assert.deepEqual(
        run.state.log.filter((e) => e.node === '2.4' && e.event === 'done').map((e) => e.verdict),
        ['fail', 'pass'],
      )
      const classic = await monitor(false)
      assert.equal(classic.diagram.rounds['2.4'], 2)
      assert.equal(classic.recent.find((step) => step.id === '2.4').managed, 'mixed')
      const ring = await monitor(true)
      assert.equal(ring.canvas.progress.nodes['2.4'].round, 2)
      assert.ok(!ring.edges.some((e) => e.from === '2.1' && e.to === '2.2' && e.taken))
      env.context.sessions.reverse()
    }
  }))

test('legacy review visits cannot displace independent ledger outcomes', () =>
  fixture(async (env) => {
    const { apply, monitor, phase } = await observations(env, 'opencode', tddGuide)
    const [row] = env.context.sessions
    const generation = row.external.generation
    const legacy = {
      ...row,
      id: 'legacy',
      host: 'dsh',
      external: { ref, generation, steps: [] },
    }
    env.context.sessions.push(legacy)
    const first = phase('2.4', 3, 'red')
    const fix = phase('2.5', 4)
    const second = phase('2.4', 7, 'green')
    for (const at of [0, 5]) {
      legacy.external.steps = [phase('2.4', at)]
      const { run } = await apply(
        'review-green',
        phase('2.2', 1),
        phase('2.3', 2),
        first,
        fix,
        phase('2.3', 6),
        second,
      )
      assert.equal(run.state.nodes['2.4'].round, 2, 'a legacy visit displaced the ledger')
      assert.equal(run.state.nodes['2.4'].verdict, 'pass')
      assert.deepEqual(
        run.state.log.filter((e) => e.node === '2.4' && e.event === 'done').map((e) => e.verdict),
        ['fail', 'pass'],
      )
      const classic = await monitor(false)
      const ring = await monitor(true)
      assert.equal(classic.diagram.rounds['2.4'], 2)
      assert.equal(ring.canvas.progress.nodes['2.4'].round, 2)
      for (const m of [classic, ring])
        assert.deepEqual(
          m.recent.filter((step) => step.id === '2.4').map((step) => step.review),
          at === 0 ? [undefined, 1, 2] : [1, undefined, 2],
          'a legacy visit was labelled as a ledger round',
        )
    }
    // An older client's independently ordered repair still establishes a round.
    await env.restart()
    legacy.external.steps = [phase('2.4', 1), phase('2.5', 2)]
    const { run } = await apply('review-green', first, fix, second)
    assert.equal(run.state.nodes['2.4'].round, 3)
    assert.equal((await monitor(false)).recent.at(-1).review, 3)
    assert.deepEqual(
      run.state.log.filter((e) => e.node === '2.4' && e.event === 'done').map((e) => e.verdict),
      [undefined, 'fail', 'pass'],
    )
    // A later collision cannot invalidate the earlier ordered repair.
    legacy.external.steps.push(phase('2.2', 4))
    const tied = await apply('review-green', first, fix, second)
    assert.deepEqual(
      tied.run.state.log
        .filter((e) => e.node === '2.4' && e.event === 'done')
        .map((e) => e.verdict),
      [undefined, 'fail', 'pass'],
    )
    assert.equal((await monitor(false)).recent.at(-1).review, 3)
  }))

test('opposing verdicts at one instant cannot replace or add to independent reviews', () =>
  fixture(async (env) => {
    const { apply, monitor, phase } = await observations(env, 'pi')
    const [row] = env.context.sessions
    const peer = {
      ...row,
      host: 'opencode',
      external: { ...row.external, receipt: 'review-green', steps: [phase('2.2', 4, 'green')] },
    }
    const visits = [
      phase('2.2', 1, 'red'),
      phase('2.3', 2),
      phase('2.2', 4, 'red'),
      phase('2.3', 5),
      phase('2.2', 7, 'green'),
    ]
    for (const sessions of [
      [row, peer],
      [peer, row],
    ]) {
      env.context.sessions = sessions
      const { run } = await apply('review-green', ...visits)
      assert.deepEqual(
        run.state.log.filter((e) => e.node === '2.2' && e.event === 'done').map((e) => e.verdict),
        ['fail', 'pass'],
      )
      assert.deepEqual(
        (await monitor(true)).recent.filter((v) => v.id === '2.2').map((v) => v.review),
        [1, undefined, 2],
      )
    }
  }))

for (const [guide, work, review, fix, exit] of [
  [tddGuide, '2.2', '2.4', '2.5', '3.1'],
  [
    ['2.6 Build for test', '2.7 Check — my gate', '2.8 Patch it', '3.7 Wrap'],
    '2.6',
    '2.7',
    '2.8',
    '3.7',
  ],
]) {
  test('project definition preserves review branches and custom titles at ' + review, () =>
    fixture(async (env) => {
      const { apply, monitor, phase } = await observations(env, 'pi', guide)
      await apply(
        'review-green',
        phase(work, 1),
        phase(review, 2, 'red'),
        phase(fix, 3),
        phase(review, 4, 'green'),
      )
      const full = await env.rpc('graph/load', { ...(await source(env.rpc)), view: 'definition' })
      const ring = await monitor(true)
      assert.equal(ring.canvas.progress.nodes[review].round, 2)
      for (const doc of [full.document, ring.canvas.definition]) {
        const has = (source, target, when) =>
          doc.edges.some((e) => e.source === source && e.target === target && e.data?.when === when)
        assert.ok(has(fix, review, 'pass'), 'definition dropped the recheck branch')
        assert.ok(has(review, fix, 'fail'))
        assert.ok(has(review, exit, 'pass'))
        assert.ok(!has(fix, exit, undefined))
        assert.ok(
          doc.nodes.some(
            (n) =>
              n.data.label ===
              (guide === tddGuide ? '2.3 Refactor within green' : '2.7 Check — my gate'),
          ),
        )
      }
    }),
  )
}
