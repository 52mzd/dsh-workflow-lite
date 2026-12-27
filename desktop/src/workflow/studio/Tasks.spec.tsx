import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import {
  autoTask,
  canvasObservation,
  currentLink,
  followAction,
  followedTask,
  location,
  previewTask,
  type FollowSelection,
  type TaskRow,
} from './model'
import { Projects } from './Projects'
import { Tasks } from './Tasks'

const task: TaskRow = {
  id: 'review',
  ref: '.specrune/tasks/review',
  generation: 'first',
  title: '核对交付物',
  status: 'in_progress',
  updated: 1,
  active: true,
  host: 'codex',
  archived: false,
}
const archive = {
  ...task,
  archived: true,
  id: 'archive/2026-12/review',
  ref: '.specrune/tasks/archive/2026-12/review',
  generation: 'older',
  active: false,
}
const render = (tasks: TaskRow[], initialId?: string, fresh = true) =>
  renderToStaticMarkup(
    <Tasks
      tasks={tasks}
      fresh={fresh}
      initialId={initialId}
      root="/repo"
      busy={false}
      link={vi.fn()}
      linked={undefined}
      follow={vi.fn()}
      choose={vi.fn()}
      relay={vi.fn()}
    />,
  )

it('leaves completed, archived and replaced task folders unlinked', () => {
  expect(currentLink([task], { ...task })).toBe(task)
  expect(currentLink([{ ...task, generation: 'new' }], task)).toBeUndefined()
  expect(currentLink([{ ...task, status: 'completed' }], task)).toBeUndefined()
  expect(currentLink([archive], archive)).toBeUndefined()
})

