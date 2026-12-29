import { expect, it, vi } from 'vitest'
import { paintRows, placements } from './desktopOrbitModel.js'
import { createRim, rimSlot } from './desktopOrbitRim.js'

function fixture(mode, count = 3) {
  const positions = placements(mode, count)
  const scene = {
    mode,
    rev: 8,
    visit: 3,
    pulse: [1, 0],
    rows: positions.slots.map((_, i) => ({ title: '行' + i, detail: 'Codex', current: i === 0 })),
    inks: ['#4ce8bf', '#fe7796', '#6baeff'],
    trail: [
      { index: 0, title: '2.2 复审', at: '22:09' },
      { index: 1, title: '2.3 修复', at: '22:08' },
      { index: 0, title: '2.2 初审', at: '22:07' },
    ],
  }
  const o = {
    W: 600,
    H: 480,
    AG: Array.from({ length: 14 }, (_, i) => ({ i, col: '#ffffff', flash: 0, hitT: 0 })),
    chanN: new Array(6),
    slotVals: new Array(72),
    tape: [],
    pad: String,
    clearHint: vi.fn(),
    drawTape: vi.fn(),
    drawRing: vi.fn(),
    sectorAt: vi.fn(() => -1),
    project: () => [0, 0],
  }
  paintRows(o, mode, scene.rows, positions, scene.trail)
  const post = vi.fn()
  const rim = createRim(o, scene, positions, post)
  const focus = (index, rank = -1) => rim.receive({ type: 'focus', index, rank })
  function label(slot) {
    const ctx = { save() {}, restore() {}, fillRect: vi.fn() }
    const tone = rim.engrave(ctx, 100, slot)
    return { tone, marks: ctx.fillRect.mock.calls }
  }
  return { positions, scene, o, post, rim, focus, label }
}

it.each(['peek', 'projects', 'replay'])(
  'only changes the outer material in %s, then restores the original labels',
  (mode) => {
    const { positions, scene, o, post, focus, label } = fixture(mode)
    const snapshot = structuredClone([scene, o.AG, o.chanN, o.slotVals, o.tape])
    const [primary, other] = positions.slots
    const idle = positions.map.map((_, i) => label(i))
    expect(idle[primary].tone?.ink).toBe(mode === 'replay' ? undefined : scene.inks[0])
    expect(idle.every((item) => !item.marks.length)).toBe(true)
    focus(0)
    expect(label(primary).tone).toEqual({ ink: scene.inks[0], color: '#fff' })
    expect(label(other)).toEqual(idle[other])
    for (const [rank, at] of ['22:09', '22:07'].entries()) {
      focus(0, rank)
      expect(label(primary).tone.detail).toContain(at)
      const slot = positions.secondary[0][rank]
      if (slot != null) expect(label(slot).tone.detail).toBe(at)
    }
    focus(-1)
    expect(positions.map.map((_, i) => label(i))).toEqual(idle)
    expect([scene, o.AG, o.chanN, o.slotVals, o.tape]).toEqual(snapshot)
    expect(post).not.toHaveBeenCalled()
  },
)

it('distinguishes rounds by time and tick when no secondary slot is available', () => {
  const { positions, focus, label } = fixture('replay', 14)
  const [slot] = positions.slots
  expect(positions.secondary[0]).toEqual([])
  focus(0, 0)
  const latest = label(slot)
  focus(0, 1)
  const earlier = label(slot)
  expect(latest.tone.detail).toBe('2.2 复审 · 22:09')
  expect(earlier.tone.detail).toBe('2.2 初审 · 22:07')
  expect(latest.marks.at(-1)[0]).toBeGreaterThan(earlier.marks.at(-1)[0])
  focus(0, 2)
  expect(label(slot).marks).toEqual([])
})

it.each(['peek', 'projects', 'replay'])(
  'returns a local visit rank only for dated secondary inscriptions in %s',
  (mode) => {
    const { positions, scene, o, rim, focus } = fixture(mode)
    const pick = (slot) => {
      o.sectorAt.mockReturnValue(slot)
      return rim.pick(120, 130)
    }
    const [first, second] = positions.secondary[0]
    expect(pick(positions.slots[0])).toEqual({ index: 0 })
    expect(pick(first)).toEqual({ index: 0, rank: 0 })
    expect(pick(second)).toEqual({ index: 0, rank: 1 })
    expect(pick(positions.secondary[1][0])).toEqual({ index: 1, rank: 0 })
    expect(pick(positions.secondary[2][0])).toEqual({ index: 2 })
    o.hitNode = () => second
    expect(pick(-1)).toEqual({ index: 0 })
    scene.trail[2].at = ''
    expect(pick(second)).toEqual({ index: 0 })
    const last = positions.secondary[0].at(-1)
    const rank = positions.secondary[0].length
    while (scene.trail.length <= rank + 1)
      scene.trail.push({ index: 0, title: '审查', at: '22:00' })
    paintRows(o, mode, scene.rows, positions, scene.trail)
    focus(0, rank)
    expect(pick(last)).toEqual({ index: 0, rank })
    expect(pick(positions.slots[0])).toEqual({ index: 0 })
  },
)

