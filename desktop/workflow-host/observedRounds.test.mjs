import assert from 'node:assert/strict'
import { fixture, test } from './fixture.mjs'
import { observation, ref, report, source } from './observedFixture.mjs'

for (const host of ['codex', 'dsh', 'pi', 'opencode']) {
  test(host + ' replays a complete repair history across the workbench, ring and monitor', () =>
    fixture(async ({ root, context, rpc, request, restart }) => {
      const row = observation(root, host)
      context.sessions = [row]
      const { generation } = row.external
      const at = Date.now() - 1000
      const phases = ['2.1', '2.2', '2.3', '2.2']
      for (const [i, id] of phases.entries()) report(row, id, at + i)
      const task = await source(rpc)
      const graph = () => rpc('graph/load', task)
      const monitor = (ring) =>
        request({ method: 'launcher', args: { ref, generation, ring, diagram: true, live: true } })
      const [run] = (await rpc('run/list')).instances
      const load = () => rpc('run/load', { id: run.id })
      const state = (await load()).state
      assert.equal(state.nodes['2.2'].round, 2)
      assert.equal(state.nodes['2.2'].verdict, undefined)
      assert.equal(state.nodes['2.2'].startedAt, new Date(at + 3).toISOString())
      assert.deepEqual(
        state.log.filter((e) => e.event === 'start').map((e) => e.node),
        phases,
      )
      row.external.steps.push(...row.external.steps)
      row.external.steps.reverse()
      for (const round of [2, 3]) {
        const { progress } = await graph()
        assert.equal(progress.taken.length, 3)
        assert.equal(progress.nodes['2.2'].round, round)
        const classic = await monitor(false)
        assert.equal(classic.diagram.rounds['2.2'], round)
        assert.equal(classic.recent.at(-1).review, round)
        const ring = await monitor(true)
        assert.equal(ring.canvas.progress.nodes['2.2'].round, round)
        assert.equal(ring.canvas.progress.taken.length, 3)
        const before = (await load()).state
        if (round === 2) assert.deepEqual(before.log, state.log)
        assert.equal(before.nodes['2.3'].round, round - 1)
        await restart()
        assert.deepEqual((await load()).state.log, before.log)
        if (round === 2) {
          report(row, '2.3', at + 4)
          report(row, '2.2', at + 5)
        }
      }
    }),
  )
}

test('a duplicate phase or a tied repair cannot prove a new review round', () =>
  fixture(async ({ root, context, rpc }) => {
    const row = observation(root, 'pi')
    context.sessions = [row]
    const at = Date.now()
    report(row, '2.2', at)
    report(row, '2.2', at + 1)
    report(row, '2.3', at + 1)
    report(row, '2.2', at + 2)
    const { progress } = await rpc('graph/load', await source(rpc))
    assert.equal(progress.nodes['2.2'].round, 1)
  }))

test('confirmed subagent receipts remain ordered phases without granting a session', () =>
  fixture(async ({ root, context, rpc }) => {
    const row = observation(root, 'opencode')
    context.sessions = [row]
    const at = Date.now()
    for (const [i, id] of ['2.1', '2.2', '2.3', '2.2'].entries()) {
      report(row, id, at + i)
      if (id === '2.2') row.external.steps.at(-1).via = 'subagent'
    }
    const { progress } = await rpc('graph/load', await source(rpc))
    assert.equal(progress.nodes['2.2'].round, 2)
    assert.equal(progress.taken.length, 3)
    const [item] = (await rpc('run/list')).instances
    assert.equal(item.session, undefined)
  }))

test('simultaneous receipts from different clients cannot pick an active step by input order', () =>
  fixture(async ({ root, context, rpc }) => {
    const first = observation(root, 'pi')
    const second = { ...structuredClone(first), host: 'opencode' }
    const at = Date.now()
    report(first, '2.2', at)
    report(second, '2.3', at)
    context.sessions = [first, second]
    const task = await source(rpc)
    for (let i = 0; i < 2; ++i) {
      const { progress } = await rpc('graph/load', task)
      assert.ok(Object.values(progress.nodes).every((step) => step.status !== 'running'))
      context.sessions.reverse()
    }
  }))

