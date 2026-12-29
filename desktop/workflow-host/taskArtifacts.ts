/** Resolve the stock task example's file slots without persisting a project in a template. */
import { existsSync, lstatSync } from 'node:fs'
import { join } from 'node:path'
import { en, zh } from '../../src/client/i18n/library.ts'
import { dispatch } from '../../src/host/rpc/dispatch.ts'
import { asRecord, ok, type RpcDeps, requireString } from '../../src/host/rpc/shared.ts'
import { isResource } from '../../src/shared/model.ts'
import type { WorkflowDocument } from '../../src/shared/types.ts'
import { RUN_STAT_MAX, type RunLatestResponse } from '../../src/shared/wire/run.ts'
import { artifactEvidence } from '../../src/sources/specrune/graph.ts'
import { reviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import type { FollowTask } from '../../src/sources/specrune/tasks.ts'
import { artifact, artifactSlots } from '../shared/taskArtifact.ts'
import { inside } from './workspaces.ts'

const placeholderNotes = new Set<string>(
  [zh, en].flatMap((dictionary) => [
    dictionary['starter.tasks.resourceNote'],
    dictionary['starter.tasks.documentNote'],
  ]),
)

function pathFor(task: FollowTask, file: string) {
  const path = join(task.fact.taskDir, file)
  if (!inside(task.workspace, path)) throw new Error('关联任务的产物不在当前项目内')
  return path
}

// A report or a context manifest can appear without changing task.json
// or any of the four files that get their own resource cards.
export function artifactSteps(task: FollowTask) {
  return artifactEvidence(task.fact, task.files, reviewSteps(task.steps), task.steps).map(
    (step) => step.id,
  )
}

// The contents of either manifest or the PRD can change the criteria hint
// without changing which document cards exist. Avoid reading them on every poll.
export function criteriaRevision(task: FollowTask) {
  if (!task.steps.some(({ id }) => id === '1.5')) return
  return ['prd.md', 'implement.jsonl', 'check.jsonl'].map((name) => {
    try {
      const info = lstatSync(join(task.fact.taskDir, name))
      return info.isFile() ? [info.size, info.mtimeMs, info.ino] : null
    } catch {
      return null
    }
  })
}

// The derived instance only contains files that existed when it was built.
// A new document need not change task.json or produce another step event.
export function artifactsChanged(
  task: FollowTask,
  document: WorkflowDocument,
  hints = artifactSteps(task),
) {
  for (const stem of artifactSlots) {
    const file = stem + '.md'
    const expected = existsSync(pathFor(task, file))
    const node = document.nodes.find((node) => node.id === 'task-' + stem)
    if (expected !== !!node) return true
    if (node && (!isResource(node) || node.data.items[0]?.value !== join(task.fact.taskRef, file)))
      return true
  }
  return hints.some(
    (id) =>
      task.steps.some((step) => step.id === id) && !document.nodes.some((node) => node.id === id),
  )
}

// Absolute paths are scoped to the snapshot. Changing outputRoot instead would
// redirect any other outputs the user added to this workflow into the project.
export function bindArtifacts(document: WorkflowDocument, task?: FollowTask): WorkflowDocument {
  let changed = false
  const nodes = document.nodes.map((node) => {
    if (!isResource(node)) return node
    const items = node.data.items.map((item) => {
      const file = item.kind === 'file' && artifact(node.id, item.value)
      if (!file) return item
      changed = true
      return {
        ...item,
        value: task ? pathFor(task, file).replaceAll('\\', '/') : file,
        ...(item.note && placeholderNotes.has(item.note)
          ? { note: task ? '关联的 SpecRune 任务产物，沿用已有内容。' : '本次执行的任务产物。' }
          : {}),
      }
    })
    return items.every((item, i) => item === node.data.items[i])
      ? node
      : { ...node, data: { ...node.data, items } }
  })
  return changed ? { ...document, nodes } : document
}

// A template can mix its own ordinary outputs with live task documents.
// Keep target positions intact so card clicks read the right instance and item.
export async function latestArtifacts(
  deps: RpcDeps,
  input: Record<string, unknown>,
  resolve: () => Promise<FollowTask | undefined>,
) {
  if (!Array.isArray(input.targets) || input.targets.length > RUN_STAT_MAX)
    return dispatch(deps, 'run/latest', input)
  const entries = input.targets.map((raw) => {
    const target = asRecord(raw)
    const node = requireString(target, 'node')
    const value = requireString(target, 'value')
    return { node, value, file: target.kind === 'folder' ? undefined : artifact(node, value) }
  })
  if (!entries.some((target) => target.file)) return dispatch(deps, 'run/latest', input)
  const task = await resolve()
  const result: RunLatestResponse = { latest: entries.map(() => null) }
  for (const linked of [false, true]) {
    const group = entries.flatMap(({ node, value, file }, index) => {
      if (!!(task && file) !== linked) return []
      if (task && file) {
        pathFor(task, file)
        return [{ index, node, value: join(task.fact.taskRef, file) }]
      }
      return [{ index, node, value: file ?? value }]
    })
    if (!group.length) continue
    const read = await dispatch(deps, 'run/latest', {
      ...input,
      workflow: linked ? task?.name : input.workflow,
      targets: group.map(({ node, value }) => ({ node, value })),
    })
    if (!read.ok) return read
    const { latest } = read.value as RunLatestResponse
    group.forEach(({ index }, i) => {
      result.latest[index] = latest[i] ?? null
    })
  }
  return ok(result)
}
