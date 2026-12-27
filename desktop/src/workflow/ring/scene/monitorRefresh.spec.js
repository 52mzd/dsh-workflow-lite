import { expect, it, onTestFinished, vi } from 'vitest'
import { mount } from './monitor.js'
import { createOrbit } from './orbit.js'
import { createTaskReader } from './reader.js'

// Drive the real scene, poll clock and conversation requests without a renderer.
vi.mock('./orbit.js', () => ({ createOrbit: vi.fn() }))
vi.mock('./reader.js', () => ({ createTaskReader: vi.fn() }))
vi.mock('./orbitLifecycle.js', () => ({ watchPage: (_, refresh) => () => refresh(true) }))
vi.mock('./chart.js', () => ({
  createSurface: () => ({ hide() {}, setFlowVisible() {}, suspend() {}, dispose() {} }),
}))

const noop = () => {}
function node() {
  const children = new Map()
  const attrs = new Set()
  return Object.assign(new EventTarget(), {
    value: '',
    dataset: {},
    style: { setProperty: noop },
    classList: { add: noop, remove: noop, toggle: noop },
    parentElement: { before: noop },
    hasAttribute: (key) => attrs.has(key),
    setAttribute: (key) => attrs.add(key),
    removeAttribute: (key) => attrs.delete(key),
    after: noop,
    textContent: '',
    append(...nodes) {
      this.textContent += nodes.map((child) => child.textContent).join('')
    },
    replaceChildren(...nodes) {
      this.textContent = ''
      this.append(...nodes)
    },
    replaceWith: noop,
    querySelectorAll: () => [],
    querySelector(selector) {
      if (selector === '#conversation .messages')
        return this.querySelector('#dialogue').querySelector('.messages')
      if (!children.has(selector)) children.set(selector, node())
      return children.get(selector)
    },
  })
}

async function openVisit() {
  const host = node()
  let ui, reader, scene
  vi.useFakeTimers()
  vi.stubGlobal('document', { createElement: node })
  onTestFinished(() => {
    scene?.dispose()
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })
  createOrbit.mockImplementationOnce((_, __, actions) => {
    ui = actions
    return {
      AG: Array.from({ length: 13 }, () => ({})),
      rows: Array.from({ length: 14 }, () => ({ el: node(), bar: node(), pc: node(), st: node() })),
      tape: [],
      chanN: [],
      heatWH: [0, 0],
      clsEl: node(),
      feedEl: node(),
      manual: true,
      clamp: (n, lo, hi) => Math.min(hi, Math.max(n, lo)),
      fmt: String,
      hms: String,
      pad: String,
      play: noop,
      clearHint: noop,
      pulseVisit: noop,
      drawRing: noop,
      drawTape: noop,
      syncButtons: noop,
    }
  })
  createTaskReader.mockImplementationOnce((state) => {
    reader = state
    return {
      compact: () => true,
      resolveStep: (id) => state.task.steps.find((s) => s.id === id),
      init: noop,
      reset: noop,
      layout: noop,
      update: noop,
      remember: noop,
      restoreChat: noop,
      close: noop,
    }
  })
  const task = {
    id: 'A',
    root: 'root',
    name: 'project',
    title: 'same title',
    live: true,
    revision: '1',
    steps: [{ id: '2.1', title: 'Implement' }],
    visits: [{ id: '2.1', host: 'codex', token: 'first', round: 1 }],
  }
  const chat = vi.fn(async () => ({ messages: [], note: 'initial' }))
  const reads = []
  let reply,
    directory = task
  async function api(route, params) {
    if (route === 'live') {
      if (reply === 'offline') throw Error('transport')
      return { ready: true, items: directory ? [directory] : [] }
    }
    if (route === 'chat') return chat(params)
    // R1 uses task for both entry and polling, with untyped errors.
    if (route !== 'task' && route !== 'task-refresh') throw Error(route)
    reads.push(params.id)
    if (reply === 'ipc') return Promise.reject('transport')
    if (typeof reply === 'string') {
      if (route === 'task') throw Error('read failed')
      return { state: reply }
    }
    const next = reply || task
    return route === 'task' ? next : { state: 'ready', task: next }
  }
  scene = mount(host, host, api, noop)
  scene.show(true)
  await vi.advanceTimersByTimeAsync(0)
  ui.pickRow(0)
  await vi.advanceTimersByTimeAsync(0)
  ui.pickRow(0)
  await vi.advanceTimersByTimeAsync(0)
  expect(reader.oldChat).toContain('initial')
  const messages = host.querySelector('#conversation .messages')
  expect(messages.textContent).toContain('initial')
  reads.length = 0
  async function poll(result, listed = task) {
    reply = result
    directory = listed
    await vi.advanceTimersByTimeAsync(1500)
  }
  return { host, reader, task, chat, reads, messages, poll }
}

