import { invoke } from '@tauri-apps/api/core'
import type { Desktop, DesktopApp } from '../../../src/client/app/desktop'
import { readRunWorkspace, writeRunWorkspace } from '../../../src/client/app/runWorkspace'
import type { SessionBridge, SessionRow } from '../../../src/client/app/sessions'
import { toBase64 } from '../../../src/client/model/pack'
import { createWorkflowLiteRpc, errorMessage, type RpcCarrier } from '../../../src/client/rpc'
import { endpointName } from '../../../src/shared/wire'
import type {
  HostPrepareSessionRequest,
  HostPrepareSessionResponse,
} from '../../../src/shared/wire/host'
import type { RunStartRequest, RunStartResponse } from '../../../src/shared/wire/run'
import type { Host, Run } from '../model'

export interface StudioLaunch {
  root: string
  host: Host
  session: string
  resume: string | null
  prompt: string
  instance?: string
  workflow?: string
  task?: string
}

export interface StudioProps {
  root: string
  active: boolean
  host: Host
  runs: readonly Run[]
  launch(input: StudioLaunch): Promise<void>
  notify(message: string): void
  openRun?(id: string): void
}

interface Target {
  host: Host
  resume: string | null
  task?: string
  workflow?: string
  instance?: string
}

type Reply = Awaited<ReturnType<RpcCarrier['rpc']['call']>>
const apps: readonly DesktopApp[] = [{ id: 'default', name: '系统程序', icon: null, default: true }]

// Rust resumes the last stage of a local run. An older stage's session id alone
// is not sufficient, even if it is still visible in the history panel.
function sessionIndex(root: string, runs: readonly Run[]) {
  const targets = new Map<string, Target>()
  const rows: SessionRow[] = []
  for (const run of [...runs].sort((a, b) => b.updated - a.updated)) {
    if (run.plan.root !== root) continue
    const session = run.outputs[run.index]?.session
    const host = run.plan.stages[run.index]?.host
    if (!session || !host || targets.has(session)) continue
    targets.set(session, { host, resume: run.id, task: run.plan.task ?? undefined })
    rows.push({
      id: session,
      title: (host === 'dsh' ? 'DSH' : 'Codex') + ' · ' + run.plan.name,
      cwd: root,
      running: run.status === 'running' || run.status === 'waiting',
      updatedAt: run.updated,
      blank: false,
      subagent: false,
    })
  }
  return { targets, rows }
}

function sameWorkspace(root: string, cwd: string | undefined) {
  if (!root) return false
  if (cwd === undefined || cwd === root) return true
  // host/list uses forward slashes on Windows.
  return root.includes('\\') && root.replaceAll('\\', '/') === cwd
}

export function studioHost(initial: StudioProps) {
  const { root } = initial
  let current = initial
  let index = sessionIndex(root, current.runs)
  const listeners = new Set<() => void>()
  const pending = new Map<string, Target>()
  let sent: string | undefined

  const sessions: SessionBridge = {
    available: () => true,
    canCreate: () => true,
    rows: () => index.rows,
    subscribe(listener) {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
    async create(_from, cwd) {
      if (!sameWorkspace(root, cwd)) throw Error('请先在桌面应用中打开所选工作区')
      const session = crypto.randomUUID()
      pending.set(session, { host: current.host, resume: null })
      return session
    },
    async deliver(session, prompt) {
      const target = pending.get(session)
      if (!target) throw Error('会话已失效，请重新选择')
      pending.delete(session)
      // Rejections propagate to the original launch handler, which rolls back
      // the newly created instance. "Fix with model" has no instance.
      await current.launch({ ...target, root, session, prompt })
      sent = session
    },
    open(session) {
      // launch() already navigated to the new run, even on a resumed thread.
      if (session === sent) {
        sent = undefined
        return true
      }
      const id = index.targets.get(session)?.resume
      if (!id || !current.openRun) return false
      current.openRun(id)
      return true
    },
  }

  const rpc = createWorkflowLiteRpc({
    rpc: {
      async call(channel, endpoint, args) {
        const request = { method: 'rpc', target: { channel, endpoint }, args }
        const send = () => invoke<Reply>('workflow_request', { root, request })
        if (endpoint === endpointName('run/start')) {
          const { session, workflow, cwd } = args as RunStartRequest
          const target = pending.get(session) ?? index.targets.get(session)
          if (!target) throw Error('会话已失效，请重新选择')
          pending.delete(session)
          if (!sameWorkspace(root, cwd)) throw Error('请先在桌面应用中打开所选工作区')
          const reply = await send()
          if (reply.ok) {
            const { instance } = reply.value as RunStartResponse
            pending.set(session, { ...target, workflow, instance: instance.id })
          }
          return reply
        }

        const reply = await send()
        if (!reply.ok) return reply
        if (endpoint === endpointName('host/prepareSession')) {
          const { session, model } = args as HostPrepareSessionRequest
          const { fallbacks } = reply.value as HostPrepareSessionResponse
          const target = pending.get(session)
          const host = model?.provider
          if (
            target &&
            (host === 'dsh' || host === 'codex') &&
            host === model?.model &&
            !fallbacks.some(
              ({ kind }) => kind === 'model' || kind === 'failed' || kind === 'unsupported',
            )
          )
            target.host = host
        } else if (
          endpoint === endpointName('graph/load') ||
          endpoint === endpointName('graph/rename')
        ) {
          // The upstream page remembers the last workspace per workflow name.
          // Rebase that default when opening the same graph in a different project.
          const { name } = reply.value as { name: string }
          if (root && readRunWorkspace(name) !== root) writeRunWorkspace(name, root)
        }
        return reply
      },
    },
  })

  const desktop: Desktop = {
    available: async () => true,
    applications: async () => apps,
    cached: () => apps,
    warm() {},
    async open(path, how) {
      try {
        const action = 'reveal' in how ? 'reveal' : 'open'
        const ok = await invoke<boolean>('workflow_file', { path, action })
        if (!ok) current.notify('没能打开这份文件')
        return ok
      } catch (error) {
        current.notify(errorMessage(error))
        return false
      }
    },
  }

  return {
    rpc,
    sessions,
    desktop,
    async download(blob: Blob, name: string) {
      try {
        const data = toBase64(new Uint8Array(await blob.arrayBuffer()))
        const saved = await invoke<boolean>('workflow_save', { name, data })
        if (!saved) current.notify('已取消保存')
      } catch (error) {
        current.notify('保存失败，' + errorMessage(error))
      }
    },
    update(next: StudioProps) {
      const previous = current
      current = next
      if (previous.runs === next.runs) return
      const updated = sessionIndex(root, next.runs)
      if (
        updated.rows.length === index.rows.length &&
        updated.rows.every((row, i) => {
          const old = index.rows[i]
          return (
            row.id === old.id &&
            row.title === old.title &&
            row.updatedAt === old.updatedAt &&
            row.running === old.running &&
            updated.targets.get(row.id)?.resume === index.targets.get(row.id)?.resume
          )
        })
      )
        return
      index = updated
      for (const listener of listeners) listener()
    },
  }
}
