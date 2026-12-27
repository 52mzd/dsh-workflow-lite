import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { SessionPick } from '../../src/client/app/sessionPick.ts'
import { useWorkflow, type Workflow } from '../../src/client/app/useWorkflow.ts'
import type { GraphLoadRequest } from '../../src/shared/wire/graph.ts'

const rpc = { call: vi.fn() }
const tasks = [
  { name: 'Shared', sourceKey: 'beta', readonly: true, updatedAt: 20 },
  { name: 'Renamed', sourceKey: 'alpha', readonly: true, updatedAt: 10, hasDefinition: true },
]
const files = [
  { name: 'Invalid', updatedAt: 8, invalid: true },
  { name: 'Editable', updatedAt: 4 },
  { name: 'Older', updatedAt: 2 },
]
const storage = new Map<string, string>()
let root: Root
let wf: Workflow
let workflows: ((typeof tasks)[number] | (typeof files)[number])[]

function Probe({ pick, cwd }: { pick?: SessionPick; cwd?: string }) {
  wf = useWorkflow(rpc, (key) => key, pick, undefined, cwd)
  return null
}
const open = (pick?: SessionPick, cwd = '/project') =>
  act(async () => {
    root.render(<Probe pick={pick} cwd={cwd} />)
  })

beforeEach(() => {
  const doc = Object.assign(new EventTarget(), { nodeType: 9 })
  const container = Object.assign(new EventTarget(), {
    nodeType: 1,
    tagName: 'DIV',
    ownerDocument: doc,
  })
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.stubGlobal('document', doc)
  vi.stubGlobal(
    'window',
    Object.assign(new EventTarget(), {
      document: doc,
      HTMLIFrameElement: class {},
      localStorage: {
        getItem: (key: string) => storage.get(key) ?? null,
        setItem: (key: string, value: string) => storage.set(key, value),
        removeItem: (key: string) => storage.delete(key),
      },
    }),
  )
  root = createRoot(container as HTMLElement)
  workflows = [...tasks, ...files]
  rpc.call.mockImplementation(async (key: string, { name, sourceKey, view }: GraphLoadRequest) => {
    if (key === 'graph/list') return { workflows, limits: { saveDebounceMs: 100 } }
    if (key !== 'graph/load') throw Error(key)
    const row = tasks.find((entry) => entry.name === name)
    if (sourceKey && sourceKey !== row?.sourceKey) throw Error('来源变更')
    return {
      name,
      ...(row && { readonly: true, sourceKey: row.sourceKey, view: view ?? 'progress' }),
      document: { nodes: [], edges: [], viewport: { x: 0, y: 0, zoom: 1 } },
      hash: '',
      problems: [],
    }
  })
})

afterEach(() => {
  act(() => root.unmount())
  vi.unstubAllGlobals()
  rpc.call.mockReset()
  storage.clear()
})

it.each([undefined, 'Shared'])('初开工作区优先有效模板，全局记录 %s 不影响选择', async (last) => {
  if (last) storage.set('workflow-lite.last', last)
  await open()
  expect(wf.state.name).toBe('Editable')
})

it('原插件没有工作区偏好时仍打开最近的图', async () => {
  await act(async () => root.render(<Probe />))
  expect(wf.state.name).toBe('Shared')
})

it('明确选过的模板优先，旧版存的名称仍能恢复', async () => {
  await open({ workflow: 'Older' })
  expect(wf.state.name).toBe('Older')
})

it('保留旧版按名称记住的任务选择', async () => {
  await open({ workflow: 'Shared' })
  expect(wf.state.sourceKey).toBe('beta')
})

it('有完整定义时按任务来源恢复对照模式', async () => {
  await open({ workflow: 'Shared', sourceKey: 'alpha', view: 'definition' })
  expect(wf.state.name).toBe('Renamed')
  expect(wf.state.view).toBe('definition')
})

it('已删除的定义回到原任务进度', async () => {
  await open({ workflow: 'Shared', sourceKey: 'beta', view: 'definition' })
  expect(wf.state.sourceKey).toBe('beta')
  expect(wf.state.view).toBe('progress')
})

