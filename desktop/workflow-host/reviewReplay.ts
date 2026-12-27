import type { DerivedInstance, DerivedRuns } from '../../src/host/runs/derived.ts'
import type { StatePatch } from '../../src/host/runs/runProgress.ts'
import type { ReviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import type { ObservedVisits } from './follow.ts'
import { clockTicks } from './receiptOrder.ts'

type Phase = { id: string; at: number; verdict?: string }
type Group = {
  at: number
  ids: Set<string>
  verdict?: string | null
  tied: boolean
  order?: number
}

// A phase on its own cannot supply a verdict. Only a verified ledger can.
// Preserve its sequence even when an unrelated phase shares this millisecond.
function phaseGroups(rows: ObservedVisits[]) {
  const phases = rows.flatMap((row) => row.visits.filter((step) => step.kind === 'phase'))
  const groups: Group[] = []
  for (const { at, ordered, other } of clockTicks(phases)) {
    const ids = new Set(other.map((step) => step.id))
    const decisions = new Set(other.map((step) => step.verdict).filter(Boolean))
    const tied = other.length > 0 && ordered.some((step) => !ids.has(step.id) || ids.size > 1)
    for (const step of ordered) {
      ids.delete(step.id)
      const verdict = step.verdict && (step.verdict === 'red' ? 'fail' : 'pass')
      groups.push({ at, ids: new Set([step.id]), verdict, tied, order: step.order })
    }
    if (!ids.size) continue
    const verdict = !decisions.size
      ? undefined
      : decisions.size > 1
        ? null
        : decisions.has('red')
          ? 'fail'
          : 'pass'
    groups.push({ at, ids, verdict, tied })
  }
  return groups
}

// Legacy clients can establish a recheck only through an ordered repair.
// Simultaneous phases or contradictory verdicts break that sequence.
function repairVisits(ordered: Group[], { work, review, fix }: ReviewSteps) {
  const trail: { id: string; group: Group }[] = []
  let rechecked = false
  for (const group of ordered) {
    const { ids, verdict, tied } = group
    const id = !tied && ids.size === 1 && verdict !== null ? [...ids][0] : null
    const previous = trail.at(-1)?.id
    if (id === previous) continue
    const follows =
      (previous === work && id === review) ||
      (previous === review && id === fix) ||
      (previous === fix && (id === work || id === review))
    if (!follows) {
      if (rechecked) break
      trail.length = 0
      if (id !== work && id !== review) continue
    }
    if (id === review && trail.length >= 2) rechecked = true
    trail.push({ id, group })
  }
  return rechecked ? trail : []
}

// Each distinct ledger decision stands on its own, even across a gap.
// A legacy visit adds a round only when its ordered repair sequence reaches
// the adjacent decisions on either side, where present.
function reviewGroups(ordered: Group[], roles: ReviewSteps) {
  const rounds = new Set(ordered.filter((group) => group.verdict))
  if (!rounds.size) return
  let start = 0
  for (let end = 0; end <= ordered.length; end++) {
    const next = ordered[end]
    if (next && !rounds.has(next)) continue
    const segment = ordered.slice(start, end + 1)
    start = end
    if (segment.length < 3) continue
    const trail = repairVisits(segment, roles)
    const first = segment[0]
    if (rounds.has(first) && trail[0]?.group !== first) continue
    if (next && trail.at(-1)?.group !== next) continue
    for (const { id, group } of trail) if (id === roles.review) rounds.add(group)
  }
  return rounds
}

// Cards are unique by ID. Replay confirmed visits separately so that a
// first read after a repair recovers the same rounds as successive polls.
function reviewVisits(rows: ObservedVisits[], roles: ReviewSteps): Phase[] {
  const ordered = phaseGroups(rows)
  let rounds = reviewGroups(ordered, roles)
  if (!rounds) {
    const repair = repairVisits(ordered, roles)
    // Distinct receipt positions also prove visits before the first decision.
    // Replaying just the unique cards would turn work → fix → work into fix → work.
    if (!ordered.some((group) => group.order !== undefined))
      return repair.map(({ id, group }) => ({ id, at: group.at }))
    rounds = new Set(repair.map(({ group }) => group))
    if (!repair.length) {
      const first = ordered.find((group) => group.ids.has(roles.review))
      if (first) rounds.add(first)
    }
  }
  const trail: Phase[] = []
  let previous: Set<string> | undefined
  for (const group of ordered) {
    const { at, ids } = group
    // Sort only for stable log serialization. The whole group keeps its
    // timestamp and cannot prove an ordering between simultaneous phases.
    for (const id of [...ids].sort()) {
      if (id === roles.review ? rounds.has(group) : !previous?.has(id))
        trail.push({
          id,
          at,
          verdict: id === roles.review ? (group.verdict ?? undefined) : undefined,
        })
    }
    if (ids.size > 1 || !ids.has(roles.review) || rounds.has(group)) previous = ids
  }
  return trail
}

// Use the normal derived-run transitions, including their timestamps and log.
// No external decision is written to a saved projection. The transient
// run is rebuilt from confirmed visits, so a late prefix can revise any round.
export function replayReviews(
  derived: DerivedRuns,
  run: DerivedInstance,
  patch: StatePatch,
  rows: ObservedVisits[],
  roles: ReviewSteps,
) {
  const { nodes } = patch
  if (!nodes) return
  const visits = reviewVisits(rows, roles)
  const first = visits[0]
  if (!first) return
  const last = new Map(visits.map((visit) => [visit.id, visit]))
  const before = Object.fromEntries(
    Object.entries(nodes).filter(
      ([id, step]) => !last.has(id) && step.status === 'done' && (step.at ?? 0) < first.at,
    ),
  )
  if (Object.keys(before).length) derived.apply(run.workflow, { nodes: before })
  for (const visit of visits) {
    const { id, at } = visit
    const final = nodes[id]
    if (!final || !run.state.nodes[id]) continue
    const latest = last.get(id) === visit
    if (latest) {
      // followPatch uses the first occurrence in card order. Reapplying
      // those times to the last round would backdate it on the next poll.
      final.from = at
      final.at = at
    }
    const { verdict } = visit
    derived.apply(run.workflow, { nodes: { [id]: { status: 'running', at, verdict } } })
    if (!latest || final.status === 'done')
      derived.apply(run.workflow, { nodes: { [id]: { status: 'done', at, from: at } } })
  }
}
