import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { copyText } from '../../../../src/client/ui/kit/clipboard'
import { clientNames, relayHosts } from '../../clientHosts'
import { invoke } from '../../shell'
import { RingConsole } from '../ring/RingConsole'
import { previewPlan } from './GoalPlanForm'
import {
  createGoalQuery,
  type GoalFacts,
  type GoalPreview,
  type GoalStatus,
  type GoalView,
} from './GoalQuery'
import { GoalDialog } from './TaskGoal'
import { Tasks } from './Tasks'
import type { TaskRow } from './model'

vi.mock('../../shell', () => ({ invoke: vi.fn() }))
vi.mock('../../../../src/client/ui/kit/clipboard', () => ({ copyText: vi.fn() }))
const native = vi.mocked(invoke)
const copy = vi.mocked(copyText)
const task: TaskRow = {
  id: 'build',
  title: '实现需求',
  ref: '.specrune/tasks/build',
  generation: 'first',
  status: 'in_progress',
  active: false,
  archived: false,
  updated: 1,
}
const target = { root: '/repo', task: task.id, generation: task.generation }
const sessions = relayHosts.map((host, i) => ({ id: 'private-' + host, host, updated: 10400 + i }))
const facts: GoalFacts = { valid: true, problems: [], sessions }
const session = sessions[0].id
const preview: GoalPreview = {
  stamp: 'private-preview',
  branch: 'topic',
  grants: ['implement', 'review', 'fix'],
  rounds: 3,
  writable: ['out file.txt'],
  tests: [],
  context: ['check.mjs'],
  materials: ['.specrune/spec/backend/index.md', task.ref + '/prd.md'],
  criteria: 2,
  deliverables: { AC1: ['out file.txt'], AC2: ['out file.txt'] },
  next: 'implement',
  step: '2.1',
  endpoint: 'review',
  hasAssertion: false,
}
const plan = previewPlan({
  files: 'out file.txt\n',
  tests: '',
  read: 'check.mjs',
  verify: '@checks.json',
  assertion: '',
  repairs: 2,
  commit: false,
  finish: false,
  archive: false,
})
const idle: GoalStatus = { stamp: 'private-status', reason: 'idle' }
const active: GoalStatus = {
  ...idle,
  reason: 'active',
  next: 'review',
  step: '2.2',
  recovery: 'resume',
  rounds: 3,
  requiredFlags: [],
}
const scope = { running: false, taskStatus: task.status }

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('document', Object.assign(new EventTarget(), { hidden: false }))
  native.mockReset()
  copy.mockReset()
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function harness() {
  let view: GoalView | undefined
  const query = createGoalQuery(target, (v) => {
    view = v
  })
  const dispose = query.observe()
  return {
    query,
    dispose,
    get view() {
      return view
    },
    html: ({ running, taskStatus } = scope) =>
      renderToStaticMarkup(
        <GoalDialog
          task={{ ...task, status: taskStatus }}
          view={view!}
          query={query}
          disabled={false}
          running={running}
        />,
      ),
  }
}

it.each([false, true])('shares the same explicit entry in both shells (ring %s)', async (ring) => {
  const page = (row: TaskRow, fresh = true, dialog?: ReturnType<typeof harness>) =>
    renderToStaticMarkup(
      <RingConsole
        enabled={ring}
        page="tasks"
        title="任务"
        rootName="repo"
        host="codex"
        tools={[]}
        busy={false}
        running={false}
        navigate={vi.fn()}
      >
        <Tasks
          root={target.root}
          tasks={[row]}
          fresh={fresh}
          linked={undefined}
          follow={vi.fn()}
          link={vi.fn()}
          choose={vi.fn()}
          relay={vi.fn()}
          busy={false}
        />
        {dialog && (
          <GoalDialog task={row} view={dialog.view!} query={dialog.query} disabled={!fresh} />
        )}
      </RingConsole>,
    )
  const normal = page(task)
  expect(normal.includes('data-ring-console="tasks"')).toBe(ring)
  expect(normal).toContain('依赖与 Goal')
  for (const label of ['查看任务流', '任务文档', '多端接力', '关联到画布'])
    expect(normal).toContain(label)
  expect(page(task, false)).toContain('disabled="" aria-haspopup="dialog"')
  expect(page({ ...task, generation: '' })).toContain('disabled="" aria-haspopup="dialog"')
  expect(page({ ...task, archived: true })).not.toContain('依赖与 Goal')
  expect(native).not.toHaveBeenCalled()
  const h = await selected(preview)
  expect(page(task, true, h)).toContain('在终端启动')
  expect(page(task, false, h)).not.toMatch(/在终端启动|复制命令/)
  native.mockResolvedValueOnce(active)
  await h.query.status()
  for (const action of ['在终端恢复', '复制命令', '停止共享 Goal'])
    expect(page(task, true, h)).toContain(action)
  expect(native.mock.calls.every(([cmd]) => cmd === 'studio_goal')).toBe(true)
  h.dispose()
})

