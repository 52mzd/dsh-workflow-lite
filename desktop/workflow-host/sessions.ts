import { randomUUID } from 'node:crypto'
import { recordFailure } from '../../src/host/triggers/reconcile.ts'
import type { SessionPort } from '../../src/host/triggers/sessions.ts'
import { TriggerStore, type FireDetail } from '../../src/host/triggers/store.ts'
import type { InstanceRecord } from '../../src/shared/runState.ts'
import type { ChoiceFallback, SessionChoice } from '../../src/shared/types.ts'
import type { Plans } from './plans.ts'
import type { Client, Workspaces } from './workspaces.ts'

export type Emit = (message: Record<string, unknown>) => Promise<void>
export const DELIVERY_TIMEOUT = 60_000
export const DELIVERY_TIMEOUT_REASON = '等待桌面端确认超时，请检查运行记录'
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
  const pending = new Map<string, { cwd: string; id: string; host?: Client }>()
  const bindings = new Map<string, { id: string; cwd: string }>()

  function managed(id: string) {
    const bound = bindings.get(id)
    const session = workspaces.target(id) ?? (bound && workspaces.target(bound.id, bound.cwd))
    if (!session) throw new Error('找不到已由桌面端管理的会话')
    workspaces.require(session.cwd)
    return session
  }

  function resume(id: string, prompt: string) {
    const session = managed(id)
    return emit({
      event: 'resume',
      session: session.id,
      root: session.cwd,
      host: session.host,
      prompt,
    })
  }

  const triggers: SessionPort = {
    unavailable: () => null,
    async open({ cwd, choice }) {
      const id = randomUUID()
      const model = choice?.model
      // An unspecified client follows the desktop selection at dispatch time.
      const host =
        model &&
        model.provider === model.model &&
        (model.provider === 'dsh' || model.provider === 'codex')
          ? model.provider
          : undefined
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
      return emit({ event: 'stop', session: session.id, host: session.host, root: session.cwd })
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
        return resume(session, prompt)
      },
    },
    bind(previous: string, id: string, cwd: string) {
      if (id === previous || workspaces.sessions.has(previous)) return
      bindings.set(previous, { id, cwd })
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
            fire: detail.record.id,
            ...plan,
            host: session.host,
            resume: opened ? null : session.id,
          }),
        failed: async (reason: string) =>
          plans.lifecycle(await plans.owner(plan.instance, plan.root), 'failed', undefined, reason),
      }
    },
  }
}

type Delivery = {
  instance: string
  dispatch(): Promise<void>
  failed(reason: string): Promise<unknown>
}

function reasonOf(error: unknown) {
  return error instanceof Error ? error.message : String(error)
}

// A prepared instance reserves its fire until the desktop replies. Session UUIDs used
// during preparation must never become historical client session IDs.
export class DesktopFires extends TriggerStore {
  prepare?: (detail: FireDetail) => Promise<Delivery>

  override queuedCounts() {
    const counts = super.queuedCounts()
    if (!counts.length) return counts
    // After a crash the original RPC may have started a paid turn. Never
    // retry its reserved instance, even if its receipt was lost.
    const expired = new Set(
      this.log.expireDeliveries(Date.now() - DELIVERY_TIMEOUT, DELIVERY_TIMEOUT_REASON),
    )
    if (!expired.size) return counts
    this.runs.update((runs) => {
      for (const { workflow, node } of counts) {
        const run = runs[workflow]?.[node]
        if (run?.pending) run.pending = run.pending.filter((item) => !expired.has(item.fire))
      }
    })
    return super.queuedCounts()
  }

  override async queuedFires(workflow: string, node: string) {
    const queue = await super.queuedFires(workflow, node)
    return queue[0]?.instance ? [] : queue
  }

  private async dispatch(detail: FireDetail, delivery: Delivery) {
    const { record } = detail
    const workflow = record.workflowId ?? record.workflow
    // Register before emitting: a fast CLI may finish while its launch
    // acknowledgement is still in transit.
    this.runs.updateOne(workflow, record.node, (run) => {
      run.pending ??= []
      run.pending.push({ fire: record.id })
    })
    try {
      await delivery.dispatch()
    } catch (error) {
      record.reason = reasonOf(error)
      await delivery.failed(record.reason).catch((e) => console.warn('实例状态更新失败', e))
    }
    if (record.reason !== undefined) {
      this.runs.updateOne(workflow, record.node, (run) => {
        this.log.deliveryResult(record.id, delivery.instance, record.reason)
        run.pending = run.pending?.filter((item) => item.fire !== record.id)
      })
    } else this.log.deliveryResult(record.id, delivery.instance)
    const stored = this.log.detail(record.id)
    if (stored) {
      record.outcome = stored.record.outcome
      if (stored.record.reason) record.reason = stored.record.reason
      if (stored.record.session) record.session = stored.record.session
    }
  }