it.each(['pi', 'opencode'])('follows verified %s activity on the read-only graph', (host) => {
  const first = { ...task, host, receiptHost: host, receipt: 'active' }
  const source: FollowSelection = {
    generation: first.generation,
    ref: first.ref,
    updated: first.updated,
    key: 'source-a',
    name: first.title,
    mode: 'auto',
    hasDefinition: true,
  }
  const view = { workflow: first.title, sourceKey: source.key, instance: null, readOnly: true }
  expect(autoTask([first])).toBe(first)
  expect(previewTask(first, 'auto')).toBe(true)
  const active = render([first])
  expect(active).toContain('收到活动 · 暂无对应步骤')
  expect(active).toContain('data-testid="follow-auto"')
  expect(active).toContain('aria-pressed="true" tabindex="0"')
  expect(active).not.toMatch(/恢复会话|停止执行|发送消息|已完成/)
  const review = { ...first, receiptStep: '2.2', receipt: 'review-red', receiptRound: 1 }
  const recheck = { ...review, receipt: 'review-green', receiptRound: 2 }
  expect(canvasObservation([recheck], { ...source, confirmed: recheck }, view, true)).toMatchObject(
    {
      followSource: null,
      receipt: expect.stringContaining('第 2 轮评审通过'),
      unavailable: false,
    },
  )
  expect(canvasObservation([recheck], source, view, false)).toEqual({
    followSource: null,
    unavailable: true,
    receipt: undefined,
  })
  const managed = { ...task, generation: 'managed', ref: 'other', active: false }
  const pinned = { ...source, ...managed, key: 'managed-key', mode: 'browse' as const }
  expect(
    canvasObservation([recheck, managed], pinned, { ...view, sourceKey: pinned.key }, true),
  ).toEqual({ followSource: pinned.key, unavailable: false, receipt: undefined })
  expect(canvasObservation([recheck, managed], pinned, view, true).receipt).toBeUndefined()
  expect(render([review])).toContain('步骤 2.2 · 第 1 轮评审未通过')
  expect(render([recheck])).toContain('步骤 2.2 · 第 2 轮评审通过')
  const pending = render([recheck], undefined, false)
  expect(pending).toContain('正在重新核实')
  expect(pending).not.toMatch(/当前会话|工作流回执|评审通过|自动跟随/)
  expect(render([{ ...first, receipt: 'invalid' }])).toContain('步骤无法核实')
  for (const row of [first, review, recheck, { ...first, receipt: 'failed' }]) {
    expect(followAction(source, row, view)).toBe('refresh')
    expect(followAction(source, row, { ...view, view: 'definition' })).toBeUndefined()
    expect(followAction(source, row, { ...view, sourceKey: 'different' })).toBeUndefined()
  }
  const replaced = { ...first, generation: 'new' }
  const pinnedTask = { ...source, mode: 'browse' as const }
  const moved = { ...archive, generation: first.generation }
  expect(followedTask([moved, replaced], source)).toBe(replaced)
  expect(followedTask([moved, replaced], source, 'definition')).toBe(moved)
  expect(followAction(source, moved, { ...view, view: 'definition' })).toBe('resolve')
  expect(followAction(source, replaced, { ...view, view: 'definition' })).toBeUndefined()
  expect(followedTask([moved, replaced], pinnedTask)).toBe(moved)
  expect(followedTask([replaced], pinnedTask)).toBeUndefined()
  expect(followedTask([replaced], { ...source, mode: 'follow' })).toBeUndefined()
  expect(followAction(pinnedTask, moved, view)).toBe('resolve')
  expect(followAction({ ...pinnedTask, ref: moved.ref }, moved, view)).toBeUndefined()
  expect(autoTask([{ ...first, archived: true }])).toBeUndefined()
  expect(autoTask([{ ...first, status: 'completed' }])).toBeUndefined()
  for (const [receipt, reason] of [
    ['missing', '缺少回执'],
    ['invalid', '无法核实回执'],
    ['unsupported', '回执读取器不可用'],
    ['changed', '任务绑定已变化'],
    ['stopped', '会话已停止'],
    ['expired', '活动已过期'],
    ['unknown', '原会话继续一轮'],
  ]) {
    const idle = { ...recheck, receipt, host: undefined, active: false }
    const html = render([idle])
    expect(html).toContain(reason)
    expect(html).toContain('仅静态查看')
    expect(html).not.toMatch(/当前会话|评审通过|自动跟随|步骤 2.2/)
    expect(autoTask([idle])).toBeUndefined()
    expect(followedTask([idle], source)).toBe(idle)
    expect(canvasObservation([idle], source, view, true).followSource).toBeNull()
    expect(followAction(source, idle, view)).toBe('refresh')
    expect(followedTask([first], source)).toBe(first)
  }
})

it.each(['pi', 'opencode'])(
  'hides revoked %s progress until a current read confirms the pinned graph',
  (host) => {
    const review = {
      ...task,
      host,
      receiptHost: host,
      receipt: 'review-green',
      receiptStep: '2.2',
      receiptRound: 2,
    }
    const view = { workflow: task.title, sourceKey: 'graph', instance: null, readOnly: true }
    for (const mode of ['browse', 'auto'] as const) {
      const source = {
        generation: task.generation,
        ref: task.ref,
        updated: task.updated,
        key: view.sourceKey,
        name: task.title,
        mode,
        hasDefinition: true,
        confirmed: review,
      }
      expect(canvasObservation([review], source, view, true).unavailable).toBe(false)
      for (const receipt of ['stopped', 'expired', 'changed', undefined]) {
        const idle = {
          ...task,
          host: undefined,
          active: false,
          receiptHost: receipt && host,
          receipt,
        }
        expect(followedTask([idle], source)).toBe(idle)
        expect(followAction(source, idle, view)).toBe('refresh')
        expect(canvasObservation([idle], source, view, true).unavailable).toBe(true)
        const refreshed = { ...source, confirmed: idle }
        const restored = canvasObservation([idle], refreshed, view, true)
        expect(restored.unavailable).toBe(false)
        expect(restored.followSource).toBeNull()
        expect(restored.receipt ?? '').not.toContain('评审通过')
        expect(canvasObservation([idle], refreshed, view, false).unavailable).toBe(true)
        expect(canvasObservation([review], refreshed, view, true).unavailable).toBe(true)
        const definition = { ...view, view: 'definition' as const }
        expect(canvasObservation([idle], source, definition, true).unavailable).toBe(false)
        for (const peer of ['codex', 'dsh']) {
          const managed = { ...idle, host: peer, active: true }
          const pinned = { ...source, confirmed: { ...review, host: peer } }
          expect(canvasObservation([managed], pinned, view, true)).toMatchObject({
            followSource: view.sourceKey,
            unavailable: false,
          })
        }
      }
    }
  },
)

