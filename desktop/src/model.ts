import {
  buildWorkflow,
  workflowPrompt,
  parseWorkflow,
  serializeWorkflow,
  type Workflow,
  type WorkflowStep,
} from './workflow'
import { uid } from './uid'
import { clientNames, type Host, type RelayHost } from './clientHosts'
export { uid } from './uid'
export {
  clientName,
  isWorkflowHost,
  isRelayHost,
  relayHosts,
  workflowHosts,
  type Host,
  type RelayHost,
} from './clientHosts'

export type Role = 'research' | 'implement' | 'check'
export type Stage<H extends RelayHost = Host> = {
  title: string
  role: Role
  host: H
  prompt: string
  model?: string
  provider?: string
}
export type Plan<H extends RelayHost = Host> = {
  root: string
  task: string | null
  name: string
  stages: Stage<H>[]
  instance?: string
  auto: boolean
  resume?: string | null
  resumeStage?: number
}
export type InputQuestion = {
  id: string
  header: string | null
  question: string
  detail: string | null
  options: { label: string; description: string | null }[] | null
  multiSelect: boolean
  isOther: boolean
}
export type Answer = { id: string; selected: string[]; custom?: string }
export type InputReply = { kind: 'cancel' } | { kind: 'submit'; answers: Answer[] }
export type Run<H extends RelayHost = Host> = {
  id: string
  plan: Plan<H>
  status: 'running' | 'waiting' | 'finished' | 'failed' | 'stopped' | 'interrupted'
  index: number
  started: number
  updated: number
  question:
    | { kind: 'approval' | 'handoff'; message: string; id: string }
    | { kind: 'input'; items: InputQuestion[]; id: string }
    | null
  error: string | null
  instanceStatus?: string
  instanceWarning?: string
  outputs: {
    session: string | null
    text: string
    activities: string[]
    inputWarning?: string
    ended: boolean
  }[]
}
export type Node<H extends RelayHost = Host> = Stage<H> & { id: string; phase?: WorkflowStep }
export type Flow<H extends RelayHost = Host> = {
  id: string
  name: string
  nodes: Node<H>[]
  source?: string
}
export const roleNames = { research: '调研', implement: '实现', check: '审查' }
export const names: Record<string, string> = clientNames
export const labels: Record<string, string> = {
  running: '运行中',
  waiting: '等待确认',
  finished: '执行结束',
  failed: '执行失败',
  stopped: '已停止',
  interrupted: '已中断',
}
export const base = (path: string) => path.split(/[\\/]/).pop() || path
export const timeText = (time: string | number) =>
  time
    ? new Date(time).toLocaleString('zh-CN', {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
      })
    : '暂无记录'
export function newNode<H extends RelayHost>(
  role: Role,
  host: H,
  title: string,
  prompt: string,
): Node<H> {
  return { id: 'step-' + uid(), role, host, title, prompt }
}
export function starter(): Flow {
  return {
    id: uid(),
    name: '需求交付',
    nodes: [
      newNode(
        'research',
        'dsh',
        '分析需求',
        '阅读需求和现有实现，梳理影响范围、约束和验收标准。列出可执行的改动计划，暂不修改代码。',
      ),
      newNode(
        'implement',
        'codex',
        '实现功能',
        '依据需求和上一步的计划完成最小改动，运行相关测试，记录修改的文件与验证结果。',
      ),
      newNode(
        'check',
        'dsh',
        '审查与验证',
        '对照验收标准审查改动，核实测试结果，按严重程度列出问题和风险。只审查，不修改文件。',
      ),
    ],
  }
}
export function imported(flow: Workflow): Flow {
  return {
    id: uid(),
    name: flow.name,
    source: serializeWorkflow(flow),
    nodes: flow.steps.map((step) => ({
      id: step.id,
      title: step.title,
      prompt: step.description,
      host: 'codex',
      role: 'implement',
    })),
  }
}
export function documentOf(flow: Flow<RelayHost>) {
  if (flow.source) return parseWorkflow(flow.source, flow.name)
  if (!flow.name.trim() || flow.nodes.some((n) => !n.title.trim() || !n.prompt.trim()))
    throw Error('请填写工作流名称、步骤名称和执行指令')
  return buildWorkflow(
    flow.name,
    flow.nodes.map((n) => ({ id: n.id, title: n.title, description: n.prompt })),
  )
}
export function stagesOf<H extends RelayHost>(flow: Flow<H>): Stage<H>[] {
  const doc = documentOf(flow)
  if (flow.source)
    return [
      {
        title: flow.name,
        host: flow.nodes[0].host,
        role: flow.nodes[0].role,
        prompt: workflowPrompt(doc),
      },
    ]
  return flow.nodes.map(({ title, role, host, prompt }) => ({ title, role, host, prompt }))
}
export function move<H extends RelayHost>(nodes: Node<H>[], id: string, index: number) {
  const copy = nodes.slice(),
    at = copy.findIndex((n) => n.id === id)
  if (at < 0 || index < 0 || index >= copy.length) return nodes
  copy.splice(index, 0, ...copy.splice(at, 1))
  return copy
}
