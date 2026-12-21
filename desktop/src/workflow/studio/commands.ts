import type { location } from './model'

type Context = ReturnType<typeof location> & {
  root: string
  running: boolean
  waiting: string
}
export type Tool = {
  action:
    | 'runs'
    | 'edit'
    | 'progress'
    | 'definition'
    | 'unlink'
    | 'tasks'
    | 'host'
    | 'new'
    | 'hosting'
    | 'guide'
    | 'choose'
    | 'add-project'
  label: string
  tone?: 'primary' | 'tinted' | 'secondary'
}

// Native chrome and the ring console consume this same ordered list. Hosts
// choose iconography; permission checks and side effects stay in Workspace.
export function studioTools(s: Context) {
  const tools: Tool[] = []
  const add = (action: Tool['action'], label: string, tone?: Tool['tone']) =>
    tools.push({ action, label, tone })
  if (s.page !== 'runs') {
    if (s.waiting) add('runs', s.waiting, 'primary')
    else if (s.running) add('runs', '执行中', 'tinted')
  }
  switch (s.page) {
    case 'studio':
      if (s.back) {
        add('edit', '返回编辑')
        if (s.definition) {
          if (s.full) add('progress', '跟随进度', 'tinted')
          else add('definition', '完整流程', 'secondary')
        }
      } else {
        if (s.linked) add('unlink', '取消关联', 'tinted')
        else if (s.root) add('tasks', '关联任务')
        add('host', '执行客户端')
        add('new', '新建工作流', 'primary')
      }
      break
    case 'projects':
      add('choose', '打开工作区')
      add('add-project', '添加项目', 'tinted')
      break
    case 'tasks':
      if (s.root) add('guide', '工作流指南', 'secondary')
      break
    case 'settings':
      add('hosting', '宿主安装', 'secondary')
      break
    case 'home':
      add('host', '执行客户端')
  }
  return tools
}
