import { join } from 'node:path'
import type { DerivedInstance } from '../../../src/host/runs/derived.ts'
import { isResource } from '../../../src/shared/model.ts'
import { resolveSteps } from '../../../src/sources/specrune/graph.ts'
import { reviewSteps } from '../../../src/sources/specrune/reviewSteps.ts'
import type { FollowTask } from '../../../src/sources/specrune/tasks.ts'
import { artifactSlots } from '../../shared/taskArtifact.ts'
import type { ObservedProgress } from '../follow.ts'
import { taskCards, taskDefinition } from '../taskDefinition.ts'

// A task without a single confirmed visit can still have a phase preview or
// document-derived cards. Keep its execution history and cursor empty.
export function previewProgress(task: FollowTask): ObservedProgress {
  return {
    roles: reviewSteps(task.steps),
    steps: resolveSteps({
      defs: task.steps,
      phase: task.fact.phase,
      taskDir: task.fact.taskDir,
      files: task.files,
      projection: null,
      fresh: [],
    }),
    records: [],
    criteriaInferred: false,
    patchSteps: [],
    snapshot: undefined,
    recent: [],
    latest: undefined,
    host: undefined,
    loop: undefined,
    restored: true,
    current: null,
  }
}

export function ringCanvas(
  task: FollowTask,
  run: DerivedInstance,
  taken: Set<string>,
  preview: boolean,
  live: boolean,
) {
  if (run.cwd !== task.workspace || run.sourceKey !== task.identity?.key)
    throw new Error('工作流来源已变更')

  const document = preview
    ? taskCards(run.document, task)
    : taskCards(run.document, task, run.state, run.restored)
  const definition = taskDefinition(task)
  const files: Record<string, string> = {}
  for (const doc of [document, definition]) {
    for (const node of doc.nodes) {
      if (!isResource(node)) continue
      const key = node.id.startsWith('task-') ? node.id.slice(5) : ''
      const item = node.data.items[0]
      if (
        !artifactSlots.has(key) ||
        node.data.items.length !== 1 ||
        item?.kind !== 'file' ||
        item.value !== join(task.fact.taskRef, key + '.md')
      )
        throw new Error('任务文档来源已变更')
      // Only the host can resolve a resource to a document in this task.
      const value = task.fact.taskRef + '/' + key + '.md'
      if (item.value !== value) node.data.items = [{ ...item, value }]
      files[node.id] = key
    }
  }
  // Keep verified review edges and completed steps when revisiting an idle task.
  const nodes = Object.fromEntries(
    Object.entries(run.state.nodes)
      .filter(([, { status }]) => live || status !== 'running')
      .map(([id, { status, round }]) => [id, { status, round: round ?? 0 }]),
  )
  return { name: task.name, document, definition, files, progress: { nodes, taken: [...taken] } }
}
