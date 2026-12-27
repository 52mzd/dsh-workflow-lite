import assert from 'node:assert/strict'
import {
  linkSync,
  mkdirSync,
  readdirSync,
  renameSync,
  statSync,
  symlinkSync,
  unlinkSync,
  writeFileSync,
} from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

const ref = '.specrune/tasks/sample'
const guide = [
  '1.0 Create task',
  '1.1 Explore',
  '1.3 配置上下文',
  '1.4 激活任务',
  '1.5 Completion criteria',
  '2.1 实现',
  '2.2 Review - fresh check',
  '2.3 修复',
  '3.4 Finish',
]
  .map((text) => '#### ' + text)
  .join('\n')
const ids = (steps) => steps.map(({ id }) => id)
const exec = (command, at, batch) => ({ tool: 'exec', command: 'specrune ' + command, at, batch })
const phase = (id, at, batch) => exec('context --mode phase --step ' + id, at, batch)
const skill = (name, at) => ({ tool: 'skill', skill: 'specrune-' + name, at })

function task(root, request) {
  const folder = join(root, ref)
  const workflow = join(root, '.specrune', 'workflow.md')
  mkdirSync(folder, { recursive: true })
  writeFileSync(
    join(folder, 'task.json'),
    JSON.stringify({ title: 'Build', status: 'in_progress' }),
  )
  writeFileSync(workflow, guide)
  const info = statSync(folder, { bigint: true })
  const generation = [info.dev, info.ino, info.birthtimeNs].join(':')
  const read = (sessions = [], args = {}, context = {}) =>
    request({
      method: 'launcher',
      sessions,
      args: { ref, generation, ring: true, live: true, ...args },
      ...context,
    })
  const source = (calls, host = 'codex', external = {}) => ({
    id: 'external:' + host + '_confidential',
    cwd: root,
    host,
    task: 'sample',
    external: { ref, generation, scoped: true, calls, ...external },
  })
  return { folder, workflow, read, source }
}

test('ring returns a read-only phase preview without changing the monitor or claiming a run', () =>
  fixture(async ({ root, request, rpc, events, dir }) => {
    const { folder, workflow, read } = task(root, request)
    writeFileSync(workflow, guide + '\n#### 4.2 示例 ' + root + '/file token=confidential')
    writeFileSync(
      join(folder, 'task.json'),
      JSON.stringify({ title: 'Build ' + root + ' password=confidential', status: 'in_progress' }),
    )
    for (const file of ['prd', 'design', 'implement', 'review'])
      writeFileSync(join(folder, file + '.md'), 'private-document')
    writeFileSync(join(folder, 'implement.jsonl'), '{}')
    for (const ring of [undefined, false, 'true', 1]) {
      assert.deepEqual(await read([], { ring }), { steps: [], edges: [], recent: [] })
    }
    const graph = await read()
    assert.deepEqual(graph.owners, [])
    assert.deepEqual(graph.visits, [])
    assert.deepEqual(ids(graph.steps), ['1.3', '2.1', '2.2'])
    assert.deepEqual(
      graph.steps.map((s) => s.inferred),
      [true, false, true],
    )
    assert.ok(graph.steps.every((s) => !s.recorded && s.status === 'pending'))
    assert.ok(!JSON.stringify(graph).includes(root))
    assert.doesNotMatch(
      JSON.stringify(graph),
      /private-document|confidential|"(?:generation|summary|log|cwd|session)":/u,
    )
    const { document, definition, files, progress } = graph.canvas
    assert.equal(definition.nodes.length, 14)
    assert.equal(document.nodes.length, 7)
    assert.equal(progress.nodes['2.2'].status, 'pending')
    assert.deepEqual(progress.taken, [])
    assert.match(document.nodes.find((n) => n.id === '2.2').data.description, /文档推断/u)
    assert.match(document.nodes.find((n) => n.id === '2.1').data.description, /阶段预览/u)
    assert.equal(Object.keys(files).length, 4)
    for (const doc of [document, definition]) {
      assert.equal(doc.settings.outputRoot, '.')
      for (const node of doc.nodes.filter((n) => n.type === 'wfResource')) {
        assert.equal(node.data.view.look, 'card')
        assert.equal(node.data.items.length, 1)
        assert.equal(node.data.items[0].value, ref + '/' + files[node.id] + '.md')
      }
    }
    assert.deepEqual(await read(), graph)
    assert.deepEqual((await rpc('run/list')).instances, [])
    assert.deepEqual(readdirSync(dir('data/projections')), [])
    assert.deepEqual(readdirSync(root), ['.specrune'])
    assert.deepEqual(events, [])
  }))