it('记住的任务已删除时不能把同名任务当作它打开', async () => {
  workflows = tasks
  await open({ workflow: 'Shared', sourceKey: 'missing', view: 'definition' })
  expect(wf.state.name).toBeNull()
})

it('没有可编辑模板时可直接打开现有跟随图', async () => {
  workflows = tasks
  await open()
  expect(wf.state.name).toBe('Shared')
})

it('重启按来源恢复改名的任务，对照流程、刷新和返回均沿用同一来源', async () => {
  await open({ workflow: 'Shared', sourceKey: 'alpha' })
  expect(wf.state.name).toBe('Renamed')
  expect(wf.state.view).toBe('progress')
  await act(async () => wf.open('Renamed', { sourceKey: 'alpha', view: 'definition' }))
  expect(wf.state.view).toBe('definition')
  await act(async () => {
    wf.reload()
    window.dispatchEvent(new Event('focus'))
  })
  expect(rpc.call).toHaveBeenLastCalledWith('graph/load', {
    name: 'Renamed',
    sourceKey: 'alpha',
    view: 'definition',
  })
  expect(wf.state.view).toBe('definition')
  await act(async () => wf.open('Shared', { sourceKey: 'alpha', view: 'progress' }))
  expect(wf.state.name).toBe('Renamed')
  expect(wf.state.phase).toBe('ready')
  await act(async () => wf.open('Renamed', { sourceKey: 'alpha', view: 'progress' }))
  expect(wf.state.view).toBe('progress')
  expect(rpc.call.mock.calls.some(([key]) => key === 'graph/save')).toBe(false)
})

function progress(...ids: string[]) {
  return {
    name: 'Renamed',
    sourceKey: 'alpha',
    readonly: true,
    view: 'progress',
    hash: '',
    problems: [],
    document: {
      nodes: ids.map((id, index) => ({
        id,
        type: 'wfNode',
        position: { x: 100, y: 100 + 160 * index },
        data: { prompt: id },
      })),
      edges: [],
      viewport: { x: 0, y: 0, zoom: 1 },
    },
  }
}

function review(round: number) {
  return {
    ...progress('2.1', '2.2'),
    progress: {
      nodes: {
        '2.1': { status: 'done', round: 1 },
        '2.2': { status: 'running', round },
      },
      taken: ['2.1->2.2'],
    },
  }
}

it('复审只更新进度，不换图，解除绑定时清除状态和已走连线', async () => {
  await open()
  rpc.call.mockResolvedValueOnce(review(1))
  await act(async () => wf.open('Renamed', { sourceKey: 'alpha' }))
  act(() => wf.select({ kind: 'node', id: '2.2' }))
  const before = wf.state
  expect(before.progress).toEqual(review(1).progress)
  rpc.call.mockResolvedValueOnce(review(1))
  await act(async () => wf.refreshProgress('alpha'))
  expect(wf.state).toBe(before)
  rpc.call.mockResolvedValueOnce(review(2))
  await act(async () => wf.refreshProgress('alpha'))
  expect(wf.state.progress).toEqual(review(2).progress)
  expect(wf.state.progress?.nodes['2.1']).toBe(before.progress?.nodes['2.1'])
  expect(wf.state.progress?.taken).toBe(before.progress?.taken)
  expect(wf.state.doc).toBe(before.doc)
  expect(wf.state.selection).toBe(before.selection)
  expect(wf.state.past).toBe(before.past)
  expect(wf.state.loadSeq).toBe(before.loadSeq)
  rpc.call.mockResolvedValueOnce(progress('2.1', '2.2'))
  await act(async () => wf.refreshProgress('alpha'))
  expect(wf.state.progress).toBeUndefined()
  expect(wf.state.doc).toBe(before.doc)
  expect(wf.toast).toBeNull()
})

