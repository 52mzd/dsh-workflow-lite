import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type RunGraph, useRunGraph } from '../../src/client/app/useRunGraph.ts'
import { type Run, type Runs, useRun, useRuns } from '../../src/client/app/useRuns.ts'
import type { T } from '../../src/client/i18n.ts'
import { WorkflowLiteRpcError } from '../../src/client/rpc.ts'
import { useRunDraft } from '../../src/client/ui/run/runView/useRunDraft.ts'
import { initialRunState } from '../../src/shared/runState.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'
import type { RunSaveResponse } from '../../src/shared/wire/run.ts'
import { need } from '../support/need.ts'

const t: T = (key) => key
const graphKey = (id: string) => `workflow-lite.run-graph.${id}`
const draftKey = (id: string) => `workflow-lite.run-draft.${id}`
const disk = new Map<string, string>()
const write = (key: string, value: string): void => {
  disk.set(key, value)
}
const storage = {
  getItem: (key: string) => disk.get(key) ?? null,
  setItem: vi.fn(write),
  removeItem: vi.fn((key: string) => {
    disk.delete(key)
  }),
}
const read = (key: string) => JSON.parse(storage.getItem(key) ?? 'null')
const rpc = { call: vi.fn() }
const submit = vi.fn<() => Promise<RunSaveResponse>>()
let root: Root
let runs: Runs
let run: Run
let graph: RunGraph
let save: () => void
let plan: string | undefined
let diskNote: string | undefined

function pendingSave() {
  let resolve!: (result: RunSaveResponse) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<RunSaveResponse>((done, fail) => {
    resolve = done
    reject = fail
  })
  submit.mockReturnValueOnce(promise)
  return { resolve, reject }
}

const flush = () => runs.writes.flush(async () => true)
const saved = { notified: false, mtime: 2, planId: 'new' }

function snapshot(id: string): WorkflowDocument {
  return {
    nodes: [{ id: 'step', type: 'wfNode', position: { x: 0, y: 0 }, data: { prompt: id } }],
    edges: [],
    viewport: { x: 0, y: 0, zoom: 1 },
  }
}

function Instance({ id }: { id: string }) {
  run = useRun(rpc, id, undefined, t, runs.writes)
  const source = run.view ? { doc: run.view.document, planId: run.view.summary.planId } : null
  graph = useRunGraph(id, source, 'test', run.local)
  save = useRunDraft({ t, current: run, graph, doc: graph.doc, shown: run.shown, facts: null }).save
  return null
}

function Shell({ id }: { id?: string }) {
  runs = useRuns(rpc, undefined)
  return id ? <Instance id={id} /> : null
}

const open = (id?: string) =>
  act(async () => {
    root.render(<Shell id={id} />)
  })
const edit = (prompt: string) =>
  act(() => {
    graph.edit({ type: 'patchNode', id: 'step', patch: { prompt } })
    run.setField(['note'], prompt)
    run.setNote(prompt)
  })

beforeEach(async () => {
  // 探针只跑真实 React 钩子和生命周期，返回 null，容器无需绘制任何元素。
  vi.useFakeTimers()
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
      localStorage: storage,
      setTimeout,
      clearTimeout,
      setInterval,
      clearInterval,
    }),
  )
  root = createRoot(container as HTMLElement)
  rpc.call.mockImplementation(async (endpoint: string, { id }: { id: string }) => {
    if (endpoint === 'run/list') return { instances: [] }
    if (endpoint === 'run/save') return submit()
    if (endpoint !== 'run/load') throw Error(endpoint)
    return {
      summary: { id, planId: plan ?? id, workflow: 'test' },
      document: snapshot(plan ?? id),
      state: {
        ...initialRunState({
          instance: id,
          workflow: 'test',
          plan: id,
          graph: '/g',
          mode: 'serial',
          steps: ['step'],
          now: '2026-12-20T00:00:00Z',
        }),
        note: diskNote,
      },
      mtime: 1,
    }
  })
  await open('A')
})

