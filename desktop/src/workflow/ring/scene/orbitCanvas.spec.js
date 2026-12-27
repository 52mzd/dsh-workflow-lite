import { Group, PerspectiveCamera, Scene } from 'three'
import { expect, it, vi } from 'vitest'
import { createCanvasOrbit } from './orbitCanvas.js'

function geometry(positions, attributes) {
  return {
    attributes: {
      position: { array: positions, count: positions.length / 3 },
      ...Object.fromEntries(Object.entries(attributes).map(([name, array]) => [name, { array }])),
    },
    drawRange: { count: Infinity },
  }
}

function canvasContext() {
  return {
    canvas: {},
    createImageData: vi.fn((width, height) => ({
      width,
      height,
      data: new Uint8ClampedArray(width * height * 4),
    })),
    putImageData: vi.fn(),
  }
}

it('projects the shared meshes, reuses the pixel buffer and restores it after parking', () => {
  const scene = new Scene()
  const spin = new Group()
  const camera = new PerspectiveCamera(60, 2, 0.05, 100)
  camera.position.z = 4
  scene.add(spin)
  const empty = geometry([], { color: [] })
  const ctx = canvasContext()
  const orbit = createCanvasOrbit(ctx, {
    brainLines: {
      material: {
        uniforms: {
          af: { value: [1, 1] },
          uPx: { value: 4 },
          uTime: { value: 0 },
          uGain: { value: 1 },
        },
      },
      geometry: geometry([-1, 0, 0, 1, 0, 0], {
        grp: [0, 0],
        col: [1, 0, 0, 1, 0, 0],
        shade: [1, 1],
      }),
    },
    brainPts: { geometry: geometry([0, 0, 0], { grp: [0], col: [0, 1, 0], sz: [1], ph: [0] }) },
    signalBuffers: { trails: empty, points: empty },
    spin,
    hud: new Group(),
    barcode: { geometry: empty, matrixWorld: spin.matrixWorld },
    bands: [],
  })
  orbit.resize(32, 16, 1.5)
  orbit.render(scene, camera)
  const first = ctx.putImageData.mock.calls[0][0]
  expect(ctx.canvas).toEqual({ width: 48, height: 24 })
  expect(first.data[(12 * 48 + 24) * 4 + 1]).toBeGreaterThan(100)
  expect(first.data[(12 * 48 + 20) * 4]).toBeGreaterThan(100)
  spin.position.y = 1
  orbit.resize(32, 16, 1.5)
  orbit.render(scene, camera)
  expect(ctx.createImageData).toHaveBeenCalledOnce()
  expect(first.data[(12 * 48 + 24) * 4 + 1]).toBeLessThan(20)
  orbit.release()
  expect(ctx.canvas).toEqual({ width: 1, height: 1 })
  orbit.render(scene, camera)
  expect(ctx.canvas).toEqual({ width: 48, height: 24 })
  expect(ctx.putImageData.mock.lastCall[0]).not.toBe(first)
})

it('breaks lines at clipped vertices, keeps segment pairs and closes only the visible loop edge', () => {
  const scene = new Scene()
  const camera = new PerspectiveCamera(90, 1, 0.05, 10)
  const ctx = canvasContext()
  const paths = []
  let path
  ctx.beginPath = () => (path = [])
  ctx.moveTo = (x) => path.push([x])
  ctx.lineTo = (x) => path.at(-1).push(x)
  ctx.stroke = () => paths.push(path)
  // Vertex 2 sits just before the near plane, vertex 5 behind the camera.
  const positions = [2, 4, 5, 6, 8, 10, 12, 14].flatMap((x, i) => [
    x / 8 - 1,
    0,
    i === 2 ? -0.02 : i === 5 ? 1 : -1,
  ])
  const line = {
    isLine: true,
    visible: true,
    material: { opacity: 1 },
    geometry: geometry(positions, {}),
    matrixWorld: scene.matrixWorld,
  }
  const empty = geometry(new Float32Array(positions.length), { color: [] })
  empty.drawRange.count = 0
  const orbit = createCanvasOrbit(ctx, {
    brainLines: { geometry: empty, material: { uniforms: { af: { value: [] } } } },
    brainPts: { geometry: empty },
    signalBuffers: { trails: empty, points: empty },
    spin: scene,
    hud: { children: [line, { ...line, isLineSegments: true }, { ...line, isLineLoop: true }] },
    barcode: { geometry: empty, matrixWorld: scene.matrixWorld },
    bands: [],
  })
  orbit.resize(16, 16, 1)
  orbit.render(scene, camera)
  expect(paths[0]).toEqual([
    [2, 4],
    [6, 8],
    [12, 14],
  ])
  expect(paths[1]).toEqual([
    [2, 4],
    [12, 14],
  ])
  expect(paths[2]).toEqual([
    [2, 4],
    [6, 8],
    [12, 14, 2],
  ])
  positions[2] = 1 // The first vertex also moves behind the camera.
  orbit.render(scene, camera)
  expect(paths.at(-1)).toEqual([
    [6, 8],
    [12, 14],
  ])
})