it.each([
  ['offline', 'unavailable'],
  ['unavailable', 'unavailable'],
  ['ipc', 'ipc'],
])('keeps the same masked visit through %s then %s', async (first, second) => {
  const { host, reader, task, chat, reads, messages, poll } = await openVisit()
  let release
  chat.mockImplementationOnce(() => new Promise((resolve) => (release = resolve)))
  await poll(task)
  expect(chat).toHaveBeenCalledTimes(2)
  for (const failure of [first, second]) {
    await poll(failure)
    expect(host.hasAttribute('data-checking')).toBe(true)
    expect(reader.task?.id).toBe('A')
    expect(reader.chosen).toBe('first')
    expect(reader.oldChat).toBe('')
    expect(messages.textContent).not.toContain('initial')
  }
  release({ messages: [], note: 'late' })
  await vi.advanceTimersByTimeAsync(0)
  expect(reader.oldChat).toBe('')
  expect(messages.textContent).not.toContain('late')
  expect(chat).toHaveBeenCalledTimes(2)
  chat.mockResolvedValueOnce({ messages: [], note: 'verified' })
  await poll(task)
  expect(host.hasAttribute('data-checking')).toBe(false)
  expect(reader.task?.id).toBe('A')
  expect(reader.oldChat).toContain('verified')
  expect(messages.textContent).toContain('verified')
  expect(chat).toHaveBeenCalledTimes(3)
  expect(chat).toHaveBeenLastCalledWith({ id: 'A', visit: 'first' })
  expect(reads).toEqual(Array(first === 'offline' ? 3 : 4).fill('A'))
})

it.each(['missing', 'replacement'])(
  'drops a %s task without following a namesake',
  async (cause) => {
    const { host, reader, task, chat, reads, poll } = await openVisit()
    const replacement = { ...task, id: 'B' }
    if (cause === 'missing') await poll('missing')
    else await poll(replacement, replacement)
    expect(reads).toEqual(['A'])
    expect(host.hasAttribute('data-checking')).toBe(false)
    expect(reader.task).toBeNull()
    expect(reader.oldChat).toBe('')
    expect(reader.chosen).toBe('')
    await poll(replacement, replacement)
    expect(reader.task).toBeNull()
    expect(chat).toHaveBeenCalledTimes(1)
  },
)

it('keeps the task but never follows a replacement visit after reconnect', async () => {
  const { reader, task, chat, poll } = await openVisit()
  await poll('offline')
  await poll({ ...task, revision: '2', visits: [{ ...task.visits[0], token: 'second' }] })
  expect(reader.task?.id).toBe('A')
  expect(reader.chosen).toBe('')
  expect(reader.oldChat).toBe('')
  expect(chat).toHaveBeenCalledTimes(1)
})

it('rechecks history access when a live task is archived during a temporary failure', async () => {
  const { host, reader, task, chat, poll } = await openVisit()
  await poll('unavailable', null)
  expect(host.hasAttribute('data-checking')).toBe(true)
  expect(reader.task?.id).toBe('A')
  expect(reader.oldChat).toBe('')
  await poll({ ...task, revision: '2', live: false, archived: true }, null)
  expect(host.hasAttribute('data-checking')).toBe(false)
  expect(reader.task).toMatchObject({ id: 'A', archived: true })
  expect(chat).toHaveBeenCalledTimes(2)
  expect(chat).toHaveBeenLastCalledWith({ id: 'A', visit: 'first' })
})