afterEach(() => {
  act(() => root.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  disk.clear()
  plan = undefined
  diskNote = undefined
})

describe('实例保存与关闭', () => {
  it('同一帧重复保存只发一次请求', async () => {
    const pending = pendingSave()
    edit('手工保存')
    act(() => {
      save()
      save()
    })
    await act(async () => {
      pending.resolve({ notified: true, mtime: 2, planId: 'new' })
    })
    expect(submit).toHaveBeenCalledTimes(1)
  })

  it('切换后旧回执不能清空新实例的状态、备注或图', async () => {
    const pending = pendingSave()
    edit('第一份')
    act(save)
    await open('B')
    edit('第二份')
    await act(async () => {
      pending.resolve({ notified: false, mtime: 2, planId: 'new' })
    })
    expect(run.note).toBe('第二份')
    expect(run.shown?.note).toBe('第二份')
    expect(graph.doc?.nodes[0]?.data).toEqual({ prompt: '第二份' })
  })

  it('本地写失败保留未写的图，恢复后可以再试', () => {
    edit('最后一笔')
    storage.setItem.mockImplementationOnce(() => {
      throw Error('quota')
    })
    act(() => {
      window.dispatchEvent(new Event('pagehide'))
    })
    expect(read(graphKey('A'))).toBeNull()
    act(() => {
      window.dispatchEvent(new Event('pagehide'))
    })
    expect(read(graphKey('A'))?.doc.nodes[0].data.prompt).toBe('最后一笔')
    expect(read(draftKey('A'))?.note).toBe('最后一笔')
    expect(submit).not.toHaveBeenCalled()
  })

  it('只改草稿：关闭立即落本地，重新挂载可恢复，不提交或通知模型', async () => {
    edit('第一笔')
    edit('最后一笔')
    expect(read(graphKey('A'))).toBeNull()
    const closing = flush()
    expect(read(graphKey('A'))?.doc.nodes[0].data.prompt).toBe('最后一笔')
    expect(read(draftKey('A'))).toEqual({
      edits: [{ path: ['note'], from: null, to: '最后一笔' }],
      note: '最后一笔',
    })
    await expect(closing).resolves.toBe(true)
    await open()
    await open('A')
    expect(run.note).toBe('最后一笔')
    expect(run.shown?.note).toBe('最后一笔')
    expect(graph.doc?.nodes[0]?.data).toEqual({ prompt: '最后一笔' })
    expect(submit).not.toHaveBeenCalled()
  })

  it('无草稿不写入或删除，无论模板或实例都必须保存成功', async () => {
    await expect(flush()).resolves.toBe(true)
    await expect(runs.writes.flush(async () => false)).resolves.toBe(false)
    expect(storage.setItem).not.toHaveBeenCalled()
    expect(storage.removeItem).not.toHaveBeenCalled()
    expect(submit).not.toHaveBeenCalled()
  })

  it('打字时不写整张图，停手或换实例时写，撤回不会被旧定时器重放', async () => {
    edit('甲')
    vi.advanceTimersByTime(399)
    edit('乙')
    vi.advanceTimersByTime(399)
    expect(read(graphKey('A'))).toBeNull()
    vi.advanceTimersByTime(1)
    expect(read(graphKey('A'))?.doc.nodes[0].data.prompt).toBe('乙')
    edit('丙')
    await open('B')
    expect(read(graphKey('A'))?.doc.nodes[0].data.prompt).toBe('丙')
    expect(read(draftKey('B'))).toBeNull()
    expect(run.note).toBe('')
    await open('A')
    act(() => {
      graph.revert(need(graph.changes[0]))
      run.undoEdit(['note'])
      run.setNote('')
    })
    await expect(flush()).resolves.toBe(true)
    vi.advanceTimersByTime(500)
    expect(read(graphKey('A'))).toBeNull()
    expect(read(draftKey('A'))).toBeNull()
    expect(submit).not.toHaveBeenCalled()
  })

  it('切回模板后仍等待实例和工作流中心的慢保存，结束后不会残留旧草稿', async () => {
    const instance = pendingSave()
    const hub = pendingSave()
    edit('已提交')
    act(() => run.setNotify(false))
    act(save)
    expect(rpc.call).toHaveBeenCalledWith(
      'run/save',
      expect.objectContaining({ id: 'A', notify: false }),
    )
    await open()
    const change = runs.setStatus('B', 'pending', 'done', { notify: false })
    const complete = vi.fn()
    const closing = flush().then(complete)
    await act(async () => {
      instance.resolve(saved)
    })
    expect(complete).not.toHaveBeenCalled()
    await act(async () => {
      hub.resolve(saved)
      await change
      await closing
    })
    expect(complete).toHaveBeenCalledWith(true)
    expect(submit).toHaveBeenCalledTimes(2)
    vi.advanceTimersByTime(500)
    expect(read(draftKey('A'))).toBeNull()
    expect(read(graphKey('A'))).toBeNull()
  })

  it('保存失败时拦截退出并保留内容，用户重试成功才清掉草稿', async () => {
    const first = pendingSave()
    edit('可重试')
    act(save)
    const closing = flush()
    await act(async () => {
      first.reject(Error('write failed'))
    })
    await expect(closing).resolves.toBe(false)
    await expect(flush()).resolves.toBe(false)
    expect(run.saving).toBe(false)
    expect(run.toast?.text).toBe('write failed')
    expect(read(draftKey('A'))?.note).toBe('可重试')
    expect(read(graphKey('A'))?.doc.nodes[0].data.prompt).toBe('可重试')
    const retry = pendingSave()
    act(save)
    const second = flush()
    await act(async () => {
      retry.resolve(saved)
    })
    await expect(second).resolves.toBe(true)
    expect(read(draftKey('A'))).toBeNull()
    expect(read(graphKey('A'))).toBeNull()
    expect(submit).toHaveBeenCalledTimes(2)
  })

  it('状态发生冲突保留本地内容，明确放弃后才能关闭', async () => {
    const first = pendingSave()
    edit('我的')
    act(save)
    const closing = flush()
    diskNote = '别人的'
    await act(async () => {
      first.reject(new WorkflowLiteRpcError('conflict', '已改动', {}))
    })
    await expect(closing).resolves.toBe(false)
    expect(run.conflicts).toEqual([{ path: ['note'], from: null, to: '我的', disk: '别人的' }])
    expect(run.shown?.note).toBe('我的')
    act(() => {
      run.discard()
      graph.discard()
    })
    await expect(flush()).resolves.toBe(true)
    expect(disk.size).toBe(0)
    expect(submit).toHaveBeenCalledTimes(1)
  })

  it('图冲突后轮询、切换实例和返回都保留草稿，放弃时才接受另一版本', async () => {
    const first = pendingSave()
    edit('我的图')
    act(save)
    const closing = flush()
    plan = '外部修改'
    await act(async () => {
      first.reject(new WorkflowLiteRpcError('conflict', '图已改动', { graph: true }))
      await run.reload()
    })
    await expect(closing).resolves.toBe(false)
    expect(graph.basePlan).toBe('A')
    expect(graph.doc?.nodes[0]?.data).toEqual({ prompt: '我的图' })
    await open('B')
    await open('A')
    expect(graph.doc?.nodes[0]?.data).toEqual({ prompt: '我的图' })
    expect(graph.basePlan).toBe('A')
    act(() => {
      run.discard()
      graph.discard()
    })
    await expect(flush()).resolves.toBe(true)
    expect(graph.doc?.nodes[0]?.data).toEqual({ prompt: '外部修改' })
    expect(graph.basePlan).toBe('外部修改')
  })

  it('在保存过程中继续编辑，旧的确认不会覆盖新草稿', async () => {
    const first = pendingSave()
    edit('旧的')
    act(save)
    edit('新的')
    const closing = flush()
    diskNote = '旧的'
    plan = 'new'
    await act(async () => {
      first.resolve(saved)
    })
    await expect(closing).resolves.toBe(true)
    expect(run.shown?.note).toBe('新的')
    expect(run.conflicts).toEqual([])
    expect(run.note).toBe('新的')
    expect(graph.doc?.nodes[0]?.data).toEqual({ prompt: '新的' })
    expect(read(draftKey('A'))?.edits).toEqual([{ path: ['note'], from: '旧的', to: '新的' }])
    expect(read(graphKey('A'))?.base).toBe('new')
    expect(read(graphKey('A'))?.doc.nodes[0].data.prompt).toBe('新的')
    expect(submit).toHaveBeenCalledTimes(1)
  })

  it('保存时切回模板再打开同一实例，迟到的失败能够重试或放弃', async () => {
    const first = pendingSave()
    edit('回来处理')
    act(save)
    await open()
    await open('A')
    expect(run.saving).toBe(true)
    const closing = flush()
    await act(async () => {
      first.reject(Error('write failed'))
    })
    await expect(closing).resolves.toBe(false)
    expect(run.saving).toBe(false)
    expect(run.note).toBe('回来处理')
    act(() => {
      run.discard()
      graph.discard()
    })
    await expect(flush()).resolves.toBe(true)
    expect(disk.size).toBe(0)
  })

  it('并发保存中只要有一次工作流中心写入失败，就不能确认关闭', async () => {
    const editor = pendingSave()
    const hub = pendingSave()
    edit('保留另一实例的结果')
    act(save)
    const change = runs.setStatus('B', 'pending', 'done', { notify: false })
    const closing = flush()
    hub.reject(Error('conflict'))
    await expect(change).rejects.toThrow('conflict')
    await act(async () => {
      editor.resolve(saved)
    })
    await expect(closing).resolves.toBe(false)
    await expect(flush()).resolves.toBe(true)
    expect(submit).toHaveBeenCalledTimes(2)
  })

  it.each([graphKey('A'), draftKey('A')])(
    '本地 %s 写失败时退出失败，切走再回来可继续重试',
    async (key) => {
      storage.setItem.mockImplementation((name, value) => {
        if (name === key) throw Error('quota exceeded')
        write(name, value)
      })
      edit('保留我')
      await act(async () => {
        await expect(flush()).resolves.toBe(false)
      })
      expect(run.toast?.text).toBe('run.draftWriteFailed')
      expect(disk.has(key)).toBe(false)
      expect(disk.size).toBe(1)
      await open('B')
      await expect(flush()).resolves.toBe(false)
      expect(read(draftKey('B'))).toBeNull()
      await open('A')
      expect(run.note).toBe('保留我')
      expect(graph.doc?.nodes[0]?.data).toEqual({ prompt: '保留我' })
      storage.setItem.mockImplementation(write)
      await expect(flush()).resolves.toBe(true)
      expect(read(draftKey('A'))?.note).toBe('保留我')
      expect(read(graphKey('A'))?.doc.nodes[0].data.prompt).toBe('保留我')
      expect(submit).not.toHaveBeenCalled()
    },
  )
})
