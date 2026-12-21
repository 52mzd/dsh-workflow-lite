import type { WorkflowDocument } from '../../src/shared/types.ts'

type Phase = { id: string; at: number }
type Neighbour = { id: string | null; at: number }

// Keep only the latest repair and its immediate neighbours. A follow poll
// can replace one client's log with a shorter window of the same task.
export type ReviewLoop = {
  fix: number
  before?: Neighbour
  after?: Neighbour
  exit?: '3.4'
  waiting: boolean
  delegated?: boolean
}

function nearest(old: Neighbour | undefined, step: Phase, fix: number): Neighbour {
  if (!old || Math.abs(step.at - fix) < Math.abs(old.at - fix)) return step
  if (old.at === step.at && old.id !== step.id) return { at: step.at, id: null }
  return old
}

// Input contains one sequence of timestamped calls. Hosts can report
// them out of order, twice, or within the same millisecond. Never use host
// order, the current cursor or the order of cards to break a tie.
function reviewLoop(
  events: readonly Phase[],
  previous?: ReviewLoop,
  active?: Phase,
): ReviewLoop | undefined {
  let fix = previous?.fix ?? 0
  for (const step of events) {
    if (step.id === '2.3') fix = Math.max(fix, step.at)
  }
  if (!fix) return
  const loop = previous?.fix === fix ? { ...previous } : { fix, waiting: false }
  for (const step of events) {
    if (step.id === '2.3') continue
    if (step.at <= fix) loop.before = nearest(loop.before, step, fix)
    if (step.at >= fix) loop.after = nearest(loop.after, step, fix)
  }
  // A tied timestamp is ambiguous, not an open fix. Historical cards,
  // inactive tasks and a cursor alone still use the default branch.
  loop.waiting = !loop.after && active?.id === '2.3' && active.at === fix
  return loop
}

// Use the same evidence as the recent trail, including task finish/archive.
// A repeated read of 2.2 is still the same recheck. A tied different step
// prevents us from inferring which transition was actually taken.
export function withReviewExit(loop: ReviewLoop | undefined, events: Phase[]): ReviewLoop | undefined {
  if (!loop) return
  const { exit: _, ...rest } = loop
  const after = loop.after
  if (fixReturn(loop) !== '2.2' || !after) return rest
  let next: Neighbour | undefined
  for (const step of events) {
    if (step.at >= after.at && step.id !== '2.2') next = nearest(next, step, after.at)
  }
  if (
    next?.id !== '3.4' ||
    next.at === after.at ||
    events.some((step) => step.at === next.at && step.id !== next.id)
  )
    return rest
  return { ...rest, exit: '3.4' }
}

// Unlike explicit phases, a dispatch is meaningful only within its own
// session. Rebuild these transitions from the current log on each poll:
// a corrected or rejected request must not survive in the previous loop.
export function reviewTimeline(
  phases: Phase[],
  sessions: Phase[][],
  previous?: ReviewLoop,
  active?: Phase,
) {
  const direct = reviewLoop(phases, previous?.delegated ? undefined : previous, active)
  let selected: { loop: ReviewLoop; events: Phase[] } | undefined
  let tied = false
  for (const events of sessions) {
    const loop = reviewLoop(events)
    if (!loop || loop.before?.id !== '2.2' || loop.before.at >= loop.fix) continue
    // A single dispatch cannot reinterpret an explicit repair or choose
    // its return target. Only a fresh review/repair pair can start a new loop.
    if (direct && loop.before.at <= direct.fix) continue
    if (selected && selected.loop.fix >= loop.fix) {
      if (selected.loop.fix === loop.fix) tied = true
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
    next.at <= loop.fix ||
    (next.id !== '2.2' && next.id !== '2.1') ||
    phases.some((step) => step.at === next.at && step.id !== next.id)
  return { loop: { ...loop, delegated: true, waiting }, recent: [...phases, ...events] }
}

export function fixReturn(loop?: ReviewLoop) {
  if (loop?.waiting) return null
  const next = loop?.after
  if (loop && next && next.at > loop.fix && (next.id === '2.1' || next.id === '2.2')) return next.id
}

// A transition is evidence that an edge ran. It does not supply a review
// verdict, so keep it out of the instance's decision and execution log.
export function reviewEdges(document: WorkflowDocument, loop?: ReviewLoop) {
  if (!loop) return []
  const reviewed = loop.before?.id === '2.2' && loop.before.at < loop.fix
  const target = fixReturn(loop)
  return document.edges
    .filter(
      (edge) =>
        (reviewed && edge.source === '2.2' && edge.target === '2.3') ||
        (edge.source === '2.3' && edge.target === target) ||
        (target === '2.2' && edge.source === '2.2' && edge.target === loop.exit),
    )
    .map((edge) => edge.id)
}
