import { makeEdgeId } from '../../../src/shared/model.ts'
import type { WorkflowEdge } from '../../../src/shared/types.ts'
import { commandStepOf, skillStepOf } from '../../../src/sources/specrune/signals.ts'
import { implicitStepIds, readObservedSteps } from '../../../src/sources/specrune/steps.ts'
import type { FollowTask } from '../../../src/sources/specrune/tasks.ts'
import type { Observation, ObservedVisits } from '../follow.ts'
import { commandBatches } from '../launcherVisits.ts'
import { clockTicks, type Position } from '../receiptOrder.ts'
import type { ExternalHistory } from '../workspaces.ts'

type Visit = Position & {
  id: string
  kind: ObservedVisits['visits'][number]['kind'] | 'signal'
  owner: string
  data: ExternalHistory
  tied?: true
}

// An unacknowledged dispatch cannot establish a review, turn a subsequent
// implementation into a repair, or supersede a confirmed cursor.
export function confirmedObservation(row: Observation): Observation {
  const { data } = row
  if (!data.calls?.some((call) => call.unconfirmed)) return row
  return { ...row, data: { ...data, calls: data.calls.filter((call) => !call.unconfirmed) } }
}

export function tiedLatest(visits: Pick<Visit, 'at' | 'tied'>[], at?: number) {
  const last = visits.at(-1)
  return last?.tied && last.at === at
}

// The generic run marks a normal edge once both steps have started. For a
// tie, keep the edge only if an independent ordered visit proves that hop.
export type TiedTransitions = ReturnType<typeof tiedTransitions>

function tiedTransitions(visits: Visit[]) {
  if (!visits.some((visit) => visit.tied)) return
  const timed = new Set(visits.map((visit) => visit.id))
  const tied = new Set<string>()
  const confirmed = new Set<string>()
  let latest = 0
  for (const [index, visit] of visits.entries()) {
    const previous = visits[index - 1]
    if (visit.tied) {
      latest = visit.at
      tied.add(visit.id)
    }
    // On a mixed tick the ordered receipts remain adjacent in their own
    // window. They cannot establish a hop to or from the other source.
    if (
      previous &&
      ((!previous.tied && !visit.tied) ||
        (previous.at === visit.at && previous.order !== undefined && visit.order !== undefined))
    )
      confirmed.add(makeEdgeId(previous.id, visit.id))
  }
  return { timed, tied, confirmed, latest }
}

export function filterTiedEdges(
  edges: WorkflowEdge[],
  taken: Set<string>,
  conflicts: TiedTransitions,
) {
  if (!conflicts) return
  const { timed, tied, confirmed } = conflicts
  for (const { id, source, target } of edges) {
    if (!timed.has(source) || !timed.has(target)) continue
    if ((tied.has(source) || tied.has(target)) && !confirmed.has(makeEdgeId(source, target)))
      taken.delete(id)
  }
}

// The parser emits supplementary signals in a second pass. For a mixed
// command, replay the individual segments to insert these in their real order.
async function orderBatch(task: FollowTask, group: Visit[]) {
  const { data, at } = group[0]
  const ordered: Visit[] = []
  const pending = [...group]
  for (const call of data.calls ?? []) {
    if (call.at !== at || call.unconfirmed) continue
    const event = {
      type: 'tool/call',
      time: at,
      data: {
        name: call.tool,
        arguments: { command: call.command, file_path: call.path, name: call.skill },
      },
    }
    await readObservedSteps(
      { cwd: task.workspace, events: [event], scoped: true, files: task.files, defs: task.steps },
      task.fact.taskDir,
      (id) => {
        const index = pending.findIndex((step) => step.id === id)
        if (index !== -1) ordered.push(...pending.splice(index, 1))
      },
    )
    if (!pending.length) return ordered
  }
}

// Retain the entire observed sequence for the ring. Never use an artifact's
// timestamp, a saved projection, or a proposed dispatch as a conversation anchor.
export async function ringVisits(
  task: FollowTask,
  rows: ObservedVisits[],
  observations: Observation[],
  recorded: ReadonlySet<string>,
) {
  const owners = new Map(observations.map(({ data, key }) => [data, key]))
  const strong = new Set<string>()
  const all: Visit[] = []
  for (const { data, visits } of rows) {
    const owner = owners.get(data)
    if (!owner) continue
    for (const visit of visits) {
      strong.add(visit.id)
      all.push({ ...visit, owner, data })
    }
  }
  // A skill or add-context command can explain a missing visit once. Stronger
  // reports take precedence across the entire task, including other sessions.
  const hints = new Map<string, Visit>()
  const implicit = implicitStepIds(task.steps)
  const batches = new Map<ExternalHistory, ReturnType<typeof commandBatches>>()
  for (const { key: owner, data } of observations) {
    if (!data.scoped || data.detached || !owner) continue
    batches.set(data, commandBatches(data))
    for (const { at, tool, skill, command, unconfirmed } of data.calls ?? []) {
      if (unconfirmed || !Number.isSafeInteger(at) || at <= 0) continue
      const signal =
        tool === 'skill' && skill
          ? skillStepOf(skill)
          : tool === 'exec' && command
            ? commandStepOf(command)
            : null
      const id = signal && implicit.get(signal)
      if (!id || !recorded.has(id) || strong.has(id)) continue
      const old = hints.get(id)
      if (!old || at < old.at) hints.set(id, { id, at, kind: 'signal', owner, data })
    }
  }
  all.push(...hints.values())
  const result: Visit[] = []
  for (const { ordered, other } of clockTicks(all)) {
    if (!other.length) {
      result.push(...ordered)
      continue
    }
    const group = ordered.length ? [...ordered, ...other] : other
    const first = group[0]
    if (group.length === 1) {
      result.push(first)
      continue
    }
    // Batch numbers are local to one observation, even when the same client
    // sends two reports for the same session. Preserve real A → B → A loops.
    const batch = batches.get(first.data)?.get(first.at)
    if (batch && group.every(({ data }) => data === first.data)) {
      const ordered = group.some((v) => v.kind === 'signal') ? await orderBatch(task, group) : group
      if (ordered) {
        for (const [i, visit] of ordered.entries()) {
          if (ordered[i - 1]?.id !== visit.id) result.push(visit)
        }
        continue
      }
    }
    const conflict = group.some((v) => v.id !== first.id)
    const seen = new Set<string>()
    for (const visit of group) {
      const key = JSON.stringify([visit.owner, visit.id, visit.order])
      if (seen.has(key)) continue
      seen.add(key)
      if (conflict) visit.tied = true
      result.push(visit)
    }
  }
  // Owners are private to the Go host. No call, session or batch fields belong
  // on the visit shared with the timeline.
  return {
    conflicts: tiedTransitions(result),
    owners: result.map(({ owner }) => owner),
    visits: result.map(({ id, at, kind, tied }) => ({ id, at, kind, tied })),
  }
}
