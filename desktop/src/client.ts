import { invoke, isTauri } from '@tauri-apps/api/core'
import { useState, useEffect, useRef, useCallback } from 'react'
import type { Plan, Task, Run, Settings, Tool } from './model'

export const native = isTauri()
export const api = {
  prefs: () =>
    native
      ? invoke<Settings>('preferences')
      : Promise.resolve({ recent: [], tools: {} } as Settings),
  pick: () => {
    if (!native) throw Error('请在 Workflow Lite 桌面应用中打开工作区')
    return invoke<string | null>('choose_project')
  },
  open: (root: string) => invoke<string>('open_project', { root }),
  tool: (tool: Tool, reset = false) => invoke<Settings>('choose_tool', { tool, reset }),
  tasks: (root: string) => invoke<Task[] | null>('scan_tasks', { root }),
  detail: (root: string, id: string) => invoke<Task>('task_detail', { root, id }),
  create: (root: string, title: string) => invoke<string>('create_task', { root, title }),
  explain: (root: string, id: string, reason: string) =>
    invoke<void>('explain_task', { root, id, reason }),
  context: (root: string, id: string, role: string, path: string, reason: string) =>
    invoke<void>('add_context', { root, id, role, path, reason }),
  start: (plan: Plan) => invoke<string>('start_run', { plan }),
  stop: (id: string) => invoke<void>('stop_run', { id }),
  answer: (id: string, key: string, allow: boolean) =>
    invoke<void>('answer_request', { id, key, allow }),
  live: () => (native ? invoke<Run[]>('live_runs') : Promise.resolve([] as Run[])),
  history: (root: string) => invoke<Run[]>('run_history', { root }),
  save: (text: string) => invoke<boolean>('export_flow', { text }),
}
export function useSaved<T>(key: string, initial: () => T) {
  const [value, setValue] = useState<T>(() => {
    try {
      return JSON.parse(localStorage.getItem(key) ?? 'null') ?? initial()
    } catch {
      return initial()
    }
  })
  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify(value))
    } catch {
      window.dispatchEvent(new Event('storage-error'))
    }
  }, [value, key])
  return [value, setValue] as const
}

export function useProject(root: string, selected: string, notify: (s: string) => void) {
  const [tasks, setTasks] = useState<Task[]>([]),
    [spec, setSpec] = useState(false),
    [detail, setDetail] = useState<Task>()
  const [history, setHistory] = useState<Run[]>([]),
    [live, setLive] = useState<Run[]>([]),
    [tick, setTick] = useState(0)
  const refresh = useCallback(() => setTick((n) => n + 1), [])
  const previous = useRef<string[]>([])
  const [error, setError] = useState('')
  useEffect(() => {
    setTasks([])
    setSpec(false)
    setHistory([])
    setError('')
  }, [root])
  useEffect(() => {
    let disposed = false,
      timer: number
    async function poll() {
      try {
        const active = await api.live()
        if (disposed) return
        if (active.length || previous.current.length) setLive(active)
        if (previous.current.some((id) => !active.some((r) => r.id === id))) refresh()
        previous.current = active.map((r) => r.id)
      } catch (e) {
        if (!disposed) notify(String(e))
      }
      if (!disposed) timer = window.setTimeout(poll, previous.current.length ? 480 : 1600)
    }
    poll()
    return () => {
      disposed = true
      clearTimeout(timer)
    }
  }, [tick, notify, refresh])
  useEffect(() => {
    if (!root) return
    let disposed = false,
      timer: number
    async function poll() {
      try {
        const rows = await api.tasks(root)
        if (disposed) return
        setTasks(rows ?? [])
        setSpec(rows !== null)
        setError('')
      } catch (e) {
        if (!disposed) {
          setError(String(e))
          setTasks([])
          setSpec(false)
        }
      }
      if (!disposed) timer = window.setTimeout(poll, document.hidden ? 10000 : 3200)
    }
    poll()
    api
      .history(root)
      .then((rows) => {
        if (!disposed) setHistory(rows)
      })
      .catch((e) => {
        if (!disposed) notify(String(e))
      })
    return () => {
      disposed = true
      clearTimeout(timer)
    }
  }, [root, tick, notify])
  useEffect(() => {
    let disposed = false
    if (!root || !selected || !tasks.some((t) => t.id === selected)) {
      setDetail(undefined)
      return
    }
    api
      .detail(root, selected)
      .then((v) => {
        if (!disposed) setDetail(v)
      })
      .catch(() => {
        if (!disposed) setDetail(undefined)
      })
    return () => {
      disposed = true
    }
  }, [root, selected, tasks])
  const runs = [
    ...live.filter((r) => r.plan.root === root),
    ...history.filter((r) => !live.some((l) => l.id === r.id)),
  ].sort((a, b) => b.started - a.started)
  return {
    tasks,
    spec,
    error,
    detail: detail?.id === selected ? detail : undefined,
    runs,
    live,
    refresh,
  }
}