  override async record(workflowId: string, detail: FireDetail) {
    const { record } = detail
    if (record.outcome !== 'sent' || !this.prepare) return super.record(workflowId, detail)
    let delivery
    try {
      delivery = await this.prepare(detail)
    } catch (error) {
      record.outcome = 'failed'
      record.reason = reasonOf(error)
      return super.record(workflowId, detail)
    } finally {
      delete record.session
    }
    record.instance = delivery.instance
    record.outcome = 'queued'
    await super.record(workflowId, detail)
    await this.dispatch(detail, delivery)
  }

  override async release(...args: Parameters<TriggerStore['release']>) {
    const [id, outcome, extra, at] = args
    if (outcome !== 'sent' || !this.prepare) return super.release(...args)
    const detail = await this.detail(id)
    if (!detail || detail.record.outcome !== 'queued' || detail.record.instance) return false
    let delivery
    try {
      delivery = await this.prepare({ ...detail, record: { ...detail.record, ...extra, outcome } })
    } catch (error) {
      return super.release(id, 'failed', { reason: reasonOf(error) }, at)
    }
    if (!this.log.claimDelivery(id, delivery.instance, at, extra.agent)) {
      await delivery.failed('排队的触发已取消')
      return false
    }
    await this.dispatch(detail, delivery)
    return true
  }

  private sourceFire(instance: string, workflow?: string, node?: string) {
    if (!workflow || !node) return
    return this.log
      .ofInstance(instance)
      .find((row) => row.workflow === workflow && row.node === node && !row.joined)
  }

  bindSession(instance: string, workflow: string, node: string, session: string) {
    const fire = this.sourceFire(instance, workflow, node)
    if (!fire) return
    this.runs.updateOne(workflow, node, (run) => {
      if (this.log.bindSession(fire.id, instance, session) && run.lastFire === fire.id)
        run.lastSession = session
    })
  }

  accepted(record: InstanceRecord) {
    const fire = this.sourceFire(record.id, record.workflowId, record.origin?.trigger?.id)
    if (!fire) return
    this.runs.updateOne(fire.workflow, fire.node, (run) => {
      const pending = run.pending ?? []
      const index = pending.findIndex((item) => item.fire === fire.id)
      if (index < 0) return
      pending.splice(index, 1)
      // A confirmed automatic send breaks the streak. Earlier callbacks
      // may still correct their own history but cannot undo this success.
      if (fire.channel !== 'now') {
        for (const prior of pending.slice(0, index)) delete prior.streak
      }
    })
  }

  rejected(record: InstanceRecord, id: string, reason: string) {
    const fire = this.sourceFire(record.id, record.workflowId, record.origin?.trigger?.id)
    if (!fire || fire.id !== id) throw new Error('触发记录与实例不匹配')
    if (fire.session && record.session !== fire.session) throw new Error('触发会话不匹配')
    return this.runs.updateOne(fire.workflow, fire.node, (run) => {
      const pending = run.pending ?? []
      const index = pending.findIndex((item) => item.fire === id)
      if (index < 0 || !this.log.deliveryResult(id, record.id, reason)) return false
      const [item] = pending.splice(index, 1)
      if (run.lastFire === id) {
        const previous = this.log.lastSent(fire.workflow, fire.node)
        run.lastFire = previous?.id
        run.lastSession = previous?.session
      }
      if (item.streak && run.since !== undefined && !run.stopped) {
        const next = pending.slice(index).find((entry) => entry.streak)?.streak
        // A later unconfirmed send provisionally reset this counter. Carry
        // the correction forward only if that send is also rejected.
        if (next) next.before += item.streak.before + 1
        else {
          const latest = run.failures
            ? this.log.lastAutomaticFailure(fire.workflow, fire.node)
            : undefined
          run.failures = (run.failures ?? 0) + item.streak.before
          recordFailure(run, item.streak.limit, latest ?? reason)
        }
      }
      return { stopped: !!run.stopped }
    })
  }
}
