/** Desktop presentation of task documents. Neither view is an execution snapshot. */
import type { GraphSource } from '../../src/shared/graphSource.ts'
import { isResource, isStep, makeEdgeId } from '../../src/shared/model.ts'
import type { InstanceView } from '../../src/shared/runState.ts'
import type { WorkflowDocument, WorkflowNode } from '../../src/shared/types.ts'
import {
  artifactEvidence,
  deriveDocument,
  SPECRUNE_STEP_PRESETS,
} from '../../src/sources/specrune/graph.ts'
import type { FollowTask } from '../../src/sources/specrune/tasks.ts'
import { displayStepTitle, isStandardStep } from '../shared/specRuneSteps.ts'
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
) {
  const nodesById = state?.nodes
  const titles = new Map(task?.steps.map((step) => [step.id, displayStepTitle(step)]))
  let artifacts: Set<string> | undefined
  const nodes = document.nodes.map((node): WorkflowNode => {
    if (!isStep(node) || !task) return card(node)
    const title = titles.get(node.id)
    if (!title) return node
    const label = `${node.id} ${title}`
    const status = nodesById?.[node.id]?.status
    let description = node.data.description
    // A graph can contain the phase's first step or an artifact-derived
    // card even when no run has ever reported the step.
    if (!restored && (!status || status === 'pending')) {
      artifacts ??= new Set(artifactEvidence(task.fact, task.files).map((step) => step.id))
      description = artifacts.has(node.id)
        ? '文档推断 · 暂无执行记录'
        : nodesById && node.id === '2.4'
          ? '可能回滚 · 根据会话操作推断'
          : nodesById
            ? '根据任务内容推断 · 暂无执行记录'
            : '阶段预览 · 暂无执行记录'
    } else if (label !== node.data.label) {
      // A renamed step can reuse a stock ID. Keep the adapter's subagent
      // and inference markers, including snapshots without timestamps.
      const preset = SPECRUNE_STEP_PRESETS[node.id]
      if (preset)
        description = description?.replace(preset.description, restored ? '历史步骤' : '会话记录')
    }
    return { ...node, data: { ...node.data, label, description } }
  })
  return { ...document, nodes }
}

// Apply the desktop default before the user's saved layout, including an
// explicitly disabled display. Always leave the source and projection intact.
export function withTaskCards(
  source: GraphSource,
  lookup: (name: string) => FollowTask | undefined,
): GraphSource {
  function cards(document: WorkflowDocument, name: string, run?: InstanceView) {
    return taskCards(document, lookup(name), run?.state, run?.summary.restored)
  }
  return {
    ...source,
    async graphOf(name, query) {
      const graph = await source.graphOf(name, query)
      const id = source.instanceIdOf?.(name)
      const run = id ? source.instance?.(id) : undefined
      return graph && { ...graph, document: cards(graph.document, name, run) }
    },
    instance(id) {
      const run = source.instance?.(id)
      return run && { ...run, document: cards(run.document, run.summary.workflow, run) }
    },
  }
}

const exampleSteps = taskExample.nodes.filter(isStep)
const positions = new Map(taskExample.nodes.map((node) => [node.id, node.position]))

// Only a complete match by ordered step ID can use the example's branches.
// A custom definition supplies an order, without any evidence of a branch.
export function taskDefinition({ fact, steps, files }: FollowTask): WorkflowDocument {
  const standard =
    steps.length === exampleSteps.length && steps.every(({ id }, i) => id === exampleSteps[i].id)
  const document = deriveDocument({ task: fact, steps, files })
  const definitions = new Map(steps.map((step) => [step.id, step]))
  const nodes = document.nodes.map((node): WorkflowNode => {
    const position = (standard && positions.get(node.id)) || node.position
    if (!isStep(node)) return card({ ...node, position })
    const step = definitions.get(node.id)
    if (!step) return node
    const label = `${node.id} ${displayStepTitle(step)}`
    return {
      ...node,
      position,
      data: {
        ...(isStandardStep(step) && node.data),
        label,
        prompt: `项目工作流定义 · ${label}\n.specrune/workflow.md`,
      },
    }
  })
  const ids = new Set(nodes.map((node) => node.id))
  const edges = standard
    ? taskExample.edges.filter(({ source, target }) => ids.has(source) && ids.has(target))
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
