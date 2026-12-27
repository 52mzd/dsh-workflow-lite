import { act, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { SessionPick } from '../../src/client/app/sessionPick.ts'
import { type Runs, useRuns } from '../../src/client/app/useRuns.ts'
import {
  type FreshRunInput,
  useFreshRun,
} from '../../src/client/ui/shell/workflowView/useFreshRun.ts'

const rpc = { call: vi.fn() }
const navigation = { current: 0 }
let root: Root
let runs: Runs
let selected: string | null
let view: ReturnType<typeof useFreshRun>

function Probe(props: Pick<FreshRunInput, 'pick' | 'workflows'>) {
  runs = useRuns(rpc, 'session')
  const [runId, setRunId] = useState<string | null>(null)
  selected = runId
  view = useFreshRun({ ...props, runs, runId, setRunId, navigation, quiet: true })
  return null
}

const render = (pick: SessionPick | null, workflows: FreshRunInput['workflows'] = []) =>
  act(async () => root.render(<Probe pick={pick} workflows={workflows} />))

function delayList() {
  let finish!: () => void
  rpc.call.mockReturnValueOnce(
    new Promise((resolve) => {
      finish = () => resolve({ current: 'current', instances: [{ id: 'saved' }] })
    }),
  )
  return () => act(async () => finish())
}

beforeEach(() => {
  const document = Object.assign(new EventTarget(), { nodeType: 9 })
  const container = Object.assign(new EventTarget(), {
    nodeType: 1,
    tagName: 'DIV',
    ownerDocument: document,
  })
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.stubGlobal('document', document)
  vi.stubGlobal(
    'window',
    Object.assign(new EventTarget(), { document, HTMLIFrameElement: class {} }),
  )
  root = createRoot(container as HTMLElement)
  navigation.current = 0
  rpc.call.mockResolvedValue({ current: 'current', instances: [] })
})

afterEach(() => {
  act(() => root.unmount())
  vi.unstubAllGlobals()
  rpc.call.mockReset()
})

it('实例列表回来前已选工作流，不切到当前实例，后续新实例仍只提示', async () => {
  const finish = delayList()
  await render(null)
  expect(view.restored).toBe(false)
  navigation.current++
  await finish()
  expect(view.restored).toBe(true)
  expect(selected).toBeNull()
  expect(view.freshRun).toBeNull()
  rpc.call.mockResolvedValueOnce({ current: 'new', instances: [] })
  await act(async () => runs.refresh())
  expect(view.freshRun).toBe('new')
  expect(selected).toBeNull()
})

it('跨会话查找上次的实例时手选了工作流，迟到的结果不能抢回焦点', async () => {
  rpc.call.mockResolvedValueOnce({ current: 'current', instances: [] })
  const finish = delayList()
  await render({ run: 'saved' })
  expect(rpc.call).toHaveBeenLastCalledWith('run/list', { session: 'session', all: true })
  expect(view.restored).toBe(false)
  navigation.current++
  await finish()
  expect(view.restored).toBe(true)
  expect(selected).toBeNull()
})

it('目录还没回来时已经选了工作流，跳过旧记录的恢复', async () => {
  const pick = { workflow: '旧记录' }
  await render(pick, null)
  expect(view.restored).toBe(false)
  navigation.current++
  await render(pick, null)
  expect(view.restored).toBe(true)
  await render(pick, [])
  expect(selected).toBeNull()
})

it('无操作时仍恢复上次的实例', async () => {
  rpc.call.mockResolvedValueOnce({ current: 'current', instances: [{ id: 'saved' }] })
  await render({ run: 'saved' })
  expect(view.restored).toBe(true)
  expect(selected).toBe('saved')
})

it.each([
  { pick: { workflow: '旧名', sourceKey: 'key' }, expected: null },
  { pick: { sourceKey: 'key' }, expected: null },
  { pick: { workflow: '同名', sourceKey: 'missing' }, expected: 'current' },
  { pick: { workflow: '同名' }, expected: null },
])('等待目录后按来源恢复工作流，兼容旧版名称记录 $pick', async ({ pick, expected }) => {
  await render(pick, null)
  expect(view.restored).toBe(false)
  await render(pick, [
    { name: '新名', sourceKey: 'key' },
    { name: '同名', sourceKey: 'another' },
  ])
  expect(view.restored).toBe(true)
  expect(selected).toBe(expected)
})