test('ring retains full cross-client review history, guarded cursor and observed branch conditions', () =>
  fixture(async ({ root, request }) => {
    const { read, source } = task(root, request)
    const loop = Array.from({ length: 17 }, (_, i) => phase(i % 2 ? '2.3' : '2.2', 105 + i))
    const codex = source([exec('task create', 101, 1), exec('task start', 101, 1), ...loop])
    const dsh = source([phase('2.1', 103)], 'dsh')
    const sessions = [codex, dsh]
    const graph = await read(sessions)
    assert.equal(graph.current, '2.2')
    assert.equal(graph.visits.length, 20)
    assert.equal(graph.recent.length, 12)
    assert.deepEqual(ids(graph.visits).slice(0, 6), ['1.0', '1.4', '2.1', '2.2', '2.3', '2.2'])
    assert.deepEqual(graph.owners.slice(0, 4), [
      'codex_confidential',
      'codex_confidential',
      'dsh_confidential',
      'codex_confidential',
    ])
    assert.ok(graph.visits.every((v) => !v.tied))
    assert.ok(graph.steps.every((s) => s.recorded && !s.inferred))
    assert.ok(
      graph.edges.some((e) => e.from === '2.3' && e.to === '2.2' && e.when === 'pass' && e.taken),
    )
    assert.equal(graph.canvas.progress.nodes['2.2'].status, 'running')
    assert.ok(graph.canvas.progress.nodes['2.2'].round > 0)
    assert.doesNotMatch(
      JSON.stringify({ ...graph, owners: [] }),
      /confidential|specrune context|batch/u,
    )
    for (const live of [false, undefined, 'true']) {
      const idle = await read(sessions, { live })
      assert.equal(idle.canvas.progress.nodes['2.2'], undefined)
      assert.equal(idle.canvas.progress.nodes['2.1'].status, 'done')
    }
    const monitor = await read(sessions, { ring: undefined })
    assert.deepEqual(ids(monitor.recent), ids(graph.recent))
    assert.doesNotMatch(
      JSON.stringify(monitor),
      /confidential|canvas|owners|visits|inferred|recorded|when|prompt/u,
    )
  }))

