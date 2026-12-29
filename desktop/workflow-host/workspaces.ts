import { existsSync, realpathSync, statSync } from 'node:fs'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import { WORKSPACE_RUNS_DIR } from '../../src/host/runs/store.ts'
import { assetsDir } from '../../src/host/store/paths.ts'
import type { TriggerGraphs, WorkflowTriggers } from '../../src/host/triggers/graphs.ts'
import { bindWorkflowPath, bindWorkspacePath, isWorkspacePath } from '../../src/shared/pathVars.ts'

export type Client = 'codex' | 'dsh'
export type ObservedHost = Client | 'pi' | 'opencode'
export const receiptStates = [
  'active',
  'pending',
  'failed',
  'unknown',
  'canceled',
  'succeeded',
  'review-red',
  'review-green',
] as const
// External sessions come from a local, read-only observer. The workspace,
// binding and session log have already been scoped by the desktop host.
export type ExternalHistory = {
  ref: string
  generation: string
  // The native reader already removed other tasks' events before redacting commands.
  scoped?: boolean
  // A confirmed task switch to another workspace ended this interval.
  detached?: boolean
  calls?: {
    at: number
    tool: string
    command?: string
    path?: string
    skill?: string
    // Ordered parts of one shell invocation. Local to this scoped observation.
    batch?: number
    // A legacy dispatch request has no matching completion receipt.
    unconfirmed?: boolean
  }[]
  // Pi and OpenCode send confirmed receipts only, with positive timestamps
  // in milliseconds. Only steps from one verified snapshot share an order.
  // A native v1 snapshot is the entire currently authorized window. An
  // earlier prefix may have expired, even in the same client run.
  receipt?: (typeof receiptStates)[number]
  receiptWindow?: string
  steps?: {
    id: string
    // A task command, such as "start", supplied a conventional step number.
    signal?: boolean
    at?: number
    order?: number
    via: 'main' | 'subagent'
    verdict?: 'red' | 'green'
  }[]
  // A verified DSH snapshot may contain untimed or inferred display cards.
  // Keep it separate from the list of confirmed execution reports.
  projection?: {
    steps: { id: string; at?: number; via?: 'main' | 'subagent'; inferred?: boolean }[]
    savedAt?: number
  }
  cursor?: string
  cursorAt?: number
}
type SessionInfo = {
  id: string
  // Native-only aggregate of per-step CLI receipts. Never a resume target.
  relaySnapshot?: boolean
  cwd: string
  running?: boolean
  task?: string
  started?: number
  updated?: number
}
export type ManagedSession = SessionInfo & {
  host: Client
  controlledTask?: string | null
  steps?: string[]
  external?: never
}
export type Session =
  ManagedSession | (SessionInfo & { host: ObservedHost; task: string; external: ExternalHistory })
export type Context = { root?: string; roots?: string[]; sessions?: Session[] }

function directory(path: string) {
  if (!isAbsolute(path) || !statSync(path).isDirectory()) throw new Error('工作区不可用')
  return realpathSync(path)
}

function contained(root: string, path: string) {
  const difference = relative(root, path)
  return !isAbsolute(difference) && difference !== '..' && !difference.startsWith('..' + sep)
}

// Resolve the nearest existing ancestor too. A symlink must not redirect a new
// instance directory or trigger command's working directory to another project.
export function inside(root: string, path: string) {
  if (!contained(root, path)) return false
  let ancestor = path
  while (!existsSync(ancestor) && ancestor !== dirname(ancestor)) ancestor = dirname(ancestor)
  return contained(root, realpathSync(ancestor))
}

export class Workspaces {
  roots = new Set<string>()
  sessions = new Map<string, ManagedSession>()
  private observed = new Set<string>()
  // Every report contributes task evidence, even when a newer turn owns
  // the same session ID in the address book.
  taskSessions: Session[] = []

