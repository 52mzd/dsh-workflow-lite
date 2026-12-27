import type { Observation } from './follow.ts'

export type Position = { at: number; order?: number }

// Pairwise only: a client outside the verified window is concurrent with
// every receipt on this tick. Use for sorting only within a single window.
export function comparePosition(a: Position, b: Position) {
  return a.at - b.at || (a.order !== undefined && b.order !== undefined ? a.order - b.order : 0)
}

// Observation rows are already restricted to one physical task generation.
// Positions are local to the current snapshot of its surviving sources.
export function sharedWindow(rows: Observation[]) {
  let window: string | undefined
  const times = new Map<number, number>()
  for (const { data, host } of rows) {
    if ((host !== 'pi' && host !== 'opencode') || !data.receiptWindow) continue
    if (window && window !== data.receiptWindow) return
    window = data.receiptWindow
    for (const { at, order } of data.steps ?? []) {
      if (!at || !order || times.has(order)) return
      times.set(order, at)
    }
  }
  let last = 0
  for (const [, at] of [...times].sort(([a], [b]) => a - b)) {
    if (at < last) return
    last = at
  }
  return window
}

// Keep the ordered subsequence even when independent visits share a tick.
// Only the former can prove two separate ledger decisions at the same time.
export function clockTicks<T extends Position>(visits: T[]) {
  const groups = new Map<number, { at: number; ordered: T[]; other: T[] }>()
  for (const visit of visits) {
    const { at, order } = visit
    let group = groups.get(at)
    if (!group) {
      group = { at, ordered: [], other: [] }
      groups.set(at, group)
    }
    if (order === undefined) group.other.push(visit)
    else group.ordered.push(visit)
  }
  const ticks = [...groups.values()].sort((a, b) => a.at - b.at)
  for (const tick of ticks) tick.ordered.sort(comparePosition)
  return ticks
}
