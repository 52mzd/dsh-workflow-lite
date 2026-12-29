/** Adapt managed reports and read-only local observations to the upstream graph source. */
import { createHash } from 'node:crypto'
import { basename, join, resolve } from 'node:path'
import { DerivedRuns, derivedId } from '../../src/host/runs/derived.ts'
import { takenEdges, type RunState } from '../../src/shared/runState.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'
import { readProjection, type DerivedProjection } from '../../src/sources/specrune/cache.ts'
import {
  deriveDocument,
  resolveHistorySteps,
  type ShownStep,
} from '../../src/sources/specrune/graph.ts'
import { createSpecruneSource, type GraphHistory } from '../../src/sources/specrune/index.ts'
import { recordedStepIds } from '../../src/sources/specrune/projection.ts'
import { reportedSteps } from '../../src/sources/specrune/reportedSteps.ts'
import { resetRestoreThrottle } from '../../src/sources/specrune/restore.ts'
import { reviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import {
  clearSessionCache,
  readObservedSteps,
  type TriggeredStep,
} from '../../src/sources/specrune/steps.ts'
import { ensureDerived, followPatch } from '../../src/sources/specrune/task.ts'
import {
  createFollowPort,
  currentDirectory,
  type FollowIndex,
  type FollowPort,
  type FollowTask,
  refreshScanCache,
} from '../../src/sources/specrune/tasks.ts'
import { comparePosition, sharedWindow, type Position } from './receiptOrder.ts'
import {
  fixReturn,
  reviewEdges,
  reviewTimeline,
  withReviewExit,
  type ReviewLoop,
} from './reviewLoop.ts'
import { replayReviews } from './reviewReplay.ts'
import { filterTiedEdges, ringVisits, tiedLatest, type TiedTransitions } from './ring/visits.ts'
import { artifactsChanged, artifactSteps, criteriaRevision } from './taskArtifacts.ts'
import { taskCards } from './taskDefinition.ts'
import {
  inside,
  receiptStates,
  type ExternalHistory,
  type ManagedSession,
  type Session,
  type Workspaces,
} from './workspaces.ts'

// The desktop adapter records only explicit phase-step calls, not shell text or
// replies. Restore their event shape for the upstream parser without fabricating
// timestamps, task start events or subagent calls.
function snapshot(cwd: string, steps: string[]) {
  return {
    session: { cwd },
    events: steps.map((step, index) => ({
      seq: index + 1,
      type: 'tool/call',
      data: {
        name: 'exec',
        arguments: JSON.stringify({ command: 'specrune context --mode phase --step ' + step }),
      },
    })),
  }
}

type EventTime = Position & { id: string }
type Visit = EventTime & { kind: 'phase' | 'command' | 'dispatch'; verdict?: Receipt['verdict'] }
export type ObservedVisits = Pick<Observation, 'data' | 'host'> & { visits: Visit[] }
export type Observation = {
  key: string
  source: string
  data: ExternalHistory
  host: Session['host']
}
type Receipt = NonNullable<ExternalHistory['steps']>[number] & { at: number }
type Phase = Receipt & { explicit: boolean }
type ReceiptWindows = Map<string, Phase[]>
type History = {
  owner?: ManagedSession
  steps: string[]
  cursor?: EventTime
  managed: Set<string>
  managedSnapshot?: boolean
  observations: Observation[]
}

// A raw log can include a denied proposal. Use only managed completions when
// both adapters supply the very same client, session and task generation.
function sessionKey(row: Session) {
  const prefix = 'external:' + row.host + '_'
  const id = row.external && row.id.startsWith(prefix) ? row.id.slice(prefix.length) : row.id
  return row.host + '_' + (row.host === 'dsh' ? id.replace(/^session-/u, '') : id)
}

type Snapshot = NonNullable<ExternalHistory['projection']> & { sources?: string[] }

function validTime(at?: number): at is number {
  return at !== undefined && at > 0 && Number.isFinite(new Date(at).getTime())
}

// The native reader verifies the project and generation and recovers missing
// IDs from the saved document. The snapshot is not a list of tool calls:
// old DSH versions also saved untimed, inferred and placeholder cards.
function savedHistory(history: History, prior?: Snapshot): Snapshot | undefined {
  const steps = new Map(prior?.steps.map((step) => [step.id, step]))
  const sources = new Set(prior?.sources)
  let savedAt = prior?.savedAt
  for (const { source, data } of history.observations) {
    if (!data.projection) continue
    sources.add(source)
    const saved = data.projection.savedAt
    if (validTime(saved) && (!savedAt || saved > savedAt)) savedAt = saved
    for (const step of data.projection.steps) {
      if (!/^\d+\.\d+$/u.test(step.id)) continue
      const old = steps.get(step.id)
      const via = old?.via === 'subagent' ? old.via : (step.via ?? old?.via)
      const at = validTime(step.at) ? step.at : old?.at
      const inferred = step.inferred ?? (!step.via && !validTime(step.at) && old?.inferred)
      steps.set(step.id, { id: step.id, via, at, inferred })
    }
  }
  return steps.size ? { steps: [...steps.values()], savedAt, sources: [...sources] } : undefined
}

// Query each source independently. Mixing two logs before asking the plugin
// about task boundaries could assign a review in one session to the other.
export async function observedProgress(
  task: FollowTask,
  history: History,
  saved: DerivedProjection | null,
  prior?: Snapshot,
  previousPhases?: ReceiptWindows,
) {
  const { fact } = task
  const roles = reviewSteps(task.steps)
  const defined = new Map(task.steps.map((step) => [step.id, step.title]))
  // Keep the local diagram separate from external snapshots. Only the
  // latter can survive clipping of a still-authorized observation window.
  const snapshot = savedHistory(history, prior)
  const historical =
    (!!saved || !!snapshot || history.observations.some(({ data }) => data.detached)) &&
    !history.steps.length &&
    !history.observations.some(
      ({ data }) =>
        !data.detached && (data.calls?.length || (!data.projection && data.steps?.length)),
    )
  const timing: { cursor?: EventTime; latest?: EventTime; host?: Session['host'] } = {}
  const phases: EventTime[] = []
  const commands: EventTime[] = []
  const dispatches: EventTime[][] = []
  const recent: ObservedVisits[] = []
  const window = sharedWindow(history.observations)
  const windows: ReceiptWindows = new Map()
  let timedReceipts = false
  let settledReviewAt = 0
  // The first occurrence is used by the chart. A repeat can still supersede
  // the explicit cursor, even when the card already existed in another turn.
  const event = (step: EventTime, explicit: boolean, host?: Session['host']) => {
    if (!defined.has(step.id)) return
    if (explicit && (!timing.cursor || comparePosition(step, timing.cursor) >= 0))
      timing.cursor = step
    if (!timing.latest || comparePosition(step, timing.latest) >= 0) {
      timing.latest = step
      timing.host = host
    }
  }
  const base = new Map<string, ShownStep>()
  const known = recordedStepIds(saved)
  for (const step of snapshot?.steps ?? []) {
    if (!step.inferred && (step.via || step.at !== undefined)) known.add(step.id)
    base.set(step.id, {
      id: step.id,
      title: defined.get(step.id) ?? step.id,
      ...(step.via === 'subagent' && { via: step.via }),
      ...(step.inferred && { inferred: true }),
      ...(step.at !== undefined && { at: step.at }),
    })
  }
  for (const step of saved?.steps ?? []) {
    if (typeof step?.id !== 'string' || !/^\d+\.\d+$/u.test(step.id)) continue
    const old = base.get(step.id)
    const at = validTime(step.at) && !step.inferred ? step.at : old?.at
    base.set(step.id, {
      id: step.id,
      title: defined.get(step.id) ?? (typeof step.title === 'string' ? step.title : ''),
      ...((step.via === 'subagent' || old?.via === 'subagent') && { via: 'subagent' as const }),
      ...((step.inferred || old?.inferred) && { inferred: true as const }),
      ...(at !== undefined && { at }),
    })
  }
  const evidence = new Map<string, TriggeredStep>()
  const add = (step: TriggeredStep) => {
    if (!defined.has(step.id)) return
    const old = evidence.get(step.id)
    const first =
      !old ||
      (old.inferred && !step.inferred) ||
      (old.inferred === step.inferred &&
        step.at !== undefined &&
        (old.at === undefined || step.at < old.at))
        ? step
        : old
    // A second host can report the same card without its original provenance.
    const delegated =
      step.via === 'subagent' || old?.via === 'subagent' || base.get(step.id)?.via === 'subagent'
    evidence.set(step.id, delegated ? { ...first, via: 'subagent' } : first)
  }
  for (const { data, host, source } of history.observations) {
    const visits: Visit[] = []
    const current = windows.get(source)
    const confirmed = new Map(current?.map((step) => [step.at + ':' + step.id, step]))
    const phase = ({ id, at, via, order, verdict }: Receipt, explicit: boolean) => {
      phases.push({ id, at, order })
      if (data.detached || !defined.has(id)) return
      visits.push({ id, at, order, verdict, kind: 'phase' })
      const key = at + ':' + id
      const prior = confirmed.get(key)
      confirmed.set(key, {
        id,
        at,
        via: prior?.via === 'subagent' ? prior.via : via,
        explicit: explicit || !!prior?.explicit,
      })
    }
    // Preserve the earlier steps, but never let a client now working in
    // another project move or suppress the cursor of a live client.
    const track = (step: EventTime, explicit = false) => {
      if (!data.detached) event(step, explicit, host)
    }
    // A verified receipt can describe a delegated phase. DSH may also
    // serialize saved cards here, which do not form a sequence of calls.
    const receipts = host === 'pi' || host === 'opencode'
    const ordered = receipts && window && data.receiptWindow === window
    for (const step of data.steps ?? []) {
      const { id, at, via } = step
      const order = ordered ? step.order : undefined
      add({ id, at, via })
      if (!data.projection && (via === 'main' || receipts) && validTime(at)) {
        if (!data.detached && defined.has(id)) timedReceipts = true
        const verdict = receipts && data.receipt ? step.verdict : undefined
        if (id === roles.review && verdict) settledReviewAt = Math.max(settledReviewAt, at)
        phase({ id, at, via, order, verdict }, data.cursor === id && data.cursorAt === at)
      }
      if (at !== undefined) track({ id, at, order })
    }
    let delegated: EventTime[] = []
    const returns = new Set<number>()
    const events = (data.calls ?? []).map(({ at, tool, command, path, skill, unconfirmed }) => ({
      type: 'tool/call',
      time: at,
      unconfirmed,
      data: { name: tool, arguments: { command, file_path: path, name: skill } },
    }))
    // The parser distinguishes implementation from repair by whether a
    // review has already occurred. A late tool result can arrive out of order.
    // Keep the original order for logs whose task boundaries still need parsing.
    if (data.scoped && events.every((event) => validTime(event.time)))
      events.sort((a, b) => a.time - b.time)
    // An unrelated dispatch can be filtered out by the project guide.
    // Keep the confirmation marker with its event instead of counting callbacks.
    const calls = await readObservedSteps(
      { cwd: task.workspace, events, scoped: data.scoped, files: task.files, defs: task.steps },
      fact.taskDir,
      (id, at, explicit, via, unconfirmed) => {
        // Preserve the parser's callback order before phases, task commands and
        // dispatches split into different inputs for the review loop. Inferred
        // signals and file writes have no execution provenance here.
        const step = { id, at }
        const timed = validTime(at)
        const visible = !data.detached && timed && defined.has(id)
        if (visible && via && !explicit && !unconfirmed) {
          const kind = via === 'subagent' ? 'dispatch' : 'command'
          visits.push({ ...step, kind })
        }
        // The first explicit step after a delegated repair can confirm
        // its return. It also ends the dispatch sequence for this session.
        if (explicit || (via === 'subagent' && !timed)) {
          if (explicit && timed) {
            phase({ id, at, via: 'main' }, true)
            if (delegated.at(-1)?.id === roles.fix && (id === roles.work || id === roles.review)) {
              returns.add(at)
              delegated.push(step)
            }
          }
          delegated = []
        } else if (via === 'subagent') {
          if (!delegated.length) dispatches.push(delegated)
          delegated.push(step)
        }
        // Task commands can confirm wrap-up but do not move the phase cursor.
        if (visible && !explicit && via === 'main') commands.push(step)
        track({ id, at }, explicit)
      },
    )
    // The parser's callback reports every visit, whereas its card list has
    // already collapsed repeated IDs. Retain only confirmed phases, never a
    // proposed dispatch, a task command or a saved display card.
    if (confirmed.size) {
      // A relay supersedes raw proposals. A corrected response to a
      // delegated repair also supersedes the old target at that instant.
      // An archived session is re-read up to its verified cutoff. A
      // shortened window revokes later phases, even for the same source.
      const prior =
        current ||
        (receipts && data.receipt) ||
        (history.managedSnapshot && data.calls?.length) ||
        (task.archived && data.scoped && data.calls?.length)
          ? undefined
          : previousPhases?.get(source)
      for (const step of prior ?? []) {
        const { id, at, via, explicit } = step
        if (confirmed.has(at + ':' + id) || returns.has(at) || !defined.has(id)) continue
        phase({ id, at, via }, explicit)
        track({ id, at }, explicit)
      }
      const ordered = [...confirmed.values()].sort((a, b) => a.at - b.at)
      for (const { id, at, via } of ordered) add({ id, at, via })
      windows.set(source, ordered.slice(-512))
    }
    if (!data.detached && visits.length) recent.push({ data, host, visits })
    for (const step of calls) add(step)
    if (
      data.cursor &&
      (data.steps?.some((s) => s.id === data.cursor) ||
        data.projection?.steps.some(
          (s) => !s.inferred && s.id === data.cursor && known.has(s.id),
        ) ||
        calls.some((s) => !s.inferred && s.id === data.cursor))
    )
      track(
        {
          id: data.cursor,
          at: data.cursorAt ?? 0,
          order: ordered ? data.steps?.at(-1)?.order : undefined,
        },
        true,
      )
  }
  for (const id of history.steps) add({ id, via: 'main' })
  if (history.cursor) event(history.cursor, true)
  // A saved diagram can reopen even when the original session is gone.
  // Only explicit evidence enters the execution log; keep inferred cards pending.
  const fresh = [...evidence.values()].filter((step) => !step.inferred || !known.has(step.id))
  if (!snapshot && !saved && !fresh.some((step) => !step.inferred)) return
  for (const step of fresh) {
    if (!step.inferred) known.add(step.id)
  }
  for (const step of base.values()) {
    if (known.has(step.id)) delete step.inferred
  }
  // With no live calls, resolveSteps preserves the snapshot order, including
  // legacy IDs. A union of partial snapshots can have acquired an earlier card.
  const projected = [...base.values()]
  if ((prior || saved) && !fresh.length) {
    const order = new Map(task.steps.map((step, index) => [step.id, index]))
    projected.sort((a, b) => (order.get(a.id) ?? order.size) - (order.get(b.id) ?? order.size))
  }
  const { steps, criteriaInferred } = await resolveHistorySteps(
    {
      defs: task.steps,
      phase: fact.phase,
      projection:
        base.size || saved
          ? {
              steps: projected,
              document: saved?.document,
              currentStep: saved?.currentStep,
              task: saved?.task,
            }
          : null,
      fresh,
      taskDir: fact.taskDir,
      files: task.files,
    },
    known,
  )
  if (!steps.length) return
  const records = steps.filter((step) => known.has(step.id) && !step.inferred)
  // Match upstream history recovery. savedAt is a fallback for the state
  // only, never a tool event or a candidate for the active cursor.
  let patchSteps = records
  if ((snapshot || saved) && records.every((step) => step.at === undefined)) {
    const savedAt = snapshot?.savedAt ?? (saved ? Date.parse(saved.savedAt) : undefined)
    if (validTime(savedAt)) patchSteps = records.map((step) => ({ ...step, at: savedAt }))
    else if (historical) patchSteps = []
  }
  // A newer ambiguous group has no cursor of its own. Check its actual
  // visit time before considering an older cursor from another client.
  // A legacy client may supply an explicit cursor on an untimed card.
  // Only normalized timed receipts infer their cursor from visit order.
  const receiptTimeline = timedReceipts
    ? await ringVisits(task, recent, history.observations, known)
    : undefined
  const { cursor, latest } = timing
  const tied = receiptTimeline && tiedLatest(receiptTimeline.visits, latest?.at)
  // An earlier relay cursor can have the same ID as a completed recheck.
  // Only a distinct later visit can reopen this review.
  const active =
    cursor &&
    !tied &&
    !task.archived &&
    !(settledReviewAt && cursor.id === roles.review && cursor.at <= settledReviewAt) &&
    !(latest && latest.id !== cursor.id && comparePosition(latest, cursor) > 0)
  const timeline = reviewTimeline(
    phases,
    dispatches,
    roles,
    active && fact.phase !== 'finish' ? cursor : undefined,
  )
  return {
    roles,
    steps,
    records,
    criteriaInferred,
    patchSteps,
    snapshot,
    recent,
    latest,
    host: tied ? undefined : timing.host,
    ...(receiptTimeline && { receiptTimeline }),
    ...(windows.size && { windows }),
    loop: withReviewExit(timeline.loop, [...timeline.recent, ...commands]),
    restored: historical && !active,
    current: active ? cursor.id : null,
  }
}

export type ObservedProgress = NonNullable<Awaited<ReturnType<typeof observedProgress>>>

export function observedEdges(
  document: WorkflowDocument,
  state: RunState,
  loop?: ReviewLoop,
  conflicts?: TiedTransitions,
) {
  const taken = takenEdges(document, state)
  for (const edge of reviewEdges(document, loop)) taken.add(edge)
  filterTiedEdges(document.edges, taken, conflicts)
  return taken
}

// The workbench retains its derived run. A read-only launcher request gives
// this same projection a private in-memory table with no connected session.
export function applyObservedProgress(
  task: FollowTask,
  progress: ObservedProgress,
  derived = new DerivedRuns(),
  settings?: WorkflowDocument['settings'],
  owner?: string,
) {
  const { fact, name, identity } = task
  if (progress.restored && !derived.restoredOf(name)) derived.remove(name)
  const instance = derived.ensure({
    ...(progress.restored && { restored: true }),
    workflow: name,
    sourceKey: identity?.key,
    cwd: fact.repoRoot,
    document: deriveDocument({
      task: fact,
      steps: progress.steps,
      roles: progress.roles,
      files: task.files,
      settings,
      fixReturn: fixReturn(progress.loop),
      reviewExit: progress.loop?.exit,
    }),
    replaceSession: true,
    session: owner,
  })
  const patch = followPatch({ steps: progress.patchSteps, recorded: true }, fact, progress.current)
  if (patch) {
    replayReviews(derived, instance, patch, progress.recent, progress.roles)
    derived.apply(name, patch)
  }
  return instance
}

// A report names the active path as it was at launch. If it has since been
// reused, only a unique generation at that time can own the report. Updating
// an old report (or finding a pointer with the same path) is not a new launch.
function taskAtLaunch(candidates: FollowTask[], started?: number) {
  if (candidates.length === 1) {
    const created = candidates[0].identity?.created
    return created && started && started < created ? undefined : candidates[0]
  }
  if (!started) return undefined
  let latest = 0
  let owner: FollowTask | undefined
  for (const task of candidates) {
    const created = task.identity?.created
    if (!created || created === started) return undefined
    if (created > started || created < latest) continue
    owner = created === latest ? undefined : task
    latest = created
  }
  return owner
}

// Pi and OpenCode provide only confirmed, timestamped receipts. A cursor,
// an old display snapshot or a proposed command is never execution evidence.
function receiptHistory(data: ExternalHistory, task: FollowTask, started?: number) {
  if (!Array.isArray(data.steps) || data.projection) return
  const { receipt } = data
  if (receipt !== undefined && !receiptStates.includes(receipt)) return
  const receiptWindow = receipt && data.scoped ? data.receiptWindow : undefined
  if (receiptWindow !== undefined && !/^[0-9a-f]{24}$/u.test(receiptWindow)) return
  const defined = new Set(task.steps.map((step) => step.id))
  const { review } = reviewSteps(task.steps)
  const seen = new Map<string, Receipt>()
  let unverified = 0
  for (const step of data.steps) {
    if (!step || !defined.has(step.id) || !validTime(step.at) || !Number.isSafeInteger(step.at))
      continue
    if (step.via !== 'main' && step.via !== 'subagent') continue
    if (started && step.at < started) continue
    if (('inferred' in step && step.inferred) || ('unconfirmed' in step && step.unconfirmed))
      continue
    const { id, at, via } = step
    // The native v1 window needs a ledger decision for a review. Ignore
    // an ordinary tool on that step without losing other confirmed visits.
    const verdict = receipt ? step.verdict : undefined
    if (
      receipt &&
      (id === review ? verdict !== 'red' && verdict !== 'green' : verdict !== undefined)
    ) {
      unverified = Math.max(unverified, at)
      continue
    }
    const order = receiptWindow ? step.order : undefined
    if (receiptWindow && (!order || !Number.isSafeInteger(order) || order < 1)) return
    const key = order ? String(order) : at + ':' + id + ':' + via
    const old = seen.get(key)
    if (old && (old.id !== id || old.at !== at || old.via !== via || old.verdict !== verdict))
      return
    seen.set(key, { id, at, via, verdict, order })
  }
  // Empty or malformed input withdraws this source. Only an active source
  // can merge a late or shorter poll with its own recent completions.
  if (!seen.size) return
  const steps = [...seen.values()].sort(comparePosition)
  const last = steps[steps.length - 1]
  if (receipt?.startsWith('review-') && receipt !== 'review-' + last.verdict) return
  // Activity alone, including a late success without a step, never resumes
  // the last recorded phase. Legacy reports omit the receipt field.
  const settled = last.verdict || unverified >= last.at || (receipt && receipt !== 'succeeded')
  const cursor =
    settled || steps.some((step) => comparePosition(step, last) === 0 && step.id !== last.id)
      ? undefined
      : last.id
  return {
    ref: data.ref,
    generation: data.generation,
    receipt,
    receiptWindow,
    steps,
    cursor,
    cursorAt: last.at,
  }
}

export function taskHistory(workspaces: Workspaces, index: Pick<FollowIndex, 'tasks'>) {
  const histories = new Map<string, History>()
  if (workspaces.taskSessions.length === 0) return histories
  const byPath = new Map<string, FollowTask[]>()
  for (const task of index.tasks) {
    const path = join(task.workspace, '.specrune', 'tasks', basename(task.fact.taskDir))
    const group = byPath.get(path) ?? []
    group.push(task)
    byPath.set(path, group)
  }
  // Replay oldest first. The newest eligible row wins control, while the
  // shared parser deduplicates explicit steps across every turn.
  for (const row of [...workspaces.taskSessions].reverse()) {
    if (!row.task || /[\\/]/u.test(row.task) || row.task === '.' || row.task === '..') continue
    const group = byPath.get(join(row.cwd, '.specrune', 'tasks', row.task))
    // An external pointer names a physical task (possibly archived), not
    // a launch. Ref and generation must both match the upstream scan.
    const observed = row.external
    const task = observed
      ? group?.find(
          (t) => t.fact.taskRef === observed.ref && t.identity?.generation === observed.generation,
        )
      : group && taskAtLaunch(group, row.started)
    if (!task) continue
    const path = task.fact.taskDir
    const history: History = histories.get(path) ?? {
      steps: [],
      observations: [],
      managed: new Set(),
    }
    const key = sessionKey(row)
    if (row.external) {
      const { host } = row
      const source = JSON.stringify([host, row.id, row.started])
      const steps = Array.isArray(row.external.steps)
        ? reportedSteps(row.external.steps, task.steps)
        : row.external.steps
      const external = steps === row.external.steps ? row.external : { ...row.external, steps }
      const data =
        host === 'pi' || host === 'opencode'
          ? receiptHistory(external, task, row.started)
          : external
      if (!data) continue
      if (row.id === 'managed:' + data.generation) history.managedSnapshot = true
      history.observations.push({ key, data, host, source })
      histories.set(path, history)
      continue
    }
    history.managed.add(key)
    // Only the currently addressable, still-bound session may be controlled.
    if (workspaces.sessions.get(row.id) === row && row.controlledTask === row.task)
      history.owner = row
    for (const step of row.steps ?? []) {
      if (!task.steps.some(({ id }) => id === step)) continue
      history.steps.push(step)
      const at = row.updated ?? row.started ?? 0
      if (!history.cursor || at >= history.cursor.at) history.cursor = { id: step, at }
    }
    histories.set(path, history)
  }
  for (const history of histories.values()) {
    // The transport may repeat an entire source. Match the normalized
    // snapshot before checking uniqueness of its positions across clients.
    const snapshots = new Set<string>()
    history.observations = history.observations.filter(({ key, source, data, host }) => {
      if (history.managed.has(key)) return false
      if ((host !== 'pi' && host !== 'opencode') || !data.receiptWindow) return true
      const snapshot = JSON.stringify([source, data])
      if (snapshots.has(snapshot)) return false
      snapshots.add(snapshot)
      return true
    })
  }
  return histories
}

export function desktopTaskScanner(workspaces: Workspaces, reserved?: () => Promise<string[]>) {
  const registry = {
    list: () =>
      [...workspaces.roots]
        .sort()
        .filter((path) => inside(path, join(path, '.specrune', 'tasks')))
        .map((path) => ({ path })),
  }
  const ctx = { get: (key: string) => (key === 'workspaceRegistry' ? registry : undefined) }
  return createFollowPort(ctx as unknown as Parameters<typeof createFollowPort>[0], {
    reserved,
    trackIdentity: true,
  })
}

export function managedFollow(
  workspaces: Workspaces,
  dataDir: () => string,
  reserved: () => Promise<string[]>,
  sessions: { running: (id: string) => Promise<boolean> },
  warn: (message: string) => void,
) {
  const derived = new DerivedRuns()
  const scan = desktopTaskScanner(workspaces, reserved)
  // The desktop host supplies the registry. Never use a viewer's fallback cwd
  // if the only available task directory linked outside its project.
  let index: FollowIndex = { tasks: [], byName: new Map() }
  let byInstance = new Map<string, FollowTask>()
  const follow: FollowPort = { index: async () => index }
  // A rebuilt document replaces the evidence from the previous read, even
  // when the instance ID stays the same. Never write these hints to disk.
  const details = new WeakMap<WorkflowDocument, GraphHistory & { revision?: string }>()
  const source = {
    ...createSpecruneSource({
      follow,
      derived,
      dataDir,
      sessions,
      warn,
      restoreAsHistory: true,
      present(document, name, run, history) {
        return taskCards(
          document,
          index.byName.get(name),
          run?.state,
          run?.summary.restored,
          run ? details.get(run.document) : history,
        )
      },
    }),
    // A preview uses the same scoped file ID as a future run. Only a report
    // or a saved projection can create a run, its log and its session.
    async ensureInstance(name: string) {
      const task = index.byName.get(name)
      return task && derivedId(name, task.identity?.key)
    },
    instanceSourceOf(id: string) {
      const instance = derived.sourceOf(id)
      if (instance) return instance
      const task = byInstance.get(id)
      return (
        task && {
          cwd: task.workspace,
          document: deriveDocument({ task: task.fact, steps: [], roles: reviewSteps(task.steps) }),
        }
      )
    },
  }
  const stamps = new Map<
    string,
    {
      value: string
      owner?: string
      sourceKey?: string
      records?: ShownStep[]
      snapshot?: Snapshot
      loop?: ReviewLoop
      managed?: string
      receipts?: ReceiptWindows
      conflicts?: TiedTransitions
    }
  >()
  let previous = ''
  let checked = 0

  async function refreshArtifacts(task: FollowTask) {
    const document = derived.documentOf(task.name)
    if (!document) return
    const { fact, name, identity } = task
    const stamp = stamps.get(name)
    // Recheck just the selected managed task. A report may be emptied or
    // removed without a visit, a task.json change or a new resource card.
    const diskOnly = !stamp && derived.restoredOf(name)
    const hints = artifactSteps(task)
    const revision =
      stamp && !stamp.records ? JSON.stringify([hints, criteriaRevision(task)]) : undefined
    if (
      !diskOnly &&
      revision === details.get(document)?.revision &&
      !artifactsChanged(task, document, hints)
    )
      return
    // Refresh resources without replaying the viewer's session or changing
    // progress, control or the on-disk history.
    const records = stamp?.records
    const projection = records
      ? { document, steps: records }
      : await readProjection(dataDir(), fact, undefined, identity)
    const recorded = records ? new Set(records.map((step) => step.id)) : recordedStepIds(projection)
    const { steps, criteriaInferred } = await resolveHistorySteps(
      {
        defs: task.steps,
        phase: fact.phase,
        projection: projection ?? { document },
        fresh: [],
        taskDir: fact.taskDir,
        files: task.files,
      },
      recorded,
    )
    const instance = derived.ensure({
      workflow: name,
      sourceKey: identity?.key,
      document: deriveDocument({
        task: fact,
        steps,
        files: task.files,
        roles: reviewSteps(task.steps),
        settings: document.settings,
        fixReturn: fixReturn(stamp?.loop),
        reviewExit: stamp?.loop?.exit,
      }),
      ...(derived.restoredOf(name) ? { restored: true } : {}),
    })
    details.set(instance.document, { revision, recorded, criteriaInferred })
  }

  async function sync(force = false, refreshRoot?: string) {
    const rows = workspaces.taskSessions.sort(
      (a, b) => Number(!!b.running) - Number(!!a.running) || (b.updated ?? 0) - (a.updated ?? 0),
    )
    const signature = createHash('sha256')
      .update(
        JSON.stringify(
          rows.map((row) => [
            row.cwd,
            row.task,
            row.id,
            row.host,
            row.started,
            row.external ? undefined : row.updated,
            !row.external && row.steps,
            row.external,
            !row.external &&
              workspaces.sessions.get(row.id) === row &&
              row.controlledTask === row.task,
          ]),
        ),
      )
      .digest('hex')
    const changed =
      refreshRoot &&
      inside(refreshRoot, join(refreshRoot, '.specrune', 'tasks')) &&
      (await refreshScanCache(refreshRoot))
    if (!force && !refreshRoot && signature === previous && Date.now() - checked < 3000) return
    const next = await scan.index()
    const reassigned =
      next.tasks.length !== index.tasks.length ||
      next.tasks.some((task) => index.byName.get(task.name)?.identity?.key !== task.identity?.key)
    index = next
    if (force || changed || reassigned || signature !== previous) {
      clearSessionCache()
      resetRestoreThrottle(derived)
    }
    if (reassigned || changed) {
      byInstance = new Map(
        index.tasks.map((task) => [derivedId(task.name, task.identity?.key), task]),
      )
    }
    const histories = taskHistory(workspaces, index)
    // Invalidate by source before applying any new names, including swaps
    // and disk-only history. A title may have been reassigned to another root.
    if (reassigned) {
      for (const item of derived.list(undefined, true)) {
        if (byInstance.get(item.id)?.name === item.workflow) continue
        derived.removeById(item.id)
        stamps.delete(item.workflow)
      }
    }
    const seen = new Set<string>()
    for (const task of index.tasks) {
      const { fact, name } = task
      const history = histories.get(fact.taskDir)
      if (!history) continue
      const observed = history.observations.length > 0
      if (!observed && !history.steps.length) continue
      const owner =
        history.steps.length && !task.archived && fact.phase !== 'finish'
          ? history.owner?.id
          : undefined
      const managed = JSON.stringify([
        owner,
        history.steps,
        fact.status,
        task.updatedAt,
        task.steps,
      ])
      // When a document disappears, rebuild the observation from its real
      // sources. Reusing the last rendered diagram would pin a stale hint.
      const hints = observed ? artifactSteps(task) : []
      const value = observed
        ? createHash('sha256')
            .update(
              JSON.stringify([
                managed,
                history.cursor,
                history.observations,
                hints,
                criteriaRevision(task),
              ]),
            )
            .digest('hex')
        : managed
      const cached = stamps.get(name)
      const old = cached?.sourceKey === task.identity?.key ? cached : undefined
      const document = derived.documentOf(name)
      if (
        old?.value === value &&
        document &&
        !force &&
        (!observed || !artifactsChanged(task, document, hints))
      ) {
        seen.add(name)
        continue
      }
      // Persist only managed reports. When both sources are present, publish
      // just the merged patch to the live run, avoiding transient starts and
      // completions on every refresh of the external log.
      if (history.steps.length && (!observed || old?.managed !== managed)) {
        // The last observer left. Resume from the managed projection alone.
        if (!observed && (!old || old.records)) derived.remove(name)
        const log = snapshot(fact.repoRoot, history.steps)
        await ensureDerived(
          {
            derived: observed ? new DerivedRuns() : derived,
            dataDir,
            follow,
            sessionQuery: () => ({
              readSession: async (key) => (key === fact.taskDir ? log : undefined),
            }),
          },
          fact,
          owner,
          { owner: !!owner, write: true, history: fact.taskDir },
        )
      }
      let records: ShownStep[] | undefined
      let recovered: Snapshot | undefined
      let loop: ReviewLoop | undefined
      let conflicts: TiedTransitions
      let receipts: ReceiptWindows | undefined
      if (observed) {
        const saved = await readProjection(dataDir(), fact, undefined, task.identity)
        // Receipts never contribute to a legacy display snapshot. Keep its
        // clipped history on revocation only while all its sources remain.
        const lostSnapshot = old?.snapshot?.sources?.some(
          (source) => !history.observations.some((row) => row.source === source),
        )
        const progress = await observedProgress(
          task,
          history,
          saved,
          lostSnapshot ? undefined : old?.snapshot,
          old?.receipts,
        )
        if (!progress) continue
        recovered = progress.snapshot
        records = progress.records
        receipts = progress.windows
        loop = progress.loop
        // A late prefix or tie can change an earlier round. Replay merged
        // receipts from a clean transient state under the same source ID.
        // Keep legacy partial projections and the independent managed owner.
        conflicts = progress.receiptTimeline?.conflicts
        derived.remove(name)
        applyObservedProgress(task, progress, derived, document?.settings, owner)
      }
      seen.add(name)
      stamps.set(name, {
        value,
        owner,
        sourceKey: task.identity?.key,
        records,
        snapshot: recovered,
        loop,
        managed,
        receipts,
        conflicts,
      })
    }
    for (const item of derived.list(undefined, true)) {
      if (
        (item.cwd && !workspaces.roots.has(item.cwd)) ||
        ((force || changed || item.session || stamps.has(item.workflow)) &&
          !seen.has(item.workflow))
      ) {
        derived.removeById(item.id)
      }
    }
    for (const name of stamps.keys()) if (!seen.has(name)) stamps.delete(name)
    previous = signature
    checked = Date.now()
  }
  return {
    source,
    sync,
    refreshArtifacts,
    async refreshInstance(id: string) {
      const task = byInstance.get(id)
      if (task) await refreshArtifacts(task)
    },
    observedEdges(name: string, document: WorkflowDocument, state: RunState) {
      const stamp = stamps.get(name)
      return observedEdges(document, state, stamp?.loop, stamp?.conflicts)
    },
    owner: (name: string) => {
      const id = stamps.get(name)?.owner
      return id === derived.sessionOf(name) ? id : undefined
    },
    task: (name: string) => index.byName.get(name),
    async requireSource(id: string, path?: string) {
      const task = byInstance.get(id)
      if (!task || !(await currentDirectory(task)))
        throw new Error('任务来源已失效，请重新打开任务流')
      if (path && !inside(task.fact.taskDir, resolve(task.workspace, path.trim())))
        throw new Error('派生实例只能读取所属任务的文件')
    },
    async linked(root: string | undefined, id: string | undefined) {
      if (id === undefined) return undefined
      if (root && !/[\\/]/u.test(id)) {
        const task = (await follow.index()).tasks.find(
          (item) => item.workspace === root && item.fact.taskRef === '.specrune/tasks/' + id,
        )
        if (task && !task.archived && !task.fact.stale && task.fact.status !== 'completed') {
          await refreshArtifacts(task)
          return task
        }
      }
      throw new Error('关联任务已失效或不属于当前项目，请重新选择')
    },
  }
}
