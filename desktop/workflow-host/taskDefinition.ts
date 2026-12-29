/** Desktop presentation of task documents. Neither view is an execution snapshot. */
import { isResource, isStep, makeEdgeId } from '../../src/shared/model.ts'
import type { InstanceView } from '../../src/shared/runState.ts'
import type { WorkflowDocument, WorkflowNode } from '../../src/shared/types.ts'
import { deriveDocument } from '../../src/sources/specrune/graph.ts'
import type { GraphHistory } from '../../src/sources/specrune/index.ts'
import { nativeReviewSteps, reviewSteps } from '../../src/sources/specrune/reviewSteps.ts'
import type { FollowTask } from '../../src/sources/specrune/tasks.ts'
import { stepCardHeader } from '../shared/specRuneSteps.ts'
import { artifactSteps } from './taskArtifacts.ts'
import { taskExample } from './taskExample.ts'

function card(node: WorkflowNode): WorkflowNode {
  if (!isResource(node) || !node.data.view || node.data.view.look) return node
  return { ...node, data: { ...node.data, view: { ...node.data.view, look: 'card' } } }
}

export function taskCards(
  document: WorkflowDocument,
  task?: FollowTask,
  state?: InstanceView['state'],
  restored?: boolean,
  history?: GraphHistory,
) {
  const nodesById = state?.nodes
  const roles = task && reviewSteps(task.steps)
  const headers = new Map(task?.steps.map((step) => [step.id, stepCardHeader(step, roles)]))
  let artifacts: Set<string> | undefined
  const nodes = document.nodes.map((node): WorkflowNode => {
    if (!isStep(node) || !task) return card(node)
    const header = headers.get(node.id)
    if (!header) return node
    const status = nodesById?.[node.id]?.status
    let description = node.data.description
    // A graph can contain the phase's first step or an artifact-derived
    // card even when no run has ever reported the step.
    if ((!status || status === 'pending') && !history?.recorded.has(node.id)) {
      artifacts ??= new Set(artifactSteps(task))
      if (artifacts.has(node.id) || (node.id === '1.5' && history?.criteriaInferred))
        description = '文档推断 · 暂无执行记录'
      else if (history) description = '历史图 · 暂无执行记录'
      else if (!restored) {
        description =
          nodesById && node.id === roles?.rollback
            ? '可能回滚 · 根据会话操作推断'
            : nodesById
              ? '根据任务内容推断 · 暂无执行记录'
              : '阶段预览 · 暂无执行记录'
      }
    } else if (!header.taskPreset) {
      const source = restored || !state ? '历史记录' : '会话记录'
      description = node.data.via === 'subagent' ? '[子代理] ' + source : source
    } else if (restored || !state) {
      description = '历史记录 · ' + description
    }
    return { ...node, data: { ...node.data, ...header, description } }
  })
  return { ...document, nodes }
}

const exampleSteps = taskExample.nodes.filter(isStep)
const positions = new Map(taskExample.nodes.map((node) => [node.id, node.position]))

// The example layout is tied to the stock review cycle and step order.
// Keep a complete, explicitly remapped cycle from the project's own guide.
export function taskDefinition({ fact, steps, files }: FollowTask): WorkflowDocument {
  const roles = reviewSteps(steps)
  const remapped = roles.review !== nativeReviewSteps.review
  const standard =
    !remapped &&
    steps.length === exampleSteps.length &&
    steps.every(({ id }, i) => id === exampleSteps[i].id)
  const document = deriveDocument({ task: fact, steps, files, roles })
  const definitions = new Map(steps.map((step) => [step.id, step]))
  const linked = new Set<string>()
  const nodes = document.nodes.map((node): WorkflowNode => {
    const position = (standard && positions.get(node.id)) || node.position
    if (!isStep(node)) return card({ ...node, position })
    const step = definitions.get(node.id)
    if (!step) return node
    const header = stepCardHeader(step, roles)
    if (header.taskPreset) linked.add(node.id)
    return {
      ...node,
      position,
      data: {
        ...(header.taskPreset && node.data),
        ...header,
        prompt: `项目工作流定义 · ${header.label}\n.specrune/workflow.md`,
      },
    }
  })
  if (
    remapped &&
    [roles.work, roles.review, roles.fix, roles.exit].every((id) => definitions.has(id))
  )
    return { ...document, nodes }
  const ids = new Set(nodes.map((node) => node.id))
  // Keep the sample's layout and branches, but only associate files with verified steps.
  const edges = standard
    ? taskExample.edges.filter(({ source, target }) => {
        if (!ids.has(source) || !ids.has(target)) return false
        if (!definitions.has(source)) return linked.has(target)
        if (!definitions.has(target)) return linked.has(source)
        return true
      })
    : document.edges.filter(
        ({ source, target }) => !definitions.has(source) || !definitions.has(target),
      )
  if (!standard) {
    for (let i = 1; i < steps.length; i++) {
      const source = steps[i - 1].id
      const target = steps[i].id
      edges.push({
        id: makeEdgeId(source, target),
        source,
        target,
        sourceHandle: null,
        targetHandle: null,
      })
    }
  }
  return { ...document, nodes, edges }
}
