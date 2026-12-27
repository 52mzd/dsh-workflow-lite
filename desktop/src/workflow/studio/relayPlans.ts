import {
  documentOf,
  imported,
  isRelayHost,
  newNode,
  stagesOf,
  starter,
  uid,
  type Flow as ClientFlow,
  type Node as ClientNode,
  type RelayHost,
  type Stage as ClientStage,
} from '../../model'
import { parsePackage, parseWorkflow } from '..'
import { maxDocumentBytes } from '../document'
import { PACK_MAX_BYTES } from '../../../../src/shared/pack'

export const MAX_STAGES = 32
export type Flow = ClientFlow<RelayHost>
export type Node = ClientNode<RelayHost>
export type Stage = ClientStage<RelayHost>

// A draft may have empty fields. Persist only the editable plan and the
// selected plan ID. A workspace, task or consent never belongs in a template.
export type Library = { flows: Flow[]; current: string }

export function initialLibrary(): Library {
  const flow = starter()
  return { flows: [flow], current: flow.id }
}

export function blankFlow(): Flow {
  return {
    id: uid(),
    name: '新方案',
    nodes: [newNode('research', 'codex', '分析任务', '')],
  }
}

export function addFlow(library: Library, flow: Flow): Library {
  const names = new Set(library.flows.map((f) => f.name))
  let name = flow.name
  for (let i = 2; names.has(name); i++) name = flow.name + ' ' + i
  return { flows: [...library.flows, { ...flow, name }], current: flow.id }
}

export function removeCurrent(library: Library): Library {
  const flows = library.flows.filter((f) => f.id !== library.current)
  return flows.length ? { flows, current: flows[0].id } : initialLibrary()
}

export function updateStage(flow: Flow, id: string, patch: Partial<Node>): Flow {
  // The upstream graph always goes to one client. Do not edit its nodes,
  // assign inconsistent clients or flatten branches into a relay.
  const { host, role } = patch
  const nodes = flow.nodes.map((node) => {
    if (flow.source) return { ...node, host: host ?? node.host, role: role ?? node.role }
    return node.id === id ? { ...node, ...patch } : node
  })
  return { ...flow, nodes }
}

function validDraft(flow: Flow) {
  const nodes = flow?.nodes
  return (
    typeof flow?.id === 'string' &&
    flow.id &&
    typeof flow.name === 'string' &&
    (flow.source === undefined || (typeof flow.source === 'string' && flow.source !== '')) &&
    Array.isArray(nodes) &&
    nodes.length > 0 &&
    (flow.source || nodes.length <= MAX_STAGES) &&
    nodes.every(
      (node) =>
        typeof node?.id === 'string' &&
        node.id &&
        typeof node.title === 'string' &&
        typeof node.prompt === 'string' &&
        (node.phase === undefined ||
          (!flow.source &&
            typeof node.phase?.id === 'string' &&
            /^\d+\.\d+$/.test(node.phase.id) &&
            typeof node.phase.title === 'string' &&
            node.phase.title.trim() !== '')) &&
        isRelayHost(node.host) &&
        ['research', 'implement', 'check'].includes(node.role),
    ) &&
    new Set(nodes.map((n) => n.id)).size === nodes.length
  )
}

export function restoreLibrary(raw: string | null): Library {
  if (!raw) return initialLibrary()
  const saved = JSON.parse(raw) as Library
  if (
    !Array.isArray(saved?.flows) ||
    !saved.flows.length ||
    !saved.flows.every(validDraft) ||
    new Set(saved.flows.map((f) => f.id)).size !== saved.flows.length
  )
    throw Error('无法读取接力方案')
  return {
    flows: saved.flows,
    current: saved.flows.find((f) => f.id === saved.current)?.id ?? saved.flows[0].id,
  }
}

export async function readFlow(file: File) {
  const zip = /\.zip$/i.test(file.name)
  if (file.size > (zip ? PACK_MAX_BYTES : maxDocumentBytes))
    throw Error(zip ? '工作流包超过 200 MB' : '工作流文档超过 8 MB')
  const graph = zip
    ? await parsePackage(new Uint8Array(await file.arrayBuffer()))
    : parseWorkflow(await file.text(), file.name.replace(/\.json$/i, ''))
  if (!graph.steps.length) throw Error('工作流没有可执行的步骤')
  return imported(graph)
}

export function checkPlan(flow: Flow) {
  const bytes = (s: string) => new TextEncoder().encode(s).length
  if (!flow.name.trim() || bytes(flow.name) > 1024) throw Error('请填写方案名称，最多 1,024 字节。')
  if (!flow.nodes.length || (!flow.source && flow.nodes.length > MAX_STAGES))
    throw Error('接力方案需要 1 到 32 个步骤。')
  if (!flow.nodes.every((node) => isRelayHost(node.host))) throw Error('请重新选择执行客户端。')
  if (!flow.source) {
    const incomplete = flow.nodes.findIndex(
      (s) => !s.title.trim() || !s.prompt.trim() || bytes(s.title) > 1024,
    )
    if (incomplete >= 0) throw Error(`请检查第 ${incomplete + 1} 步的名称和执行指令。`)
  }
  const steps = stagesOf(flow)
  if (steps.reduce((size, s) => size + bytes(s.prompt), 0) > 512 * 1024)
    throw Error('执行指令总长度不能超过 512 KiB。')
  return steps
}

export function exportGraph(flow: Flow) {
  if (!flow.name.trim()) throw Error('请填写方案名称。')
  return documentOf(flow)
}
