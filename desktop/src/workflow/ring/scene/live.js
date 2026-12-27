import { clientName, isReceiptHost } from '../../../clientHosts'

export const client = (host) => clientName(host) || 'SpecRune'
export const hostsOf = (task) => task?.hosts?.map(client).join(' + ') || 'SpecRune'

// A task may contain visits from several clients. Only the selected visit
// determines whether the observer may attempt to read a conversation.
export async function readVisitChat(api, task, token) {
  const visit = token && task.visits.find((item) => item.token === token)
  if (!visit) return { messages: [], note: '该次执行已更新，请重新选择。' }
  if (isReceiptHost(visit.host))
    return {
      messages: [],
      note: client(visit.host) + ' 的只读预览仅显示已确认的步骤。完整对话请在原客户端查看。',
    }
  return api('chat', { id: task.id, visit: token })
}

export function activateRow(event, pick) {
  if (
    (event.key !== 'Enter' && event.key !== ' ') ||
    event.defaultPrevented ||
    event.isComposing ||
    event.ctrlKey ||
    event.altKey ||
    event.metaKey
  )
    return
  event.preventDefault()
  if (!event.repeat) pick()
}

// Overview counts each project once per host, a task counts actual turns.
export function hostCount(host, rows, visits) {
  let count = 0
  for (const item of visits || rows) {
    if (visits ? item.host === host : item.obj.hosts?.includes(host)) count++
  }
  return count
}

// Only task IDs can open a graph or contribute visits. Put conversations
// after tasks so the same page bounds also select the task previews to poll.
export function liveDirectory(data = {}) {
  const tasks = data.items || []
  const chats = data.chats || []
  const caption = []
  if (tasks.length) caption.push(tasks.length + ' 个任务正在执行')
  if (chats.length) caption.push(chats.length + ' 个项目对话中')
  return {
    tasks,
    chats,
    total: tasks.length + chats.length,
    caption: caption.join(' · ') || '暂无活跃项目',
  }
}

// A list carries its own verified flags. Only a later successful live
// request may override them, even when the replies arrive out of order.
export function createHistoryActivity() {
  let issued = 0,
    applied = 0,
    ids
  return {
    begin() {
      const order = ++issued
      return (liveIds) => {
        if (order < applied) return false
        applied = order
        ids = liveIds
        return true
      }
    },
    isLive: (row) => ids?.has(row.id) ?? row.live,
  }
}

export function chatRow(chat, hosts, code) {
  const activity = chat.activity && 'SpecRune ' + chat.activity
  return {
    chat: true,
    obj: chat,
    code,
    zh: '对话中',
    main: chat.name,
    detail: [hosts, activity, '未绑定任务'].filter(Boolean).join(' · '),
    label: hosts + ' · ' + (chat.activity || '未绑定任务'),
    status: '对话中',
    lit: true,
    progress: 0,
  }
}
