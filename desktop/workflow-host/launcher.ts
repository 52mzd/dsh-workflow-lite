// Private, read-only desktop request. Never replace the workbench registry or
// populate the instance index that owns controls, triggers and editor state.
import { join } from 'node:path'
import { isStep } from '../../src/shared/model.ts'
import { readProjection } from '../../src/sources/specrune/cache.ts'
import { currentDirectory, refreshScanCache } from '../../src/sources/specrune/tasks.ts'
import { displayStepTitle } from '../shared/specRuneSteps.ts'
import {
  applyObservedProgress,
  desktopTaskScanner,
  observedEdges,
  observedProgress,
  taskHistory,
} from './follow.ts'
import { launcherDiagram } from './launcherDiagram.ts'
import { recentEvents } from './launcherVisits.ts'
import { previewProgress, ringCanvas } from './ring/canvas.ts'
import { ringTask } from './ring/task.ts'
import { confirmedObservation, ringVisits, tiedLatest } from './ring/visits.ts'
import { artifactSteps } from './taskArtifacts.ts'
import { inside, Workspaces, type Context } from './workspaces.ts'

async function monitorTask(observer: Workspaces, root: string, ref: string, generation: string) {
  await refreshScanCache(root)
  const index = await desktopTaskScanner(observer).index()
  return index.tasks.find(
    (item) => item.fact.taskRef === ref && item.identity?.generation === generation,
  )
}

export async function launcherGraph(
  input: Context,
  dataDir: string,
  ref: string,
  generation: string,
  options: { ring?: { live: boolean }; diagram?: boolean },
) {
  const { ring } = options
  const observer = new Workspaces()
  observer.update({
    roots: input.root && input.roots?.includes(input.root) ? [input.root] : [],
    sessions: input.sessions?.filter((row) => row.external),
  })
  const root = observer.require(input.root)
  if (root !== input.root || !inside(root, join(root, '.specrune', 'tasks')))
    throw new Error('项目目录已更换')
  // The upstream scanner supplies physical task identity, including the
  // archive path and reused-directory checks. Limit it to this one project.
  const task = ring
    ? await ringTask(root, ref, generation)
    : await monitorTask(observer, root, ref, generation)
  if (!task || !(await currentDirectory(task))) throw new Error('任务来源已失效')
  const { fact } = task
  observer.taskSessions.sort((a, b) => (b.updated ?? 0) - (a.updated ?? 0))
  const history = taskHistory(observer, { tasks: [task] }).get(fact.taskDir) ?? {
    managed: new Set<string>(),
    observations: [],
    steps: [],
  }
  if (ring) history.observations = history.observations.map(confirmedObservation)
  const saved = await readProjection(dataDir, fact, undefined, task.identity)
  const observed = await observedProgress(task, history, saved)
  if (!observed && !ring) return { steps: [], edges: [], recent: [] }
  const progress = observed ?? previewProgress(task)
  // An old diagram may include numbers no longer defined by the project.
  // Only the sanitized current guide can supply labels to the ring.
  if (ring && saved) {
    const titles = new Map(task.steps.map((step) => [step.id, step.title]))
    progress.steps = progress.steps.map((step) => ({ ...step, title: titles.get(step.id) ?? '' }))
  }

  // The instance, its control state and raw history are private to this request.
  const run = applyObservedProgress(task, progress)
  const { state, document } = run
  const evidence = ring && {
    recorded: new Set(progress.records.map((step) => step.id)),
    inferred: new Set(artifactSteps(task)),
  }
  const timeline =
    progress.receiptTimeline ??
    (evidence && (await ringVisits(task, progress.recent, history.observations, evidence.recorded)))
  const taken = observedEdges(document, state, progress.loop, timeline?.conflicts)
  // A legacy diagram alone is neither a receipt nor a document hint.
  if (evidence && progress.criteriaInferred) evidence.inferred.add('1.5')
  const steps = progress.steps.map((step) => ({
    id: step.id,
    title: displayStepTitle(step, progress.roles),
    status: state.nodes[step.id]?.status ?? 'pending',
    ...(evidence && {
      recorded: evidence.recorded.has(step.id),
      inferred: !evidence.recorded.has(step.id) && evidence.inferred.has(step.id),
      via: step.via,
    }),
  }))
  const byId = new Map(steps.map((step) => [step.id, step]))
  const links = document.edges.filter(({ source, target }) => byId.has(source) && byId.has(target))
  const edges = links.map(({ id, source, target, data }) => ({
    from: source,
    to: target,
    taken: taken.has(id),
    ...(ring && { when: data?.when }),
  }))
  const diagram =
    !ring &&
    options.diagram &&
    launcherDiagram(
      {
        nodes: document.nodes.filter((node) => isStep(node) && byId.has(node.id)),
        edges: links,
        viewport: document.viewport,
      },
      taken,
    )
  // Preserve the original occurrence time through filtering and the bounded
  // trail. A review may appear several times with the same step ID.
  // The receipt reader may replace the incoming data with a filtered,
  // time-ordered copy. Use the identity retained by the timeline.
  const aggregate = history.observations.find(
    (row) => row.key === row.host + '_managed:' + generation,
  )?.data
  // The full timeline also includes signals hidden from the short trail
  // (e.g. a skill call). A simultaneous signal can still break the trail.
  const conflictAt = progress.receiptTimeline?.conflicts?.latest
  const recent = recentEvents(progress.recent, progress.roles.review, state.log, aggregate).flatMap(
    ({ id, at, host, managed, review }) => {
      if (conflictAt !== undefined && at <= conflictAt) return []
      const step = byId.get(id)
      return step ? [{ step: { ...step, host, managed, review }, at }] : []
    },
  )
  // A timestamp shared by independent calls cannot identify the live card.
  const ambiguous = timeline && tiedLatest(timeline.visits, progress.latest?.at)
  const canvas = ring && ringCanvas(task, run, taken, !observed, ring.live && !ambiguous)
  if (!(await currentDirectory(task))) throw new Error('任务来源已失效')
  return {
    steps,
    edges,
    recent: recent.map(({ step }) => step),
    recentAt: recent.map(({ at }) => at),
    ...(ring && timeline && { visits: timeline.visits, owners: timeline.owners }),
    ...(canvas && { canvas }),
    ...(diagram && {
      diagram: {
        ...diagram,
        rounds: Object.fromEntries(steps.map(({ id }) => [id, state.nodes[id]?.round ?? 0])),
      },
    }),
    current: ambiguous ? undefined : steps.find((step) => step.status === 'running')?.id,
    host: progress.host,
    updated: progress.latest?.at,
  }
}
