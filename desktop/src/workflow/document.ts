import { buildContext, stepOrder } from '../../../src/shared/compile/context.ts'
import { buildPortablePlan } from '../../../src/shared/compile/render.ts'
import { analyzeGraph } from '../../../src/shared/graph.ts'
import {
  isResource,
  makeEdgeId,
  normalizeDocument,
  withoutWorkflowId,
  writeDocument,
} from '../../../src/shared/model.ts'
import { normalizeName } from '../../../src/shared/naming.ts'
import { rootOf } from '../../../src/shared/outputPaths.ts'
import { isMemoryPath, isSkillPath, isWorkflowPath } from '../../../src/shared/pathVars.ts'
import { withSwitchesOff } from '../../../src/shared/trigger.ts'
import {
  NODE_TYPE,
  type InputAnswer,
  type PlanFacts,
  type WorkflowDocument,
} from '../../../src/shared/types.ts'
import { validateDocument } from '../../../src/shared/validate.ts'

export interface Step {
  id: string
  title: string
  description: string
  done: boolean
}

export interface Workflow {
  name: string
  steps: Step[]
  /** Authoritative graph. The flattened list is a presentation in reading order. */
  document: WorkflowDocument
}

// Same default graph limit as Workflow Lite. Check before traversing nested paths.
const maxNodes = 400
export const maxDocumentBytes = 8 * 1024 * 1024

function inspect(name: string, document: WorkflowDocument) {
  if (document.nodes.length > maxNodes) throw new Error(`工作流超过 ${maxNodes} 个节点`)
  const analysis = analyzeGraph(document)
  const report = validateDocument(document, { workflowName: name, maxNodes }, [], analysis)
  const problem = report.save[0] ?? report.compile[0]
  if (problem) throw new Error(problem.message)
  return { analysis, warnings: report.warning }
}

function fromDocument(name: string, document: WorkflowDocument): Workflow {
  const { analysis } = inspect(name, document)
  const ctx = buildContext({ name, document, payloadPaths: new Map() }, analysis)
  const steps = stepOrder(ctx).map((id) => {
    const data = ctx.nodes.get(id)?.data
    return { id, title: data?.label?.trim() || id, description: data?.prompt ?? '', done: false }
  })
  return { name, steps, document }
}

/** Build a linear graph only for newly authored templates. Keep imported edges intact. */
export function buildWorkflow(name: string, steps: readonly Omit<Step, 'done'>[]): Workflow {
  const nodes = steps.map(
    ({ id, title, description }, index) =>
      ({
        id,
        type: NODE_TYPE,
        position: { x: 80, y: 80 + index * 144 },
        data: { label: title.trim(), prompt: description },
      }) as const,
  )
  const edges = nodes.slice(1).map(({ id: target }, index) => {
    const source = nodes[index].id
    return {
      id: makeEdgeId(source, target),
      source,
      target,
      sourceHandle: null,
      targetHandle: null,
    }
  })
  return fromDocument(normalizeName(name.trim().replace(/\s+/gu, '-')), {
    nodes,
    edges,
    viewport: { x: 0, y: 0, zoom: 1 },
    settings: { outputRoot: '.' },
  })
}

export function readJson(text: string): unknown {
  if (text.length > maxDocumentBytes || new TextEncoder().encode(text).length > maxDocumentBytes)
    throw new Error('工作流文档超过 8 MB')
  try {
    return JSON.parse(text)
  } catch {
    throw new Error('无法读取工作流，请检查 JSON 格式')
  }
}

/** Also accept the plugin's versions/<name>/<n>.json wrapper. */
export function parseWorkflow(text: string, nameHint?: string): Workflow {
  const raw = readJson(text)
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw new Error('工作流需要 JSON 对象')
  const wrapped = 'document' in raw
  if (wrapped && 'format' in raw && raw.format !== 1) throw new Error('不支持这个工作流版本格式')
  const parsed = normalizeDocument(wrapped ? raw.document : raw)
  const problem = parsed.problems.find(
    (issue) => issue.level === 'save' || issue.code === 'unknown_node_type',
  )
  if (problem || !parsed.document) throw new Error(problem?.message ?? '无效的工作流文档')
  // An imported template must not claim the original repository identity or run its triggers.
  const document = withSwitchesOff(withoutWorkflowId(parsed.document))
  const rawName = 'name' in raw && typeof raw.name === 'string' ? raw.name : undefined
  const name = nameHint ?? rawName ?? '未命名工作流'
  return fromDocument(normalizeName(name.trim().replace(/\s+/gu, '-')), document)
}

/** Native JSON. The plugin uses the file name for the workflow name. */
export function serializeWorkflow({ name, document }: Workflow): string {
  inspect(name, document)
  return writeDocument(withSwitchesOff(withoutWorkflowId(document)))
}

/** Compile the real graph, including conditions, parallel batches, handoffs and loops. */
export function workflowPrompt(
  { name, document }: Workflow,
  answers: Readonly<Record<string, InputAnswer>> = {},
): string {
  const { analysis, warnings } = inspect(name, document)
  for (const resource of document.nodes.filter(isResource)) {
    for (const { kind, value } of resource.data.items) {
      if (kind !== 'file' && kind !== 'folder') continue
      if (isWorkflowPath(value) || isMemoryPath(value) || isSkillPath(value))
        throw new Error(`资源「${resource.id}」引用了插件专用目录，请先改用工作区路径`)
    }
  }
  const facts: PlanFacts = {
    name,
    document: {
      ...document,
      settings: { ...document.settings, outputRoot: rootOf(document.settings) },
    },
    cwd: '.',
    payloadPaths: new Map(),
    answers,
  }
  const { plan, problems } = buildPortablePlan(facts, analysis, warnings)
  if (problems.length) throw new Error(problems[0].message)
  return plan
}
