import { afterEach, expect, it, vi } from 'vitest'
import { invoke } from '../shell'
import { rpcTarget } from '../../../src/shared/wire'
import type { EditorActions } from './Studio'
import { returnToEditor, saveBeforeLeaving, showProgress, taskSource } from './goTasks'

vi.mock('../shell', () => ({ invoke: vi.fn() }))

const send = vi.mocked(invoke)
const root = '/repo'
const ref = '.specrune/tasks/test'
const file = { name: '同名', nodeCount: 0, updatedAt: 3 }
const row = { ...file, workspace: root, readonly: true as const, sourceRef: ref, sourceKey: 'new' }
const source = taskSource([row], root, ref)

function actions() {
  return {
    flush: vi.fn(async () => true),
    openInstance: vi.fn(async (_id: string, _current?: () => boolean) => true),
    refreshProgress: vi.fn(async () => {}),
    openTemplate: vi.fn(async () => {}),
    workflows: vi.fn(async () => [row, file]),
    preferTemplate: vi.fn(),
    add: vi.fn(),
    create: vi.fn(async () => {}),
  } satisfies EditorActions
}

afterEach(() => vi.resetAllMocks())

it('addresses tasks by workspace + reference and rejects ambiguous file or stale entries', () => {
  const other = { ...row, workspace: '/other', sourceKey: 'other' }
  expect(taskSource([file, other, row], root, ref)).toEqual(source)
  expect(() => taskSource([file, other], root, ref)).toThrow('SpecRune')
  expect(() => taskSource([{ ...row, sourceKey: undefined }], root, ref)).toThrow('SpecRune')
})

it('opens the matching live instance using the upstream typed run/list channel', async () => {
  const canvas = actions()
  send.mockResolvedValueOnce({
    ok: true,
    value: {
      instances: [
        { id: 'old', sourceKey: 'old', cwd: root },
        { id: 'foreign', sourceKey: 'new', cwd: '/foreign' },
        { id: 'match', sourceKey: 'new', cwd: root },
      ],
    },
  })
  await showProgress(canvas, root, source, () => true, true)
  expect(send).toHaveBeenCalledExactlyOnceWith('workflow_request', {
    root,
    request: { method: 'rpc', target: rpcTarget('run/list'), args: { all: true } },
  })
  expect(canvas.openInstance).toHaveBeenCalledExactlyOnceWith('match', expect.any(Function))
  expect(canvas.openTemplate).not.toHaveBeenCalled()
})

it('previews once, then probes without resetting the viewport or creating runs', async () => {
  const canvas = actions()
  send.mockResolvedValue({ ok: true, value: { instances: [] } })
  await showProgress(canvas, root, source, () => true, true)
  await showProgress(canvas, root, source, () => true, false)
  expect(canvas.openTemplate).toHaveBeenCalledExactlyOnceWith('同名', 'new', 'progress')
  expect(canvas.openInstance).not.toHaveBeenCalled()
  expect(canvas.create).not.toHaveBeenCalled()
})

it('opens history without a running badge and resumes after a live client returns', async () => {
  const canvas = actions()
  const instance = { id: 'match', sourceKey: 'new', cwd: root }
  send.mockResolvedValue({ ok: true, value: { instances: [{ ...instance, restored: true }] } })
  await showProgress(canvas, root, source, () => true, true)
  await showProgress(canvas, root, source, () => true, false)
  expect(canvas.openTemplate).toHaveBeenCalledExactlyOnceWith('同名', 'new', 'progress')
  expect(canvas.openInstance).not.toHaveBeenCalled()
  send.mockResolvedValueOnce({ ok: true, value: { instances: [instance] } })
  await showProgress(canvas, root, source, () => true, false)
  expect(canvas.openInstance).toHaveBeenCalledExactlyOnceWith('match', expect.any(Function))
})

it('does not apply a late probe after switching tasks', async () => {
  const canvas = actions()
  send.mockResolvedValue({
    ok: true,
    value: { instances: [{ id: 'late', sourceKey: 'new', cwd: root }] },
  })
  let mounted = true
  const pending = showProgress(canvas, root, source, () => mounted, true)
  mounted = false
  await pending
  expect(canvas.openTemplate).not.toHaveBeenCalled()
  expect(canvas.openInstance).not.toHaveBeenCalled()
})

it('cancels a pending instance lookup as soon as the user picks a workflow', async () => {
  const canvas = actions()
  send.mockResolvedValue({
    ok: true,
    value: { instances: [{ id: 'late', sourceKey: 'new', cwd: root }] },
  })
  let following = true
  canvas.openInstance.mockImplementationOnce(async (_, current) => {
    following = false
    expect(current?.()).toBe(false)
    return false
  })
  await showProgress(canvas, root, source, () => following, true)
  expect(canvas.openInstance).toHaveBeenCalledOnce()
  expect(canvas.openTemplate).not.toHaveBeenCalled()
})

it('requires a successful flush before switching and restores an editable file', async () => {
  const canvas = actions()
  canvas.flush.mockResolvedValueOnce(false)
  await expect(saveBeforeLeaving(canvas)).rejects.toThrow('保存')
  expect(await saveBeforeLeaving(canvas)).toBe(canvas)
  await returnToEditor(canvas)
  expect(canvas.openTemplate).toHaveBeenCalledExactlyOnceWith(file.name)
  canvas.workflows.mockResolvedValueOnce([row])
  await returnToEditor(canvas)
  expect(canvas.create).toHaveBeenCalledOnce()
})
