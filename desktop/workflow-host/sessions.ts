import { randomUUID } from 'node:crypto'
import type { SessionPort } from '../../src/host/triggers/sessions.ts'
import { TriggerStore, type FireDetail } from '../../src/host/triggers/store.ts'
import type { ChoiceFallback, SessionChoice } from '../../src/shared/types.ts'
import type { Plans } from './plans.ts'
import type { Session, Workspaces } from './workspaces.ts'

export type Emit = (message: Record<string, unknown>) => void
const clients = [
  { id: 'codex', name: 'Codex' },
  { id: 'dsh', name: 'DSH' },
]

function fallbacks(choice: SessionChoice = {}) {
  const failures: ChoiceFallback[] = []
  if (choice.preset) failures.push({ kind: 'preset', preset: choice.preset })
  if (
    choice.model &&
    !clients.some((c) => c.id === choice.model?.provider && c.id === choice.model.model)
  )
    failures.push({ kind: 'model', provider: choice.model.provider, model: choice.model.model })
  if (choice.permission)
    failures.push({ kind: 'permissionUnsupported', permission: choice.permission })
  return failures
}

export function sessionPorts(workspaces: Workspaces, emit: Emit) {
  const pending = new Map<string, Session>()
  const bindings = new Map<string, string>()

  function managed(id: string) {
    const session = workspaces.sessions.get(bindings.get(id) ?? id)
    if (!session) throw new Error('找不到已由桌面端管理的会话')
    workspaces.require(session.cwd)
    return session
  }

  function resume(id: string, prompt: string) {
    const session = managed(id)
    emit({ event: 'resume', session: session.id, root: session.cwd, host: session.host, prompt })
  }

  const triggers: SessionPort = {
    unavailable: () => null,
    async open({ cwd, choice }) {
      const id = randomUUID()
      const host = choice?.model?.provider === 'dsh' ? 'dsh' : 'codex'
      pending.set(id, { id, cwd: workspaces.runRoot(cwd), host })
      return { session: id, fallbacks: fallbacks(choice) }
    },
    // The launcher calls this before recording the structured fire. Validate
    // routing here. Deliver the real plan once we have the structured input.
    async send(id) {
      if (!pending.has(id)) managed(id)
    },
    async stop(id) {
      const session = managed(id)
      if (!session.running) throw new Error('当前会话未在运行')
      emit({ event: 'stop', session: session.id, host: session.host, root: session.cwd })
    },
    async running(id) {
      return managed(id).running === true
    },
    async prepare(_session, choice) {
      return fallbacks(choice)
    },
    async catalog() {
      return {
        presets: [],
        providers: clients.map((c) => ({ ...c, models: [{ ...c, efforts: [] }] })),
        failures: [],
        modelSelectable: true,
      }
    },
  }

  return {
    triggers,
    follow: {
      ...triggers,
      async send(session: string, prompt: string) {
        resume(session, prompt)
      },
    },
    bind(previous: string, id: string) {
      if (id === previous || workspaces.sessions.has(previous)) return
      bindings.set(previous, id)
      const oldest = bindings.keys().next().value
      if (bindings.size > 512 && oldest) bindings.delete(oldest)
    },
    async prepare(detail: FireDetail, plans: Plans) {
      const id = detail.record.session
      if (!id) throw new Error('触发会话缺失')
      const opened = pending.get(id)
      pending.delete(id)
      const session = opened ?? managed(id)
      const plan = await plans.prepareFire(detail, session.cwd)
      return {
        instance: plan.instance,
        dispatch: () =>
          emit({
            event: 'dispatch',
            ...plan,
            host: session.host,
            resume: opened ? null : session.id,
          }),
      }
    },
  }
}

type Prepare = (detail: FireDetail) => Promise<{ instance: string; dispatch(): void }>

// Observe the structured handoff, never parse model-facing text for paths,
// workflow IDs, inputs or instructions. Queued releases take the same path.
export class DesktopFires extends TriggerStore {
  prepare?: Prepare

  override async record(workflowId: string, detail: FireDetail) {
    let delivery
    if (detail.record.outcome === 'sent' && this.prepare) {
      try {
        delivery = await this.prepare(detail)
        detail.record.instance = delivery.instance
      } catch (error) {
        detail.record.outcome = 'failed'
        detail.record.reason = error instanceof Error ? error.message : String(error)
      }
    }
    await super.record(workflowId, detail)
    delivery?.dispatch()
  }

  override async release(...args: Parameters<TriggerStore['release']>) {
    const [id, outcome, extra, at] = args
    if (outcome !== 'sent' || !this.prepare) return super.release(...args)
    const detail = await this.detail(id)
    if (!detail || detail.record.outcome !== 'queued') return false
    let delivery
    try {
      delivery = await this.prepare({ ...detail, record: { ...detail.record, ...extra, outcome } })
    } catch (error) {
      const reason = error instanceof Error ? error.message : String(error)
      return super.release(id, 'failed', { ...extra, reason }, at)
    }
    if (!(await super.release(...args))) return false
    await this.bind(id, delivery.instance)
    delivery.dispatch()
    return true
  }
}
