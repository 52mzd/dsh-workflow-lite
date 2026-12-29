import assert from 'node:assert/strict'
import { mkdirSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fixture, test } from './fixture.mjs'

const ref = '.specrune/tasks/sample'
const titles = {
  '1.0': 'Create task',
  1.1: 'Publish changes',
  1.2: '',
  1.3: 'Run deploy',
  1.4: 'Activate task',
  1.5: 'Backup database',
  2.1: 'Implement',
  2.2: 'Update readme',
  2.3: 'Ship a release',
  2.4: 'Rollback',
  3.1: 'Debug retrospective',
  3.2: 'Spec update',
  3.3: 'Commit',
  3.4: 'Finish',
}
const ids = (steps) => steps.map(({ id }) => id)

test('a raw task start cannot turn documents into unrelated custom steps in either view', () =>
  fixture(async ({ root, context, request, rpc }) => {
    const folder = join(root, ref)
    mkdirSync(join(folder, 'research'), { recursive: true })
    writeFileSync(join(folder, 'task.json'), JSON.stringify({ title: 'Demo', status: 'completed' }))
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      Object.entries(titles)
        .map(([id, text]) => '#### ' + id + ' ' + text)
        .join('\n'),
    )
    writeFileSync(join(folder, 'prd.md'), '## Acceptance Criteria\n- [x] Done\n' + 'a'.repeat(801))
    for (const file of ['check.jsonl', 'implement.jsonl', 'review.md', 'research/report.md'])
      writeFileSync(join(folder, file), '{}')
    const info = statSync(folder, { bigint: true })
    const generation = [info.dev, info.ino, info.birthtimeNs].join(':')
    const calls = [{ tool: 'exec', command: 'specrune task start sample', at: 100 }]
    context.sessions = [
      {
        id: 'external:codex_test',
        host: 'codex',
        cwd: root,
        task: 'sample',
        external: { ref, generation, scoped: true, calls },
      },
    ]
    const ring = () => request({ method: 'launcher', args: { ref, generation, ring: true } })
    const first = await ring()
    assert.deepEqual(ids(first.steps), ['1.4'])
    assert.deepEqual(ids(first.visits), ['1.4'])
    const [graph] = (await rpc('graph/list')).workflows
    const open = (view) => rpc('graph/load', { name: graph.name, sourceKey: graph.sourceKey, view })
    const progress = await open('progress')
    assert.deepEqual(ids(progress.document.nodes.filter((n) => n.type === 'wfNode')), ['1.4'])
    const { document } = await open('definition')
    assert.deepEqual(ids(document.nodes.filter((n) => n.type === 'wfNode')), Object.keys(titles))
    assert.equal(document.nodes.find((n) => n.id === '1.5').data.label, '1.5 Backup database')
    assert.equal(document.nodes.find((n) => n.id === '1.5').data.taskPreset, undefined)
    assert.ok(!document.edges.some((e) => e.source === '1.1' && e.target === 'task-prd'))
    assert.ok(!document.edges.some((e) => e.source === '2.2' && e.target === 'task-review'))
    calls.push({ tool: 'exec', command: 'specrune context --mode phase --step 1.5', at: 200 })
    const confirmed = await ring()
    assert.deepEqual(ids(confirmed.visits), ['1.4', '1.5'])
    assert.deepEqual(ids(confirmed.steps.filter((s) => s.recorded)), ['1.4', '1.5'])
    assert.equal(confirmed.steps[1].inferred, false)
  }))

