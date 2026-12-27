import { WebGLRenderer } from 'three'
import { expect, it, onTestFinished, vi } from 'vitest'
import { createOrbit } from './orbit.js'

// Keep Three's real geometry, projection and animation. Only skip GPU work.
vi.mock('three', async (original) => ({
  ...(await original()),
  WebGLRenderer: class {
    capabilities = { getMaxAnisotropy: () => 1 }
    getSize(size) {
      return size.set(1320, 806)
    }
    getPixelRatio() {
      return 1
    }
    render(scene, camera) {
      scene.updateMatrixWorld()
      camera.updateMatrixWorld()
    }
    setClearColor() {}
    dispose() {}
    forceContextLoss() {}
  },
}))
vi.mock('three/examples/jsm/postprocessing/EffectComposer.js', () => ({ EffectComposer: null }))

const noop = () => {}
const gradient = () => ({ addColorStop: noop })
function element() {
  const children = new Map()
  const captures = new Set()
  return Object.assign(new EventTarget(), {
    clientWidth: 1320,
    clientHeight: 806,
    getBoundingClientRect: () => ({ width: 1320, height: 806 }),
    dataset: {},
    style: { setProperty: noop },
    classList: { add: noop, remove: noop, toggle: noop },
    appendChild: noop,
    querySelectorAll: () => [],
    querySelector(selector) {
      if (!children.has(selector)) {
        const child = element()
        child.replaceWith = (next) => children.set(selector, next)
        children.set(selector, child)
      }
      return children.get(selector)
    },
    cloneNode: element,
    ownerDocument: { createElement: element },
    setPointerCapture: (id) => captures.add(id),
    hasPointerCapture: (id) => captures.has(id),
    releasePointerCapture: (id) => captures.delete(id),
    getContext() {
      return new Proxy(
        {
          canvas: this,
          measureText: () => ({ width: 55 }),
          createRadialGradient: gradient,
          createLinearGradient: gradient,
          getImageData(x, y, width, height) {
            return this.createImageData(width, height)
          },
          createImageData: (width, height) => ({
            width,
            height,
            data: new Uint8ClampedArray(width * height * 4),
          }),
        },
        { get: (target, key) => target[key] ?? noop },
      )
    },
  })
}

function fixture(initialGL, reducedMotion = false) {
  const host = element()
  const original = host.querySelector('#gl')
  if (initialGL === null) {
    const ctx = original.getContext('2d')
    original.getContext = (kind) => (kind === '2d' ? ctx : null)
  } else if (initialGL) original.getContext = (kind) => (kind === 'webgl2' ? initialGL : null)
  const life = new AbortController()
  onTestFinished(() => {
    life.abort()
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })
  vi.stubGlobal(
    'document',
    Object.assign(element(), { createElement: element, fonts: new EventTarget() }),
  )
  vi.stubGlobal('window', { devicePixelRatio: 1 })
  vi.stubGlobal('matchMedia', () => Object.assign(new EventTarget(), { matches: reducedMotion }))
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      disconnect() {}
    },
  )
  let now = 0
  let frame
  vi.stubGlobal('performance', { now: () => now })
  vi.stubGlobal('requestAnimationFrame', (fn) => (frame = fn))
  vi.stubGlobal('cancelAnimationFrame', () => (frame = null))
  const advance = (frames = 120) => {
    for (let i = 0; i < frames; i++) {
      now += 20
      const tick = frame
      frame = null
      tick?.(now)
    }
  }
  const ui = { back: vi.fn(), resizeUI: noop, paintHeat: noop, paintStats: noop, paintRows: noop }
  const orbit = createOrbit(host, host, ui, life.signal)
  const canvas = host.querySelector('#gl')
  orbit.chooseCamera(1)
  orbit.play(true)
  advance(orbit.software ? 3 : 120)
  function event(type, data, target = host.querySelector('#gl')) {
    target.dispatchEvent(Object.assign(new Event(type, { cancelable: true }), data))
  }
  const pointer = (type, pointerId, clientX = 660) =>
    event(type, { button: 0, pointerId, clientX, clientY: 380 })
  return { orbit, host, original, canvas, ui, advance, event, pointer, dispose: () => life.abort() }
}

it('renders and picks on the replacement canvas when WebGL starts lost', () => {
  const { orbit, original, canvas, ui, pointer } = fixture({ isContextLost: () => true })
  expect(orbit.software).toBe(true)
  expect(canvas).not.toBe(original)
  expect(canvas.dataset.renderer).toBe('canvas')
  expect([canvas.width, canvas.height]).toEqual([1320, 806])
  expect(orbit.sectorAt(...orbit.project(3, 2.52))).toBe(3)
  original.dispatchEvent(new Event('webglcontextlost'))
  expect(orbit.glOK).toBe(true)
  pointer('pointerdown', 1)
  pointer('pointerup', 1)
  expect(ui.back).toHaveBeenCalledOnce()
})

