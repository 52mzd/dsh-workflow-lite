import { expect, it } from 'vitest'
import { createSignalBuffers } from './orbitSignals.js'

it('retains capacity but uploads only the used point slots and current trail vertices', () => {
  const { points, trails, update } = createSignalBuffers()
  const { position, sz } = points.attributes
  const { color } = trails.attributes
  expect(position.count).toBe(4000)
  expect(color.count).toBe(12000)
  sz.array.set([1, 2, 3, 4])
  update(4, 3)
  expect(points.drawRange.count).toBe(4)
  expect(trails.drawRange.count).toBe(6)
  expect(position.updateRange.count).toBe(12)
  expect(sz.updateRange.count).toBe(4)
  expect(color.updateRange.count).toBe(18)

  // Three resets each range once the driver consumes it.
  position.updateRange.count = color.updateRange.count = -1
  const uploaded = color.version
  update(2, 0)
  expect(position.updateRange.count).toBe(12)
  expect(points.drawRange.count).toBe(4)
  expect(Array.from(sz.array.slice(0, 4))).toEqual([1, 2, 0, 0])
  expect(trails.drawRange.count).toBe(0)
  expect(color.version).toBe(uploaded)
  update(5, 1)
  expect(position.updateRange.count).toBe(15)
  expect(color.updateRange.count).toBe(6)
  expect(trails.drawRange.count).toBe(2)
})