for (const host of ['codex', 'dsh', 'pi', 'opencode']) {
  test(host + ' repairs a late prefix on the original run just like a cold read', () =>
    fixture(async ({ root, context, rpc, restart }) => {
      const row = observation(root, host)
      context.sessions = [row]
      const at = Date.now()
      report(row, '2.2', at + 3)
      const [first] = (await rpc('run/list')).instances
      const load = async () => (await rpc('run/load', { id: first.id })).state
      assert.equal((await load()).nodes['2.2'].round, 1)
      for (const [index, id] of ['2.1', '2.2', '2.3'].entries()) report(row, id, at + index)
      row.external.cursor = '2.2'
      row.external.cursorAt = at + 3
      const live = await load()
      await restart()
      const cold = await load()
      assert.deepEqual(live.log, cold.log)
      assert.deepEqual(live.nodes, cold.nodes)
      assert.equal(live.nodes['2.2'].round, 2)
      const times = live.log.map((entry) => Date.parse(entry.at))
      assert.deepEqual(
        times,
        [...times].sort((a, b) => a - b),
      )
    }),
  )
}

test('a late conflicting completion retracts an unproved round until its source leaves', () =>
  fixture(async ({ root, context, rpc, request, restart }) => {
    const row = observation(root, 'opencode')
    const peer = { ...structuredClone(row), host: 'pi' }
    const at = Date.now()
    for (const [index, id] of ['2.1', '2.2', '2.3', '2.2'].entries()) report(row, id, at + index)
    context.sessions = [row]
    const [first] = (await rpc('run/list')).instances
    const load = async () => (await rpc('run/load', { id: first.id })).state
    const confirmed = await load()
    assert.equal(confirmed.nodes['2.2'].round, 2)
    report(peer, '2.2', at + 2)
    context.sessions.push(peer)
    const ambiguous = await load()
    const { diagram } = await request({
      method: 'launcher',
      args: { ref, generation: row.external.generation, diagram: true },
    })
    assert.equal(ambiguous.nodes['2.2'].round, diagram.rounds['2.2'])
    assert.equal(ambiguous.nodes['2.2'].round, 1)
    await restart()
    assert.deepEqual((await load()).log, ambiguous.log)
    context.sessions = [row]
    assert.deepEqual((await load()).log, confirmed.log)
  }))

test('the newest tied receipts suppress an older cursor in every view', () =>
  fixture(async ({ root, context, rpc, request }) => {
    const first = observation(root, 'pi')
    const second = { ...structuredClone(first), host: 'opencode' }
    const at = Date.now()
    report(first, '2.2', at)
    report(second, '2.3', at + 1)
    report(second, '2.2', at + 1)
    context.sessions = [first, second]
    const task = await source(rpc)
    const graph = async () => (await rpc('graph/load', task)).progress.nodes
    const monitor = (ring) =>
      request({
        method: 'launcher',
        args: { ref, generation: first.external.generation, ring, live: true },
      })
    const nodes = await graph()
    second.external.steps.reverse()
    assert.deepEqual(await graph(), nodes)
    assert.ok(Object.values(nodes).every((step) => step.status !== 'running'))
    for (const ring of [false, true]) assert.equal((await monitor(ring)).current, undefined)
    report(first, '2.3', at + 2)
    assert.equal((await graph())['2.3'].status, 'running')
    for (const ring of [false, true]) assert.equal((await monitor(ring)).current, '2.3')
  }))

test('a simultaneous pair needs a separate ordered visit to mark its edge in all views', () =>
  fixture(async ({ root, context, rpc, request }) => {
    const first = observation(root, 'pi')
    const second = { ...structuredClone(first), host: 'opencode' }
    const at = Date.now()
    report(first, '2.1', at)
    report(second, '2.2', at)
    context.sessions = [first, second]
    const task = await source(rpc)
    const verify = async (expected) => {
      const { progress } = await rpc('graph/load', task)
      assert.deepEqual(progress.taken, expected)
      for (const ring of [false, true]) {
        const view = await request({
          method: 'launcher',
          args: { ref, generation: first.external.generation, ring, live: true },
        })
        const taken = view.edges
          .filter((edge) => edge.taken)
          .map((edge) => edge.from + '->' + edge.to)
        assert.deepEqual(taken, expected)
        if (ring) assert.deepEqual(view.canvas.progress.taken, expected)
        else {
          assert.equal('owners' in view, false)
          assert.equal('visits' in view, false)
        }
      }
    }
    await verify([])
    report(first, '2.1', at + 1)
    report(second, '2.2', at + 2)
    await verify(['2.1->2.2'])
  }))

