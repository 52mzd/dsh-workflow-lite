export const monitorTitle = 'Specrune Ring'

// The project index and unbound sessions use the same label positions.
// Nearby clusters belong to the same row, even when only one project is live.
const projectSlots = [
  [],
  [3],
  [3, 10],
  [2, 4, 10],
  [2, 4, 9, 11],
  [2, 3, 4, 9, 11],
  [2, 3, 4, 8, 9, 10],
]
const peek = [11, 5, 8, 2]
export function placements(mode, n) {
  const sectors = Math.max(13, n)
  const preferred =
    mode === 'replay'
      ? Array.from({ length: n }, (_, i) => Math.round(1 + (12 * i) / Math.min(12, n)))
      : mode === 'peek'
        ? peek
        : projectSlots[Math.min(6, n)]
  const order = [...preferred, ...Array.from({ length: 12 }, (_, i) => i + 1), 0, 13]
  const slots = [...new Set(order.filter((i) => i < sectors))].slice(0, n)
  const map = Array.from({ length: sectors }, (_, s) => {
    if (!s && n <= 12) return -1
    let nearest = -1
    let distance = Infinity
    slots.forEach((slot, index) => {
      const delta = Math.abs(slot - s)
      const d = Math.min(delta, sectors - delta)
      if (d < distance) {
        distance = d
        nearest = index
      }
    })
    return nearest
  })
  // The native visit rank and the text strip both count newest first.
  const secondary = slots.map(() => [])
  map.forEach((index, slot) => {
    if (index >= 0 && slots[index] !== slot) secondary[index].push(slot)
  })
  return { sectors, slots, map, secondary }
}

// Multiple sectors can resolve to one project. Keep the leader anchors
// indexed by row, but project every clickable sector for native hit testing.
export function projectLabels(positions, project) {
  const hitPoints = Array.from({ length: positions.sectors }, (_, slot) => project(slot, 2.52))
  return { points: positions.slots.map((slot) => hitPoints[slot]), hitPoints }
}

function channel(id) {
  if (id === '1.0') return 0
  if (id.startsWith('1.')) return 1
  if (id === '2.1') return 2
  if (id === '2.2') return 3
  if (id.startsWith('2.')) return 4
  if (id.startsWith('3.')) return 5
  return -1
}

const short = (s, n) => (s.length > n ? s.slice(0, n - 1) + '…' : s)
export function paintRows(o, mode, rows, positions, trail = []) {
  const replay = mode === 'replay'
  o.chanN.fill(0)
  o.tape.length = 0
  rows.forEach((row) => {
    const id = (replay ? row.title : row.detail).match(/\b[123]\.\d+\b/)?.[0]
    const stage = channel(id || '')
    if (stage >= 0) o.chanN[stage]++
    if (!trail.length) o.tape.push([row.title, row.info, row.detail].filter(Boolean).join(' · '))
  })
  // A cluster may have several lobes. Engrave its name just once,
  // then use the remaining space for distinct observed visits.
  const stamps = rows.map(() => [])
  for (const v of trail) {
    const row = rows[v.index]
    if (!row) continue
    o.tape.push([v.at, replay ? '' : row.title, v.title].filter(Boolean).join(' · '))
    stamps[v.index].push(v)
  }
  for (const a of o.AG) {
    const index = positions.map[a.i]
    const row = rows[index]
    const primary = positions.slots[index] === a.i
    const hub = a.i === 0 && !row
    const active = row && (row.current || row.live || row.complete)
    const visit = !primary && stamps[index]?.[positions.secondary[index].indexOf(a.i)]
    const title = primary ? row?.title : visit?.title
    const label = primary ? row?.detail : visit?.at
    Object.assign(a, {
      item: row,
      k: hub ? 'SR' : primary ? o.pad(index + 1) : '',
      zh: hub ? monitorTitle : short(title || '', 13),
      label: hub ? rows.length + (replay ? ' 个步骤' : ' 个项目') : short(label || '', 21),
      role: row?.title || '',
      cur: active ? row : null,
      prog: row?.complete ? 1 : 0,
    })
  }
  for (let i = 0; i < o.slotVals.length; i++) {
    const row = rows[positions.map[1 + (i % 12)]]
    o.slotVals[i] = row?.current || row?.live ? 0.8 : row?.complete ? 0.52 : 0.2
  }
  o.clearHint()
  o.drawRing()
  o.drawTape()
  o.needsT = 0.8
}

// An index pair describes one observed visit. The visible order of labels
// cannot tell us which edge was taken, especially after review and repair.
export function pulseVisit(o, positions, scene, previous) {
  const visit = scene.mode === 'replay' ? scene.visit : undefined
  if (visit === previous) return previous
  o.clearPulses()
  if (!visit || !scene.pulse || o.paused) return visit
  const [from, to] = scene.pulse.map((index) => positions.slots[index])
  if (to === undefined) return visit
  const target = o.AG[to]
  target.hitT = 1
  target.flash = 1
  if (from !== undefined && from !== to) o.sendSignal(from, to, target.col, null, 'pulse')
  else o.scanAt(to)
  return visit
}