it.each(['pi', 'opencode'])(
  'rechecks secondary progress behind a stable %s header without blinking on a heartbeat',
  (host) => {
    const first = { ...task, host, receiptHost: host, receipt: 'active', receiptRevision: 7 }
    const view = { workflow: task.title, sourceKey: 'graph', instance: null, readOnly: true }
    const source: FollowSelection = {
      generation: task.generation,
      ref: task.ref,
      updated: task.updated,
      key: view.sourceKey,
      name: task.title,
      mode: 'browse',
      hasDefinition: true,
      confirmed: first,
    }
    const changed = { ...first, receiptRevision: 8 }
    const surviving = { ...first, receiptRevision: 9 }
    expect(followedTask([surviving], source)).toBe(surviving)
    expect(followAction(source, surviving, view)).toBe('refresh')
    for (const confirmed of [first, changed, null]) {
      expect(canvasObservation([surviving], { ...source, confirmed }, view, true)).toMatchObject({
        unavailable: true,
        followSource: null,
      })
    }
    const reread = { ...source, confirmed: surviving }
    expect(canvasObservation([surviving], reread, view, true)).toMatchObject({
      unavailable: false,
      followSource: null,
    })
    // A separate client's heartbeat can move the active marker to another task.
    const heartbeat = { ...surviving, active: false }
    expect(canvasObservation([heartbeat], reread, view, true).unavailable).toBe(false)
  },
)

it.each(['codex', 'dsh'])(
  'rechecks a secondary receipt under %s on the graph and mounted run',
  (host) => {
    const live = {
      ...task,
      host,
      receiptHost: 'pi',
      receipt: 'succeeded',
      receiptStep: '2.1',
      receiptRevision: 10,
    }
    const stopped = { ...task, host, receiptHost: 'pi', receipt: 'stopped' }
    const view = { workflow: task.title, sourceKey: 'graph', instance: null, readOnly: true }
    const run = { ...view, instance: 'same-run' }
    for (const mode of ['browse', 'follow', 'auto'] as const) {
      const source: FollowSelection = {
        generation: task.generation,
        ref: task.ref,
        updated: task.updated,
        key: view.sourceKey,
        name: task.title,
        mode,
        hasDefinition: true,
        confirmed: live,
      }
      expect(canvasObservation([live], source, view, false).unavailable).toBe(true)
      for (const next of [stopped, { ...live, receiptRevision: 11 }]) {
        expect(followedTask([next], source)).toBe(next)
        expect(autoTask([next])).toBe(next)
        // Reconnection or a late read of the old contributors cannot unmask either surface.
        for (const confirmed of [live, null]) {
          const pending = { ...source, confirmed }
          for (const mounted of [view, run]) {
            expect(canvasObservation([next], pending, mounted, true)).toMatchObject({
              unavailable: true,
              followSource: null,
            })
          }
          expect(followAction(pending, next, view)).toBe('refresh')
          expect(followAction(pending, next, run)).toBe('resolve')
          expect(previewTask(next, mode, pending)).toBe(true)
        }
        const reread = { ...source, confirmed: next }
        expect(canvasObservation([next], reread, view, true)).toMatchObject({
          unavailable: false,
          followSource: view.sourceKey,
        })
        expect(followAction(reread, next, view)).toBe(mode === 'browse' ? 'refresh' : 'probe')
        expect(followAction(reread, next, run)).toBeUndefined()
        expect(previewTask(next, mode, reread)).toBe(mode === 'browse')
      }
    }
  },
)