it('tracks a moving rim under a stationary pointer and only posts row changes', () => {
  const { positions, o, post, rim, label } = fixture('peek')
  const [a, b] = positions.slots
  o.sectorAt.mockReturnValue(a)
  rim.receive({ type: 'hover', x: 0.25, y: 0.75 })
  expect(o.sectorAt).toHaveBeenCalledWith(150, 360, 2.29, 2.71)
  const draws = o.drawRing.mock.calls.length
  rim.project()
  expect(o.drawRing).toHaveBeenCalledTimes(draws)
  o.sectorAt.mockReturnValue(positions.secondary[0][0])
  rim.project()
  expect(label(a).tone.detail).toContain('复审')
  o.sectorAt.mockReturnValue(b)
  rim.project()
  expect(label(a).marks).toEqual([])
  expect(label(b).tone.color).toBe('#fff')
  rim.receive({ type: 'leave' })
  rim.project()
  expect(label(b).marks).toEqual([])
  expect(post.mock.calls).toEqual([0, 1, -1].map((index) => [{ type: 'hover', rev: 8, index }]))
})

it('clears during drag and ignores the hub, blank sectors and unbound scenes', () => {
  for (const count of [0, 1]) {
    const { o, positions, rim, post, label } = fixture('projects', count)
    const hover = { type: 'hover', x: 0.5, y: 0.5 }
    for (const slot of [0, -1, 12]) {
      o.sectorAt.mockReturnValue(slot)
      rim.receive(hover)
    }
    expect(post).not.toHaveBeenCalled()
    if (!count) continue
    const [primary] = positions.slots
    o.paused = true
    o.needsT = 0
    o.sectorAt.mockReturnValue(primary)
    rim.receive(hover)
    expect(o.needsT).toBeGreaterThan(0)
    rim.receive({ type: 'down' })
    rim.project()
    expect(label(primary).marks).toEqual([])
    expect(post.mock.calls.map(([m]) => m.index)).toEqual([0, -1])
  }
})

it('prefers the nearest projected label when an edge-on view collapses the strip', () => {
  const o = {
    project(slot, radius) {
      const a = (2 * Math.PI * slot) / 14 + 0.37
      return [300, 240 - (radius * Math.cos(a) * 80) / (1 + 0.1 * Math.sin(a))]
    },
    sectorAt: vi.fn(() => -1),
  }
  for (let i = 0; i < 14; i++) expect(rimSlot(o, 14, ...o.project(i, 2.52))).toBe(i)
  expect(o.sectorAt).not.toHaveBeenCalled()
})

async function withMonitor(check) {
  const { scene, positions, o } = fixture('replay')
  const sent = []
  const page = Object.assign(new EventTarget(), {
    nsgo: { postMessage: (data) => sent.push(JSON.parse(data)) },
  })
  const canvas = Object.assign(new EventTarget(), { setAttribute: vi.fn() })
  const host = { style: {}, querySelector: () => canvas }
  const doc = Object.assign(new EventTarget(), { getElementById: () => host })
  const send = (m) => page.dispatchEvent(new MessageEvent('message', { data: JSON.stringify(m) }))
  Object.assign(o, {
    glOK: true,
    paused: false,
    action: vi.fn((name) => {
      if (name === 'pause') o.paused = !o.paused
    }),
    play: vi.fn(),
    chooseCamera: vi.fn(),
    clearPulses: vi.fn(),
    sendSignal: vi.fn(),
  })
  o.sectorAt.mockReturnValue(positions.slots[0])
  vi.stubGlobal('window', page)
  vi.stubGlobal('document', doc)
  vi.stubGlobal('performance', { now: () => 0 })
  vi.doMock('./orbit.js', () => ({
    createOrbit: (_, __, { desktop }, signal) => Object.assign(o, { desktop, signal }),
  }))
  async function mount() {
    vi.resetModules()
    await import('./desktopOrbit.js')
    expect(canvas.setAttribute).toHaveBeenCalledWith(
      'aria-label',
      expect.stringContaining('Specrune Ring'),
    )
  }
  try {
    await mount()
    await check({ scene, positions, o, sent, send, doc, page, mount })
  } finally {
    page.dispatchEvent(new Event('pagehide'))
    vi.doUnmock('./orbit.js')
    vi.unstubAllGlobals()
  }
}

