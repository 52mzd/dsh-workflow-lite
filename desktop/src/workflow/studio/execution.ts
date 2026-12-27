import { useCallback, useEffect, useMemo, useState } from 'react'
import type { RelayHost, Role, Run } from '../../model'
import { invoke } from '../../shell'
import { canLink, type TaskRow } from './model'

export interface StepResult {
  name: string
  status: string
  role?: Role
  host?: RelayHost
  session?: string
  endedAt?: number
  output?: string
  activities?: string[]
  unavailable?: string
}
export interface ManagedProgress {
  managed?: boolean
  phase?: string
  round?: number
  paused?: boolean
  pauseRequested?: boolean
  returning?: boolean
  summary?: string
}

export interface LiveRun extends ManagedProgress {
  revision?: number
  id: string
  instance?: string
  state: string
  output: string
  task?: string
  generation?: string
  steps?: StepResult[]
  index?: number
  failure?: string
  instanceStatus?: string
  question?: Run['question']
}
export type Report = { report: string; stage: number }
export type Bound = {
  host: RelayHost
  session: string
  task: string
  generation: string
  title: string
  updated?: number
  unavailable?: string
}
export type SessionRun = Run<RelayHost> & { generation?: string; endedAt?: (number | undefined)[] }
export type Resume = Report | { external: Bound }
export type Continue = (from: Resume, prompt: string) => Promise<void>
interface Summary {
  id: string
  task?: string
  generation?: string
  name: string
  workspace: string
  instance?: string
  index: number
  started: number
  updated: number
  status: Run['status']
  steps: StepResult[]
}

// StudioHost accepts the same session picker as the Rust shell. Project
// summaries intentionally omit prompts, transcripts and pending requests.
export function canvasSessions(root: string, rows: Summary[], tasks: TaskRow[]): SessionRun[] {
  const current = new Map(tasks.filter(canLink).map((t) => [t.id, t.generation]))
  return rows
    .filter(
      (r) =>
        r.workspace === root && (!r.task || (r.generation && current.get(r.task) === r.generation)),
    )
    .map((r) => ({
      id: r.id,
      generation: r.generation,
      endedAt: r.steps.map((s) => s.endedAt),
      status: r.status,
      started: r.started,
      updated: r.updated,
      index: r.index,
      error: null,
      question: null,
      plan: {
        name: r.name,
        root,
        task: r.task ?? null,
        instance: r.instance,
        auto: false,
        stages: r.steps.map((s) => ({
          host: s.host!,
          role: s.role!,
          title: s.name,
          prompt: '',
        })),
      },
      outputs: r.steps.map((s) => ({
        session: s.session ?? null,
        text: '',
        activities: [],
        ended: true,
      })),
    }))
}
export function useSessionIndex(
  root: string,
  run: LiveRun | undefined,
  tasks: TaskRow[],
  report: (e: unknown) => void,
) {
  const [rows, read] = useState<Summary[]>([])
  const [retry, reload] = useState(0)
  const [loading, load] = useState(false)
  const [error, fail] = useState('')
  const refreshSessions = useCallback(() => reload((n) => n + 1), [])
  const executing = run?.state === 'running' || run?.state === 'waiting'
  useEffect(() => {
    if (!root) return
    let disposed = false
    load(true)
    fail('')
    invoke<Summary[]>('studio_sessions', { root })
      .then((next) => {
        if (!disposed) read(next)
      })
      .catch((e) => {
        if (disposed) return
        read([])
        fail(String(e))
        report(e)
      })
      .finally(() => {
        if (!disposed) load(false)
      })
    return () => {
      disposed = true
    }
  }, [root, run?.id, executing, report, retry])
  const runs = useMemo(() => canvasSessions(root, rows, tasks), [root, rows, tasks])
  return { runs, refreshSessions, loading, error }
}

export function waitingLabel(q: Run['question'] | undefined) {
  if (!q) return ''
  return { approval: '等待审批', handoff: '等待交接', input: '等待回答' }[q.kind]
}

export function useBoundSessions(root: string, busy: boolean, refreshSessions?: () => void) {
  const [bound, setBound] = useState<Bound[]>([])
  const [externalError, fail] = useState('')
  const [retry, refresh] = useState(0)
  const [checking, load] = useState(!!root)
  // Recheck local reports when entering the page after a binding changed
  // in another client, even if no new local run has completed.
  useEffect(() => {
    if (root) refreshSessions?.()
  }, [root, retry, refreshSessions])
  useEffect(() => {
    if (!root) return
    let disposed = false
    load(true)
    fail('')
    invoke<Bound[] | null>('studio_bound_sessions', { root })
      .then((rows) => {
        if (!disposed) setBound(rows ?? [])
      })
      .catch((e) => {
        if (!disposed) {
          setBound([])
          fail(String(e))
        }
      })
      .finally(() => {
        if (!disposed) load(false)
      })
    return () => {
      disposed = true
    }
  }, [root, retry, busy])
  return { bound, checking, externalError, refresh }
}

export function runWaiting(run?: LiveRun) {
  return waitingLabel(run?.question) || (run?.paused ? '托管已暂停' : '')
}