test('ring keeps confirmed batch order, distinguishes repeated visits and marks conflicting timestamps', () =>
  fixture(async ({ root, request }) => {
    const { read, source } = task(root, request)
    const row = source([
      exec('task create', 101),
      skill('brainstorm', 102),
      skill('brainstorm', 103),
      exec('task add-context .', 104, 1),
      exec('task start', 104, 1),
      skill('before-dev', 105),
      phase('2.1', 106),
      phase('2.1', 106),
      { tool: 'write', path: ref + '/review.md', at: 109 },
      { ...skill('finish-work', 110), unconfirmed: true },
      { tool: 'specrune_check', at: 111, unconfirmed: true },
    ])
    const graph = await read([row])
    assert.deepEqual(ids(graph.visits), ['1.0', '1.1', '1.3', '1.4', '2.1'])
    assert.deepEqual(
      graph.visits.map((v) => v.kind),
      ['command', 'signal', 'signal', 'command', 'phase'],
    )
    assert.ok(graph.visits.every((v) => !v.tied))
    const batch = source(['2.2', '2.3', '2.2'].map((id) => phase(id, 113, 2)))
    const recheck = await read([batch])
    assert.deepEqual(ids(recheck.visits), ['2.2', '2.3', '2.2'])
    assert.ok(recheck.visits.every((v) => !v.tied))
    assert.ok(!recheck.edges.some((e) => e.from === '2.3' && e.to === '2.2' && e.taken))
    for (const host of ['dsh', 'codex']) {
      const conflict = await read([
        source([phase('2.1', 118, 1)]),
        source([phase('2.2', 118, 1)], host),
      ])
      assert.equal(conflict.visits.length, 2)
      assert.ok(conflict.visits.every((v) => v.tied))
      assert.equal(conflict.current, undefined)
      assert.deepEqual(conflict.canvas.progress.taken, [])
      assert.deepEqual(conflict.edges, [{ from: '2.1', to: '2.2', taken: false }])
      assert.ok(
        !Object.values(conflict.canvas.progress.nodes).some((node) => node.status === 'running'),
      )
    }
    // A known command order and an earlier confirmed transition both survive.
    for (const calls of [
      [phase('2.1', 118, 1), phase('2.2', 118, 1)],
      [phase('2.1', 116), phase('2.2', 117), phase('2.1', 118), phase('2.2', 118)],
    ]) {
      const ordered = await read([source(calls)])
      assert.ok(ordered.edges.some((e) => e.from === '2.1' && e.to === '2.2' && e.taken))
      assert.equal(ordered.canvas.progress.taken.length, 1)
    }
    const dispatched = await read([source([{ tool: 'specrune_implement', at: 119 }])])
    assert.equal(dispatched.visits[0].kind, 'dispatch')
    assert.equal(dispatched.steps[0].via, 'subagent')
  }))

test('ring excludes unconfirmed dispatches before inferring progress, routing or a cursor', () =>
  fixture(async ({ root, request }) => {
    const { read, source, folder } = task(root, request)
    const proposal = { tool: 'specrune_check', at: 101, unconfirmed: true }
    const only = await read([source([proposal])])
    assert.deepEqual(only.visits, [])
    assert.deepEqual(only, await read())
    const implement = { tool: 'specrune_implement', at: 102 }
    const actual = await read([source([proposal, implement])])
    assert.deepEqual(ids(actual.visits), ['2.1'])
    assert.deepEqual(ids(actual.steps), ['2.1'])
    assert.equal((await read([source([phase('2.1', 100), proposal])])).current, '2.1')
    writeFileSync(join(folder, 'review.md'), 'review')
    const inferred = await read([source([proposal])])
    assert.ok(inferred.steps.some((s) => s.id === '2.2' && s.inferred && !s.recorded))
    assert.equal(inferred.canvas.progress.nodes['2.2'].status, 'pending')
  }))

test('ring preserves the native managed owner and all confirmed phase reports', () =>
  fixture(async ({ root, request }) => {
    const { read, source } = task(root, request)
    const steps = ['2.1', '2.2', '2.3', '2.2'].map((id, i) => ({ id, via: 'main', at: 100 + i }))
    for (const host of ['codex', 'dsh']) {
      const managed = source([], host, { steps, scoped: false, cursor: '2.2', cursorAt: 103 })
      managed.id = 'managed:' + managed.external.generation
      const graph = await read([managed])
      assert.deepEqual(ids(graph.visits), ids(steps))
      assert.deepEqual(
        graph.owners,
        steps.map(() => host + '_' + managed.id),
      )
    }
  }))