it('separates validated materials, waiting tasks, warnings and preview eligibility', async () => {
  const h = harness()
  const waiting = { ref: task.id, title: task.title, status: 'in_progress', waitingOn: ['prepare'] }
  const parent = {
    parent: 'project',
    ready: [{ ref: 'prepare', title: '准备', status: 'planning' }],
    blocked: [waiting],
    warnings: ['核对任务关系'],
  }
  native.mockResolvedValueOnce({ ...facts, parent, block: '前置任务未完成' })
  await h.query.refresh()
  expect(native).toHaveBeenCalledExactlyOnceWith('studio_goal', { ...target, op: 'facts' })
  for (const label of [
    '材料检查通过',
    '依赖就绪 1 项',
    '等待前置 1 项',
    '规划中',
    '等待 prepare',
    '核对任务关系',
    '前置任务未完成',
  ]) {
    expect(h.html()).toContain(label)
  }
  h.query.select(session)
  expect(h.html()).not.toContain('生成预览')
  await h.query.preview(plan)
  expect(native).toHaveBeenCalledTimes(1)
  native.mockResolvedValueOnce(idle)
  await h.query.status()
  expect(h.html()).toContain('未启动')
  native.mockResolvedValueOnce({
    ...facts,
    parent: { ...parent, ready: [{ ...waiting, waitingOn: undefined }], blocked: [], warnings: [] },
  })
  await h.query.refresh()
  expect(h.html()).toContain('已阻塞 0 项')
  expect(h.html()).not.toMatch(/前置任务未完成|等待 prepare|未启动/)
  expect(h.view?.session).toBeUndefined()
  h.dispose()
})

it.each([{ waitingOn: [] }, {}])(
  'does not invent a prerequisite when a closed parent blocks a child (%j)',
  async (fields) => {
    const h = harness()
    const warning = '父任务 project 已是 completed，没有可开工的子任务'
    const child = { ref: task.id, title: task.title, status: task.status, ...fields }
    const parent = { parent: 'project', ready: [], blocked: [child], warnings: [warning] }
    native.mockResolvedValueOnce({ ...facts, parent, block: '任务依赖尚未就绪' })
    await h.query.refresh()
    const result = h.html()
    expect(result).not.toMatch(/等待前置 1 项|等待 前置任务/)
    expect(result).toContain('已阻塞 1 项')
    expect(result).toContain('>已阻塞</span>')
    expect(result).toContain(warning)
    const waiting = { ref: 'publish', title: '发布', status: 'planning', waitingOn: [task.id] }
    native.mockResolvedValueOnce({ ...facts, parent: { ...parent, blocked: [child, waiting] } })
    await h.query.refresh()
    expect(h.html()).toContain('已阻塞 2 项（其中等待前置 1 项）')
    expect(h.html()).toContain('等待 build')
    h.dispose()
  },
)