it('rejects stale host previews without restarting the camera, replay or pick route', async () => {
  await withMonitor(({ scene, positions, o, sent, send }) => {
    send({ type: 'scene', ...scene })
    o.drawRing.mockClear()
    const hover = { type: 'hover', x: 0.3, y: 0.8 }
    const focus = { type: 'focus', index: 1, rank: 0 }
    send({ ...hover, rev: scene.rev - 1 })
    send({ ...focus, rev: scene.rev - 1 })
    expect(o.drawRing).not.toHaveBeenCalled()
    send({ ...hover, rev: scene.rev })
    send({ ...focus, rev: scene.rev })
    expect(o.drawRing).toHaveBeenCalledTimes(2)
    expect(sent).toEqual([
      { type: 'ready' },
      { type: 'hover', rev: scene.rev, index: 0 },
      { type: 'hover', rev: scene.rev, index: -1 },
    ])
    o.sectorAt.mockReturnValue(positions.secondary[0][1])
    send({ ...hover, type: 'click', rev: scene.rev })
    expect(sent.at(-1)).toEqual({ type: 'pick', rev: scene.rev, index: 0, rank: 1 })
    for (const fn of [o.play, o.chooseCamera, o.clearPulses, o.sendSignal])
      expect(fn).toHaveBeenCalledTimes(1)

    // The project index and a task share the user's full-size camera.
    // Only crossing the preview boundary should select a new preset.
    let rev = scene.rev
    const show = (mode) => send({ type: 'scene', ...scene, rev: ++rev, mode })
    show('projects')
    expect(o.AG[0].label).toBe('3 个项目')
    show('replay')
    expect(o.AG[0].label).toBe('3 个步骤')
    expect(o.chooseCamera.mock.calls).toEqual([[2]])
    show('peek')
    show('projects')
    show('replay')
    expect(o.chooseCamera.mock.calls).toEqual([[2], [0], [2]])
  })
})

it('waits for both visibility signals and projects the latest paused scene immediately', async () => {
  await withMonitor(({ scene, o, sent, send, doc, page }) => {
    const visible = (value) => send({ type: 'visibility', visible: value })
    const hidden = (value) => {
      doc.hidden = value
      doc.dispatchEvent(new Event('visibilitychange'))
    }
    const project = () => o.desktop.onProjection({ setViewOffset() {} })
    send({ type: 'scene', ...scene, paused: true })
    project()
    expect(sent.at(-1)).toMatchObject({ type: 'projection', rev: 8 })
    visible(false)
    expect(o.play).toHaveBeenLastCalledWith(false)
    send({ type: 'hover', rev: 8, x: 0.4, y: 0.4 })
    expect(sent.at(-1).type).toBe('projection')
    const rows = [{ title: '2.3 修复', detail: 'Codex' }]
    send({ type: 'scene', ...scene, rows, rev: 9, visit: 4, paused: true })
    expect(o.play).toHaveBeenLastCalledWith(false)
    hidden(true)
    visible(true)
    expect(o.play).toHaveBeenLastCalledWith(false)
    hidden(false)
    expect(o.play).toHaveBeenLastCalledWith(true)
    expect(o.AG[1].zh).toBe('2.3 修复')
    expect(o.paused).toBe(true)
    expect(o.sendSignal).not.toHaveBeenCalled()
    project()
    expect(sent.at(-1)).toMatchObject({ type: 'projection', rev: 9 })
    visible(false)
    visible(true)
    project() // same revision and clock, still need a fresh hit region
    expect(sent.filter((m) => m.type === 'projection')).toHaveLength(3)
    expect(o.action.mock.calls).toEqual([['pause']])
    expect(o.chooseCamera).toHaveBeenCalledOnce()
    page.dispatchEvent(new Event('pagehide'))
    expect(o.signal.aborted).toBe(true)
    visible(false)
    expect(o.play).toHaveBeenLastCalledWith(true)
  })
})

it('releases the old monitor before remounting into the same window', async () => {
  await withMonitor(async ({ scene, o, sent, send, doc, page, mount }) => {
    for (let rev = 1; rev <= 5; rev++) {
      const { signal } = o
      o.play.mockClear()
      send({ type: 'scene', ...scene, rev })
      expect(o.play.mock.calls).toEqual([[true]])
      page.dispatchEvent(new Event('pagehide'))
      expect(signal.aborted).toBe(true)
      send({ type: 'visibility', visible: false })
      doc.dispatchEvent(new Event('visibilitychange'))
      expect(o.play).toHaveBeenCalledOnce()
      if (rev < 5) await mount()
    }
    expect(sent.filter((m) => m.type === 'ready')).toHaveLength(5)
  })
})