test('implicit commands and file writes cannot execute custom steps with matching numbers', () =>
  fixture(async ({ root, context, request, rpc, restart }) => {
    const ref = '.specrune/tasks/archive/2026-12/sample'
    const folder = join(root, ref)
    mkdirSync(folder, { recursive: true })
    writeFileSync(join(folder, 'task.json'), JSON.stringify({ title: 'Test', status: 'completed' }))
    const headings = [
      '1.0发布准备',
      '1.1发布页面',
      '1.2',
      '1.3推送生产',
      '1.4备份数据库',
      '2.2更新说明',
      '3.3推送版本',
      '3.4 Finish',
    ]
    writeFileSync(
      join(root, '.specrune', 'workflow.md'),
      headings.map((s) => '#### ' + s).join('\n'),
    )
    const stat = statSync(folder, { bigint: true })
    const generation = [stat.dev, stat.ino, stat.birthtimeNs].join(':')
    const calls = [
      { tool: 'exec', command: 'specrune task start sample', at: 100 },
      { tool: 'write', path: ref + '/prd.md', at: 110 },
      { tool: 'exec', command: 'specrune task add-context sample implement guide.md', at: 120 },
      { tool: 'write', path: ref + '/review.md', at: 130 },
      { tool: 'specrune_research', at: 140 },
      { tool: 'skill', skill: 'specrune-review', at: 150 },
      { tool: 'exec', command: 'git commit -m change', at: 160 },
    ]
    const row = (host, data) => ({
      id: 'external:' + host + '_fixture',
      cwd: root,
      host,
      task: 'sample',
      external: { ref, generation, scoped: true, ...data },
    })
    const ring = () =>
      request({ method: 'launcher', args: { ref, generation, ring: true, live: false } })
    const runs = async () => (await rpc('run/list', { all: true })).instances
    context.sessions = [row('codex', { calls, steps: [{ id: '1.0', via: 'main', signal: true }] })]
    const entry = (await rpc('graph/list')).workflows.find((g) => g.sourceRef === ref)
    const graph = () =>
      rpc('graph/load', { name: entry.name, sourceKey: entry.sourceKey, view: 'progress' })
    const initial = await ring()
    assert.deepEqual(initial.visits, [])
    assert.ok(initial.steps.every((s) => !s.recorded && s.status === 'pending'))
    assert.ok(!(await graph()).document.nodes.some((n) => n.id === '1.4'))
    assert.deepEqual(await runs(), [])
    for (const host of ['pi', 'opencode']) {
      context.sessions = [row(host, { steps: [{ id: '1.4', at: 175, via: 'main', signal: true }] })]
      assert.deepEqual((await ring()).visits, [])
      assert.deepEqual(await runs(), [])
    }
    // A separately verified card cannot lend its identity to an unrelated skill or command.
    context.sessions = [
      row('dsh', {
        calls,
        projection: {
          savedAt: 170,
          steps: [
            { id: '1.3', via: 'main' },
            { id: '2.2', via: 'main' },
          ],
        },
      }),
    ]
    const snapshot = await ring()
    assert.deepEqual(ids(snapshot.steps.filter((step) => step.recorded)), ['1.3', '2.2'])
    assert.deepEqual(snapshot.visits, [])
    // An actual numbered phase must survive the earlier command and keep its own timestamp.
    calls.push({ tool: 'exec', command: 'specrune context --mode phase --step 1.4', at: 180 })
    context.sessions = [
      row('codex', { calls }),
      row('pi', { steps: [{ id: '1.3', at: 170, via: 'main' }] }),
    ]
    for (const reload of [false, true]) {
      if (reload) await restart()
      const current = await ring()
      assert.deepEqual(
        current.visits.map((s) => [s.id, s.at]),
        [
          ['1.3', 170],
          ['1.4', 180],
        ],
      )
      const [summary] = await runs()
      const instance = await rpc('run/load', { id: summary.id })
      assert.equal(summary.done, 2)
      assert.equal(instance.state.nodes['1.4'].finishedAt, new Date(180).toISOString())
      assert.equal(instance.state.nodes['1.3'].finishedAt, new Date(170).toISOString())
      assert.equal(
        (await graph()).document.nodes.find((n) => n.id === '1.4').data.label,
        '1.4 备份数据库',
      )
    }
  }))