it.each(relayHosts)(
  'requires an explicit %s selection and never exposes private handles',
  async (host) => {
    const h = harness()
    const selected = sessions.find((s) => s.host === host)!.id
    native.mockResolvedValueOnce(facts).mockResolvedValueOnce(idle).mockResolvedValueOnce(preview)
    await h.query.refresh()
    expect(h.html()).toContain(clientNames[host])
    expect(h.html()).toContain('每步使用新会话')
    expect(h.html()).toContain('桌面托管')
    expect(h.html()).toContain('disabled="">查询状态')
    await h.query.status()
    h.query.select('forged')
    await h.query.preview(plan)
    h.query.select(selected)
    await vi.advanceTimersByTimeAsync(18000)
    expect(native).toHaveBeenCalledTimes(1)
    expect(h.html()).toContain('不执行验证')
    expect(h.html()).toContain('disabled="">生成预览')
    await h.query.status()
    expect(native).toHaveBeenLastCalledWith('studio_goal', {
      ...target,
      op: 'status',
      session: selected,
    })
    expect(h.html()).toContain('未启动')
    expect(h.html()).not.toContain('private-')
    await h.query.preview(plan)
    expect(native).toHaveBeenLastCalledWith('studio_goal', {
      ...target,
      op: 'preview',
      session: selected,
      plan,
    })
    const result = h.html()
    for (const label of [
      '独立复审 · 最多复审 3 轮',
      '授权终点',
      '尚未授权',
      '2 项',
      'AC1 必交文件',
      'AC2 必交文件',
      'out file.txt',
      'check.mjs',
      'backend/index.md',
    ]) {
      expect(result).toContain(label)
    }
    expect(result).not.toMatch(/private-|未启动|开始执行|恢复运行|接管会话/)
    native.mockResolvedValueOnce(true)
    h.query.edit()
    expect(native).toHaveBeenLastCalledWith('studio_goal_release', {
      ...target,
      session: selected,
      stamp: preview.stamp,
    })
    expect(h.html()).not.toContain('授权终点')
    await vi.advanceTimersByTimeAsync(18000)
    expect(native).toHaveBeenCalledTimes(4)
    h.dispose()
  },
)

it('preserves individual path lines and keeps commit independent from finish and archive', () => {
  expect(
    previewPlan({
      files: 'one item.ts\r\ntwo.ts\n\n',
      tests: 'case.ts',
      read: 'input.ts',
      verify: '["node","a b.js"]',
      assertion: 'fail',
      repairs: 0,
      commit: true,
      finish: false,
      archive: true,
    }),
  ).toEqual({
    files: ['one item.ts', 'two.ts'],
    tests: ['case.ts'],
    read: ['input.ts'],
    verify: '["node","a b.js"]',
    assertion: 'fail',
    repairs: 0,
    commit: true,
    finish: false,
    archive: false,
  })
})

it('separates TDD writes from implementation files and presents the chosen endpoint', async () => {
  const h = harness()
  const tests = ['tests/feature.test.ts']
  const tdd = {
    ...preview,
    writable: [...preview.writable, ...tests],
    tests,
    grants: ['test', ...preview.grants, 'finish', 'archive'],
    endpoint: 'archive',
    next: 'test',
    hasAssertion: true,
    deliverables: { AC2: tests, AC1: preview.writable },
  }
  native.mockResolvedValueOnce(facts).mockResolvedValueOnce(tdd)
  await h.query.refresh()
  h.query.select(session)
  await h.query.preview({ ...plan, tests, finish: true, archive: true })
  const result = h.html()
  expect(result).toContain('归档 · 最多复审 3 轮')
  expect(result).toContain('2.1 · 编写测试')
  expect(result).toContain(
    '实现与回修可写</dt><dd><ul><li><code>out file.txt</code></li></ul></dd>',
  )
  expect(result).toContain('仅测试步骤可写</dt><dd><ul><li><code>tests/feature.test.ts')
  expect(result.indexOf('AC1 必交文件')).toBeLessThan(result.indexOf('AC2 必交文件'))
  h.dispose()
})

it('reports only observed rounds, recovery and endpoint evidence without inferring permission', async () => {
  const h = harness()
  native.mockResolvedValueOnce(facts)
  await h.query.refresh()
  h.query.select(session)
  async function show(status: GoalStatus) {
    native.mockResolvedValueOnce(status)
    await h.query.status()
    return h.html()
  }
  const active = {
    stamp: idle.stamp,
    reason: 'active' as const,
    next: 'review',
    step: '2.2',
    rounds: 50,
  }
  const pending = await show({ ...active, pending: 'review', recovery: 'reconcile' })
  expect(pending).toContain('待核查 · 2.2 独立复审')
  expect(pending).toContain('不要重复执行')
  expect(pending).not.toMatch(/复审结论|上次已确认/)
  const retry = await show({
    ...active,
    completed: 'implement',
    recovery: 'retry-checks',
    missingChecks: ['AC1'],
    requiredFlags: ['--verify'],
  })
  for (const label of [
    '上次已确认 · 实现',
    '上限 50 轮',
    '下一步 · 2.2 独立复审',
    '连续验证通过两次',
    'AC1',
    '--verify',
  ]) {
    expect(retry).toContain(label)
  }
  const recheck = await show({
    ...active,
    round: 1,
    completed: 'review',
    next: 'finish',
    step: '3.4',
    rechecked: false,
    recovery: 'recheck',
  })
  expect(recheck).toContain('恢复复验 · 未通过')
  expect(recheck).not.toContain('复审结论')
  const done = await show({
    stamp: idle.stamp,
    reason: 'done',
    round: 1,
    next: 'done',
    completed: 'review',
    verdict: 'green',
  })
  expect(done).toContain('本次授权已结束')
  expect(done).toContain('复审结论 · 通过')
  expect(done).not.toMatch(/下一步|恢复建议/)
  expect(await show({ ...idle, reason: 'changed' })).toContain('原绑定或计划已变化')
  expect(await show({ ...idle, reason: 'revoked', pending: 'commit' })).toContain('已撤销授权')
  h.dispose()
})

