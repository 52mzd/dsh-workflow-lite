import { Matrix4, PerspectiveCamera, Plane, Ray, Vector3 } from 'three'
import { expect, it, vi } from 'vitest'
import { createBandPainter } from './orbitCanvasBands.js'

function bitmap(width, height) {
  return { width, height, data: new Uint8ClampedArray(width * height * 4) }
}

function fixture(inner, outer, texture) {
  const read = vi.fn(() => texture)
  const image = { ...texture, getContext: () => ({ getImageData: read }) }
  const map = { image, version: 0 }
  const matrixWorld = new Matrix4()
  const painter = createBandPainter({
    material: { map, opacity: 1 },
    matrixWorld,
    geometry: { attributes: { position: { array: [inner, 0, 0, outer, 0, 0] } } },
  })
  return { painter, matrixWorld, map, read }
}

it.each([
  ['front', 4, 0],
  ['tilted', 3, 0.9],
  ['near edge-on', 3, 1.51],
  ['back', 3, 2.6],
  ['close-up', 0.9, 1.18],
])('matches camera rays through the %s ring, including its empty centre', (_, distance, yaw) => {
  const texture = bitmap(8, 2)
  texture.data.fill(255)
  const { painter, matrixWorld } = fixture(0.72, 1.25, texture)
  matrixWorld.makeRotationY(yaw)
  const frame = bitmap(120, 93)
  const { width, height } = frame
  const camera = new PerspectiveCamera(48, width / height, 0.05, 100)
  camera.setViewOffset(width, height, -3, 4, width, height)
  camera.position.z = distance
  camera.updateMatrixWorld()
  painter.draw(
    frame,
    new Matrix4().multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse),
  )

  // A separate geometric oracle avoids repeating the scanline equations.
  const plane = new Plane(new Vector3(0, 0, 1), 0).applyMatrix4(matrixWorld)
  const ray = new Ray(camera.position)
  const hit = new Vector3()
  let mismatches = 0,
    painted = 0
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      ray.direction
        .set((2 * x + 1) / width - 1, 1 - (2 * y + 1) / height, 0)
        .unproject(camera)
        .sub(camera.position)
        .normalize()
      const r = ray.intersectPlane(plane, hit) ? hit.length() : Infinity
      const visible = frame.data[(y * width + x) * 4] > 0
      if (visible) painted++
      if (visible !== (r >= 0.72 && r < 1.25)) mismatches++
    }
  }
  expect(painted).toBeGreaterThan(0)
  expect(mismatches).toBe(0)
})

it('wraps the text seam, filters with alpha and evicts the cached engraving', () => {
  const texture = bitmap(4, 1)
  texture.data.set([0, 0, 255, 0], 0)
  texture.data.set([255, 0, 0, 255], 12)
  const { painter, map, read } = fixture(0.3, 0.7, texture)
  const frame = bitmap(21, 21)
  const offset = (10 * 21 + 16) * 4
  const view = new Matrix4()
  painter.draw(frame, view)
  expect([...frame.data.slice(offset, offset + 3)]).toEqual([128, 0, 0])
  painter.draw(frame, view)
  expect(read).toHaveBeenCalledOnce()
  map.version++
  painter.draw(frame, view)
  expect(read).toHaveBeenCalledTimes(2)
  painter.release()
  painter.draw(frame, view)
  expect(read).toHaveBeenCalledTimes(3)
})

it('prefilters the engraving once at small sizes and reloads full detail on zoom', () => {
  const { painter, map, read } = fixture(0.3, 0.7, bitmap(128, 8))
  const drawImage = vi.fn()
  const getImageData = vi.fn(() => bitmap(64, 4))
  const layer = { getContext: () => ({ drawImage, getImageData }) }
  map.image.ownerDocument = { createElement: () => layer }
  const view = new Matrix4()
  painter.draw(bitmap(24, 24), view)
  painter.draw(bitmap(24, 24), view)
  expect(drawImage).toHaveBeenCalledOnce()
  expect(getImageData).toHaveBeenCalledWith(0, 0, 64, 4)
  expect(layer).toMatchObject({ width: 1, height: 1 })
  expect(read).not.toHaveBeenCalled()
  painter.draw(bitmap(120, 120), view)
  expect(read).toHaveBeenCalledOnce()
})
