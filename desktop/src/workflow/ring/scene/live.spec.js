import { expect, it, vi } from 'vitest'
import {
  activateRow,
  chatRow,
  client,
  createHistoryActivity,
  hostCount,
  hostsOf,
  liveDirectory,
  readVisitChat,
} from './live.js'

const chat = { id: 'chat', name: 'Project', hosts: ['codex'], activity: '读取上下文' }
const task = { id: 'task', name: 'Project', hosts: ['codex'], title: 'Draft' }

it('only asks for an eligible visit in a task shared by several clients', async () => {
  const api = vi.fn().mockResolvedValue({ messages: [{ text: 'private' }] })
  const visits = ['pi', 'opencode', 'codex', 'dsh'].map((host) => ({ host, token: host + '-id' }))
  const current = { ...task, visits }
  for (const token of ['pi-id', 'opencode-id', 'missing', '']) {
    const display = await readVisitChat(api, current, token)
    expect(display.messages).toEqual([])
    expect(display.note).toContain(token.endsWith('-id') ? '原客户端' : '重新选择')
  }
  expect(api).not.toHaveBeenCalled()
  await readVisitChat(api, current, 'codex-id')
  await readVisitChat(api, current, 'dsh-id')
  expect(api.mock.calls).toEqual([
    ['chat', { id: task.id, visit: 'codex-id' }],
    ['chat', { id: task.id, visit: 'dsh-id' }],
  ])
})

it.each([' ', 'Enter'])('activates a ring row once without a scene shortcut (%j)', (key) => {
  const pick = vi.fn()
  const event = { key, preventDefault: vi.fn() }
  activateRow(event, pick)
  activateRow({ ...event, repeat: true }, pick)
  expect(event.preventDefault).toHaveBeenCalledTimes(2)
  for (const flag of ['isComposing', 'ctrlKey', 'metaKey', 'altKey', 'defaultPrevented'])
    activateRow({ ...event, [flag]: true }, pick)
  activateRow({ ...event, key: 'Escape' }, pick)
  expect(pick).toHaveBeenCalledOnce()
})

it('orders list and live replies without reviving a stopped history row', () => {
  const history = createHistoryActivity()
  const running = { ...task, live: true }
  const idle = { ...task, live: false }
  const lateList = history.begin()
  history.begin()(new Set())
  expect(lateList()).toBe(false)
  expect(history.isLive(running)).toBe(false)

  const latePoll = history.begin()
  history.begin()()
  expect(latePoll(new Set([task.id]))).toBe(false)
  expect(history.isLive(idle)).toBe(false)
  expect(history.isLive(running)).toBe(true)

  history.begin()(new Set([task.id]))
  expect(history.isLive(idle)).toBe(true)
  expect(history.isLive({ ...running, id: 'different-worktree' })).toBe(false)
})

it('labels all relay hosts and distinguishes projects from individual execution receipts', () => {
  const mixed = { hosts: ['codex', 'dsh', 'opencode', 'pi'] }
  expect(hostsOf(mixed)).toBe('Codex + DSH + OpenCode + Pi')
  expect(hostsOf({})).toBe('SpecRune')
  expect(client('pi')).toBe('Pi')
  expect(client('opencode')).toBe('OpenCode')
  expect(client('unknown')).toBe('SpecRune')
  const rows = [{ obj: mixed }, { obj: { ...chat, hosts: ['pi'] } }]
  expect(hostCount('pi', rows)).toBe(2)
  expect(hostCount('opencode', rows)).toBe(1)
  const visits = [{ host: 'opencode' }, { host: 'opencode' }, { host: 'pi' }]
  expect(hostCount('opencode', rows, visits)).toBe(2)
  expect(hostCount('pi', rows, visits)).toBe(1)
  expect(hostCount('codex', rows, [])).toBe(0)
})

it('keeps a conversation visible without giving it a task ID or execution progress', () => {
  const unbound = liveDirectory({ items: [], chats: [chat] })
  expect(unbound.total).toBe(1)
  expect(unbound.tasks).toEqual([])
  expect(unbound.caption).toBe('1 个项目对话中')
  expect(chatRow(chat, 'Codex', 'PROJECT')).toMatchObject({
    chat: true,
    main: 'Project',
    status: '对话中',
    detail: 'Codex · SpecRune 读取上下文 · 未绑定任务',
    progress: 0,
  })
  expect(chatRow({ ...chat, activity: '' }, 'Codex', 'PROJECT').detail).toBe('Codex · 未绑定任务')
})

it('counts tasks separately when a project binds while another is still chatting', () => {
  const other = { ...chat, id: 'second', name: 'Second' }
  const live = liveDirectory({ items: [task], chats: [other] })
  expect(live.total).toBe(2)
  expect(live.caption).toBe('1 个任务正在执行 · 1 个项目对话中')
  expect(live.tasks.map((entry) => entry.id)).toEqual(['task'])
  expect(liveDirectory({ items: [task] }).caption).toBe('1 个任务正在执行')
  expect(liveDirectory({ items: [], chats: [] }).total).toBe(0)
})