it('rechecks only the bound identity and retires the result when that check fails', async () => {
  const h = harness()
  native
    .mockResolvedValueOnce(facts)
    .mockResolvedValueOnce(preview)
    .mockResolvedValueOnce(true)
    .mockResolvedValueOnce(false)
  await h.query.refresh()
  h.query.select(session)
  await h.query.preview(plan)
  await vi.advanceTimersByTimeAsync(5000)
  expect(native).toHaveBeenLastCalledWith('studio_goal', { ...target, op: 'current', session })
  expect(h.view?.preview).toBe(preview)
  await vi.advanceTimersByTimeAsync(20000)
  expect(h.html()).toContain('已过期')
  expect(h.view?.facts).toBeUndefined()
  expect(h.view?.preview).toBeUndefined()
  expect(native).toHaveBeenCalledTimes(4)
  h.dispose()
})

it('does not overlap identity checks and hides the result on a verification timeout', async () => {
  const h = harness()
  let done!: (ok: boolean) => void
  native
    .mockResolvedValueOnce(facts)
    .mockResolvedValueOnce(idle)
    .mockReturnValueOnce(new Promise<boolean>((resolve) => (done = resolve)))
  await h.query.refresh()
  h.query.select(session)
  await h.query.status()
  await vi.advanceTimersByTimeAsync(25001)
  expect(h.html()).toContain('已过期')
  expect(h.view?.session).toBeUndefined()
  done(true)
  await vi.advanceTimersByTimeAsync(15000)
  expect(h.view?.status).toBeUndefined()
  expect(native).toHaveBeenCalledTimes(3)
  h.dispose()
})

it('rechecks the selection once after an error without rerunning a preview', async () => {
  const h = harness()
  native
    .mockResolvedValueOnce(facts)
    .mockRejectedValueOnce(Error('文件有误'))
    .mockResolvedValueOnce(true)
  await h.query.refresh()
  h.query.select(session)
  await h.query.preview(plan)
  await vi.advanceTimersByTimeAsync(15000)
  expect(native).toHaveBeenCalledTimes(3)
  expect(h.view?.session).toBe(session)
  expect(h.html()).toContain('文件有误')
  native.mockRejectedValueOnce(Error('绑定变更')).mockResolvedValueOnce(false)
  await h.query.preview(plan)
  await vi.advanceTimersByTimeAsync(5000)
  expect(h.view?.session).toBeUndefined()
  expect(h.html()).toContain('已过期')
  h.dispose()
})

it('discards responses across edits, session switches, visibility and replacement of the workspace', async () => {
  const h = harness()
  const doc = document as unknown as { hidden: boolean; dispatchEvent(event: Event): boolean }
  function defer() {
    let finish!: (data: unknown) => void
    native.mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve
      }),
    )
    return finish
  }
  native.mockResolvedValueOnce(facts)
  await h.query.refresh()
  h.query.select(session)
  const oldPreview = defer()
  const old = h.query.preview(plan)
  h.query.edit()
  oldPreview(preview)
  await old
  expect(h.view?.preview).toBeUndefined()
  const reply = defer()
  const first = h.query.status()
  h.query.select(sessions[1].id)
  native.mockResolvedValueOnce(idle)
  await h.query.status()
  reply({ ...idle, reason: 'revoked' })
  await first
  expect(h.view?.status).toBe(idle)
  const current = defer()
  await vi.advanceTimersByTimeAsync(5000)
  doc.hidden = true
  doc.dispatchEvent(new Event('visibilitychange'))
  await h.query.refresh()
  expect(h.view?.status).toBeUndefined()
  doc.hidden = false
  doc.dispatchEvent(new Event('visibilitychange'))
  current(true)
  await vi.advanceTimersByTimeAsync(30000)
  expect(native).toHaveBeenCalledTimes(5)
  expect(h.html()).toContain('已过期')
  const late = defer()
  const loading = h.query.refresh()
  h.dispose()
  late(facts)
  await loading
  expect(h.view?.facts).toBeUndefined()
})