it.each([
  ['codex', 'pi', 'Pi'],
  ['codex', 'opencode', 'OpenCode'],
  ['dsh', 'pi', 'Pi'],
  ['dsh', 'opencode', 'OpenCode'],
])('shows %s with a verified %s receipt in Tasks and on the canvas', (host, receiptHost, label) => {
  const live = { ...task, host, receiptHost, receiptRevision: 10 }
  const view = { workflow: task.title, sourceKey: 'graph', instance: null, readOnly: true }
  const source: FollowSelection = {
    generation: task.generation,
    ref: task.ref,
    updated: task.updated,
    key: view.sourceKey,
    name: task.title,
    mode: 'browse',
    hasDefinition: true,
  }
  for (const [receipt, receiptStep, receiptRound, expected] of [
    ['review-green', '2.2', 2, '步骤 2.2 · 第 2 轮评审通过'],
    ['review-red', '2.2', 1, '步骤 2.2 · 第 1 轮评审未通过'],
    ['failed', '2.1', undefined, '步骤 2.1 · 操作失败'],
    ['active', undefined, undefined, '暂无对应步骤'],
  ] as const) {
    const row = { ...live, receipt, receiptStep, receiptRound }
    const text = label + ' · 收到活动 · ' + expected
    const html = render([row])
    const canvas = canvasObservation([row], { ...source, confirmed: row }, view, true)
    expect({ details: html.includes(text), hint: canvas.receipt }).toEqual({
      details: true,
      hint: text,
    })
    expect(autoTask([row])).toBe(row)
    expect(canvas.followSource).toBe(view.sourceKey)
    expect(html).not.toMatch(/未核实本次活动|仅静态查看|恢复会话|停止执行|发送消息/)
    const pinned = { ...row, active: false }
    expect(autoTask([pinned])).toBeUndefined()
    expect(render([pinned])).toContain(text)
  }
})

it.each(['pi', 'opencode'])('rejects unverified or conflicting %s peer evidence', (receiptHost) => {
  const review = {
    ...task,
    receiptHost,
    receiptRevision: 10,
    receipt: 'review-green',
    receiptStep: '2.2',
    receiptRound: 2,
  }
  for (const row of [
    { ...review, receipt: undefined },
    { ...review, receipt: 'unrecognized' },
    { ...review, status: 'completed' },
    { ...review, archived: true },
    ...[undefined, 0, -1, 0.5, Number.NaN].map((receiptRevision) => ({
      ...review,
      receiptRevision,
    })),
  ]) {
    expect(render([row])).not.toMatch(/收到活动|步骤 2.2|评审通过/)
  }
  for (const incomplete of [
    { ...review, receiptRound: 0 },
    { ...review, receiptRound: 1.5 },
    { ...review, receiptStep: undefined },
  ]) {
    expect(render([incomplete])).not.toContain('评审通过')
  }
  for (const [receipt, reason] of [
    ['expired', '活动已过期'],
    ['stopped', '会话已停止'],
    ['changed', '任务绑定已变化'],
  ]) {
    const idle = { ...review, receipt }
    const html = render([idle])
    expect(html).toContain(reason)
    expect(html).not.toMatch(/收到活动|步骤 2.2|评审通过|仅静态查看/)
    expect(autoTask([idle])).toBe(idle)
  }
  for (const host of [undefined, 'other', receiptHost === 'pi' ? 'opencode' : 'pi']) {
    const conflict = { ...review, host }
    expect(autoTask([conflict])).toBeUndefined()
    expect(render([conflict])).not.toMatch(/收到活动|评审通过|自动跟随/)
  }
})