  update(input: Context) {
    const roots = new Set<string>()
    for (const path of input.roots ?? []) {
      try {
        roots.add(directory(path))
      } catch {
        /* e.g. a disconnected volume */
      }
    }
    const changed =
      roots.size !== this.roots.size || [...roots].some((path) => !this.roots.has(path))
    this.roots = roots
    this.sessions.clear()
    this.observed.clear()
    this.taskSessions = []
    const canonical = new Map<string, string>()
    for (const session of input.sessions ?? []) {
      if (typeof session?.id !== 'string' || !session.id.trim()) continue
      const { id, host, external } = session
      const receipts = host === 'pi' || host === 'opencode'
      if (!receipts && host !== 'dsh' && host !== 'codex') continue
      if (receipts || external !== undefined) this.observed.add(id)
      try {
        const cwd = canonical.get(session.cwd) ?? this.require(session.cwd)
        canonical.set(session.cwd, cwd)
        // Never expose a locally observed client as a target for resume,
        // stop, triggers or execution, even if it shares a managed ID.
        if (session.external !== undefined) {
          if (
            typeof session.task !== 'string' ||
            !session.task ||
            !external?.ref ||
            !external.generation
          )
            continue
          if (receipts && external.detached) continue
          if (
            receipts &&
            id.startsWith('managed:') &&
            (session.relaySnapshot !== true || id !== 'managed:' + external.generation)
          )
            continue
          this.taskSessions.push({ ...session, cwd })
          continue
        }
        if (receipts) continue
        const row = { ...session, cwd }
        if (row.task) this.taskSessions.push(row)
        const known = this.sessions.get(row.id)
        if (known && !row.running && (known.running || (known.updated ?? 0) >= (row.updated ?? 0)))
          continue
        this.sessions.set(row.id, row)
      } catch {
        /* sessions in other projects are not addressable */
      }
    }
    return changed
  }

  // The app can allocate a new ID before the client registers. An observed
  // ID, however, must resolve to an independent, authorized managed target.
  target(id: string, cwd?: string) {
    const row = this.sessions.get(id)
    if (!row && this.observed.has(id)) throw new Error('只读会话不能用于执行')
    if (row && cwd && row.cwd !== cwd) throw new Error('会话工作区不匹配')
    return row
  }

  require(path?: string) {
    if (!path) throw new Error('请先选择工作区')
    const root = directory(path)
    if (!this.roots.has(root)) throw new Error('工作区尚未授权')
    return root
  }

  runRoot(path: string | undefined, id?: string) {
    const root = this.require(path)
    const runs = join(root, WORKSPACE_RUNS_DIR)
    if (!inside(root, runs) || (id && !inside(root, join(runs, id, 'state.yaml'))))
      throw new Error('实例目录不在工作区内')
    return root
  }

  // Trigger command directories are relative to a selected workspace or
  // the workflow's own script directory. Never fall back to process.cwd().
  command(dataDir: string, workflow: string, workspace?: string, cwd?: string) {
    const root = workspace ? this.require(workspace) : undefined
    if (!cwd) return
    const assets = assetsDir(dataDir, workflow)
    const path =
      root && isWorkspacePath(cwd) ? bindWorkspacePath(cwd, root) : bindWorkflowPath(cwd, assets)
    if (
      isAbsolute(path) &&
      ((root && inside(root, resolve(path))) ||
        (inside(dataDir, assets) &&
          contained(assets, resolve(path)) &&
          inside(dataDir, resolve(path))))
    )
      return
    throw new Error('触发器目录不在工作区或工作流目录内')
  }

  // Enforce the same boundary for background schedules as for "fire now".
  scope(source: TriggerGraphs, dataDir: string): TriggerGraphs {
    const guard = (graph: WorkflowTriggers): WorkflowTriggers => {
      if (graph.kind !== 'ok') return graph
      const triggers = graph.triggers.map((trigger) => {
        const { data } = trigger
        try {
          if (!this.roots.size) throw new Error('未选择工作区')
          this.command(dataDir, graph.workflow, data.workspace, data.cwd)
          return trigger
        } catch {
          return { ...trigger, data: { ...data, enabled: undefined } }
        }
      })
      return { ...graph, triggers }
    }
    return {
      ...source,
      read: async (name) => guard(await source.read(name)),
      readById: async (id) => guard(await source.readById(id)),
    }
  }
}