it('keeps CLI errors distinct from an idle run and clears invalid replies', async () => {
  const h = harness()
  native.mockResolvedValueOnce({ ...facts, unavailable: '此平台不支持共享 Goal' })
  await h.query.refresh()
  h.query.select(session)
  await h.query.status()
  await h.query.preview(plan)
  expect(native).toHaveBeenCalledTimes(1)
  expect(h.html()).toContain('此平台不支持')
  expect(h.html()).not.toContain('查询状态')
  native
    .mockResolvedValueOnce(facts)
    .mockResolvedValueOnce(idle)
    .mockRejectedValueOnce(Error('CLI 查询失败 TOKEN=private-marker'))
  await h.query.refresh()
  h.query.select(session)
  await h.query.status()
  await h.query.status()
  expect(h.html()).toContain('CLI 查询失败')
  expect(h.html()).toContain('role="alert"')
  expect(h.html()).not.toMatch(/未启动|private-marker/)
  native.mockResolvedValueOnce({ ...preview, deliverables: { AC1: null } })
  await h.query.preview(plan)
  expect(h.html()).toContain('信息无效')
  native.mockResolvedValueOnce({ ...idle, verdict: 'green' })
  await h.query.status()
  expect(h.html()).not.toContain('复审结论')
  native.mockResolvedValueOnce({ ...facts, sessions: [sessions[0], sessions[0]] })
  await h.query.refresh()
  expect(h.html()).toContain('信息无效')
  expect(h.view?.facts).toBeUndefined()
  h.query.close()
  expect(h.view).toBeUndefined()
  h.dispose()
})

async function selected(result: GoalPreview | GoalStatus, selected = session, taskFacts = facts) {
  const h = harness()
  native.mockResolvedValueOnce(taskFacts).mockResolvedValueOnce(result)
  await h.query.refresh()
  h.query.select(selected)
  if ('reason' in result) await h.query.status()
  else await h.query.preview(plan)
  return h
}

it.each(relayHosts)(
  'hands off only the selected %s preview after an explicit click',
  async (host) => {
    const session = sessions.find((s) => s.host === host)!.id
    const h = await selected(preview, session)
    const before = h.html()
    for (const text of [
      '0 次（复审 1 轮）',
      '1 次（复审 2 轮）',
      '2 次（复审 3 轮）',
      '在终端启动',
      '复制命令',
      '默认设置',
      '模型',
      '费用',
      '运行项目代码',
      '亲自输入确认码',
      '5 分钟',
    ])
      expect(before).toContain(text)
    expect(before).not.toMatch(/在终端恢复|停止共享 Goal|private-/)
    expect(native).toHaveBeenCalledTimes(2)
    const from = h.view!
    native.mockResolvedValueOnce({ message: '已请求打开终端，请核对。' })
    const opened = h.query.act(from, 'open', scope)
    expect(h.html()).toContain('正在核对终端交接')
    await Promise.all([
      opened,
      h.query.act(from, 'open', scope),
      h.query.act(h.view!, 'copy', scope),
    ])
    expect(native).toHaveBeenCalledTimes(3)
    expect(native).toHaveBeenLastCalledWith('studio_goal_action', {
      ...target,
      session,
      stamp: preview.stamp,
      op: 'open',
    })
    expect(h.html()).toContain('已请求打开终端')
    expect(h.html()).toContain('复制命令')
    expect(h.html()).not.toMatch(/在终端启动|已授权|运行成功/)
    expect(copy).not.toHaveBeenCalled()
    native.mockResolvedValueOnce({ message: '请核对。', command: 'one-use-command' })
    copy.mockResolvedValueOnce(true)
    await h.query.act(h.view!, 'copy', scope)
    expect(native).toHaveBeenLastCalledWith('studio_goal_action', {
      ...target,
      session,
      stamp: preview.stamp,
      op: 'copy',
    })
    expect(copy).toHaveBeenCalledExactlyOnceWith('one-use-command')
    expect(h.html()).toContain('已复制命令')
    expect(h.html()).toContain('待用命令失效')
    expect(h.html()).not.toMatch(/在终端启动|one-use-command|private-/)
    await h.query.act(h.view!, 'copy', scope)
    expect(native).toHaveBeenCalledTimes(4)
    h.dispose()
  },
)