it.each(['codex', 'dsh'])('keeps %s independent of a missing peer receipt', (host) => {
  const ordinary = { ...task, host, receiptHost: 'pi', receipt: 'missing' }
  expect(autoTask([ordinary])).toBe(ordinary)
  expect(previewTask(ordinary, 'auto')).toBe(false)
  expect(previewTask(ordinary, 'browse')).toBe(true)
  const page = render([ordinary])
  expect(page).toContain('自动跟随')
  expect(page).toContain('Pi · 缺少回执')
  expect(page).not.toContain('仅静态查看')
})
it('starts in the archive for projects without any current tasks', () => {
  const html = render([archive])
  expect(html).toContain('核对交付物')
  expect(html).toContain('查看任务流')
  expect(html).toContain('任务文档')
  expect(html).not.toContain('归档任务')
  expect(html).not.toContain('关联到画布')
  expect(html).not.toContain('多端接力')
  expect(html).not.toContain('自动跟随')
})
it('takes the panel task ref over the current session, including archive months', () => {
  const other = { ...task, id: 'second', generation: 'next', title: '修订', active: false }
  const tasks = [task, other, archive]
  const current = render(tasks, other.id)
  expect(current).toContain('<h2>修订</h2>')
  expect(current).toContain('任务文档')
  expect(current).toContain('归档任务')
  const archived = render(tasks, archive.id)
  expect(archived).toContain('<code>' + archive.ref + '</code>')
  expect(archived).not.toContain('归档任务')
  expect(archived).not.toContain('查看任务流 · 修订')
})
it('keeps documents and archive accessible when a task is complete', () => {
  const html = render([{ ...task, active: false, status: 'completed' }])
  expect(html).toContain('任务文档')
  expect(html).toContain('归档任务')
  expect(html).not.toContain('关联到画布')
})
it('offers automatic following and linking only for eligible tasks', () => {
  const html = render([task, archive])
  expect(html).toContain('Codex')
  expect(html).toContain('关联到画布')
  expect(html).toContain('自动跟随')
  expect(html).not.toContain('2026-12/review')
})
it('previews the active task even if an earlier row has no session', () => {
  const first = { ...task, id: 'other', generation: 'second', title: '编写文档', active: false }
  const html = render([first, task])
  expect(html).toContain('<h2>核对交付物</h2>')
  expect(html).toContain('查看任务流 · 编写文档')
  expect(html).toContain('查看任务流 · 核对交付物')
  expect(html.match(/多端接力/g)).toHaveLength(1)
  expect(html).toContain('data-testid="follow-auto"')
})
it('uses full project paths for distinct names in both display modes', () => {
  const root = '/local/one/desktop'
  const other = '/local/two/desktop'
  try {
    for (const view of ['grid', 'list']) {
      vi.stubGlobal('localStorage', { getItem: () => view })
      const html = renderToStaticMarkup(
        <Projects root={root} recent={[other, root]} busy={false} open={vi.fn()} />,
      )
      expect(html).toContain('data-grid="' + (view === 'grid') + '"')
      expect(html).toContain('title="' + root + '"')
      expect(html).toContain('title="' + other + '"')
      expect(html.match(/aria-current="true"/g)).toHaveLength(1)
    }
  } finally {
    vi.unstubAllGlobals()
  }
})
it('keeps full workflow and automatic progress distinct in the native toolbar', () => {
  const source = {
    name: '核对交付物',
    key: 'foo',
    ref: task.ref,
    mode: 'auto' as const,
    hasDefinition: true,
  }
  const view = { workflow: null, instance: 'run-id', readOnly: true }
  const info = location('studio', view, source, undefined, 'Project')
  expect(info).toMatchObject({
    title: task.title,
    selected: 'auto',
    subtitle: '自动跟随',
    back: true,
  })
  expect(
    location('studio', { ...view, view: 'definition' }, source, undefined, 'Project'),
  ).toMatchObject({ full: true, selected: '', subtitle: '完整流程' })
})
