import { invoke } from '../shell'
import { uid } from '../uid'
import type { Desktop, DesktopApp } from '../../../src/client/app/desktop'
import { showFollowTools, type EmbeddedView } from '../../../src/client/app/embeddedView'
import type { SessionBridge, SessionRow } from '../../../src/client/app/sessions'
import { toBase64 } from '../../../src/client/model/pack'
import { createWorkflowLiteRpc, errorMessage, type RpcCarrier } from '../../../src/client/rpc'
import { endpointName } from '../../../src/shared/wire'
import type { FollowControlRequest } from '../../../src/shared/wire/follow'
import type {
  HostPrepareSessionRequest,
  HostPrepareSessionResponse,
} from '../../../src/shared/wire/host'
import type { RunStartRequest, RunStartResponse } from '../../../src/shared/wire/run'
import { isRelayHost, isWorkflowHost, names, type Host, type RelayHost, type Run } from '../model'
import { clientSessions } from '../sessions'

export interface StudioLaunch {
  root: string
  host: Host
  session: string
  resume: string | null
  resumeStage?: number
  prompt: string
  instance?: string
  workflow?: string
  task?: string
}

export interface StudioProps {
  root: string
  active: boolean
  followSource?: EmbeddedView['followSource']
  host: Host
  linkedTask?: string | undefined
  runs: readonly Run<RelayHost>[]
  launch(input: StudioLaunch): Promise<void>
  notify(message: string): void
  openRun?(id: string, stage: number): void
}

interface Target {
  host: Host
  resume: string | null
  resumeStage?: number
  task?: string
  workflow?: string
  instance?: string
  selection?: string | undefined
}

type Reply = Awaited<ReturnType<RpcCarrier['rpc']['call']>>
const apps: readonly DesktopApp[] = [{ id: 'default', name: '系统程序', icon: null, default: true }]
const workflowOnly = '画布执行仅支持 Codex 和 DSH。要使用 OpenCode 或 Pi，请打开多端接力。'

// Resume by local report and stage. The native process checks the client,
// workspace and task before looking up the session ID on disk.
function sessionIndex(root: string, runs: StudioProps['runs']) {
  const targets = new Map<string, Target>()
  const rows: SessionRow[] = []
  const recent = clientSessions(runs.filter((run) => run.plan.root === root))
  for (const { run, index, session, host, title, status } of recent) {
    if (!isWorkflowHost(host)) continue
    targets.set(session, {
      host,
      resume: run.id,
      resumeStage: index,
      task: run.plan.task ?? undefined,
    })
    rows.push({
      id: session,
      title: names[host] + ' · ' + title,
      cwd: root,
      running: status === 'running' || status === 'waiting',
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
      if (!isWorkflowHost(current.host)) throw Error(workflowOnly)
      const session = uid()
      pending.set(session, { host: current.host, resume: null })
      return session
    },
    async deliver(session, prompt) {
      const target = pending.get(session)
      if (!target) throw Error('会话已失效，请重新选择')
      pending.delete(session)
      const { selection, ...launch } = target
      if (target.instance && selection !== current.linkedTask)
        throw Error('关联任务已切换，请重新执行')
      // Rejections propagate to the original launch handler, which rolls back
      // the newly created instance. "Fix with model" has no instance.
      await current.launch({ ...launch, root, session, prompt })
      sent = session
    },
    open(session) {
      // launch() already navigated to the new run, even on a resumed thread.
      if (session === sent) {
        sent = undefined
        return true
      }
      const target = index.targets.get(session)
      if (!target?.resume || target.resumeStage === undefined || !current.openRun) return false
      current.openRun(target.resume, target.resumeStage)
      return true
    },
  }

  const rpc = createWorkflowLiteRpc({
    rpc: {
      async call(channel, endpoint, args) {
        if (
          endpoint === endpointName('follow/control') &&
          !showFollowTools(current.followSource, (args as FollowControlRequest).sourceKey)
        )
          throw Error('外部会话仅供查看，请在原客户端操作。')
        const send = (linkedTask?: string) => {
          const payload = linkedTask ? { ...(args as object), linkedTask } : args
          const request = { method: 'rpc', target: { channel, endpoint }, args: payload }
          return invoke<Reply>('workflow_request', { root, request })
        }
        if (endpoint === endpointName('run/start')) {
          const { session, workflow, cwd } = args as RunStartRequest
          const target = pending.get(session) ?? index.targets.get(session)
          if (!target) throw Error('会话已失效，请重新选择')
          pending.delete(session)
          if (!sameWorkspace(root, cwd)) throw Error('请先在桌面应用中打开所选工作区')
          const selection = current.linkedTask
          if (target.resume && selection && target.task !== selection)
            throw Error('会话与关联任务不匹配，请改用新会话')
          const task = target.task ?? selection
          const reply = await send(task)
          if (reply.ok) {
            const { instance } = reply.value as RunStartResponse
            pending.set(session, {
              ...target,
              ...(task && { task }),
              selection,
              workflow,
              instance: instance.id,
            })
          }
          return reply
        }

        if (endpoint === endpointName('host/prepareSession')) {
          const { session, model } = args as HostPrepareSessionRequest
          // A saved desktop client selection must not fall through to the
          // default canvas client when it is restricted to relay/continuation.
          if (
            isRelayHost(model?.provider) &&
            model.provider === model.model &&
            !isWorkflowHost(model.provider)
          ) {
            pending.delete(session)
            throw Error(workflowOnly)
          }
          const reply = await send()
          if (!reply.ok) return reply
          const { fallbacks } = reply.value as HostPrepareSessionResponse
          const target = pending.get(session)
          const host = model?.provider
          if (
            target &&
            isWorkflowHost(host) &&
            host === model?.model &&
            !fallbacks.some(
              ({ kind }) => kind === 'model' || kind === 'failed' || kind === 'unsupported',
            )
          )
            target.host = host
          return reply
        }
        const preview =
          endpoint === endpointName('run/latest') || endpoint === endpointName('plan/build')
        return send(preview ? current.linkedTask : undefined)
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
        return await invoke<string | null>('workflow_save', { name, data })
      } catch (error) {
        throw Error('保存失败，' + errorMessage(error))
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
