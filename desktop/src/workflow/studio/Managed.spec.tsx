import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { canvasSessions, type Bound, type LiveRun } from './execution'
import { candidates, canManage, roles, sessionKey } from './ManagedPlan'
import { ManagedDialog } from './ManagedDialog'
import { RecordReader } from './Records'
import { threads } from './Sessions'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))

const task = {
  id: 'task',
  title: '项目工作台',
  generation: 'first',
  ref: '.specrune/tasks/task',
  archived: false,
  status: 'in_progress',
  active: true,
  updated: 0,
}
const origin: Bound = {
  host: 'codex',
  session: 'a',
  task: task.id,
  generation: task.generation,
  title: '原会话',
}
const root = '/project'
const entry = {
  id: 'report',
  name: '接力',
  host: 'dsh' as const,
  status: 'finished' as const,
  started: 1,
  updated: 2,
}
const runs = canvasSessions(
  root,
  [
    {
      ...entry,
      workspace: root,
      task: task.id,
      generation: task.generation,
      index: 0,
      steps: [{ host: 'dsh', session: 'b', name: '实现', status: 'finished' }],
    },
  ],
  [task],
)
const rows = candidates(threads(runs, [origin, { ...origin, session: 'c' }], [task]), task)

it('keeps the original thread for implementation by default and opens a separate reviewer', () => {
  expect(roles(rows, 'codex:a', '', '').plan).toEqual({
    origin: { host: 'codex', session: 'a' },
    implement: { host: 'codex', session: 'a' },
    review: { host: 'dsh' },
  })
  expect(roles(rows, 'dsh:b', '', '').plan?.review).toEqual({ host: 'codex' })
  expect(roles(rows, 'codex:a', 'new:codex', 'new:codex').plan?.review).toEqual({ host: 'codex' })
})

it('accepts three existing sessions but cannot review an implementation or original in place', () => {
  const setup = roles(rows, 'codex:a', 'dsh:b', 'codex:c')
  expect(setup.plan).toEqual({
    origin: { host: 'codex', session: 'a' },
    implement: { host: 'dsh', session: 'b' },
    review: { host: 'codex', session: 'c' },
  })
  expect(setup.reviewers.map((s) => s.session)).toEqual(['c'])
  for (const key of ['codex:a', 'dsh:b', 'codex:missing'])
    expect(roles(rows, 'codex:a', 'dsh:b', key).plan).toBeUndefined()
  expect(roles(rows, 'new:dsh', 'dsh:b', 'codex:c').plan).toBeUndefined()
  expect(roles(rows, 'codex:a', 'dsh:missing', 'codex:c').plan).toBeUndefined()
})

it('keeps relay-only clients out of automated management even for a matching existing session', () => {
  const extra = threads(
    [],
    [
      { ...origin, host: 'opencode' },
      { ...origin, host: 'pi' },
    ],
    [task],
  )
  expect(candidates(extra, task)).toEqual([])
  expect(roles(extra, 'opencode:a', '', '').plan).toBeUndefined()
  expect(roles([...rows, ...extra], 'codex:a', 'pi:a', '').plan).toBeUndefined()
  expect(roles([...rows, ...extra], 'codex:a', '', 'opencode:a').plan).toBeUndefined()
})

it('excludes stale, unavailable, and rebound conversations even if a local report remains', () => {
  expect(
    roles([{ ...rows[0], unavailable: '已失效' }], sessionKey(rows[0]), '', '').plan,
  ).toBeUndefined()
  const invalid = [
    { ...origin, generation: 'archived' },
    { ...origin, session: 'b', host: 'dsh' as const, task: 'other' },
    { ...origin, session: 'c', unavailable: '会话已移动' },
  ]
  expect(candidates(threads(runs, invalid, [task]), task)).toEqual([])
  expect(candidates(rows, { ...task, generation: 'replacement' })).toEqual([])
  for (const change of [
    { status: 'planning' },
    { archived: true },
    { generation: '' },
    { id: 'a/b' },
  ])
    expect(canManage({ ...task, ...change })).toBe(false)
})

it('leaves the start action disabled after a directory replacement and keeps the original identity', () => {
  const html = renderToStaticMarkup(
    <ManagedDialog
      root={root}
      tasks={[{ ...task, generation: 'replaced' }]}
      initial={{ task }}
      runs={runs}
      busy={false}
      loading={false}
      refreshSessions={vi.fn()}
      start={vi.fn()}
      close={vi.fn()}
    />,
  )
  expect(html).toContain('任务已变更')
  expect(html).toMatch(/<button[^>]*disabled=""[^>]*>开始托管/)
  expect(html).toContain('最多审查 3 轮')
})

it('preserves real permission decisions beside pause and return controls only while active', () => {
  const render = (progress: Partial<LiveRun>) =>
    renderToStaticMarkup(
      <RecordReader
        root={root}
        entry={entry}
        notify={vi.fn()}
        openInstance={vi.fn()}
        run={{
          id: entry.id,
          state: 'waiting',
          managed: true,
          round: 2,
          phase: '复审',
          output: '',
          ...progress,
        }}
      />,
    )
  const pending = render({ question: { id: 'ask', kind: 'approval', message: '需要写入' } })
  expect(pending).toContain('托管 · 第 2 轮 · 复审')
  expect(pending).toContain('DSH 请求审批')
  expect(pending).toContain('本轮后暂停')
  expect(pending).toContain('本轮后交还')
  expect(pending).toContain('立即停止')
  expect(render({ pauseRequested: true })).toContain('取消暂停')
  expect(render({ paused: true })).toContain('继续托管')
  expect(render({ returning: true })).toContain('交还中')
  const history = render({ state: 'finished', summary: '交还完成' })
  expect(history).toContain('交还完成')
  expect(history).not.toContain('本轮后暂停')
  expect(history).not.toContain('立即停止')
})
