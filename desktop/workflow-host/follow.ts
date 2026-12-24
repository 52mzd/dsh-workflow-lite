/** Adapt managed reports and read-only local observations to the upstream graph source. */
import { createHash } from 'node:crypto'
import { basename, join, resolve } from 'node:path'
import { DerivedRuns, derivedId } from '../../src/host/runs/derived.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'
import { readProjection } from '../../src/sources/specrune/cache.ts'
import { deriveDocument, resolveSteps, type ShownStep } from '../../src/sources/specrune/graph.ts'
import { createSpecruneSource } from '../../src/sources/specrune/index.ts'
import { resetRestoreThrottle } from '../../src/sources/specrune/restore.ts'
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
import {
  fixReturn,
  reviewEdges,
  reviewTimeline,
  withReviewExit,
  type ReviewLoop,
} from './reviewLoop.ts'
import { artifactsChanged } from './taskArtifacts.ts'
import { inside, type ExternalHistory, type Session, type Workspaces } from './workspaces.ts'

// The Rust adapter records only explicit phase-step calls, not shell text or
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

type EventTime = { id: string; at: number }
type Visit = EventTime & { kind: 'phase' | 'command' | 'dispatch' }
export type ObservedVisits = Pick<Observation, 'data' | 'host'> & { visits: Visit[] }
export type Observation = { key: string; data: ExternalHistory; host: Session['host'] }
type History = {
  owner?: Session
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

type Snapshot = NonNullable<ExternalHistory['projection']>

function validTime(at?: number): at is number {
  return at !== undefined && at > 0 && Number.isFinite(new Date(at).getTime())
}

// The native reader verifies the project and generation and recovers missing
// IDs from the saved document. The snapshot is not a list of tool calls:
// old DSH versions also saved untimed, inferred and placeholder cards.
function savedHistory(history: History, prior?: Snapshot): Snapshot | undefined {
  const steps = new Map(prior?.steps.map((step) => [step.id, step]))
  let savedAt = prior?.savedAt
  for (const { data } of history.observations) {
    if (!data.projection) continue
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
  return steps.size ? { steps: [...steps.values()], savedAt } : undefined
}

// Query each source independently. Mixing two logs before asking the plugin
// about task boundaries could assign a review in one session to the other.
export async function observedProgress(
  task: FollowTask,
  history: History,
  previous: ShownStep[],
  prior?: Snapshot,
  priorLoop?: ReviewLoop,
) {
  const { fact } = task
  const defined = new Map(task.steps.map((step) => [step.id, step.title]))
  const snapshot = savedHistory(history, prior)
  const historical =
    (!!snapshot || history.observations.some(({ data }) => data.detached)) &&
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
  // The first occurrence is used by the chart. A repeat can still supersede
  // the explicit cursor, even when the card already existed in another turn.
  const event = (id: string, at: number, explicit = false, host?: Session['host']) => {
    if (!defined.has(id)) return
    if (explicit && (!timing.cursor || at >= timing.cursor.at)) timing.cursor = { id, at }
    if (!timing.latest || at >= timing.latest.at) {
      timing.latest = { id, at }
      timing.host = host
    }
  }
  const base = new Map<string, ShownStep>()
  const known = new Set(previous.filter((step) => !step.inferred).map((step) => step.id))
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
  for (const step of previous) base.set(step.id, { ...base.get(step.id), ...step })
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
  for (const { data, host } of history.observations) {
    const visits: Visit[] = []
    // Preserve the earlier steps, but never let a client now working in
    // another project move or suppress the cursor of a live client.
    const track = (id: string, at: number, explicit = false) => {
      if (!data.detached) event(id, at, explicit, host)
    }
    for (const step of data.steps ?? []) {
      add(step)
      // DSH may also serialize its saved cards as steps. Only managed
      // completions carry an independent sequence of phase calls here.
      if (!data.projection && step.via === 'main' && validTime(step.at)) {
        const phase = { id: step.id, at: step.at }
        phases.push(phase)
        if (defined.has(step.id)) visits.push({ ...phase, kind: 'phase' })
      }
      if (step.at !== undefined) track(step.id, step.at)
    }
    let delegated: EventTime[] = []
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
    // The scoped native reader marks legacy requests. Each dispatch yields
    // one callback in parser order, even when two share a timestamp. Keep
    // the original events intact for step attribution, routing and cursors.
    const requests = events.some((event) => event.unconfirmed)
      ? events.filter(({ data }) =>
          ['specrune_implement', 'specrune_check', 'specrune_research'].includes(data.name),
        )
      : undefined
    let dispatchIndex = 0
    const calls = await readObservedSteps(
      { cwd: task.workspace, events, scoped: data.scoped, files: task.files },
      fact.taskDir,
      (id, at, explicit, via) => {
        // Preserve the parser's callback order before phases, task commands and
        // dispatches split into different inputs for the review loop. Inferred
        // signals and file writes have no execution provenance here.
        const step = { id, at }
        const timed = validTime(at)
        const visible = !data.detached && timed && defined.has(id)
        const unconfirmed = via === 'subagent' && requests?.[dispatchIndex++]?.unconfirmed
        if (visible && via && !unconfirmed) {
          const kind = via === 'subagent' ? 'dispatch' : explicit ? 'phase' : 'command'
          visits.push({ ...step, kind })
        }
        // The first explicit step after a delegated repair can confirm
        // its return. It also ends the dispatch sequence for this session.
        if (explicit || (via === 'subagent' && !timed)) {
          if (explicit && timed) {
            phases.push(step)
            if (delegated.at(-1)?.id === '2.3' && (id === '2.1' || id === '2.2'))
              delegated.push(step)
          }
          delegated = []
        } else if (via === 'subagent') {
          if (!delegated.length) dispatches.push(delegated)
          delegated.push(step)
        }
        // Task commands can confirm wrap-up but do not move the phase cursor.
        if (visible && !explicit && via === 'main') commands.push(step)
        track(id, at, explicit)
      },
    )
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
      track(data.cursor, data.cursorAt ?? 0, true)
  }
  for (const id of history.steps) add({ id, via: 'main' })
  if (history.cursor) event(history.cursor.id, history.cursor.at, true)
  // A saved diagram can reopen even when the original session is gone.
  // Only explicit evidence enters the execution log; keep inferred cards pending.
  const fresh = [...evidence.values()].filter((step) => !step.inferred || !known.has(step.id))
  if (!snapshot && !fresh.some((step) => !step.inferred)) return
  for (const step of fresh) {
    if (!step.inferred) known.add(step.id)
  }
  for (const step of base.values()) {
    if (known.has(step.id)) delete step.inferred
  }
  // With no live calls, resolveSteps preserves the snapshot order, including
  // legacy IDs. A union of partial snapshots can have acquired an earlier card.
  const projected = [...base.values()]
  if (prior && !fresh.length) {
    const order = new Map(task.steps.map((step, index) => [step.id, index]))
    projected.sort((a, b) => (order.get(a.id) ?? order.size) - (order.get(b.id) ?? order.size))
  }
  const steps = resolveSteps({
    defs: task.steps,
    phase: fact.phase,
    projection: base.size ? { steps: projected } : null,
    fresh,
    taskDir: fact.taskDir,
    files: task.files,
  })
  const records = steps.filter((step) => known.has(step.id) && !step.inferred)
  // Match upstream history recovery. savedAt is a fallback for the state
  // only, never a tool event or a candidate for the active cursor.
  let patchSteps = records
  if (snapshot && records.every((step) => step.at === undefined)) {
    const saved = snapshot.savedAt
    if (saved !== undefined) patchSteps = records.map((step) => ({ ...step, at: saved }))
    else if (historical) patchSteps = []
  }
  const { cursor, latest } = timing
  const active =
    cursor && !task.archived && !(latest && latest.id !== cursor.id && latest.at > cursor.at)
  const timeline = reviewTimeline(
    phases,
    dispatches,
    // Managed completions supersede proposals in an earlier snapshot.
    history.managedSnapshot ? undefined : priorLoop,
    active && fact.phase !== 'finish' ? cursor : undefined,
  )
  return {
    steps,
    records,
    patchSteps,
    snapshot,
    recent,
    latest,
    host: timing.host,
    loop: withReviewExit(timeline.loop, [...timeline.recent, ...commands]),
    restored: historical && !active,
    current: active ? cursor.id : null,
  }
}

export type ObservedProgress = NonNullable<Awaited<ReturnType<typeof observedProgress>>>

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
      files: task.files,
      settings,
      fixReturn: fixReturn(progress.loop),
      reviewExit: progress.loop?.exit,
    }),
    replaceSession: true,
    session: owner,
  })
  const patch = followPatch({ steps: progress.patchSteps, recorded: true }, fact, progress.current)
  if (patch) derived.apply(name, patch)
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
    if (observed) {
      if (row.id === 'managed:' + observed.generation) history.managedSnapshot = true
      history.observations.push({ key, data: observed, host: row.host })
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
    history.observations = history.observations.filter(({ key }) => !history.managed.has(key))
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
  const source = {
    ...createSpecruneSource({ follow, derived, dataDir, sessions, warn, restoreAsHistory: true }),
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
        task && { cwd: task.workspace, document: deriveDocument({ task: task.fact, steps: [] }) }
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
      sources?: Set<string>
    }
  >()
  let previous = ''
  let checked = 0

  async function refreshArtifacts(task: FollowTask) {
    const document = derived.documentOf(task.name)
    if (!document || !artifactsChanged(task, document)) return
    // Refresh resources without replaying the viewer's session or changing
    // progress, control or the on-disk history.
    const { fact, name, identity } = task
    const stamp = stamps.get(name)
    const records = stamp?.records
    const projection = records
      ? { document, steps: records }
      : await readProjection(dataDir(), fact, undefined, identity)
    const steps = resolveSteps({
      defs: task.steps,
      phase: fact.phase,
      projection: projection ?? { document },
      fresh: [],
      taskDir: fact.taskDir,
    })
    derived.ensure({
      workflow: name,
      sourceKey: identity?.key,
      document: deriveDocument({
        task: fact,
        steps,
        settings: document.settings,
        fixReturn: fixReturn(stamp?.loop),
        reviewExit: stamp?.loop?.exit,
      }),
      ...(derived.restoredOf(name) ? { restored: true } : {}),
    })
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
            row.steps,
            row.external,
            workspaces.sessions.get(row.id) === row && row.controlledTask === row.task,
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
      const value = observed
        ? createHash('sha256')
            .update(JSON.stringify([managed, history.cursor, history.observations]))
            .digest('hex')
        : managed
      const cached = stamps.get(name)
      const old = cached?.sourceKey === task.identity?.key ? cached : undefined
      const takeover = [...history.managed].some((key) => old?.sources?.has(key))
      const document = derived.documentOf(name)
      if (
        old?.value === value &&
        document &&
        !takeover &&
        !force &&
        (!observed || !artifactsChanged(task, document))
      ) {
        seen.add(name)
        continue
      }
      // A raw proposal visible before takeover must also disappear from
      // the run log. Rebuild it from managed completions and other clients.
      if (takeover) {
        derived.remove(name)
        stamps.delete(name)
      }
      // Persist only managed reports. When both sources are present, publish
      // just the merged patch to the live run, avoiding transient starts and
      // completions on every refresh of the external log.
      if (history.steps.length && (!observed || old?.managed !== managed)) {
        if (!observed && !old) derived.remove(name)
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
      let sources: Set<string> | undefined
      if (observed) {
        const previous =
          (takeover ? undefined : old?.records) ??
          (await readProjection(dataDir(), fact, undefined, task.identity))?.steps ??
          []
        const progress = await observedProgress(
          task,
          history,
          previous,
          takeover ? undefined : old?.snapshot,
          takeover ? undefined : old?.loop,
        )
        if (!progress) continue
        recovered = progress.snapshot
        records = progress.records
        loop = progress.loop
        sources = new Set(takeover ? undefined : old?.sources)
        for (const { key } of history.observations) sources.add(key)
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
        sources,
      })
    }
    for (const item of derived.list(undefined, true)) {
      if (
        (item.cwd && !workspaces.roots.has(item.cwd)) ||
        ((force || changed || item.session || stamps.has(item.workflow)) &&
          !seen.has(item.workflow))
      ) {
        derived.removeById(item.id)
        stamps.delete(item.workflow)
      }
    }
    previous = signature
    checked = Date.now()
  }
  return {
    source,
    sync,
    refreshArtifacts,
    observedEdges: (name: string, document: WorkflowDocument) =>
      reviewEdges(document, stamps.get(name)?.loop),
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