it('只读进度连续读取失败后，只有同源有效结果才能确认恢复', async () => {
  await open({ sourceKey: 'alpha' })
  rpc.call.mockResolvedValueOnce(review(2))
  await act(async () => wf.reload())
  const before = wf.state
  for (let i = 0; i < 2; i++) {
    rpc.call.mockRejectedValueOnce(Error('工作流服务不可用'))
    await act(async () => {
      expect(await wf.refreshProgress('alpha')).toBe(false)
    })
    expect(wf.state).toBe(before)
  }
  rpc.call.mockResolvedValueOnce({ ...progress('2.1'), sourceKey: 'beta' })
  await act(async () => {
    expect(await wf.refreshProgress('alpha')).toBe(false)
  })
  expect(wf.state).toBe(before)
  for (let i = 0; i < 2; i++) {
    rpc.call.mockResolvedValueOnce(progress('2.1'))
    await act(async () => {
      expect(await wf.refreshProgress('alpha')).toBe(true)
    })
    expect(wf.state.progress).toBeUndefined()
    expect(wf.state.doc?.nodes.map((node) => node.id)).toEqual(['2.1'])
    expect(wf.state.loadSeq).toBe(before.loadSeq)
  }
})

it('同源回执失效后，迟到的刷新不能恢复旧评审进度', async () => {
  await open({ sourceKey: 'alpha' })
  const before = wf.state
  let current = true
  let finish!: () => void
  rpc.call.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = () => resolve(review(2))
      }),
  )
  const pending = wf.refreshProgress('alpha', () => current)
  current = false
  await act(async () => {
    finish()
    await pending
  })
  expect(wf.state).toBe(before)
  expect(wf.state.progress).toBeUndefined()
  expect(await pending).toBe(false)
})

it.each(['重新加载', '重开同图', '保存布局回读'])(
  '%s 的旧结果不能覆盖已复核的静态图',
  async (operation) => {
    await open({ sourceKey: 'alpha' })
    rpc.call.mockResolvedValueOnce(review(2))
    await act(async () => wf.reload())
    expect(wf.state.progress).toEqual(review(2).progress)
    let finish!: () => void
    const late = new Promise((resolve) => {
      finish = () => resolve(review(2))
    })
    let pending: Promise<boolean> | undefined
    await act(async () => {
      if (operation === '保存布局回读') {
        wf.edit({ type: 'moveNodes', positions: { '2.1': { x: 400, y: 200 } } })
        rpc.call.mockResolvedValueOnce({ hash: '' })
      }
      rpc.call.mockReturnValueOnce(late)
      if (operation === '保存布局回读') pending = wf.flush()
      else if (operation === '重开同图') pending = wf.open('Renamed', { sourceKey: 'alpha' })
      else wf.reload()
    })
    rpc.call.mockResolvedValueOnce(progress('2.1'))
    await act(async () => wf.refreshProgress('alpha', () => true))
    const current = wf.state
    expect(current.progress).toBeUndefined()
    expect(current.doc?.nodes.map((node) => node.id)).toEqual(['2.1'])
    await act(async () => {
      finish()
      await pending
    })
    expect(wf.state).toBe(current)
  },
)

it('重新加载和聚焦同步最新进度，切换到完整流程、模板和其他来源不带入标记', async () => {
  await open({ sourceKey: 'alpha' })
  rpc.call.mockResolvedValueOnce(review(1))
  await act(async () => wf.reload())
  expect(wf.state.progress).toEqual(review(1).progress)
  rpc.call.mockResolvedValueOnce(review(2))
  await act(async () => {
    window.dispatchEvent(new Event('focus'))
  })
  expect(wf.state.progress).toEqual(review(2).progress)
  expect(wf.toast).toBeNull()
  await act(async () => wf.open('Shared', { sourceKey: 'beta' }))
  expect(wf.state.progress).toBeUndefined()
  rpc.call.mockResolvedValueOnce({ ...review(1), view: 'definition' })
  await act(async () => wf.open('Renamed', { sourceKey: 'alpha', view: 'definition' }))
  expect(wf.state.progress).toBeUndefined()
  rpc.call.mockResolvedValueOnce({ ...review(1), name: 'Editable', readonly: undefined })
  await act(async () => wf.open('Editable'))
  expect(wf.state.progress).toBeUndefined()
})

