import { expect, it, vi } from 'vitest'
import { paintRows, placements, projectLabels, pulseVisit } from './desktopOrbitModel.js'

function stub() {
  return {
    AG: Array.from({ length: 14 }, (_, i) => ({ i, col: 'ink-' + i })),
    chanN: new Array(6),
    tape: [],
    pad: String,
    slotVals: new Array(72),
    clearHint: vi.fn(),
    drawRing: vi.fn(),
    drawTape: vi.fn(),
    clearPulses: vi.fn(),
    sendSignal: vi.fn(),
    scanAt: vi.fn(),
  }
}

it('maps every primary sector back to its displayed index, including steps 13 and 14', () => {
  for (const mode of ['peek', 'projects', 'replay']) {
    for (let count = 0; count <= 14; count++) {
      const { slots, map } = placements(mode, count)
      expect(slots).toHaveLength(count)
      expect(slots.map((s) => map[s])).toEqual(Array.from({ length: count }, (_, i) => i))
      if (!count) expect(map.every((i) => i === -1)).toBe(true)
    }
  }
  expect(placements('peek', 3).slots).toEqual([11, 5, 8])
  expect(placements('projects', 6).slots).toEqual([2, 3, 4, 8, 9, 10])
})

it('counts a step once across all related clusters and clears labels when a binding ends', () => {
  const o = stub()
  const step = { title: '2.2 审查', detail: 'Codex · 审查中', current: true }
  const positions = placements('replay', 1)
  paintRows(o, 'replay', [step], positions)
  expect(o.AG[0].zh).toBe('Specrune Ring')
  expect(o.AG[positions.slots[0]].item).toBe(step)
  expect(o.chanN).toEqual([0, 0, 0, 1, 0, 0])
  expect(o.tape).toEqual(['2.2 审查 · Codex · 审查中'])
  paintRows(o, 'replay', [], placements('replay', 0))
  expect(o.AG.every((a) => !a.item && !a.cur)).toBe(true)
  expect(o.chanN.every((n) => n === 0)).toBe(true)
  expect(o.tape).toEqual([])
})

it('sends a single pulse on an observed repair → review, even after refresh', () => {
  const o = stub()
  const layout = placements('replay', 3)
  const scene = { mode: 'replay', visit: 4, pulse: [2, 1] }
  const visit = pulseVisit(o, layout, scene)
  pulseVisit(o, layout, scene, visit)
  expect(o.sendSignal).toHaveBeenCalledTimes(1)
  expect(o.sendSignal.mock.calls[0].slice(0, 2)).toEqual([layout.slots[2], layout.slots[1]])
  pulseVisit(o, layout, { ...scene, pulse: [1, 1], visit: 5 }, visit)
  pulseVisit(o, layout, { ...scene, pulse: [-1, 1], visit: 6 }, 5)
  expect(o.scanAt).toHaveBeenCalledTimes(2)
  expect(o.sendSignal).toHaveBeenCalledTimes(1)
  o.paused = true
  pulseVisit(o, layout, { ...scene, visit: 7 }, 6)
  expect(o.sendSignal).toHaveBeenCalledTimes(1)
})

it('labels one project once and distinguishes multiple visits to review on its rim', () => {
  const o = stub()
  const layout = placements('projects', 1)
  const rows = [{ title: '工作台', detail: 'Codex · 2.2 审查', current: true }]
  const trail = [
    { index: 0, title: '2.2 审查', at: '22:09:00' },
    { index: 0, title: '2.3 修复', at: '22:08:00' },
    { index: 0, title: '2.2 审查', at: '22:07:00' },
  ]
  paintRows(o, 'projects', rows, layout, trail)
  expect(o.AG.filter((slot) => slot.zh === '工作台')).toHaveLength(1)
  expect(o.AG.filter((slot) => slot.zh === '2.2 审查').map((slot) => slot.label)).toEqual([
    '22:09:00',
    '22:07:00',
  ])
  expect(o.tape[1]).toBe('22:08:00 · 工作台 · 2.3 修复')
  paintRows(o, 'projects', [], placements('projects', 0))
  expect(o.AG.some((slot) => slot.zh === '2.2 审查')).toBe(false)
})

it('projects the full rim even when one project owns all visit labels', () => {
  const layout = placements('projects', 1)
  const o = stub()
  const trail = Array.from({ length: 8 }, (_, i) => ({ index: 0, title: '记录' + i }))
  paintRows(o, 'projects', [{ title: '工作台', detail: 'Codex' }], layout, trail)
  const { points, hitPoints } = projectLabels(layout, (slot, radius) => [slot, radius])
  expect(points).toEqual([[3, 2.52]])
  expect(hitPoints).toHaveLength(13)
  for (const slot of [7, 8, 9]) {
    expect(o.AG[slot].zh).toMatch(/^记录/)
    expect(hitPoints[slot]).toEqual([slot, 2.52])
  }
})
