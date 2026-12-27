import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { clientSessions } from '../../sessions'
import { canvasSessions, waitingLabel, type Bound } from './execution'
import { Compose, filterThreads, sameDestination, Sessions, threads } from './Sessions'
import { Decision } from './Decisions'
import { RecordReader } from './Records'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))

const task = {
  id: 'review',
  generation: 'a',
  ref: '.specrune/tasks/review',
  title: '复核',
  archived: false,
  status: 'in_progress',
  active: true,
  updated: 0,
}
const run = {
  workspace: '/project',
  task: task.id,
  generation: task.generation,
  name: '交付',
  id: 'run-1',
  started: 1,
  updated: 2,
  index: 1,
  status: 'finished' as const,
  steps: [
    {
      host: 'dsh' as const,
      role: 'research' as const,
      name: '分析',
      status: 'finished',
      session: 'dsh-a',
    },
    {
      host: 'codex' as const,
      role: 'check' as const,
      name: '校验',
      status: 'finished',
      session: 'codex-b',
    },
  ],
}
it('offers separate sessions per step and retains only the most recent owner after a resume', () => {
  const next = { ...run, id: 'run-2', updated: 4, index: 0, steps: [run.steps[0]] }
  const recent = canvasSessions(run.workspace, [run, next], [task])
  expect(clientSessions(recent).map((s) => [s.run.id, s.index, s.session])).toEqual([
    ['run-2', 0, 'dsh-a'],
    ['run-1', 1, 'codex-b'],
  ])
  const bound: Bound = {
    host: 'dsh',
    session: 'dsh-a',
    task: task.id,
    generation: task.generation,
    title: task.title,
  }
  const other = { ...bound, session: 'external' }
  expect(threads(recent, [bound, other]).map((s) => s.from)).toEqual([
    { report: 'run-2', stage: 0 },
    { report: 'run-1', stage: 1 },
    { external: other },
  ])
})
it('does not reuse old project or task identities in the workflow picker', () => {
  expect(canvasSessions('/other', [run], [task])).toHaveLength(0)
  expect(
    canvasSessions(run.workspace, [run], [{ ...task, generation: 'replacement' }]),
  ).toHaveLength(0)
  expect(canvasSessions(run.workspace, [run], [{ ...task, archived: true }])).toHaveLength(0)
})

it('keeps distinct four-client sessions without shadowing the original canvas choice', () => {
  const hosts = ['codex', 'dsh', 'opencode', 'pi'] as const
  const steps = hosts.map((host) => ({ ...run.steps[0], host, session: 'same' }))
  const runs = canvasSessions(run.workspace, [{ ...run, index: 3, steps }], [task])
  const rows = threads(runs, [], [task])
  expect(rows.map((s) => s.host)).toEqual(['pi', 'opencode', 'dsh', 'codex'])
  expect(clientSessions(runs).map((s) => s.host)).toEqual(['dsh'])
  expect(filterThreads(rows, '', 'pi')).toEqual({
    counts: { all: 4, pi: 1, opencode: 1, dsh: 1, codex: 1 },
    rows: [rows[0]],
  })
  const html = renderToStaticMarkup(
    <Sessions
      root={run.workspace}
      runs={runs}
      tasks={[task]}
      busy={false}
      resume={vi.fn()}
      openRun={vi.fn()}
      choose={vi.fn()}
      manage={vi.fn()}
    />,
  )
  expect(html.match(/会话托管/g)).toHaveLength(2)
  expect(html).toContain('OpenCode')
  expect(html).toContain('Pi')
})