it.each(['progress', undefined])(
  '原地刷新视图 %s，空哈希也能看到新步骤并保留选择',
  async (view) => {
    await open()
    rpc.call.mockResolvedValueOnce({ ...progress('2.1'), view })
    await act(async () => wf.open('Renamed', { sourceKey: 'alpha' }))
    act(() => wf.select({ kind: 'node', id: '2.1' }))
    const before = wf.state
    rpc.call.mockResolvedValueOnce({ ...progress('2.1'), view })
    await act(async () => wf.refreshProgress('alpha'))
    expect(wf.state).toBe(before)
    rpc.call.mockResolvedValueOnce({ ...progress('2.1', '2.2'), view })
    await act(async () => wf.refreshProgress('alpha'))
    expect(rpc.call).toHaveBeenLastCalledWith('graph/load', {
      name: 'Renamed',
      sourceKey: 'alpha',
      view,
    })
    expect(wf.state.doc?.nodes.map((node) => node.id)).toEqual(['2.1', '2.2'])
    expect(wf.state.doc?.nodes[0]).toBe(before.doc?.nodes[0])
    expect(wf.state.selection).toBe(before.selection)
    expect(wf.state.loadSeq).toBe(before.loadSeq)
    expect(wf.toast).toBeNull()
    expect(rpc.call.mock.calls.some(([key]) => key === 'graph/save')).toBe(false)
  },
)

it('只刷新正在看的只读任务进度，忽略同名换源和完整定义', async () => {
  await open()
  rpc.call.mockClear()
  await act(async () => wf.refreshProgress('alpha'))
  expect(rpc.call).not.toHaveBeenCalled()
  await act(async () => wf.open('Renamed', { sourceKey: 'alpha', view: 'definition' }))
  rpc.call.mockClear()
  await act(async () => wf.refreshProgress('alpha'))
  expect(rpc.call).not.toHaveBeenCalled()
  await act(async () => wf.open('Renamed', { sourceKey: 'alpha' }))
  rpc.call.mockClear()
  const before = wf.state
  await act(async () => wf.refreshProgress('beta'))
  expect(rpc.call).not.toHaveBeenCalled()
  rpc.call.mockResolvedValueOnce({ ...progress('2.1'), sourceKey: 'beta' })
  await act(async () => wf.refreshProgress('alpha'))
  expect(wf.state).toBe(before)
})

it('刷新期间重新打开同源工作流，迟到的旧进度不能覆盖新图', async () => {
  await open({ workflow: 'Renamed', sourceKey: 'alpha' })
  let finish!: () => void
  rpc.call.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        finish = () => resolve(progress('2.1'))
      }),
  )
  const pending = wf.refreshProgress('alpha')
  rpc.call.mockResolvedValueOnce(progress('2.1', '2.2'))
  await act(async () => wf.open('Renamed', { sourceKey: 'alpha' }))
  const current = wf.state
  await act(async () => {
    finish()
    await pending
  })
  expect(wf.state).toBe(current)
  expect(wf.state.doc?.nodes).toHaveLength(2)
})

it('聚焦检查与进度刷新重叠时，合并的下一次读取仍会比对进度内容', async () => {
  await open({ workflow: 'Renamed', sourceKey: 'alpha' })
  rpc.call.mockClear()
  rpc.call.mockResolvedValueOnce(progress('2.1')).mockResolvedValueOnce(progress('2.1', '2.2'))
  await act(async () => {
    window.dispatchEvent(new Event('focus'))
    const pending = wf.refreshProgress('alpha')
    window.dispatchEvent(new Event('focus'))
    expect(rpc.call).toHaveBeenCalledTimes(1)
    await pending
  })
  expect(rpc.call).toHaveBeenCalledTimes(2)
  expect(wf.state.doc?.nodes).toHaveLength(2)
  expect(wf.toast).toBeNull()
})

it('普通工作流聚焦检查仍按文件版本同步并提示', async () => {
  await open()
  rpc.call.mockResolvedValueOnce({
    name: 'Editable',
    document: progress('new').document,
    problems: [],
    hash: 'new-version',
  })
  await act(async () => {
    window.dispatchEvent(new Event('focus'))
  })
  expect(wf.state.baseHash).toBe('new-version')
  expect(wf.state.doc?.nodes[0].id).toBe('new')
  expect(wf.toast?.text).toBe('banner.synced')
})
