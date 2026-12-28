import { clientName, isReceiptHost, isWorkflowHost } from '../../clientHosts.ts'
import type { Host } from '../../model'
import type { EditorLocation } from '../Studio'
import type { TaskSource } from '../goTasks'
import type { LiveRun } from './execution'

export interface TaskRow {
  id: string
  title: string
  ref: string
  active: boolean
  host?: string
  archived: boolean
  updated: number
  generation: string
  status: string
  receiptHost?: string
  receipt?: string
  receiptStep?: string
  receiptRound?: number
  receiptRevision?: number
}
export interface Workbench {
  root: string
  host: Host
  tasks: TaskRow[]
  run?: LiveRun
}
export type Page =
  'home' | 'studio' | 'tasks' | 'runs' | 'settings' | 'projects' | 'relay' | 'sessions'
// Browsing stays on the graph. Follow can open the selected task's instance,
// while auto can additionally change tasks when a different client takes over.
export type Source = TaskSource & { mode: 'browse' | 'follow' | 'auto' }

const receiptIssues = new Map([
  ['missing', '缺少回执，请核对插件与 CLI'],
  ['unsupported', '回执读取器不可用'],
  ['invalid', '无法核实回执'],
  ['changed', '任务绑定已变化'],
  ['expired', '活动已过期'],
  ['stopped', '会话已停止'],
])
const operationLabels = new Map([
  ['active', ''],
  ['invalid', '步骤无法核实'],
  ['pending', '等待操作结果'],
  ['succeeded', '操作成功'],
  ['failed', '操作失败'],
  ['canceled', '操作已取消'],
  ['unknown', '操作结果未知'],
])

function receiptActivity(task: TaskRow) {
  return (
    !task.archived &&
    (task.status === 'planning' || task.status === 'in_progress') &&
    isReceiptHost(task.receiptHost) &&
    (operationLabels.has(task.receipt ?? '') ||
      task.receipt === 'review-green' ||
      task.receipt === 'review-red')
  )
}

// The native observer chooses one task. A diagnostic for an idle pointer
// never selects a task or suppresses an independent Codex/DSH binding.
export function isAutoTask(task: TaskRow) {
  return (
    task.active &&
    !task.archived &&
    (isWorkflowHost(task.host) || (task.host === task.receiptHost && receiptActivity(task)))
  )
}

export function autoTask(tasks: TaskRow[]) {
  return tasks.find(isAutoTask)
}

export type FollowSelection = Source &
  Pick<TaskRow, 'generation' | 'updated'> & {
    // shareSame retains the row until the native evidence changes. A successful
    // list read alone cannot confirm what the mounted graph still displays.
    confirmed?: TaskRow | null
  }

export function followedTask(
  tasks: TaskRow[],
  source?: FollowSelection,
  view?: EditorLocation['view'],
) {
  if (!source) return
  const active = source.mode === 'auto' && view !== 'definition' && autoTask(tasks)
  return active || tasks.find((task) => task.generation === source.generation)
}

// Selecting an already mounted instance does not reload its contents. Read
// the graph first on invalidation, then let normal following probe for a run.
export function previewTask(task: TaskRow, mode: Source['mode'], prior?: FollowSelection) {
  return (
    task.archived ||
    mode === 'browse' ||
    !isWorkflowHost(task.host) ||
    (prior?.generation === task.generation && needsProgressRead(prior, task))
  )
}

function needsProgressRead({ confirmed }: FollowSelection, task: TaskRow) {
  if (task.archived || confirmed === task) return false
  if (confirmed === null) return true
  // A secondary peer can be the only contributor, even with a managed
  // primary. Heartbeats can reorder the headers without changing the graph.
  if (confirmed?.receiptRevision !== undefined || task.receiptRevision !== undefined)
    return confirmed?.receiptRevision !== task.receiptRevision
  return (
    isReceiptHost(confirmed?.host) ||
    (!isWorkflowHost(task.host) &&
      (isReceiptHost(task.receiptHost) || isReceiptHost(confirmed?.receiptHost)))
  )
}

// A managed peer may own a task even when a second client's receipt expires.
// Bind the restriction to the displayed graph, not the next automatic target.
export function canvasObservation(
  tasks: TaskRow[],
  source: FollowSelection | undefined,
  view: EditorLocation,
  fresh: boolean,
) {
  const row =
    fresh && source
      ? tasks.find((task) => task.generation === source.generation && task.ref === source.ref)
      : undefined
  const selected = row && source?.key === view.sourceKey ? row : undefined
  const unavailable = source
    ? !selected || (view.view !== 'definition' && needsProgressRead(source, selected))
    : !!view.sourceKey && !view.instance
  return {
    unavailable,
    followSource:
      !unavailable && selected && !selected.archived && isWorkflowHost(selected.host)
        ? (view.sourceKey ?? null)
        : null,
    receipt: selected && view.view !== 'definition' ? receiptText(selected) : undefined,
  }
}