it.each([
  ['opencode', 'OpenCode'],
  ['pi', 'Pi'],
] as const)('confirms the existing %s session without changing the target', (host, name) => {
  const existing: Bound = {
    host,
    session: 'original',
    task: task.id,
    generation: task.generation,
    title: task.title,
  }
  const [row] = threads([], [existing], [task])
  expect(row.from).toEqual({ external: existing })
  const html = renderToStaticMarkup(<Compose thread={row} resume={vi.fn()} close={vi.fn()} />)
  expect(html).toContain(name)
  expect(html).toContain('接管已有会话')
  expect(html).toContain('向原会话追加一轮')
  const blocked = threads([], [{ ...existing, unavailable: '会话正在运行' }], [task])[0]
  expect(blocked.unavailable).toBe('会话正在运行')
  expect(
    threads(
      [],
      [
        { ...existing, task: '' },
        { ...existing, generation: '' },
      ],
      [task],
    ),
  ).toEqual([])
})
it('keeps equal client IDs separate and keeps original indexes for partially valid runs', () => {
  const duplicate = {
    ...run,
    steps: run.steps.map((step) => ({ ...step, session: 'same' })),
  }
  const runs = canvasSessions(run.workspace, [duplicate], [task])
  expect(threads(runs, []).map((row) => [row.host, row.from])).toEqual([
    ['codex', { report: run.id, stage: 1 }],
    ['dsh', { report: run.id, stage: 0 }],
  ])
  // The canvas still resolves a bare ID to a single destination.
  expect(clientSessions(runs)).toHaveLength(1)
  const partial = {
    ...run,
    steps: [{ ...run.steps[0], session: undefined }, run.steps[1]],
  }
  const valid = threads(canvasSessions(run.workspace, [partial], [task]), [], [task])
  expect(valid.map((row) => row.from)).toEqual([{ report: run.id, stage: 1 }])
  expect(valid[0].title).toContain('第 2 步 校验')
})
it('prefers a current binding when a client was rebound or its task was recreated', () => {
  const runs = canvasSessions(run.workspace, [run], [task])
  const [old] = threads(runs, [], [task])
  for (const id of [task.id, 'new-task']) {
    const next = {
      ...task,
      id,
      title: '核对新版',
      generation: 'next',
      ref: '.specrune/tasks/' + id,
    }
    const binding: Bound = {
      host: old.host,
      session: old.session,
      generation: next.generation,
      task: next.id,
      title: next.title,
      updated: 1234,
    }
    const all = threads(runs, [binding], [task, next])
    const matches = all.filter((row) => row.session === old.session)
    expect(matches).toHaveLength(1)
    expect(matches[0]).toMatchObject({ from: { external: binding }, taskRef: next.ref })
    expect(sameDestination(matches[0], old)).toBe(false)
    expect(sameDestination(matches[0], { ...matches[0], generation: 'changed' })).toBe(false)
    expect(sameDestination(old, { ...old, from: { report: run.id, stage: 0 } })).toBe(false)
    expect(sameDestination(old, { ...old, host: 'dsh' })).toBe(false)
  }
})
it('keeps a verified local report viewable and prevents sending when the target is unavailable', () => {
  const runs = canvasSessions(run.workspace, [run], [task])
  const binding: Bound = {
    host: 'codex',
    session: 'codex-b',
    task: task.id,
    generation: task.generation,
    title: task.title,
    unavailable: '请先填写拆分说明',
  }
  const [blocked] = threads(runs, [binding], [task])
  expect(blocked.from).toEqual({ report: run.id, stage: 1 })
  expect(blocked.unavailable).toBe(binding.unavailable)
  const html = renderToStaticMarkup(<Compose thread={blocked} resume={vi.fn()} close={vi.fn()} />)
  expect(html).toContain('请先填写拆分说明')
  expect(html).toContain('沿用原步骤的模型设置')
  expect(html).toContain('第 2 步 校验')
  expect(html).toContain('复核 · review')
  expect(html).toContain('只在这个会话追加一轮')
  const changed = threads([], [binding], [{ ...task, generation: 'new' }])[0]
  expect(changed.taskRef).toBeUndefined()
  expect(changed.unavailable).toBeTruthy()
})
it('scopes sessions by task identity and labels source, time and busy state', () => {
  const other = { ...task, id: 'another', generation: 'new', title: '另一任务' }
  const tasks = [task, other]
  const scoped = { ...run, steps: [{ ...run.steps[0], endedAt: 1700000000000 }] }
  const runs = canvasSessions(
    run.workspace,
    [
      scoped,
      { ...run, id: 'other', task: other.id, generation: other.generation, steps: [run.steps[1]] },
    ],
    tasks,
  )
  const props = {
    root: run.workspace,
    runs,
    tasks,
    busy: true,
    resume: vi.fn(),
    openRun: vi.fn(),
    openTask: vi.fn(),
    choose: vi.fn(),
  }
  const html = renderToStaticMarkup(<Sessions {...props} taskFilter={task} />)
  expect(html).toContain('复核 · review')
  expect(html).toContain('查看全部会话')
  expect(html).toContain('本机运行')
  expect(html).toContain('步骤结束')
  expect(html).toContain('当前执行结束后')
  expect(html).not.toContain('codex-b')
  expect(html).not.toContain(other.title)
  expect(filterThreads(threads(runs, [], tasks), '复核', 'all').rows.map((s) => s.task)).toEqual([
    task.id,
  ])
  const stale = renderToStaticMarkup(
    <Sessions {...props} taskFilter={{ ...task, generation: 'old' }} />,
  )
  expect(stale).toContain('任务已变更或结束')
  expect(stale).not.toContain('dsh-a')
})
it('keeps the client approval separate from manual handoff and escapes tool descriptions', () => {
  const props = { root: '/project', id: 'run-1', host: 'codex' as const }
  const approval = { id: 'pending', kind: 'approval' as const, message: '<script>command</script>' }
  const html = renderToStaticMarkup(<Decision {...props} question={approval} />)
  expect(waitingLabel(approval)).toBe('等待审批')
  expect(html).toContain('允许一次')
  expect(html).toContain('拒绝')
  expect(html).toContain('&lt;script&gt;command&lt;/script&gt;')
  expect(html).not.toContain('交给下一步')
  const handoff = renderToStaticMarkup(
    <Decision {...props} question={{ ...approval, kind: 'handoff' }} />,
  )
  expect(handoff).toContain('交给下一步')
  expect(handoff).not.toContain('允许一次')
})
it('shows the actual client of the pending step even when the first step ran elsewhere', () => {
  const html = renderToStaticMarkup(
    <RecordReader
      root="/project"
      openInstance={vi.fn()}
      notify={vi.fn()}
      entry={{ ...run, host: 'dsh' }}
      run={{
        ...run,
        state: 'waiting',
        output: '',
        question: { id: 'pending', kind: 'approval', message: 'test' },
      }}
    />,
  )
  expect(html).toContain('Codex 请求审批')
  expect(html).toContain('停止执行')
  expect(html).toContain('接力步骤')
  expect(html).not.toContain('继续会话')
})

