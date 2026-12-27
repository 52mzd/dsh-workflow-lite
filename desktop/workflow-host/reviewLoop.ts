import type { WorkflowDocument } from '../../src/shared/types.ts'
import { nativeReviewSteps, type ReviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import { comparePosition, type Position } from './receiptOrder.ts'

type Phase = Position & { id: string }
type Neighbour = Position & { id: string | null }

// The latest repair and its immediate neighbours in the merged phase history.
export type ReviewLoop = {
  roles: ReviewSteps
  fix: Position
  before?: Neighbour
  after?: Neighbour
  exit?: string
  waiting: boolean
}

function nearest(old: Neighbour | undefined, step: Phase, side: 'before' | 'after'): Neighbour {
  if (!old) return step
  const delta = comparePosition(step, old)
  if (side === 'before' ? delta > 0 : delta < 0) return step
  if (delta === 0 && old.id !== step.id) return { at: step.at, id: null }
  return old
}

// Input contains one sequence of timestamped calls. Hosts can report
// them out of order, twice, or within the same millisecond. Never use host
// order, the current cursor or the order of cards to break a tie.
function reviewLoop(
  events: readonly Phase[],
  roles: ReviewSteps,
  active?: Phase,
): ReviewLoop | undefined {
  let fix: Position | undefined
  for (const step of events) {
    if (step.id !== roles.fix || !(step.at > 0)) continue
    if (
      !fix ||
      comparePosition(step, fix) > 0 ||
      (step.at === fix.at && step.order !== undefined && fix.order === undefined)
    )
      fix = step
  }
  if (!fix) return
  const loop: ReviewLoop = { roles, fix, waiting: false }
  let tied = false
  for (const step of events) {
    if (step.id === roles.fix) continue
    const delta = comparePosition(step, fix)
    if (delta < 0) loop.before = nearest(loop.before, step, 'before')
    else if (delta > 0) loop.after = nearest(loop.after, step, 'after')
    else tied = true
  }
  // A simultaneous external report cannot establish either neighbour.
  // Keep neighbours independently proved by this window on the same tick.
  if (tied) {
    if (loop.before?.at !== fix.at) loop.before = { at: fix.at, id: null }
    if (loop.after?.at !== fix.at) loop.after = { at: fix.at, id: null }
  }
  // A tied timestamp is ambiguous, not an open fix. Historical cards,
  // inactive tasks and a cursor alone still use the default branch.
  loop.waiting = !loop.after && active?.id === roles.fix && comparePosition(active, fix) === 0
  return loop
}

// Use the same evidence as the recent trail, including task finish/archive.
// A repeated read of the review is still the same recheck. A tied different step
// prevents us from inferring which transition was actually taken.
export function withReviewExit(
  loop: ReviewLoop | undefined,
  events: Phase[],
): ReviewLoop | undefined {
  if (!loop) return
  const { exit: _, ...rest } = loop
  const { after, roles } = loop
  if (fixReturn(loop) !== roles.review || !after) return rest
  let next: Neighbour | undefined
  for (const step of events) {
    if (comparePosition(step, after) >= 0 && step.id !== roles.review)
      next = nearest(next, step, 'after')
  }
  if (
    !next?.id ||
    (next.id !== roles.exit && !(roles.review === nativeReviewSteps.review && next.id === '3.4')) ||
    comparePosition(next, after) === 0 ||
    events.some((step) => comparePosition(step, next) === 0 && step.id !== next.id)
  )
    return rest
  return { ...rest, exit: next.id }
}

// Unlike explicit phases, a dispatch is meaningful only within its own
// session. Rebuild these transitions from the current log on each poll:
// a corrected or rejected request must not survive in the previous loop.
export function reviewTimeline(
  phases: Phase[],
  sessions: Phase[][],
  roles: ReviewSteps,
  active?: Phase,
) {
  const direct = reviewLoop(phases, roles, active)
  let selected: { loop: ReviewLoop; events: Phase[] } | undefined
  let tied = false
  for (const events of sessions) {
    const loop = reviewLoop(events, roles)
    if (!loop || loop.before?.id !== roles.review || comparePosition(loop.before, loop.fix) >= 0)
      continue
    // A single dispatch cannot reinterpret an explicit repair or choose
    // its return target. Only a fresh review/repair pair can start a new loop.
    if (direct && comparePosition(loop.before, direct.fix) <= 0) continue
    if (selected && comparePosition(selected.loop.fix, loop.fix) >= 0) {
      if (comparePosition(selected.loop.fix, loop.fix) === 0) tied = true
      continue
    }
    selected = { loop, events }
    tied = false
  }
  if (!selected || tied) {
    // The first implementation and review are visible before any repair.
    // Never stitch independent sessions into an apparent dispatch sequence.
    const recent = !phases.length && sessions.length === 1 ? (sessions[0] ?? phases) : phases
    return { loop: direct, recent }
  }
  const { loop, events } = selected
  // Wait for a real return target. An explicit phase and a dispatch
  // stamped with the same time cannot choose two different successors.
  const next = loop.after
  const waiting =
    !next ||
    comparePosition(next, loop.fix) <= 0 ||
    (next.id !== roles.review && next.id !== roles.work) ||
    phases.some((step) => comparePosition(step, next) === 0 && step.id !== next.id)
  return { loop: { ...loop, waiting }, recent: [...phases, ...events] }
}

export function fixReturn(loop?: ReviewLoop) {
  if (loop?.waiting) return null
  const next = loop?.after
  if (
    loop &&
    next &&
    comparePosition(next, loop.fix) > 0 &&
    (next.id === loop.roles.work || next.id === loop.roles.review)
  )
    return next.id
}

// A transition is evidence that an edge ran. It does not supply a review
// verdict, so keep it out of the instance's decision and execution log.
export function reviewEdges(document: WorkflowDocument, loop?: ReviewLoop) {
  if (!loop) return []
  const { review, fix } = loop.roles
  const reviewed = loop.before?.id === review && comparePosition(loop.before, loop.fix) < 0
  const target = fixReturn(loop)
  return document.edges
    .filter(
      (edge) =>
        (reviewed && edge.source === review && edge.target === fix) ||
        (edge.source === fix && edge.target === target) ||
        (target === review && edge.source === review && edge.target === loop.exit),
    )
    .map((edge) => edge.id)
}
