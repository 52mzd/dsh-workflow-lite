import type { ObservedVisits } from './follow.ts'
import type { ExternalHistory } from './workspaces.ts'

// The parser reports visits without call IDs. Its order is conclusive only
// when all calls at this time belong to a single native shell invocation.
export function commandBatches(data: ExternalHistory) {
  const batches = new Map<number, number | null>()
  if (data.scoped !== true) return batches
  for (const { at, tool, batch, unconfirmed } of data.calls ?? []) {
    if (unconfirmed) continue
    const ordered =
      (tool === 'exec' || tool === 'write') &&
      batch !== undefined &&
      Number.isSafeInteger(batch) &&
      batch > 0 &&
      (!batches.has(at) || batches.get(at) === batch)
    batches.set(at, ordered ? batch : null)
  }
  // Managed phase reports have no position inside a shell command.
  if (!data.projection)
    for (const step of data.steps ?? []) {
      if (step.via === 'main' && step.at !== undefined) batches.delete(step.at)
    }
  return batches
}

const RECENT_LIMIT = 12

// A local dispatch followed by a phase or a different dispatch is a real
// sequence. A lone dispatch cannot borrow that context from another client.
// Task create/start/finish are independent of these hand-offs.
function isolatedDispatches(rows: ObservedVisits[]) {
  const isolated = new Set<ObservedVisits>()
  let sources = 0
  for (const row of rows) {
    const reports = row.visits.filter((step) => step.kind !== 'command')
    if (!reports.length) continue
    sources++
    if (reports.every((step) => step.kind === 'dispatch' && step.id === reports[0].id))
      isolated.add(row)
  }
  if (sources === 1) isolated.clear()
  return isolated
}

export function recentEvents(rows: ObservedVisits[]) {
  const isolated = isolatedDispatches(rows)
  type Group = { ids: string[]; visible: boolean; orderedBy?: ObservedVisits }
  const byTime = new Map<number, Group | null>()
  for (const row of rows) {
    const batches = commandBatches(row.data)
    for (const { id, at, kind } of row.visits) {
      // An isolated dispatch still makes a different simultaneous visit
      // ambiguous. Test for conflicts before hiding it from the trail.
      const visible = kind !== 'dispatch' || !isolated.has(row)
      const group = byTime.get(at)
      if (group === null) continue
      if (!group) {
        byTime.set(at, { ids: [id], visible, orderedBy: batches.get(at) ? row : undefined })
      } else if (group.orderedBy === row) {
        if (group.ids.at(-1) !== id) group.ids.push(id)
      } else if (group.ids.length === 1 && group.ids[0] === id) {
        // Duplicate reports agree on one step but cannot order a later tie.
        group.orderedBy = undefined
        group.visible ||= visible
      } else {
        byTime.set(at, null)
      }
    }
  }
  const result: { id: string; at: number }[] = []
  for (const at of [...byTime.keys()].sort((a, b) => b - a)) {
    const group = byTime.get(at)
    if (!group) break
    if (!group.visible) continue
    const remaining = RECENT_LIMIT - result.length
    result.unshift(...group.ids.slice(-remaining).map((id) => ({ id, at })))
    if (result.length === RECENT_LIMIT) break
  }
  return result
}