it('disposes the renderer if the context is lost during construction', () => {
  const dispose = vi.spyOn(WebGLRenderer.prototype, 'dispose')
  onTestFinished(() => dispose.mockRestore())
  const { orbit } = fixture({
    isContextLost: vi.fn().mockReturnValueOnce(false).mockReturnValue(true),
    getExtension: () => null,
  })
  expect(dispose).toHaveBeenCalledOnce()
  expect(orbit.software).toBe(true)
})

it('keeps clipped HUD paths off the canvas centre when dragging a zoomed close-up', () => {
  const { orbit, canvas, advance, event, pointer } = fixture(null, true)
  const ctx = canvas.getContext('2d')
  const hits = { fill: 0, stroke: 0 }
  const draws = { fill: 0, stroke: 0 }
  let centre, other
  ctx.beginPath = () => {
    centre = other = false
  }
  ctx.lineTo = ctx.moveTo = (x, y) => {
    if (x === canvas.width / 2 && y === canvas.height / 2) centre = true
    else other = true
  }
  for (const kind of ['fill', 'stroke']) {
    ctx[kind] = () => {
      draws[kind]++
      if (centre && other) hits[kind]++
    }
  }
  orbit.chooseCamera(3)
  event('wheel', { deltaY: -650 })
  advance(3)
  expect(hits).toEqual({ fill: 0, stroke: 0 })
  const before = { ...draws }
  pointer('pointerdown', 1, 420)
  pointer('pointermove', 1, 730)
  advance(3)
  pointer('pointerup', 1, 730)
  expect(orbit.manual).toBe(true)
  expect(draws.fill).toBeGreaterThan(before.fill)
  expect(draws.stroke).toBeGreaterThan(before.stroke)
  expect(hits).toEqual({ fill: 0, stroke: 0 })
})

it('drops unfinished and missed visits while WebGL is lost, then plays only new visits', () => {
  const { orbit, advance, event } = fixture()
  orbit.pulseVisit(1, 2, false)
  expect(orbit.AG[2].hitT).toBe(1)
  event('webglcontextlost')
  expect(orbit.glOK).toBe(false)
  for (let i = 0; i < 100; i++) orbit.pulseVisit(2, 3, true)
  expect(orbit.AG[3].hitT).toBe(0)
  event('webglcontextrestored')
  expect(orbit.glOK).toBe(true)
  orbit.pulseVisit(3, 4, true)
  advance()
  expect(orbit.AG[2].flash).toBe(0)
  expect(orbit.AG[3].flash).toBe(0)
  expect(orbit.AG[4].flash).toBeGreaterThan(0)
})

it('resumes the same paused scene on Canvas after a persistent WebGL loss', () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  const release = vi.spyOn(WebGLRenderer.prototype, 'dispose')
  onTestFinished(() => release.mockRestore())
  const { orbit, host, canvas, event, pointer, advance, dispose } = fixture(undefined, true)
  orbit.chooseCamera(2)
  advance(1)
  event('webglcontextlost')
  orbit.focus = 3
  orbit.AG[3].item = { id: '2.2' }
  host.getBoundingClientRect = () => ({ width: 1152, height: 700 })
  vi.advanceTimersByTime(2999)
  expect(host.querySelector('#gl')).toBe(canvas)
  expect(orbit.glOK).toBe(false)
  vi.advanceTimersByTime(1)
  const replacement = host.querySelector('#gl')
  expect(replacement.dataset.renderer).toBe('canvas')
  expect(replacement).not.toBe(canvas)
  expect(release).toHaveBeenCalledOnce()
  expect(host.querySelector('#glFail').hidden).toBe(true)
  expect(orbit).toMatchObject({ software: true, glOK: true, paused: true, modeI: 2 })
  expect(orbit.AG[orbit.focus].item.id).toBe('2.2')
  // The fallback keeps its 20 fps ceiling and resumes picking only after drawing.
  advance(2)
  expect([replacement.width, replacement.height]).toEqual([1, 1])
  expect(orbit.hitNode(576, 330)).toBe(-1)
  advance(1)
  expect([replacement.width, replacement.height]).toEqual([1152, 700])
  expect(orbit.sectorAt(...orbit.project(3, 2.52))).toBe(3)
  event('webglcontextrestored', {}, canvas)
  event('webglcontextlost', {}, canvas)
  expect(orbit.glOK).toBe(true)
  expect(host.querySelector('#gl')).toBe(replacement)
  event('pointerdown', { button: 0, pointerId: 1, clientX: 560, clientY: 350 }, canvas)
  expect(replacement.hasPointerCapture(1)).toBe(false)
  pointer('pointerdown', 2, 560)
  pointer('pointermove', 2, 700)
  pointer('pointerup', 2, 700)
  expect(orbit.manual).toBe(true)
  orbit.play(false)
  vi.advanceTimersByTime(1500)
  expect([replacement.width, replacement.height]).toEqual([1, 1])
  orbit.play(true)
  advance(3)
  expect([replacement.width, replacement.height]).toEqual([1152, 700])
  dispose()
  expect(release).toHaveBeenCalledOnce()
  expect(vi.getTimerCount()).toBe(0)
})