it('permits an explicit copy fallback after a failed open and expires the manual copy', async () => {
  const h = await selected(preview)
  native.mockResolvedValueOnce({ message: '终端不可用', canCopy: true })
  await h.query.act(h.view!, 'open', scope)
  expect(h.html()).toContain('终端不可用')
  expect(h.html()).not.toContain('在终端启动')
  expect(h.html()).toContain('复制命令')
  expect(copy).not.toHaveBeenCalled()
  native.mockResolvedValueOnce({ message: '请核对。', command: 'manual-only' })
  copy.mockResolvedValueOnce(false)
  await h.query.act(h.view!, 'copy', scope)
  expect(copy).toHaveBeenCalledExactlyOnceWith('manual-only')
  expect(h.view?.handoff?.command).toBe('manual-only')
  expect(h.html()).toContain('请手动复制命令')
  expect(h.html()).toMatch(/<textarea readonly="" aria-label="共享 Goal 一次性命令"/i)
  native.mockResolvedValue(true)
  await vi.advanceTimersByTimeAsync(300000)
  expect(h.html()).toContain('交接已过期')
  expect(h.view?.handoff).toBeUndefined()
  expect(native.mock.calls.filter(([cmd]) => cmd === 'studio_goal_action')).toHaveLength(2)
  h.dispose()
})

it.each([
  { recovery: 'resume' as const, requiredFlags: [], resume: {} },
  { recovery: 'reconcile' as const, pending: 'review', requiredFlags: [], resume: {} },
  {
    recovery: 'retry-checks' as const,
    requiredFlags: ['--verify'],
    resume: { verify: '["node","run.mjs"]' },
  },
  {
    recovery: 'recheck' as const,
    requiredFlags: ['--assertion'],
    next: 'finish',
    step: '3.4',
    rechecked: false,
    resume: { assertion: 'expected' },
  },
  {
    recovery: 'add-assertion' as const,
    requiredFlags: ['--verify', '--assertion'],
    resume: { verify: '["node","run.mjs"]', assertion: 'expected' },
  },
])('resumes $recovery with exactly the requested arguments', async ({ resume, ...fields }) => {
  const h = await selected({ ...active, ...fields })
  const visible = h.html()
  expect(visible).toContain('在终端恢复')
  expect(visible.includes('原验证命令与参数')).toBe('verify' in resume)
  expect(visible.includes('新的复审总上限')).toBe(false)
  if ('verify' in resume) {
    h.query.editResume({ verify: '@profile.json' })
    await h.query.act(h.view!, 'copy', scope)
    expect(native).toHaveBeenCalledTimes(2)
  }
  h.query.editResume({ verify: '["node","run.mjs"]', assertion: 'expected', rounds: '15' })
  expect(native).toHaveBeenCalledTimes(2)
  native.mockResolvedValueOnce({ message: '请在终端确认。' })
  await h.query.act(h.view!, 'open', scope)
  expect(native).toHaveBeenLastCalledWith('studio_goal_action', {
    ...target,
    session,
    stamp: active.stamp,
    op: 'open',
    resume,
  })
  native.mockResolvedValueOnce(true)
  h.query.editResume({ verify: 'changed' })
  expect(native).toHaveBeenLastCalledWith('studio_goal_release', {
    ...target,
    session,
    stamp: active.stamp,
  })
  expect(h.view?.status).toBeUndefined()
  expect(h.html()).toContain('重新查询状态')
  h.dispose()
})

