import { Matrix4 } from 'three'
import { createBandPainter } from './orbitCanvasBands.js'

// Canvas fallback for the main workbench. It consumes the very same meshes,
// labels, live signal buffers and camera as WebGL. No independent simulation,
// animation loop or picking coordinates.
export function createCanvasOrbit(
  ctx,
  { brainLines, brainPts, signalBuffers, spin, hud, barcode, bands },
) {
  const labels = bands.map(createBandPainter)
  const view = new Matrix4()
  const transform = new Matrix4()
  const uniforms = brainLines.material.uniforms
  const activity = uniforms.af.value
  const projected = new Float32Array(brainLines.geometry.attributes.position.array.length)
  let image, words
  let width, height
  const background = new Uint32Array(new Uint8Array([3, 5, 10, 255]).buffer)[0]

  function project(node, geometry = node.geometry) {
    const { position } = geometry.attributes
    const p = position.array
    const n = Math.min(position.count, geometry.drawRange.count) * 3
    const m = transform.multiplyMatrices(view, node.matrixWorld).elements
    for (let i = 0; i < n; i += 3) {
      const x = p[i],
        y = p[i + 1],
        z = p[i + 2]
      const w = m[3] * x + m[7] * y + m[11] * z + m[15]
      const inv = w > 0.05 ? 1 / w : 0
      projected[i] = ((1 + (m[0] * x + m[4] * y + m[8] * z + m[12]) * inv) * width) / 2
      projected[i + 1] = ((1 - (m[1] * x + m[5] * y + m[9] * z + m[13]) * inv) * height) / 2
      projected[i + 2] = inv
    }
    return n
  }

  // Accumulate the light of subpixel wires directly. One reusable colour
  // buffer avoids thousands of separate path and gradient objects per frame.
  function light(x, y, color, i, strength) {
    if (x < 0 || y < 0 || x >= width - 1 || y >= height - 1) return
    const col = x | 0,
      row = y | 0
    const dx = x - col,
      dy = y - row
    const offset = (row * width + col) * 4
    const next = offset + width * 4
    const data = image.data
    const left = 1 - dx,
      top = 1 - dy
    const a = strength * left * top,
      b = strength * dx * top
    const c = strength * left * dy,
      d = strength * dx * dy
    for (let k = 0; k < 3; k++) {
      const v = color[i + k]
      data[offset + k] += v * a
      data[offset + 4 + k] += v * b
      data[next + k] += v * c
      data[next + 4 + k] += v * d
    }
  }
  function wires(geometry, signals) {
    const n = project(spin, geometry)
    const { col, color, grp, shade } = geometry.attributes
    const tint = (col ?? color).array
    for (let i = 0; i < n; i += 6) {
      if (!projected[i + 2] || !projected[i + 5]) continue
      const x = projected[i],
        y = projected[i + 1]
      const dx = projected[i + 3] - x,
        dy = projected[i + 4] - y
      const steps = Math.ceil(Math.max(Math.abs(dx), Math.abs(dy)))
      if (steps > width + height) continue
      let gain = 255
      if (!signals) {
        const g = grp.array[i / 3] * 2
        gain *= shade.array[i / 3] * (0.52 + activity[g]) * activity[g + 1] * uniforms.uGain.value
      }
      for (let k = 0; k < steps; k++) {
        const t = k / steps
        light(x + dx * t, y + dy * t, tint, i + (t < 0.5 ? 0 : 3), gain)
      }
    }
  }
  function points(geometry, signals) {
    const n = project(spin, geometry)
    const { col, grp, al, ph, sz } = geometry.attributes
    for (let i = 0; i < n; i += 3) {
      const index = i / 3
      const diameter = sz.array[index] * uniforms.uPx.value * projected[i + 2]
      if (diameter <= 0) continue
      let alpha
      if (signals) alpha = al.array[index]
      else {
        const g = grp.array[index] * 2
        const phase = ph.array[index]
        const twinkle =
          0.62 + 0.38 * Math.sin(uniforms.uTime.value * (0.9 + phase * 2.2) + phase * 40)
        alpha = (0.42 + activity[g]) * activity[g + 1] * twinkle
      }
      const x = projected[i],
        y = projected[i + 1]
      const radius = Math.min(signals ? 18 : 5, diameter * 0.33)
      const brightness = 260 * alpha
      light(x, y, col.array, i, brightness)
      if (radius < 1) continue
      const r = Math.floor(radius)
      for (let a = -r; a <= r; a++) {
        for (let b = -r; b <= r; b++) {
          const d = (a * a + b * b) / (radius * radius)
          if (d < 1 && d > 0) light(x + a, y + b, col.array, i, brightness * (1 - d) * (1 - d))
        }
      }
    }
  }

  function instruments() {
    ctx.lineWidth = 0.8
    for (const mesh of hud.children) {
      if (!mesh.isLine || !mesh.visible) continue
      const n = project(mesh)
      ctx.beginPath()
      ctx.strokeStyle = 'rgba(175,208,240,' + mesh.material.opacity + ')'
      // Walk edges so a clipped vertex breaks the path, including at the loop seam.
      const end = mesh.isLineLoop ? n : n - 3
      const step = mesh.isLineSegments ? 6 : 3
      let last = -1
      for (let i = 0; i < end; i += step) {
        const j = i + 3 === n ? 0 : i + 3
        if (!projected[i + 2] || !projected[j + 2]) continue
        if (last !== i) ctx.moveTo(projected[i], projected[i + 1])
        ctx.lineTo(projected[j], projected[j + 1])
        last = j
      }
      ctx.stroke()
    }
    const n = project(barcode)
    const c = barcode.geometry.attributes.color.array
    for (let i = 0; i + 11 < n; i += 12) {
      if (!projected[i + 2] || !projected[i + 5] || !projected[i + 8] || !projected[i + 11])
        continue
      ctx.fillStyle =
        'rgb(' +
        ((255 * c[i]) | 0) +
        ',' +
        ((255 * c[i + 1]) | 0) +
        ',' +
        ((255 * c[i + 2]) | 0) +
        ')'
      ctx.beginPath()
      ctx.moveTo(projected[i], projected[i + 1])
      ctx.lineTo(projected[i + 3], projected[i + 4])
      ctx.lineTo(projected[i + 9], projected[i + 10])
      ctx.lineTo(projected[i + 6], projected[i + 7])
      ctx.fill()
    }
  }

  return {
    resize(w, h, ratio) {
      width = Math.max(1, Math.floor(w * ratio))
      height = Math.max(1, Math.floor(h * ratio))
      if (image && width === image.width && height === image.height) return
      image = words = undefined
    },
    release() {
      for (const label of labels) label.release()
      image = words = undefined
      ctx.canvas.width = ctx.canvas.height = 1
    },
    render(scene, camera) {
      if (!image) {
        ctx.canvas.width = width
        ctx.canvas.height = height
        image = ctx.createImageData(width, height)
        words = new Uint32Array(image.data.buffer)
      }
      scene.updateMatrixWorld()
      camera.updateMatrixWorld()
      view.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse)
      words.fill(background)
      wires(brainLines.geometry, false)
      points(brainPts.geometry, false)
      wires(signalBuffers.trails, true)
      points(signalBuffers.points, true)
      for (const label of labels) label.draw(image, view)
      ctx.putImageData(image, 0, 0)
      instruments()
    },
  }
}
