import { afterEach, expect, it, vi } from 'vitest'
import { createFrameLoop, watchPage } from './orbitLifecycle.js'

afterEach(() => vi.unstubAllGlobals())

it('suspends cached pages, restores only when visible and releases listeners on unload', () => {
  const life = new AbortController()
  const page = new EventTarget()
  const doc = Object.assign(new EventTarget(), { hidden: false })
  vi.stubGlobal('window', page)
  vi.stubGlobal('document', doc)
  const show = vi.fn()
  const dispose = vi.fn(() => life.abort())
  const refresh = watchPage(life.signal, show, dispose)
  const hide = (persisted) =>
    page.dispatchEvent(Object.assign(new Event('pagehide'), { persisted }))
  refresh()
  expect(show).toHaveBeenLastCalledWith(true)
  hide(true)
  expect(show).toHaveBeenLastCalledWith(false)
  expect(dispose).not.toHaveBeenCalled()
  refresh() // an incoming scene while the document is still cached
  expect(show).toHaveBeenLastCalledWith(false)
  doc.hidden = true
  page.dispatchEvent(new Event('pageshow'))
  expect(show).toHaveBeenLastCalledWith(false)
  doc.hidden = false
  doc.dispatchEvent(new Event('visibilitychange'))
  expect(show).toHaveBeenLastCalledWith(true)
  hide(false)
  show.mockClear()
  hide(false)
  doc.dispatchEvent(new Event('visibilitychange'))
  expect(show).not.toHaveBeenCalled()
  expect(dispose).toHaveBeenCalledOnce()
})

it('coalesces camera and hover requests, sleeps once settled and never advances by hidden time', () => {
  let now = 0
  let id = 0
  const callbacks = new Map()
  vi.stubGlobal('performance', { now: () => now })
  vi.stubGlobal('requestAnimationFrame', (fn) => {
    callbacks.set(id, fn)
    return id++
  })
  vi.stubGlobal('cancelAnimationFrame', (handle) => callbacks.delete(handle))
  function advance(ms) {
    now += ms
    const frames = Array.from(callbacks.values())
    callbacks.clear()
    for (const fn of frames) fn(now)
  }
  const frame = vi.fn().mockReturnValueOnce(true).mockReturnValue(false)
  const loop = createFrameLoop(frame, 50)
  loop.wake()
  loop.wake()
  expect(callbacks.size).toBe(1)
  advance(10)
  expect(frame).not.toHaveBeenCalled()
  advance(10)
  advance(25)
  expect(frame.mock.calls).toEqual([[0.02], [0.025]])
  expect(callbacks.size).toBe(0)
  advance(60000)
  loop.wake()
  advance(20)
  expect(frame).toHaveBeenLastCalledWith(0.02)
  loop.wake()
  loop.stop()
  advance(50)
  expect(frame).toHaveBeenCalledTimes(3)
  expect(callbacks.size).toBe(0)
})