it('narrows both thread origins by client and searches across task, title, and ID', () => {
  const external: Bound = {
    host: 'codex',
    session: 'long-thread-9a31',
    task: task.id,
    generation: task.generation,
    title: '外部复核',
  }
  const all = threads(canvasSessions(run.workspace, [run], [task]), [external])
  expect(filterThreads(all, '  ReVIEW ', 'dsh')).toEqual({
    counts: { all: 3, codex: 2, dsh: 1, opencode: 0, pi: 0 },
    rows: [all[1]],
  })
  expect(filterThreads(all, '复核  9A3', 'all').rows).toEqual([all[2]])
  expect(filterThreads(all, 'DSH 分析', 'codex').rows).toEqual([])
  expect(filterThreads(all, '', 'all').rows).toEqual(all)
})
it('shows recent and bound session controls and the complete destination in the confirmation sheet', () => {
  const props = {
    root: run.workspace,
    runs: canvasSessions(run.workspace, [run], [task]),
    busy: false,
    resume: vi.fn(),
    openRun: vi.fn(),
    choose: vi.fn(),
  }
  const page = renderToStaticMarkup(<Sessions {...props} />)
  expect(page).toContain('按客户端筛选')
  expect(page.match(/aria-label="复制会话 ID"/g)).toHaveLength(2)
  expect(page.match(/查看记录/g)).toHaveLength(2)
  expect(page.match(/继续会话/g)).toHaveLength(2)
  const external: Bound = {
    host: 'codex',
    task: task.id,
    generation: task.generation,
    title: '校验',
    session: 'external-' + 'a'.repeat(128),
    updated: 1700000000000,
  }
  const dialog = renderToStaticMarkup(
    <Compose thread={threads([], [external])[0]} resume={props.resume} close={vi.fn()} />,
  )
  expect(dialog).toContain('接管已有会话')
  expect(dialog).toContain('外部绑定')
  expect(dialog).toContain('最近活动')
  expect(dialog).toContain('使用当前 Codex 的模型设置')
  expect(dialog).toContain('SpecRune · review')
  expect(dialog).toContain('请先在原客户端结束当前轮次')
  expect(dialog).toContain(external.session)
  expect(dialog).toContain('发送到原会话')
})
