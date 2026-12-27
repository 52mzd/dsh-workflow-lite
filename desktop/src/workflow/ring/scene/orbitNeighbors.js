// Coordinates are clamped to a radius of 1.8 in buildBrain. Including the
// adjacent cells, each axis stays in [-13, 12], so a stride of 32 is unique.
const cell = 0.16
const key = (x, y, z) => (x * 32 + y) * 32 + z

// Preserve the original grid traversal and stable distance ordering. Retain
// only three neighbours instead of allocating and sorting every candidate.
export function visitNeighbours(x, y, z, groups, emit) {
  const count = x.length
  const grid = new Map()
  const cells = new Int32Array(count)
  for (let i = 0; i < count; i++) {
    const id = key(Math.floor(x[i] / cell), Math.floor(y[i] / cell), Math.floor(z[i] / cell))
    cells[i] = id
    let bucket = grid.get(id)
    if (!bucket) grid.set(id, (bucket = []))
    bucket.push(i)
  }

  const distances = new Float64Array(3)
  const nearest = new Int32Array(3)
  const seen = new Set()
  for (let i = 0; i < count; i++) {
    const limit = groups[i] === 13 ? 0.28 : 0.22
    distances.fill(limit * limit)
    nearest.fill(-1)
    for (let a = -1; a <= 1; a++) {
      for (let b = -1; b <= 1; b++) {
        for (let c = -1; c <= 1; c++) {
          const bucket = grid.get(cells[i] + key(a, b, c))
          if (!bucket) continue
          for (const j of bucket) {
            if (j === i) continue
            const d = (x[i] - x[j]) ** 2 + (y[i] - y[j]) ** 2 + (z[i] - z[j]) ** 2
            if (d >= distances[2]) continue
            let k = 2
            while (k && d < distances[k - 1]) {
              distances[k] = distances[k - 1]
              nearest[k] = nearest[k - 1]
              k--
            }
            distances[k] = d
            nearest[k] = j
          }
        }
      }
    }
    for (const j of nearest) {
      if (j === -1) break
      const id = Math.min(i, j) * count + Math.max(i, j)
      if (seen.has(id)) continue
      seen.add(id)
      emit(i, j)
    }
  }
}
