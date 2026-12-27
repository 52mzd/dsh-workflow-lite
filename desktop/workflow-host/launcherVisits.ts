import type { RunLogEntry } from '../../src/shared/runState.ts'
import type { ObservedVisits } from './follow.ts'
import { clockTicks } from './receiptOrder.ts'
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

// A legacy visit can share the task without starting a review round. With
// a ledger, use the replayed start times and retain other visits unnumbered.
function replayedRounds(log: readonly RunLogEntry[], review: string) {
  if (!log.some((e) => e.node === review && e.event === 'done' && e.verdict)) return
  const rounds = new Map<number, number[]>()
  for (const entry of log) {
    if (entry.node !== review || entry.event !== 'start' || !entry.round) continue
    const at = Date.parse(entry.at)
    const group = rounds.get(at) ?? []
    group.push(entry.round)
    rounds.set(at, group)
  }
  return rounds
}

export function recentEvents(
  rows: ObservedVisits[],
  review: string,
  log: readonly RunLogEntry[],
  aggregate?: ExternalHistory,
) {
  const isolated = isolatedDispatches(rows)
  type Group = {
    at: number
    ids: string[]
    visible: boolean
    // Only real sessions can confirm a client here. The aggregate has
    // one latest client for many completions. Go retains the receipts.
    host?: ObservedVisits['host'] | null // null means conflicting real clients
    managed: boolean
    orderedBy?: ObservedVisits
  }
  const visits = rows.flatMap((row) => {
    const batches = commandBatches(row.data)
    const managed = row.data === aggregate
    return row.visits.map((visit) => ({ ...visit, row, batches, managed }))
  })
  const groups: (Group | null)[] = []
  for (const { at, ordered, other } of clockTicks(visits)) {
    if (!other.length) {
      for (const { id, row } of ordered)
        groups.push({ at, ids: [id], visible: true, host: row.host, managed: false })
      continue
    }
    let group: Group | null = null
    for (const { id, kind, row, batches, managed } of [...ordered, ...other]) {
      // An isolated dispatch still makes a different simultaneous visit
      // ambiguous. Test for conflicts before hiding it from the trail.
      const visible = kind !== 'dispatch' || !isolated.has(row)
      if (!group) {
        group = {
          at,
          ids: [id],
          visible,
          host: managed ? undefined : row.host,
          managed,
          orderedBy: batches.get(at) ? row : undefined,
        }
      } else if (group.orderedBy === row) {
        if (group.ids.at(-1) !== id) group.ids.push(id)
      } else if (group.ids.length === 1 && group.ids[0] === id) {
        // Duplicate reports agree on one step but cannot order a later tie.
        group.orderedBy = undefined
        if (managed) group.managed = true
        else if (group.host === undefined) group.host = row.host
        else if (group.host !== row.host) group.host = null
        group.visible ||= visible
      } else {
        group = null
        break
      }
    }
    groups.push(group)
  }
  // Count before limiting the visible suffix. Never promote a clipped
  // re-review to the first review or guess the order past a conflict.
  let reviews = 0
  let ordered = true
  for (const group of groups) {
    if (!group) ordered = false
    else if (group.visible) {
      for (const id of group.ids) if (id === review) reviews++
    }
  }
  const rounds = replayedRounds(log, review)
  const repeated = rounds
    ? rounds.size > 1 || [...rounds.values()].some((r) => r.length > 1)
    : ordered && reviews > 1
  const result: {
    id: string
    at: number
    host?: ObservedVisits['host']
    managed?: 'only' | 'mixed'
    review?: number
  }[] = []
  for (const group of groups.reverse()) {
    if (!group) break
    if (!group.visible) continue
    const { at } = group
    for (let i = group.ids.length - 1; i >= 0 && result.length < RECENT_LIMIT; i--) {
      const id = group.ids[i]
      result.push({
        id,
        at,
        host: group.host ?? undefined,
        managed: group.managed ? (group.host === undefined ? 'only' : 'mixed') : undefined,
        review:
          repeated && id === review ? (rounds ? rounds.get(at)?.pop() : reviews--) : undefined,
      })
    }
    if (result.length === RECENT_LIMIT) break
  }
  return result.reverse()
}
