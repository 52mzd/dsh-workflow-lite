import { invoke } from '@tauri-apps/api/core'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RunWrites } from '../../src/client/app/runWrites'
import { closeHandler } from './close'

vi.mock('@tauri-apps/api/core', () => ({ invoke: vi.fn() }))
const send = vi.mocked(invoke)

beforeEach(() => {
  vi.stubGlobal('document', { body: { inert: false } })
})

afterEach(() => {
  vi.useRealTimers()
  vi.resetAllMocks()
  vi.unstubAllGlobals()
})

describe('Save before closing Workflow Lite', () => {
  it('waits for the current editor and holds changes through native confirmation', async () => {
    vi.useFakeTimers()
    const flush = vi.fn(
      () => new Promise<boolean>((resolve) => setTimeout(() => resolve(true), 2_000)),
    )
    const editor = { current: { flush: vi.fn(async () => false) } }
    const close = closeHandler(editor, vi.fn())
    editor.current = { flush }
    send.mockImplementation(() => new Promise((resolve) => setTimeout(() => resolve(false), 500)))
    const pending = close('first')
    expect(flush).toHaveBeenCalledOnce()
    expect(document.body.inert).toBe(true)
    await vi.advanceTimersByTimeAsync(1_500)
    await close('first')
    expect(flush).toHaveBeenCalledOnce()
    expect(send).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(500)
    expect(send).toHaveBeenCalledExactlyOnceWith('workflow_close_result', {
      id: 'first',
      saved: true,
    })
    expect(document.body.inert).toBe(true)
    await vi.advanceTimersByTimeAsync(500)
    await pending
    expect(document.body.inert).toBe(false)
  })

  it('cancels on a conflict or thrown write, then allows a successful retry', async () => {
    const notify = vi.fn()
    const flush = vi
      .fn<() => Promise<boolean>>()
      .mockResolvedValueOnce(false)
      .mockRejectedValueOnce(Error('disk full'))
      .mockResolvedValueOnce(true)
    const close = closeHandler({ current: { flush } }, notify)
    send.mockResolvedValueOnce(false).mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    for (const id of ['conflict', 'error']) {
      await close(id)
      expect(send).toHaveBeenLastCalledWith('workflow_close_result', { id, saved: false })
      expect(document.body.inert).toBe(false)
    }
    expect(notify).toHaveBeenCalledTimes(2)
    await close('retry')
    expect(send).toHaveBeenLastCalledWith('workflow_close_result', { id: 'retry', saved: true })
    expect(document.body.inert).toBe(true)
  })

  it('reports no pending edits while the editor is still loading and recovers from IPC errors', async () => {
    const notify = vi.fn()
    const close = closeHandler({ current: null }, notify)
    send.mockRejectedValueOnce(Error('unavailable'))
    await close('loading')
    expect(send).toHaveBeenCalledWith('workflow_close_result', { id: 'loading', saved: true })
    expect(document.body.inert).toBe(false)
    expect(notify).toHaveBeenCalledWith(expect.stringContaining('unavailable'))
  })

  it('unlocks on timeout and ignores the late write', async () => {
    vi.useFakeTimers()
    const flush = () => new Promise<boolean>((resolve) => setTimeout(() => resolve(true), 30_000))
    const close = closeHandler({ current: { flush } }, vi.fn())
    const pending = close('slow')
    await vi.advanceTimersByTimeAsync(15_000)
    await pending
    expect(document.body.inert).toBe(false)
    await vi.advanceTimersByTimeAsync(15_000)
    expect(send).toHaveBeenCalledExactlyOnceWith('workflow_close_result', {
      id: 'slow',
      saved: false,
    })
  })

  it('keeps the instance draft on timeout and waits for the same save on a second close', async () => {
    vi.useFakeTimers()
    const storage = { getItem: () => null, setItem: vi.fn(), removeItem: vi.fn() }
    vi.stubGlobal('window', { localStorage: storage, clearTimeout })
    const writes = new RunWrites()
    const instance = writes.draft('run-a')
    const edits = [{ path: ['status'], from: 'running', to: 'waiting' }]
    instance.writeDraft('run-a', edits, 'review')
    const save = vi.fn(
      () =>
        new Promise<{ notified: boolean; mtime: number }>((resolve) => {
          setTimeout(() => resolve({ notified: false, mtime: 1 }), 18_000)
        }),
    )
    const saving = writes.track(instance.save({ id: 'run-a', edits, note: 'review' }, save))
    const flush = () => writes.flush(async () => true)
    const close = closeHandler({ current: { flush } }, vi.fn())
    send.mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    const first = close('timeout')
    await vi.advanceTimersByTimeAsync(15_000)
    await first
    expect(send).toHaveBeenLastCalledWith('workflow_close_result', { id: 'timeout', saved: false })
    expect(document.body.inert).toBe(false)
    expect(storage.setItem).toHaveBeenCalledWith(
      'workflow-lite.run-draft.run-a',
      JSON.stringify({ edits, note: 'review' }),
    )
    expect(storage.removeItem).not.toHaveBeenCalled()
    const retry = close('retry')
    await vi.advanceTimersByTimeAsync(2_999)
    expect(send).toHaveBeenCalledOnce()
    await vi.advanceTimersByTimeAsync(1)
    await Promise.all([saving, retry])
    expect(save).toHaveBeenCalledOnce()
    expect(storage.removeItem).toHaveBeenCalledWith('workflow-lite.run-draft.run-a')
    expect(send).toHaveBeenLastCalledWith('workflow_close_result', { id: 'retry', saved: true })
  })

  it('does not let an expired request unlock a retry while confirmation is pending', async () => {
    vi.useFakeTimers()
    const close = closeHandler({ current: null }, vi.fn())
    send
      .mockImplementationOnce(() => new Promise((resolve) => setTimeout(() => resolve(false), 100)))
      .mockImplementationOnce(() => new Promise((resolve) => setTimeout(() => resolve(false), 300)))
    const old = close('expired')
    await vi.advanceTimersByTimeAsync(1)
    const retry = close('retry')
    await vi.advanceTimersByTimeAsync(100)
    await old
    expect(document.body.inert).toBe(true)
    await vi.advanceTimersByTimeAsync(300)
    await retry
    expect(document.body.inert).toBe(false)
  })
})
