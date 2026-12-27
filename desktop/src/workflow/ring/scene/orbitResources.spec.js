import { afterEach, expect, it, vi } from 'vitest'
import {
  createOrbitSurface,
  manageTargets,
  syncOrbitSize,
  watchDensity,
  webGLContext,
} from './orbitResources.js'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

it('uses a colour-only WebGL surface and allows a fallback when blocked', () => {
  const gl = {}
  const getContext = vi
    .fn()
    .mockImplementationOnce(() => {
      throw Error('unavailable')
    })
    .mockReturnValueOnce(gl)
    .mockReturnValue(null)
  expect(webGLContext({ getContext })).toBe(gl)
  expect(getContext.mock.calls.map(([kind]) => kind)).toEqual(['webgl2', 'webgl'])
  for (const [, options] of getContext.mock.calls) {
    expect(options).toMatchObject({ depth: false, stencil: false, antialias: false, alpha: true })
  }
  expect(webGLContext({ getContext })).toBeNull()
})

it('reuses the original canvas when WebGL was never acquired', () => {
  const ctx = {}
  const canvas = { getContext: (kind) => (kind === '2d' ? ctx : null) }
  expect(createOrbitSurface(canvas, false)).toEqual({ canvas, ctx })
})

it.each([false, true])('releases a failed Three renderer on startup (desktop=%s)', (desktop) => {
  // Exercise Three's actual constructor with the null precision seen on Windows.
  const loseContext = vi.fn()
  const gl = {
    isContextLost: () => false,
    getContextAttributes: () => ({ alpha: true }),
    getShaderPrecisionFormat: vi.fn(() => null),
    getExtension: (name) => (name === 'WEBGL_lose_context' ? { loseContext } : null),
  }
  const ctx = {}
  const fresh = { getContext: vi.fn(() => ctx) }
  const canvas = Object.assign(new EventTarget(), {
    getContext: (kind) => (kind === 'webgl2' ? gl : null),
    cloneNode: vi.fn(() => fresh),
    replaceWith: vi.fn(),
  })
  if (desktop) {
    expect(() => createOrbitSurface(canvas, true)).toThrow()
    expect(canvas.cloneNode).not.toHaveBeenCalled()
    expect(canvas.replaceWith).not.toHaveBeenCalled()
    expect(fresh.getContext).not.toHaveBeenCalled()
  } else {
    expect(createOrbitSurface(canvas, false)).toEqual({ canvas: fresh, ctx })
    expect(canvas.cloneNode).toHaveBeenCalledWith(false)
    expect(fresh.getContext).toHaveBeenCalledWith('2d', { alpha: false })
    expect(canvas.replaceWith).toHaveBeenCalledWith(fresh)
  }
  expect(gl.getShaderPrecisionFormat).toHaveBeenCalled()
  expect(loseContext).toHaveBeenCalledOnce()
})

it('catches a resize missed during context loss without reallocating unchanged buffers', () => {
  let current = [1320, 806, 1]
  const renderer = {
    getSize: (size) => size.set(current[0], current[1]),
    getPixelRatio: () => current[2],
    setDrawingBufferSize: vi.fn((...size) => {
      current = size
    }),
  }
  const composer = { setSize: vi.fn(), setPixelRatio: vi.fn() }
  // Both calls see the same DOM size after recovery.
  syncOrbitSize(renderer, composer, 1152, 700, 1)
  syncOrbitSize(renderer, composer, 1152, 700, 1)
  expect(renderer.setDrawingBufferSize).toHaveBeenCalledOnce()
  expect(composer.setSize).toHaveBeenCalledWith(1152, 700)
  syncOrbitSize(renderer, composer, 1152, 700, 1.5)
  expect(current).toEqual([1152, 700, 1.5])
  expect(composer.setPixelRatio).toHaveBeenCalledWith(1.5)
  expect(composer.setSize).toHaveBeenCalledOnce()
})

it('parks only transient colour targets and cancels pending releases on exit', () => {
  vi.useFakeTimers()
  const targets = Array.from({ length: 13 }, () => ({ depthBuffer: true, dispose: vi.fn() }))
  const [renderTarget1, renderTarget2, renderTargetBright, ...levels] = targets
  const life = new AbortController()
  const show = manageTargets(
    { renderTarget1, renderTarget2 },
    {
      renderTargetBright,
      renderTargetsHorizontal: levels.slice(0, 5),
      renderTargetsVertical: levels.slice(5),
    },
    life.signal,
  )
  expect(targets.every((t) => !t.depthBuffer)).toBe(true)
  show(false)
  vi.advanceTimersByTime(1000)
  show(true)
  vi.advanceTimersByTime(2000)
  for (const t of targets) expect(t.dispose).not.toHaveBeenCalled()
  show(false)
  vi.advanceTimersByTime(900)
  show(false)
  vi.advanceTimersByTime(900)
  for (const t of targets) expect(t.dispose).toHaveBeenCalledOnce()
  show(true)
  show(false)
  life.abort()
  vi.runAllTimers()
  for (const t of targets) expect(t.dispose).toHaveBeenCalledOnce()
})

it('re-arms the monitor density query and detaches it on unmount', () => {
  const life = new AbortController()
  const queries = []
  vi.stubGlobal('window', { devicePixelRatio: 1 })
  vi.stubGlobal('matchMedia', (name) => {
    const events = new EventTarget()
    queries.push({ name, events })
    return events
  })
  const change = vi.fn()
  watchDensity(life.signal, change)
  window.devicePixelRatio = 1.5
  queries[0].events.dispatchEvent(new Event('change'))
  expect(queries[1].name).toBe('(resolution: 1.5dppx)')
  window.devicePixelRatio = 2
  queries[1].events.dispatchEvent(new Event('change'))
  expect(queries[2].name).toBe('(resolution: 2dppx)')
  life.abort()
  queries[2].events.dispatchEvent(new Event('change'))
  expect(change).toHaveBeenCalledTimes(2)
})