it('cancels the fallback on quick WebGL recovery and on disposal during a later loss', () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  const { orbit, canvas, host, event, advance, dispose } = fixture()
  event('webglcontextlost')
  vi.advanceTimersByTime(2900)
  event('webglcontextrestored')
  vi.advanceTimersByTime(5000)
  advance(1)
  expect(orbit.glOK).toBe(true)
  expect(orbit.software).toBe(false)
  expect(host.querySelector('#gl')).toBe(canvas)
  event('webglcontextlost')
  dispose()
  expect(vi.getTimerCount()).toBe(0)
  vi.advanceTimersByTime(5000)
  expect(host.querySelector('#gl')).toBe(canvas)
})

it('allows a late WebGL recovery if the host also blocks 2D', () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  const { orbit, host, canvas, event, advance } = fixture()
  canvas.cloneNode = () => ({
    getContext() {
      throw new Error('2D blocked')
    },
  })
  event('webglcontextlost')
  vi.advanceTimersByTime(5000)
  expect(orbit.glOK).toBe(false)
  expect(host.querySelector('#gl')).toBe(canvas)
  event('webglcontextrestored')
  advance(1)
  expect(orbit.hitNode(660, 380)).toBe(0)
  expect(orbit.software).toBe(false)
})

it.each(['chart', 'page'])(
  'waits until the %s uncovers the ring before drawing on Canvas',
  (cover) => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { orbit, host, event, advance, ui } = fixture()
    function show(visible) {
      if (cover === 'page') return orbit.play(visible)
      ui.graphMode = !visible
      orbit.needsT = visible ? 0.8 : 0
    }
    event('webglcontextlost')
    show(false)
    vi.advanceTimersByTime(5000)
    const canvas = host.querySelector('#gl')
    expect(orbit.software).toBe(true)
    advance(3)
    expect([canvas.width, canvas.height]).toEqual([1, 1])
    show(true)
    advance(3)
    expect([canvas.width, canvas.height]).toEqual([1320, 806])
  },
)

it('skips visit animation while hidden, without a viewport, in the chart or paused', () => {
  const { orbit, host, ui, advance } = fixture()
  orbit.play(false)
  orbit.pulseVisit(1, 2, false)
  host.clientWidth = 0
  orbit.play(true)
  orbit.pulseVisit(2, 3, false)
  orbit.play(false)
  host.clientWidth = 1320
  ui.graphMode = true
  orbit.play(true)
  orbit.pulseVisit(3, 4, false)
  ui.graphMode = false
  orbit.action('pause')
  orbit.pulseVisit(4, 5, false)
  orbit.action('pause')
  orbit.pulseVisit(5, 6, false)
  advance()
  for (const slot of [2, 3, 4, 5]) expect(orbit.AG[slot].flash).toBe(0)
  expect(orbit.AG[6].flash).toBeGreaterThan(0)
})

it('cancels captured pointers and ignores picking, dragging and zoom on a lost projection', () => {
  const { orbit, canvas, ui, advance, event, pointer } = fixture()
  orbit.action('pause')
  advance()
  const before = orbit.project(1, 2.52)
  expect(orbit.hitNode(660, 380)).toBe(0)
  pointer('pointerdown', 1)
  event('webglcontextlost')
  expect(canvas.hasPointerCapture(1)).toBe(false)
  expect(orbit.hitNode(660, 380)).toBe(-1)
  pointer('pointerdown', 2)
  pointer('pointerup', 2)
  pointer('pointerdown', 3)
  pointer('pointermove', 3, 840)
  event('wheel', { deltaY: 300 })
  event('webglcontextrestored')
  expect(orbit.hitNode(660, 380)).toBe(-1)
  advance()
  pointer('pointerup', 1)
  pointer('pointerup', 3)
  expect(orbit.manual).toBe(false)
  orbit.project(1, 2.52).forEach((v, i) => expect(v).toBeCloseTo(before[i], 1))
  expect(ui.back).not.toHaveBeenCalled()
  pointer('pointerdown', 4)
  pointer('pointerup', 4)
  expect(ui.back).toHaveBeenCalledOnce()
  event('wheel', { deltaY: 300 })
  advance()
  expect(orbit.project(1, 2.52)[0]).not.toBeCloseTo(before[0], 1)
  pointer('pointerdown', 5)
  pointer('pointermove', 5, 840)
  expect(orbit.manual).toBe(true)
})
