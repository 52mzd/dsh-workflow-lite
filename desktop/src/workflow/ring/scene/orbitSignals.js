import { BufferAttribute, BufferGeometry, DynamicDrawUsage } from 'three'

function geometry(capacity, fields) {
  const result = new BufferGeometry()
  result.setDrawRange(0, 0)
  for (const [key, size] of Object.entries(fields)) {
    const values = new Float32Array(capacity * size)
    result.setAttribute(key, new BufferAttribute(values, size).setUsage(DynamicDrawUsage))
  }
  return result
}

// Both buffers are packed from zero each frame. Three r147 resets updateRange
// after uploading, and WebGL2 interprets a zero length as the entire array.
function upload(geometry, count) {
  geometry.setDrawRange(0, count)
  if (!count) return
  for (const key in geometry.attributes) {
    const attr = geometry.attributes[key]
    attr.updateRange.count = count * attr.itemSize
    attr.needsUpdate = true
  }
}

export function createSignalBuffers() {
  const points = geometry(4000, { position: 3, col: 3, sz: 1, al: 1 })
  const trails = geometry(6000 * 2, { position: 3, color: 3 })
  return {
    points,
    trails,
    update(count, segments) {
      // Some drivers clamp a zero-sized point to one pixel. Keep the original
      // zero-size tail for every used slot, skipping only untouched capacity.
      const peak = Math.max(points.drawRange.count, count)
      points.attributes.sz.array.fill(0, count, peak)
      upload(points, peak)
      upload(trails, segments * 2)
    },
  }
}