export function followAction(source: FollowSelection, task: TaskRow, view: EditorLocation) {
  if (view.sourceKey && view.sourceKey !== source.key) return
  if (view.view === 'definition') {
    if (task.generation === source.generation && task.ref !== source.ref) return 'resolve'
    return
  }
  const preview = previewTask(task, source.mode)
  if (
    task.generation !== source.generation ||
    task.ref !== source.ref ||
    (view.instance
      ? !view.sourceKey || (!isWorkflowHost(task.host) && preview && source.mode !== 'browse')
      : task.updated !== source.updated)
  )
    return 'resolve'
  if (needsProgressRead(source, task)) return view.instance ? 'resolve' : 'refresh'
  if (view.instance || task.archived) return
  return preview ? 'refresh' : 'probe'
}

export function receiptText(task: TaskRow) {
  if (task.archived || !isReceiptHost(task.receiptHost)) return
  const host = clientName(task.receiptHost)
  // A newer Codex/DSH binding may own the selection. Only a live receipt
  // snapshot distinguishes its peer's activity from an idle pointer diagnostic.
  const revision = task.receiptRevision ?? 0
  const peer = isWorkflowHost(task.host) && Number.isSafeInteger(revision) && revision > 0
  if (!receiptActivity(task) || (task.host !== task.receiptHost && !peer)) {
    const issue = receiptIssues.get(task.receipt ?? '') ?? '未核实本次活动，请在原会话继续一轮'
    return (
      host + ' · ' + issue + (task.host && task.host !== task.receiptHost ? '' : ' · 仅静态查看')
    )
  }
  const step = task.receiptStep ? '步骤 ' + task.receiptStep : '暂无对应步骤'
  const round = task.receiptRound ?? 0
  const result =
    task.receipt === 'review-green' || task.receipt === 'review-red'
      ? Number.isSafeInteger(round) && round > 0 && task.receiptStep
        ? '第 ' + round + ' 轮评审' + (task.receipt === 'review-green' ? '通过' : '未通过')
        : '评审结果待核实'
      : operationLabels.get(task.receipt ?? '')
  return [host, '收到活动', step, result].filter(Boolean).join(' · ')
}

export const pageNames = {
  home: '工作台',
  studio: '工作流',
  tasks: 'SpecRune 任务',
  relay: '多端接力',
  sessions: '客户端会话',
  runs: '运行记录',
  settings: '设置',
  projects: '项目管理',
} satisfies Record<Page, string>
export const canLink = (task: TaskRow) =>
  !task.archived &&
  task.status !== 'canceled' &&
  task.status !== 'completed' &&
  !/[\\/]/.test(task.id)
export function currentLink(tasks: TaskRow[], selected: TaskRow | undefined) {
  return tasks.find(
    (t) => t.id === selected?.id && t.generation === selected.generation && canLink(t),
  )
}
export function taskStatus(task: Pick<TaskRow, 'status' | 'archived'>) {
  if (task.archived) return '已归档'
  const statuses: Record<string, string> = {
    planning: '规划中',
    in_progress: '进行中',
    completed: '已完成',
    canceled: '已取消',
    pending: '待处理',
  }
  return statuses[task.status] || task.status || '未标记'
}
export function location(
  page: Page,
  view: EditorLocation,
  source: Source | undefined,
  linked: TaskRow | undefined,
  rootName: string,
) {
  const back = !!(view.instance || view.readOnly || source)
  const full = view.view === 'definition'
  const auto = source?.mode === 'auto' && !full
  const title = page === 'studio' ? view.workflow || source?.name || '工作流' : pageNames[page]
  const caption = source
    ? full
      ? '完整流程'
      : auto
        ? '自动跟随'
        : '任务进度'
    : view.instance
      ? '运行实例'
      : linked
        ? '关联任务 · ' + linked.title
        : ''
  const subtitle =
    page === 'studio'
      ? caption || rootName
      : page === 'settings'
        ? '本地客户端'
        : page === 'projects'
          ? '本机工作区'
          : rootName
  return {
    page,
    title,
    subtitle,
    back,
    full,
    auto,
    linked: !!linked,
    definition: !!source?.hasDefinition,
    selected: auto ? 'auto' : '',
  }
}
