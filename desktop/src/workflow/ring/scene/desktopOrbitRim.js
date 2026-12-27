// Projected label centres remain distinguishable even when the ray almost
// grazes the plane. Elsewhere, use the camera's exact ray on the text strip.
export function rimSlot(o, count, x, y) {
  let nearest = -1,
    distance = 3
  for (let i = 0; i < count; i++) {
    const [u, v] = o.project(i, 2.52)
    const d = Math.hypot(u - x, v - y)
    if (d < distance) {
      nearest = i
      distance = d
    }
  }
  return nearest >= 0 ? nearest : o.sectorAt(x, y, 2.29, 2.71)
}

// Local to one native scene revision. Never write to the agents' colour,
// current item, pulse or focus: those drive the neural mesh and the LEDs.
export function createRim(o, { mode, rev, inks, trail = [] }, { slots, map, secondary }, post) {
  let pointer, focus
  let reported = -1
  function report(index) {
    if (index === reported) return
    reported = index
    post({ type: 'hover', rev, index })
  }
  function target(index, rank) {
    const primary = slots[index]
    if (primary == null || !Number.isInteger(index) || !Number.isInteger(rank)) return
    if (rank === -1) return { index, rank, slot: primary }
    const visits = trail.filter((v) => v.index === index)
    const stamp = visits[rank]
    if (!stamp) return
    // Overflow rounds share the last visible inscription. A distinct
    // tick and timestamp identify each visit, even on a single sector.
    const extra = secondary[index]
    const last = Math.max(0, extra.length - 1)
    const start = Math.min(rank, last)
    const size = start < last ? 1 : visits.length - start
    const center = 1 - (rank - start + 0.5) / size
    return { index, rank, slot: extra[start] ?? primary, stamp, center }
  }
  function select(index, rank) {
    if (focus && focus.index === index && focus.rank === rank) return
    const next = target(index, rank)
    if (!focus && !next) return
    focus = next
    o.drawRing()
    if (o.paused) o.needsT = 0.01
  }
  function project() {
    if (!pointer) return
    const slot = rimSlot(o, map.length, pointer.x * o.W, pointer.y * o.H)
    const index = o.AG[slot]?.zh ? map[slot] : -1
    select(index, secondary[index]?.indexOf(slot) ?? -1)
    report(index)
  }
  function pick(x, y) {
    const slot = rimSlot(o, map.length, x, y)
    // An inner cluster shares a sector number with a label, but never
    // represents a visit. Only an actual dated inscription can open one.
    if (slot < 0) return { index: map[o.hitNode(x, y)] ?? -1 }
    const index = map[slot]
    if (index < 0 || slots[index] === slot || !o.AG[slot].zh) return { index }
    const label = focus?.slot === slot ? focus : target(index, secondary[index].indexOf(slot))
    return label?.stamp?.at ? { index, rank: label.rank } : { index }
  }
  function receive(message) {
    if (message.type === 'hover' && Number.isFinite(message.x) && Number.isFinite(message.y)) {
      pointer = message
      project()
    } else if (message.type === 'focus') {
      pointer = undefined
      report(-1)
      select(message.index, message.rank)
    } else if (pointer) {
      pointer = undefined
      report(-1)
      select(-1, -1)
    }
  }
  function engrave(ctx, width, slot) {
    const index = map[slot]
    if (index < 0 || !o.AG[slot].zh) return
    const selected = focus?.index === index
    const hot = selected && focus.slot === slot
    const primary = slots[index] === slot
    if (mode === 'replay' && !hot && !(primary && selected)) return
    const ink = inks?.[index] ?? (selected ? o.AG[slot].col : undefined)
    if (!ink) return
    const tone = { ink, color: hot || (selected && primary) ? '#fff' : ink }
    if (!selected) return tone
    if (focus.stamp) {
      const { title, at } = focus.stamp
      if (primary) tone.detail = [title, at].filter(Boolean).join(' · ')
      else if (hot) {
        tone.title = title
        tone.detail = at
      }
    }
    ctx.save()
    ctx.fillStyle = ink
    ctx.globalAlpha = hot ? 0.36 : primary ? 0.27 : 0.09
    ctx.fillRect(-width / 2, -30, width, 60)
    ctx.globalAlpha = hot ? 1 : 0.8
    ctx.fillRect(-width / 2, 26, width, 4)
    if (hot && focus.center != null) {
      const tick = Math.min(12, width)
      ctx.fillStyle = 'white'
      ctx.fillRect((focus.center - 0.5) * (width - tick) - tick / 2, 26, tick, 4)
    }
    ctx.restore()
    return tone
  }
  return { receive, project, pick, engrave }
}
