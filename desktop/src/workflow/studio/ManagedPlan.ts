import { isWorkflowHost, type Host } from '../../model'
import { canLink, type TaskRow } from './model'
import type { Thread } from './Sessions'

type Existing = { host: Host; session: string }
type Client = { host: Host; session?: string }
export type ManagedPlan = {
  task: string
  generation: string
  origin: Existing
  implement: Client
  review: Client
  goal: string
  maxRepairs: number
  auto: boolean
}

export function canManage(task: TaskRow) {
  return canLink(task) && task.status === 'in_progress' && !!task.generation
}

export function sessionKey(s: Pick<Thread, 'host' | 'session'>) {
  return s.host + ':' + s.session
}

type ManagedThread = Thread & Existing

function isManagedThread(s: Thread): s is ManagedThread {
  return isWorkflowHost(s.host) && !s.unavailable && !!s.session
}

export function candidates(rows: Thread[], task?: TaskRow) {
  if (!task || !canManage(task)) return []
  return rows.filter(
    (s) => isManagedThread(s) && s.task === task.id && s.generation === task.generation,
  )
}

export const freshClients = ['new:codex', 'new:dsh'] as const

function client(rows: ManagedThread[], key: string): Client | undefined {
  if (key === 'new:codex') return { host: 'codex' }
  if (key === 'new:dsh') return { host: 'dsh' }
  const row = rows.find((s) => sessionKey(s) === key)
  return row && { host: row.host, session: row.session }
}

// Resolve choices against the current index again rather than submitting
// cached session objects. A refreshed or rebound choice must fail closed.
export function roles(choices: Thread[], origin: string, implement: string, review: string) {
  const rows = choices.filter(isManagedThread)
  const original = rows.find((s) => sessionKey(s) === origin)
  const author = implement || origin
  const worker = client(rows, author)
  const reviewers = rows.filter((s) => ![origin, author].includes(sessionKey(s)))
  const check = review || (worker?.host === 'dsh' ? 'new:codex' : 'new:dsh')
  const reviewer = client(reviewers, check)
  const plan =
    original && worker && reviewer
      ? {
          origin: { host: original.host, session: original.session },
          implement: worker,
          review: reviewer,
        }
      : undefined
  return { original, author, worker, reviewers, check, reviewer, plan }
}