it('requires a deliberate, larger round limit and never extends it on its own', async () => {
  const h = await selected({
    ...active,
    next: 'fix',
    step: '2.3',
    round: 3,
    recovery: 'extend-rounds',
    requiredFlags: ['--rounds'],
  })
  expect(h.html()).toContain('新的复审总上限（高于 3 轮，最多 50 轮）')
  await h.query.act(h.view!, 'open', scope)
  for (const rounds of ['', '3', '2', '3.5', '4e1', '51']) {
    h.query.editResume({ rounds })
    await h.query.act(h.view!, 'open', scope)
  }
  expect(native).toHaveBeenCalledTimes(2)
  h.query.editResume({ rounds: '50' })
  native.mockResolvedValueOnce({ message: '请在终端确认。', command: 'copy-only' })
  copy.mockResolvedValueOnce(true)
  await h.query.act(h.view!, 'copy', scope)
  expect(native).toHaveBeenLastCalledWith('studio_goal_action', {
    ...target,
    session,
    stamp: active.stamp,
    op: 'copy',
    resume: { rounds: 50 },
  })
  h.dispose()
})

it('allows inspection and stopping only the current active run when resumption is unsafe', async () => {
  const h = await selected({ ...active, actionBlock: '未找到宿主' })
  expect(h.html()).toContain('未找到宿主')
  expect(h.html()).toContain('停止共享 Goal')
  native.mockResolvedValueOnce({
    ...active,
    actionBlock: '正在运行',
    stopBlock: '由另一个会话持有',
  })
  await h.query.status()
  expect(h.html()).toContain('由另一个会话持有')
  expect(h.html()).not.toMatch(/在终端恢复|复制命令|停止共享 Goal/)
  await h.query.act(h.view!, 'cancel', scope)
  for (const fields of [
    { requiredFlags: undefined },
    { rounds: undefined },
    { incompatible: true },
    { recovery: 'inspect' },
    { requiredFlags: ['--extra'] },
    { recovery: 'extend-rounds', rounds: 50, requiredFlags: ['--rounds'] },
    { pending: 'review' },
  ]) {
    native.mockResolvedValueOnce({ ...active, ...fields })
    await h.query.status()
    expect(h.html()).not.toMatch(/在终端恢复|复制命令/)
    expect(h.html()).toContain('停止共享 Goal')
    await h.query.act(h.view!, 'open', scope)
    await h.query.act(h.view!, 'copy', scope)
  }
  expect(native.mock.calls.every(([cmd]) => cmd === 'studio_goal')).toBe(true)
  const from = h.view!
  native.mockResolvedValueOnce({ message: '未停止，保留现场。' })
  await h.query.act(from, 'cancel', scope)
  expect(native).toHaveBeenLastCalledWith('studio_goal_action', {
    ...target,
    session,
    stamp: active.stamp,
    op: 'cancel',
  })
  expect(h.html()).toContain('未停止，保留现场')
  expect(h.html()).not.toContain('停止共享 Goal')
  await h.query.act(from, 'cancel', scope)
  for (const reason of ['done', 'idle', 'changed', 'revoked']) {
    native.mockResolvedValueOnce({ ...idle, reason })
    await h.query.status()
    expect(h.html()).not.toMatch(/在终端恢复|复制命令|停止共享 Goal/)
    await h.query.act(h.view!, 'cancel', scope)
  }
  expect(native.mock.calls.filter(([cmd]) => cmd === 'studio_goal_action')).toHaveLength(1)
  h.dispose()
})

it('never reports revocation if an old command may already be in use', async () => {
  const h = await selected(active)
  native.mockResolvedValueOnce({ message: '请在终端确认。' }).mockResolvedValueOnce(false)
  await h.query.act(h.view!, 'open', scope)
  h.query.editResume({ assertion: 'changed' })
  await vi.advanceTimersByTimeAsync(0)
  expect(h.html()).toContain('无法核实旧命令是否已失效')
  expect(h.html()).not.toMatch(/已撤回|在终端恢复|复制命令/)
  h.dispose()
})

it('keeps queries available without handing off a blocked preview or conflicting job', async () => {
  const h = await selected({ ...preview, actionBlock: '未找到客户端' })
  expect(h.html()).toContain('未找到客户端')
  expect(h.html()).not.toMatch(/在终端启动|复制命令/)
  await h.query.act(h.view!, 'copy', scope)
  const busy = { ...scope, running: true }
  for (const response of [preview, active]) {
    native.mockResolvedValueOnce(response)
    if ('reason' in response) await h.query.status()
    else await h.query.preview(plan)
    expect(h.html(busy)).toContain('工作台正在执行其他作业')
    expect(h.html(busy)).toContain('查询状态')
    expect(h.html(busy)).not.toMatch(/在终端|复制命令|停止共享 Goal/)
    await h.query.act(h.view!, 'open', busy)
  }
  expect(native.mock.calls.every(([cmd]) => cmd === 'studio_goal')).toBe(true)
  h.dispose()
})

