import { afterEach, expect, it, vi } from 'vitest'
import { pollWorkbench } from './workbenchPoll'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('retires a hidden read, refreshes on return and retries a disconnected workspace once per tick', async () => {
  vi.useFakeTimers()
  const doc = Object.assign(new EventTarget(), { hidden: false })
  const visible = (value: boolean) => {
    doc.hidden = !value
    doc.dispatchEvent(new Event('visibilitychange'))
  }
  vi.stubGlobal('document', doc)
  vi.stubGlobal('window', globalThis)
  const invalidate = vi.fn()
  const fail = vi.fn()
  let late!: (error: Error) => void
  const read = vi.fn(async () => {})
  read.mockImplementationOnce(() => new Promise<void>((_, reject) => (late = reject)))
  read.mockRejectedValueOnce(Error('offline'))
  const stop = pollWorkbench(read, invalidate, fail)
  visible(false)
  await vi.advanceTimersByTimeAsync(12000)
  expect(invalidate).toHaveBeenCalledOnce()
  visible(true)
  expect(read).toHaveBeenCalledOnce()
  late(Error('obsolete'))
  await vi.advanceTimersByTimeAsync(0)
  expect(read).toHaveBeenCalledTimes(2)
  expect(fail).toHaveBeenCalledExactlyOnceWith(Error('offline'))
  await vi.advanceTimersByTimeAsync(1200)
  expect(read).toHaveBeenCalledTimes(3)
  visible(false)
  await vi.advanceTimersByTimeAsync(12000)
  expect(read).toHaveBeenCalledTimes(3)
  visible(true)
  expect(read).toHaveBeenCalledTimes(4)
  stop()
  visible(false)
  visible(true)
  await vi.advanceTimersByTimeAsync(12000)
  expect(read).toHaveBeenCalledTimes(4)
})
