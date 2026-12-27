import { Matrix3, Matrix4 } from 'three'

// The text and tick marks come from the same local canvases as the WebGL
// textures. Read once per engraving change. Prefilter small lettering before
// projection so that narrow strokes survive minification.
function readTexture(source, half) {
  if (!half) return source.getContext('2d').getImageData(0, 0, source.width, source.height)
  const layer = source.ownerDocument.createElement('canvas')
  layer.width = source.width / 2
  layer.height = source.height / 2
  const ctx = layer.getContext('2d', { willReadFrequently: true })
  ctx.drawImage(source, 0, 0, layer.width, layer.height)
  const pixels = ctx.getImageData(0, 0, layer.width, layer.height)
  layer.width = layer.height = 1
  return pixels
}

// Invert the projection on the local z=0 plane of polarRing. Sampling into
// the existing frame avoids 1,232 transformed drawImage calls per frame on a
// software compositor. The two radii are the first inner/outer vertex pair.
export function createBandPainter(mesh) {
  const vertices = mesh.geometry.attributes.position.array
  const inner = vertices[0],
    outer = vertices[3]
  const clip = new Matrix4()
  const inverse = new Matrix3()
  const map = mesh.material.map
  let pixels, version
  return {
    release() {
      pixels = undefined
    },
    draw(frame, view) {
      const m = clip.multiplyMatrices(view, mesh.matrixWorld).elements
      inverse.set(m[0], m[4], m[12], m[1], m[5], m[13], m[3], m[7], m[15]).invert()
      const diameter =
        (outer *
          Math.max(frame.width * Math.hypot(m[0], m[4]), frame.height * Math.hypot(m[1], m[5]))) /
        Math.abs(m[15])
      const half = diameter * Math.PI < map.image.width * 0.7
      const width = map.image.width / (half ? 2 : 1)
      if (version !== map.version || pixels?.width !== width) {
        pixels = readTexture(map.image, half)
        version = map.version
      }
      paint(frame, pixels, inverse.elements, inner, outer, mesh.material.opacity)
    },
  }
}

function paint(frame, texture, m, inner, outer, opacity) {
  const { width, height, data: dst } = frame
  const { width: w, height: h, data } = texture
  const dx = (m[0] * 2) / width,
    dy = (m[1] * 2) / width,
    dw = (m[2] * 2) / width
  const firstX = 1 / width - 1
  const gain = opacity / 255
  const scale = h / (outer - inner)
  const angle = -w / (2 * Math.PI)
  const inner2 = inner * inner,
    outer2 = outer * outer
  const step = dx * dx + dy * dy
  const ai = step - inner2 * dw * dw,
    ao = step - outer2 * dw * dw

  // Intersect each screen row with both projected circles. In homogeneous
  // coordinates the circle is x² + y² = r² z². Its two roots bound a span.
  for (let row = 0; row < height; row++) {
    const v = 1 - (2 * row + 1) / height
    const x = firstX * m[0] + v * m[3] + m[6]
    const y = firstX * m[1] + v * m[4] + m[7]
    const z = firstX * m[2] + v * m[5] + m[8]
    // A close-up can straddle the eye plane. The projected rim is then
    // unbounded and the per-pixel clip below is authoritative.
    if (ao <= 0) {
      span(row, 0, width, x, y, z)
      continue
    }
    const b = x * dx + y * dy,
      c = x * x + y * y
    const bo = b - outer2 * z * dw
    const det = bo * bo - ao * (c - outer2 * z * z)
    if (det <= 0) continue
    const radius = Math.sqrt(det)
    const start = Math.max(0, Math.ceil((-bo - radius) / ao))
    const end = Math.min(width, Math.ceil((-bo + radius) / ao))
    if (start >= end) continue
    const bi = b - inner2 * z * dw
    const skip = bi * bi - ai * (c - inner2 * z * z)
    if (skip <= 0) span(row, start, end, x, y, z)
    else {
      const hole = Math.sqrt(skip)
      span(row, start, Math.min(end, Math.ceil((-bi - hole) / ai)), x, y, z)
      span(row, Math.max(start, Math.ceil((-bi + hole) / ai)), end, x, y, z)
    }
  }

  function span(row, left, right, ox, oy, oz) {
    let x = ox + left * dx,
      y = oy + left * dy,
      z = oz + left * dw
    for (let col = left; col < right; col++, x += dx, y += dy, z += dw) {
      const rr = x * x + y * y
      if (z <= 0 || rr > outer2 * z * z || rr < inner2 * z * z) continue
      const u = angle * Math.atan2(y, x) + w - 0.5
      const v = Math.min(h - 1, Math.max(0, (outer - Math.sqrt(rr) / z) * scale - 0.5))
      const ix = (u | 0) % w,
        iy = v | 0
      // Bilinear sampling with premultiplied alpha. Wrap the last column to
      // the first so there is no gap where the label goes through 0 degrees.
      const i = (iy * w + ix) * 4,
        j = i + (ix === w - 1 ? 1 - w : 1) * 4
      const next = iy + 1 < h ? w * 4 : 0
      if (!(data[i + 3] | data[j + 3] | data[i + next + 3] | data[j + next + 3])) continue
      const fu = u - (u | 0),
        fv = v - iy
      const a = data[i + 3] * (1 - fu) * (1 - fv) * gain
      const b = data[j + 3] * fu * (1 - fv) * gain
      const c = data[i + next + 3] * (1 - fu) * fv * gain
      const d = data[j + next + 3] * fu * fv * gain
      const remain = 1 - (a + b + c + d)
      const offset = (row * width + col) * 4
      for (let k = 0; k < 3; k++)
        dst[offset + k] =
          dst[offset + k] * remain +
          data[i + k] * a +
          data[j + k] * b +
          data[i + next + k] * c +
          data[j + next + k] * d
    }
  }
}