test('replaying and withdrawing receipts preserves a clipped DSH snapshot and managed control', () =>
  fixture(async ({ root, context, rpc, events }) => {
    const row = observation(root, 'pi')
    const snapshot = { ...structuredClone(row), id: 'saved', host: 'dsh' }
    const at = Date.now()
    snapshot.external.projection = {
      steps: [
        { id: '2.1', at, via: 'main' },
        { id: '2.2', at: at + 1, via: 'main' },
      ],
    }
    const owner = {
      id: 'owner',
      host: 'codex',
      cwd: root,
      task: row.task,
      controlledTask: row.task,
      updated: at + 1,
      steps: ['2.2'],
    }
    report(row, '2.3', at + 2)
    context.sessions = [row, snapshot, owner]
    const [run] = (await rpc('run/list')).instances
    const load = async () => {
      const { summary, state } = await rpc('run/load', { id: run.id })
      assert.equal(summary.session, owner.id)
      assert.equal(state.nodes['2.1']?.status, 'done')
      return state
    }
    assert.equal((await load()).nodes['2.3'].status, 'running')
    snapshot.external.projection.steps.shift()
    report(row, '2.2', at + 3)
    assert.equal((await load()).nodes['2.2'].status, 'running')
    context.sessions = [owner, snapshot]
    const remaining = await load()
    assert.equal(remaining.nodes['2.3'], undefined)
    assert.ok(!remaining.log.some((e) => e.node === '2.3'))
    await rpc('follow/control', {
      workflow: run.workflow,
      sourceKey: run.sourceKey,
      action: 'resume',
    })
    assert.deepEqual(
      events.map((e) => [e.event, e.host, e.session]),
      [['resume', owner.host, owner.id]],
    )
  }))

test('receipt filtering keeps an independently ordered legacy command batch', () =>
  fixture(async ({ root, context, rpc, request }) => {
    const row = observation(root, 'pi')
    const batch = { ...structuredClone(row), host: 'codex' }
    const at = Date.now()
    batch.external.scoped = true
    batch.external.calls = ['2.1', '2.2'].map((id) => ({
      at,
      batch: 1,
      tool: 'exec',
      command: 'specrune context --mode phase --step ' + id,
    }))
    report(row, '2.3', at + 1)
    context.sessions = [row, batch]
    const { progress } = await rpc('graph/load', await source(rpc))
    assert.ok(progress.taken.includes('2.1->2.2'))
    for (const ring of [false, true]) {
      const view = await request({
        method: 'launcher',
        args: { ref, generation: row.external.generation, ring, live: true },
      })
      assert.ok(view.edges.some((edge) => edge.from === '2.1' && edge.to === '2.2' && edge.taken))
    }
  }))

function deliver(row, mode, phases) {
  const steps = phases.map(([id, at]) => ({ id, at, via: 'main' }))
  const latest = steps.toSorted((a, b) => a.at - b.at).at(-1)
  if (mode !== 'steps') {
    row.external.scoped = mode !== 'unscoped'
    row.external.calls = steps.map(({ id, at }) => ({
      tool: 'exec',
      command: 'specrune context --mode phase --step ' + id,
      at,
    }))
  }
  if (mode === 'steps' || mode === 'both') {
    row.external.steps = steps
    row.external.cursor = latest?.id
    row.external.cursorAt = latest?.at
  }
}

