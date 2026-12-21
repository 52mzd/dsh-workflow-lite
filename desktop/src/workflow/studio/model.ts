import type { LiveRun } from './execution'
import type { Host } from '../../model'
import type { EditorLocation } from '../Studio'
import type { TaskSource } from '../goTasks'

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
export function taskStatus(task: TaskRow) {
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