it.each(['inspect', 'reconcile'] as const)(
  'keeps a pending archive read-only during %s',
  async (recovery) => {
    const h = await selected({
      ...active,
      next: 'archive',
      step: '3.4',
      pending: 'archive',
      round: 1,
      recovery,
      requiredFlags: recovery === 'inspect' ? undefined : [],
    })
    for (const taskStatus of ['in_progress', 'completed']) {
      const current = { ...scope, taskStatus }
      const html = h.html(current)
      expect(html).not.toMatch(/在终端恢复|复制命令|停止共享 Goal|恢复建议/)
      expect(html).toContain('待核查 · 3.4 归档')
      expect(html).toContain('原终端核实')
      for (const op of ['open', 'copy', 'cancel'] as const) await h.query.act(h.view!, op, current)
    }
    expect(native.mock.calls.every(([cmd]) => cmd === 'studio_goal')).toBe(true)
    h.dispose()
  },
)

it('allows pending finish and pre-archive handoffs on a completed task', async () => {
  const h = await selected(active, session, { ...facts, block: '任务已完成' })
  const completed = { ...scope, taskStatus: 'completed' }
  expect(h.html(completed)).not.toMatch(/生成预览|在终端恢复/)
  for (const fields of [
    { next: 'finish', pending: 'finish', recovery: 'reconcile' },
    { next: 'archive', completed: 'finish' },
    { next: 'archive', pending: 'recheck', recovery: 'reconcile' },
  ]) {
    native.mockResolvedValueOnce({ ...active, ...fields, round: 1, step: '3.4' })
    await h.query.status()
    expect(h.html(completed)).toContain('在终端恢复')
    expect(h.html()).not.toContain('在终端恢复')
  }
  h.dispose()
})

it('releases a superseded handoff but keeps a pending command alive on switching to Terminal', async () => {
  const h = await selected(preview)
  native.mockResolvedValueOnce({ message: '请在终端确认。' }).mockResolvedValueOnce(true)
  await h.query.act(h.view!, 'open', scope)
  const stale = h.view!
  h.query.select(sessions[1].id)
  expect(native).toHaveBeenLastCalledWith('studio_goal_release', {
    ...target,
    session,
    stamp: preview.stamp,
  })
  await h.query.act(stale, 'copy', scope)
  expect(native).toHaveBeenCalledTimes(4)
  expect(h.html()).not.toMatch(/交接时的范围|复制命令/)
  native.mockResolvedValueOnce(active).mockResolvedValueOnce({ message: '请在终端确认。' })
  await h.query.status()
  await h.query.act(h.view!, 'open', scope)
  Object.assign(document, { hidden: true }).dispatchEvent(new Event('visibilitychange'))
  await vi.advanceTimersByTimeAsync(10000)
  expect(native).toHaveBeenCalledTimes(6)
  expect(h.view?.handoff).toBeUndefined()
  h.dispose()
})

it('never copies a stale, malformed or uncertain command and does not retry on failure', async () => {
  const h = await selected(preview)
  native.mockResolvedValueOnce({ message: '请复制', command: 'stale' })
  const pending = h.query.act(h.view!, 'copy', scope)
  h.query.expire()
  await pending
  expect(h.html()).toContain('已过期')
  native
    .mockResolvedValueOnce(facts)
    .mockResolvedValueOnce(preview)
    .mockResolvedValueOnce({ message: '请复制', command: 'invalid\nsecond' })
    .mockResolvedValueOnce(preview)
    .mockRejectedValueOnce(Error('现场已变化 TOKEN=private-key'))
  await h.query.refresh()
  h.query.select(session)
  await h.query.preview(plan)
  await h.query.act(h.view!, 'copy', scope)
  expect(h.html()).toContain('交接结果无法核实')
  await h.query.preview(plan)
  await h.query.act(h.view!, 'open', scope)
  await vi.advanceTimersByTimeAsync(30000)
  expect(h.html()).toContain('现场已变化')
  expect(h.html()).not.toMatch(/在终端启动|复制命令|private-/)
  expect(copy).not.toHaveBeenCalled()
  expect(native).toHaveBeenCalledTimes(8)
  h.dispose()
})