for (const host of ['codex', 'dsh']) {
  for (const mode of ['calls', 'steps', 'both', 'unscoped']) {
    test(host + ' replays late ' + mode + ' with a snapshot and a managed owner', () =>
      fixture(async ({ root, context, rpc, restart }) => {
        const row = observation(root, host)
        const at = Date.now()
        const phases = [
          ['2.1', at],
          ['2.2', at + 1],
          ['2.3', at + 2],
          ['2.2', at + 3],
        ]
        const saved = { ...structuredClone(row), id: 'saved', host: 'dsh' }
        saved.external.projection = { steps: [{ id: '2.1', at, via: 'main' }] }
        const owner = {
          host: 'codex',
          id: 'owner',
          cwd: root,
          task: row.task,
          controlledTask: row.task,
          steps: ['2.1'],
          updated: at,
        }
        context.sessions = [row, saved, owner]
        deliver(row, mode, [phases[3]])
        const [run] = (await rpc('run/list')).instances
        const load = async () => {
          const { summary, state } = await rpc('run/load', { id: run.id })
          assert.equal(summary.session, owner.id)
          return state
        }
        assert.equal((await load()).nodes['2.2'].round, 1)
        deliver(row, mode, [phases[3], phases[1], phases[0], phases[2]])
        const live = await load()
        await restart()
        const cold = await load()
        assert.deepEqual(live.log, cold.log)
        assert.deepEqual(live.nodes, cold.nodes)
        assert.equal(live.nodes['2.2'].round, 2)
        const times = live.log.map((entry) => Date.parse(entry.at))
        assert.deepEqual(
          times,
          times.toSorted((a, b) => a - b),
        )
      }),
    )
  }

  for (const mode of ['calls', 'steps']) {
    test(host + ' retains the last confirmed review across clipped and restored ' + mode, () =>
      fixture(async ({ root, context, rpc }) => {
        const row = observation(root, host)
        const at = Date.now()
        const phases = [
          ['2.1', at],
          ['2.2', at + 1],
          ['2.3', at + 2],
          ['2.2', at + 3],
        ]
        context.sessions = [row]
        deliver(row, mode, phases)
        const [run] = (await rpc('run/list')).instances
        const load = async () => (await rpc('run/load', { id: run.id })).state
        const full = await load()
        assert.equal(full.nodes['2.2'].round, 2)
        assert.equal(full.nodes['2.2'].startedAt, new Date(at + 3).toISOString())
        for (const window of [phases.slice(0, -1), phases, [phases[3]], phases]) {
          deliver(row, mode, window)
          const current = await load()
          assert.deepEqual(current.log, full.log)
          assert.deepEqual(current.nodes, full.nodes)
        }
        row.id = 'different'
        deliver(row, mode, [phases[0]])
        assert.deepEqual(Object.keys((await load()).nodes), ['2.1'])
        context.sessions = []
        assert.deepEqual((await rpc('run/list')).instances, [])
      }),
    )
  }
}

test('two reports from one run keep their confirmed visits when the next poll is shorter', () =>
  fixture(async ({ root, context, rpc }) => {
    const row = observation(root, 'dsh')
    const peer = structuredClone(row)
    const at = Date.now()
    deliver(row, 'calls', [
      ['2.1', at],
      ['2.2', at + 1],
    ])
    deliver(peer, 'steps', [
      ['2.3', at + 2],
      ['2.2', at + 3],
    ])
    context.sessions = [row, peer]
    const [run] = (await rpc('run/list')).instances
    const load = async () => (await rpc('run/load', { id: run.id })).state
    const full = await load()
    assert.equal(full.nodes['2.2'].round, 2)
    context.sessions = [row]
    assert.deepEqual((await load()).log, full.log)
    row.started = at
    assert.equal((await load()).nodes['2.3'], undefined)
  }))

test('withdrawing dispatch proposals leaves only independently confirmed visits', () =>
  fixture(async ({ root, context, rpc }) => {
    const row = observation(root, 'codex')
    const at = Date.now()
    deliver(row, 'calls', [['2.1', at]])
    context.sessions = [row]
    const [run] = (await rpc('run/list')).instances
    const load = async () => (await rpc('run/load', { id: run.id })).state
    const original = await load()
    for (const unconfirmed of [true, false]) {
      row.external.calls.push(
        { at: at + 1, tool: 'specrune_check', unconfirmed },
        { at: at + 2, tool: 'specrune_implement', unconfirmed },
      )
      await load()
      row.external.calls.length = 1
      const corrected = await load()
      assert.deepEqual(corrected.log, original.log)
      assert.deepEqual(corrected.nodes, original.nodes)
    }
  }))