test('ring isolates task generations, projects and snapshots, and preserves completed archive edges', () =>
  fixture(async ({ root, other, request }) => {
    const { folder, read, source } = task(root, request)
    const peer = task(other, request)
    await assert.rejects(read([], { generation: 'expired' }), /来源/u)
    await assert.rejects(read([], { ref: '.specrune/tasks/../sample' }), /来源/u)
    await assert.rejects(read([], {}, { roots: [other] }), /来源/u)
    const history = await read([
      peer.source([phase('2.2', 80)]),
      source([phase('2.3', 90)], 'dsh', { generation: 'expired' }),
      source([], 'dsh', { projection: { steps: [{ id: '2.1', via: 'main', at: 95 }] } }),
      source([phase('1.1', 97)], 'codex', { detached: true }),
    ])
    assert.deepEqual(history.visits, [])
    assert.deepEqual(history.owners, [])
    assert.deepEqual(ids(history.steps), ['1.1', '2.1'])
    const archived = '.specrune/tasks/archive/2026-12/sample'
    mkdirSync(join(root, '.specrune/tasks/archive/2026-12'), { recursive: true })
    renameSync(folder, join(root, archived))
    writeFileSync(join(root, archived, 'task.json'), '{"title":"Done","status":"completed"}')
    writeFileSync(join(root, archived, 'review.md'), 'completed')
    task(root, request)
    await assert.rejects(read(), /来源/u)
    const row = source(
      ['2.1', '2.2', '2.3', '2.2', '3.4'].map((id, i) => phase(id, 100 + i)),
      'codex',
      { ref: archived },
    )
    const done = await read([row], { ref: archived, live: false })
    assert.equal(done.current, undefined)
    assert.equal(done.canvas.progress.nodes['2.2'].status, 'done')
    assert.ok(JSON.stringify(done.canvas).includes(archived + '/review.md'))
    for (const [from, to] of [
      ['2.2', '2.3'],
      ['2.3', '2.2'],
      ['2.2', '3.4'],
    ]) {
      assert.ok(done.edges.some((e) => e.from === from && e.to === to && e.taken))
      assert.ok(
        done.canvas.document.edges.some(
          (e) => e.source === from && e.target === to && done.canvas.progress.taken.includes(e.id),
        ),
      )
    }
  }))

test('ring never treats aliases as workflow, metadata, resource or completion-criteria sources', () =>
  fixture(async ({ root, other, request }) => {
    const { folder, workflow, read, source } = task(root, request)
    const prd = join(folder, 'prd.md')
    const outside = join(other, 'outside')
    writeFileSync(outside, '## Acceptance Criteria\n- [ ] confidential\n#### 3.4 confidential')
    for (const name of ['check.jsonl', 'implement.jsonl']) writeFileSync(join(folder, name), '{}')
    symlinkSync(outside, prd)
    linkSync(outside, join(folder, 'design.md'))
    writeFileSync(join(folder, 'review.md'), 'review')
    const row = source([exec('task start', 10)])
    const restricted = await read([row])
    assert.ok(!ids(restricted.steps).includes('1.5'))
    assert.deepEqual(restricted.canvas.files, { 'task-review': 'review' })
    unlinkSync(prd)
    writeFileSync(prd, '## Acceptance Criteria\n- [ ] approved')
    const checked = await read([row])
    assert.ok(checked.steps.some((s) => s.id === '1.5' && s.inferred && !s.recorded))
    assert.deepEqual(ids(checked.visits), ['1.4'])
    unlinkSync(workflow)
    symlinkSync(outside, workflow)
    const metadata = join(folder, 'task.json')
    const foreign = join(other, 'foreign.json')
    writeFileSync(foreign, '{"title":"confidential","status":"completed"}')
    unlinkSync(metadata)
    symlinkSync(foreign, metadata)
    const hidden = await read()
    assert.equal(hidden.canvas.name, 'sample')
    assert.equal(hidden.canvas.definition.nodes.length, 3)
    assert.doesNotMatch(JSON.stringify(hidden), /confidential/u)
    unlinkSync(workflow)
    writeFileSync(workflow, guide + '\n' + ' '.repeat(2 << 20))
    assert.deepEqual((await read()).steps, [])
  }))
