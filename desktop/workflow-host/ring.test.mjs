import assert from 'node:assert/strict'
import {
  linkSync,
  mkdirSync,
  readFileSync,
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

test('ring restores saved diagram cards alongside a new receipt without treating them as visits', () =>
  fixture(async ({ root, request, dir }) => {
    const { read, source } = task(root, request)
    const session = source([phase('2.3', 205)])
    const { generation } = session.external
    const path = join(dir('data/projections'), 'sample.json')
    const saved = {
      task: { repoRoot: root, taskRef: ref },
      generation,
      savedAt: new Date(200).toISOString(),
      cursor: { seq: 1, time: 150 },
      document: {
        nodes: ['1.0', '1.4', '2.1', '2.2'].map((id) => ({
          id,
          type: 'wfNode',
          data: { label: id + ' archived', prompt: 'private instructions' },
        })),
        edges: [],
      },
      steps: [{ id: '2.2', title: 'Review', via: 'subagent', at: 150 }],
    }
    writeFileSync(path, JSON.stringify(saved))
    for (const sessions of [[], [session]]) {
      const graph = await read(sessions)
      const live = sessions.length > 0
      assert.deepEqual(ids(graph.steps), ['1.0', '1.4', '2.1', '2.2', ...(live ? ['2.3'] : [])])
      assert.deepEqual(
        ids(graph.steps.filter((step) => step.recorded)),
        live ? ['2.2', '2.3'] : ['2.2'],
      )
      assert.equal(graph.visits.length, live ? 1 : 0)
      assert.equal(graph.steps.find((s) => s.id === '2.2').via, 'subagent')
      for (const step of graph.steps.slice(0, 3)) {
        assert.equal(step.status, 'pending')
        assert.equal(step.inferred, false)
        assert(!graph.edges.some((e) => e.taken && (e.from === step.id || e.to === step.id)))
      }
      assert.doesNotMatch(JSON.stringify(graph), /private instructions/u)
    }
    // A diagram alone retains its structure, never the old cursor or timestamp.
    writeFileSync(path, JSON.stringify({ ...saved, steps: [] }))
    const diagram = await read()
    assert.deepEqual(ids(diagram.steps), ['1.0', '1.4', '2.1', '2.2'])
    assert.ok(diagram.steps.every((s) => !s.recorded && s.status === 'pending'))
    assert.deepEqual(diagram.visits, [])
    assert.deepEqual(diagram.canvas.progress.taken, [])
    // Old IDs survive changes to the guide without exporting arbitrary
    // text or control data cached in a previous display.
    const unknown = { id: '7.1', type: 'wfNode', data: { label: root + '/private-label' } }
    writeFileSync(
      path,
      JSON.stringify({
        ...saved,
        steps: [null, ...saved.steps],
        document: { ...saved.document, nodes: [...saved.document.nodes, unknown] },
      }),
    )
    const legacy = await read()
    assert.equal(legacy.steps.at(-1).id, '7.1')
    assert.doesNotMatch(JSON.stringify(legacy), /private-label|private instructions/u)
    writeFileSync(path, JSON.stringify({ ...saved, generation: generation + '-other' }))
    assert.deepEqual(ids((await read([session])).steps), ['2.3'])
  }))

test('a confirmed activation receipt can support checked criteria without a raw call or a second visit', () =>
  fixture(async ({ root, request, rpc, dir }) => {
    const { read, source, folder } = task(root, request)
    writeFileSync(join(folder, 'prd.md'), '## 验收标准\n- [x] 已验证')
    for (const name of ['check.jsonl', 'implement.jsonl']) writeFileSync(join(folder, name), '{}')
    const at = Date.now()
    const activation = { id: '1.4', via: 'main', at }
    const receipt = source([], 'pi', { steps: [activation] })
    const graph = await read([receipt])
    assert.deepEqual(ids(graph.visits), ['1.4'])
    assert.ok(
      graph.steps.some(
        (s) => s.id === '1.5' && s.inferred && !s.recorded && s.status === 'pending',
      ),
    )
    const path = join(dir('data/projections'), 'sample.json')
    const saved = {
      task: { repoRoot: root, taskRef: ref },
      generation: receipt.external.generation,
      savedAt: new Date(at).toISOString(),
      cursor: { seq: 1, time: at },
      document: { nodes: [{ id: '1.4', type: 'wfNode' }], edges: [] },
    }
    writeFileSync(path, JSON.stringify({ ...saved, steps: [] }))
    assert.ok(!ids((await read()).steps).includes('1.5'))
    const description = (view, id) => view.document.nodes.find((n) => n.id === id)?.data.description
    const diagram = await rpc('graph/load', { name: 'Build', view: 'progress' })
    assert.match(description(diagram, '1.4'), /历史图 · 暂无执行记录/u)
    assert.equal(description(diagram, '1.5'), undefined)
    writeFileSync(path, JSON.stringify({ ...saved, steps: [activation] }))
    const stored = await read()
    assert.ok(stored.steps.some((s) => s.id === '1.5' && s.inferred && !s.recorded))
    assert.deepEqual(stored.visits, [])
    const [entry] = (await rpc('graph/list')).workflows
    const classic = await rpc('graph/load', {
      name: entry.name,
      sourceKey: entry.sourceKey,
      view: 'progress',
    })
    assert.match(description(classic, '1.5'), /文档推断/u)
    assert.match(description(classic, '1.4'), /历史记录 · 把会话绑到这个任务上/u)
    assert.deepEqual(
      ids(classic.document.nodes.filter((n) => n.type === 'wfNode')),
      ids(stored.steps),
    )
    assert.equal(entry.nodeCount, stored.steps.length)
    const [run] = (await rpc('run/list')).instances
    const reopened = await rpc('run/load', { id: run.id })
    for (const id of ['1.4', '1.5'])
      assert.equal(description(reopened, id), description(classic, id))
    assert.equal(reopened.state.nodes['1.5'].status, 'pending')
    assert.ok(!reopened.state.log.some((event) => event.node === '1.5'))
    writeFileSync(join(folder, 'check.jsonl'), '')
    assert.ok(!ids((await read()).steps).includes('1.5'))
    const withdrawn = await rpc('run/load', { id: run.id })
    assert.equal(withdrawn.state.nodes['1.5'], undefined)
    assert.ok(!ids(withdrawn.document.nodes).includes('1.5'))
    writeFileSync(join(folder, 'check.jsonl'), '{}')
    const refreshed = await rpc('graph/load', { name: entry.name, sourceKey: entry.sourceKey })
    assert.ok(ids(refreshed.document.nodes).includes('1.5'))
    assert.deepEqual((await rpc('run/load', { id: run.id })).state.log, reopened.state.log)
  }))

test('managed progress withdraws document hints without replaying visits or dropping old cards', () =>
  fixture(async ({ root, request, context, dir, rpc }) => {
    const { folder, workflow, read } = task(root, request)
    const write = (file, value) => writeFileSync(join(folder, file), value)
    writeFileSync(workflow, guide.replace('#### 1.3', '#### 1.2 Research\n#### 1.3'))
    write('task.json', '{"title":"Build","status":"completed"}')
    context.sessions = [
      {
        id: 'managed',
        cwd: root,
        host: 'dsh',
        task: 'sample',
        steps: ['2.1'],
        updated: Date.now(),
      },
    ]
    const [{ name, sourceKey }] = (await rpc('graph/list')).workflows
    const graph = () => rpc('graph/load', { name, sourceKey, view: 'progress' })
    const cards = (view) => ids(view.document.nodes.filter((n) => n.type === 'wfNode'))
    assert.deepEqual(cards(await graph()), ['2.1'])
    const [run] = (await rpc('run/list')).instances
    const load = () => rpc('run/load', { id: run.id })
    const first = await load()
    const projection = () =>
      readFileSync(join(dir('data/projections'), sourceKey + '.json'), 'utf8')
    const initial = projection()
    mkdirSync(join(folder, 'research'))
    write('research/a.md', 'Report')
    assert.deepEqual(cards(await graph()), ['1.2', '2.1'])
    write('research/a.md', '')
    assert.deepEqual(cards(await graph()), ['2.1'])
    assert.deepEqual(ids((await read()).steps), ['2.1'])
    write('research/a.md', 'Report')
    assert.equal((await load()).state.nodes['1.2'].status, 'pending')
    write('research/a.md', '')
    const withdrawn = await load()
    assert.deepEqual(cards(withdrawn), ['2.1'])
    assert.deepEqual(withdrawn.state.log, first.state.log)
    assert.equal(projection(), initial)
  }))

test('managed criteria follow the PRD and both manifests independently of the saved diagram', () =>
  fixture(async ({ root, request, context, dir, rpc }) => {
    const { folder, source } = task(root, request)
    const at = Date.now()
    writeFileSync(
      join(dir('data/projections'), 'sample.json'),
      JSON.stringify({
        task: { repoRoot: root, taskRef: ref },
        generation: source([]).external.generation,
        cursor: { seq: 1, time: at },
        savedAt: new Date(at).toISOString(),
        document: { nodes: [{ id: '1.3', type: 'wfNode' }], edges: [] },
        steps: [{ id: '1.4', title: 'Activate task', at }],
      }),
    )
    context.sessions = [{ id: 'managed', cwd: root, host: 'dsh', task: 'sample', steps: ['2.1'] }]
    const [run] = (await rpc('run/list')).instances
    const load = () => rpc('run/load', { id: run.id })
    const first = await load()
    const files = {
      'prd.md': '## 验收标准\n- [x] 已验证',
      'implement.jsonl': '{}',
      'check.jsonl': '{}',
    }
    for (const [file, text] of Object.entries(files)) writeFileSync(join(folder, file), text)
    for (const [file, text] of Object.entries(files)) {
      assert.equal((await load()).state.nodes['1.5']?.status, 'pending', file)
      writeFileSync(join(folder, file), '')
      const withdrawn = await load()
      assert.equal(withdrawn.state.nodes['1.5'], undefined, file)
      assert.deepEqual(withdrawn.state.log, first.state.log)
      writeFileSync(join(folder, file), text)
    }
    for (const file of Object.keys(files)) writeFileSync(join(folder, file), '')
    const final = await load()
    assert.equal(final.state.nodes['1.3'].status, 'pending')
    assert.equal(final.state.nodes['1.4'].status, 'done')
    assert.deepEqual(final.state.log, first.state.log)
  }))

test('research is a document hint only for a verified task report and a matching guide', () =>
  fixture(async ({ root, request, other }) => {
    const { folder, workflow, read } = task(root, request)
    const research = join(folder, 'research')
    mkdirSync(research)
    const titles = guide.replace('#### 1.3', '#### 1.2 Research\n#### 1.3')
    writeFileSync(workflow, titles)
    const report = join(research, 'findings.md')
    const unrelated = join(other, 'report.md')
    writeFileSync(unrelated, 'unrelated')
    symlinkSync(unrelated, report)
    assert.deepEqual(ids((await read()).steps), ['2.1'])
    unlinkSync(report)
    linkSync(unrelated, report)
    assert.deepEqual(ids((await read()).steps), ['2.1'])
    unlinkSync(report)
    writeFileSync(report, 'private research notes')
    const graph = await read()
    assert.deepEqual(ids(graph.steps), ['1.2', '2.1'])
    const hint = graph.steps[0]
    assert.equal(hint.inferred, true)
    assert.equal(hint.recorded, false)
    assert.equal(hint.status, 'pending')
    assert.deepEqual(graph.visits, [])
    assert.deepEqual(graph.canvas.progress.taken, [])
    const card = graph.canvas.document.nodes.find((n) => n.id === '1.2')
    assert.equal(card.data.taskPreset, 'research')
    assert.match(card.data.description, /文档推断/u)
    assert.doesNotMatch(JSON.stringify(graph), /private research notes|findings\.md/u)
    writeFileSync(workflow, titles.replace('Research', 'Release review'))
    const custom = await read()
    assert.deepEqual(ids(custom.steps), ['2.1'])
    assert.equal(
      custom.canvas.definition.nodes.find((n) => n.id === '1.2').data.taskPreset,
      undefined,
    )
  }))
