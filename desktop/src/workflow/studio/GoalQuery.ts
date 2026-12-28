import { copyText } from '../../../../src/client/ui/kit/clipboard'
import { isRelayHost, type RelayHost } from '../../clientHosts'
import { diagnostic, readStatus } from '../../panel/HostActivity'
import { invoke } from '../../shell'
import { goalActions, type GoalOperation, type GoalScope, type ResumeDraft } from './GoalAction'

type Child = { ref: string; title: string; status: string; waitingOn?: string[] }
export type Family = { parent: string; ready: Child[]; blocked: Child[]; warnings: string[] }
export type GoalFacts = {
  valid: boolean
  problems: string[]
  parent?: Family
  children?: Family
  sessions: { id: string; host: RelayHost; updated: number }[]
  unavailable?: string
  block?: string
}
export type GoalPlan = {
  files: string[]
  tests: string[]
  read: string[]
  verify: string
  assertion?: string
  repairs: number
  commit: boolean
  finish: boolean
  archive: boolean
}
export type GoalPreview = {
  stamp: string
  actionBlock?: string
  branch: string
  grants: string[]
  rounds: number
  writable: string[]
  tests: string[]
  context: string[]
  materials: string[]
  criteria: number
  deliverables: Record<string, string[]>
  next: string
  step: string
  endpoint: string
  hasAssertion: boolean
}
const recoveryHints = [
  'inspect',
  'reconcile',
  'recheck',
  'retry-checks',
  'add-assertion',
  'extend-rounds',
  'resume',
] as const
export type GoalStatus = {
  stamp: string
  actionBlock?: string
  stopBlock?: string
  reason: 'idle' | 'active' | 'done' | 'changed' | 'revoked'
  next?: string
  step?: string
  pending?: string
  round?: number
  rounds?: number
  completed?: string
  verdict?: 'red' | 'green'
  skipped?: 'unchanged'
  recovery?: (typeof recoveryHints)[number]
  rechecked?: boolean
  missingChecks?: string[]
  requiredFlags?: string[]
  incompatible?: boolean
}

type ActionReply = { message: string; command?: string; canCopy?: boolean }
export type GoalView = {
  facts?: GoalFacts
  session?: string
  pending?: 'facts' | 'status' | 'preview'
  error?: string
  status?: GoalStatus
  preview?: GoalPreview
  draft?: ResumeDraft
  sending?: GoalOperation
  handoff?: ActionReply & { op: 'open' | 'copy' }
  notice?: string
}

const text = (v: unknown) => typeof v === 'string' && !!v.trim()
const list = (v: unknown) => Array.isArray(v) && v.every(text)
const count = (v: number) => Number.isSafeInteger(v) && v >= 0

function family(f?: Family) {
  if (f === undefined) return true
  const child = (item: Child) =>
    item &&
    text(item.ref) &&
    typeof item.title === 'string' &&
    text(item.status) &&
    (item.waitingOn === undefined || list(item.waitingOn))
  return (
    f &&
    text(f.parent) &&
    list(f.warnings) &&
    Array.isArray(f.ready) &&
    f.ready.every(child) &&
    Array.isArray(f.blocked) &&
    f.blocked.every(child)
  )
}

function validFacts(f: GoalFacts) {
  return (
    f &&
    typeof f.valid === 'boolean' &&
    list(f.problems) &&
    family(f.parent) &&
    family(f.children) &&
    (f.unavailable === undefined || text(f.unavailable)) &&
    (f.block === undefined || text(f.block)) &&
    Array.isArray(f.sessions) &&
    f.sessions.every(
      (s) =>
        s &&
        text(s.id) &&
        isRelayHost(s.host) &&
        count(s.updated) &&
        Number.isFinite(new Date(s.updated).getTime()),
    ) &&
    new Set(f.sessions.map((s) => s.id)).size === f.sessions.length
  )
}

function validPreview(p: GoalPreview) {
  return (
    p &&
    (p.actionBlock === undefined || text(p.actionBlock)) &&
    [p.stamp, p.branch, p.next, p.step, p.endpoint].every(text) &&
    [p.grants, p.writable, p.tests, p.context, p.materials].every(list) &&
    p.grants.includes(p.endpoint) &&
    p.grants.includes(p.next) &&
    count(p.rounds) &&
    p.rounds > 0 &&
    count(p.criteria) &&
    typeof p.hasAssertion === 'boolean' &&
    p.deliverables &&
    typeof p.deliverables === 'object' &&
    !Array.isArray(p.deliverables) &&
    Object.entries(p.deliverables).every(
      ([id, paths]) => /^AC[1-9]\d*$/.test(id) && Number(id.slice(2)) <= p.criteria && list(paths),
    )
  )
}

function validStatus(s: GoalStatus) {
  return (
    s &&
    (s.actionBlock === undefined || text(s.actionBlock)) &&
    (s.stopBlock === undefined || text(s.stopBlock)) &&
    text(s.stamp) &&
    ['idle', 'active', 'done', 'changed', 'revoked'].includes(s.reason) &&
    (s.reason === 'active'
      ? s.recovery !== undefined &&
        recoveryHints.includes(s.recovery) &&
        text(s.next) &&
        text(s.step)
      : s.recovery === undefined) &&
    (!s.pending || (s.reason !== 'idle' && s.reason !== 'done')) &&
    (!s.completed || (!s.pending && (s.reason === 'active' || s.reason === 'done'))) &&
    (!s.verdict || s.completed === 'review') &&
    [s.next, s.step, s.pending, s.completed].every((v) => v === undefined || text(v)) &&
    [s.round, s.rounds].every((v) => v === undefined || (count(v) && v <= 50)) &&
    [s.rechecked, s.incompatible].every((v) => v === undefined || typeof v === 'boolean') &&
    [s.missingChecks, s.requiredFlags].every((v) => v === undefined || list(v)) &&
    (s.verdict === undefined || s.verdict === 'red' || s.verdict === 'green') &&
    (s.skipped === undefined || (s.skipped === 'unchanged' && s.completed === 'commit'))
  )
}

type Target = { root: string; task: string; generation: string }

// One dialog owns one task generation. Only an explicit click can invoke the CLI.
// The lightweight current check can withdraw a result, never refresh or authorize it.
export function createGoalQuery(target: Target, publish: (view?: GoalView) => void) {
  let view: GoalView | undefined
  let version = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let expiry: ReturnType<typeof setTimeout> | undefined
  function stop() {
    clearTimeout(timer)
    clearTimeout(expiry)
    version++
  }
  function change(next?: GoalView) {
    stop()
    view = next
    publish(next)
    return version
  }
  function expire() {
    if (view) change({ error: '任务或会话信息已过期，请刷新后重新选择。刷新将作废待用命令。' })
  }
  function observe() {
    function visibility() {
      if (document.hidden) expire()
    }
    document.addEventListener('visibilitychange', visibility)
    return () => {
      document.removeEventListener('visibilitychange', visibility)
      stop()
      view = undefined
    }
  }
  function watch(ticket: number, session: string) {
    timer = setTimeout(async () => {
      if (ticket !== version || document.hidden) return
      const current = await readStatus(
        invoke('studio_goal', { ...target, op: 'current', session }),
      ).catch(() => false)
      if (ticket !== version) return
      if (current !== true || document.hidden) expire()
      else if (view?.preview || view?.status) watch(ticket, session)
    }, 5000)
  }
  async function read<T>(args: Record<string, unknown>, valid: (data: T) => boolean) {
    const data = await invoke<T>('studio_goal', { ...target, ...args })
    if (!valid(data)) throw Error('返回的任务或 Goal 信息无效，请刷新后重试。')
    return data
  }
  async function request(op: NonNullable<GoalView['pending']>, plan?: GoalPlan) {
    if (view?.sending || document.hidden || !target.root || !target.task || !target.generation)
      return
    const { facts, session } = view ?? {}
    if (
      op !== 'facts' &&
      (!session || !facts || facts.unavailable || (op === 'preview' && facts.block))
    )
      return
    const base = op === 'facts' ? {} : { facts, session }
    const ticket = change({ ...base, pending: op })
    try {
      const data =
        op === 'facts'
          ? { facts: await read({ op }, validFacts) }
          : op === 'status'
            ? { status: await read({ op, session }, validStatus) }
            : { preview: await read({ op, session, plan }, validPreview) }
      if (ticket !== version || document.hidden) return
      const next = change({ ...base, ...data })
      if (op !== 'facts' && session) watch(next, session)
    } catch (error) {
      if (ticket !== version || document.hidden) return
      const next = change({ ...base, error: diagnostic(error) || '查询失败，请刷新后重试。' })
      // Keep editable inputs after a bad plan, but discard a stale selection.
      if (op !== 'facts' && session) watch(next, session)
    }
  }
  // Editing invalidates the displayed snapshot immediately. Switching to
  // Terminal, closing the dialog and late replies must not revoke a handoff.
  function discard(next: GoalView) {
    const session = view?.session
    const stamp = (view?.preview ?? view?.status)?.stamp
    const ticket = change(next)
    if (!session || !stamp) return
    void invoke<boolean>('studio_goal_release', { ...target, session, stamp })
      .catch(() => false)
      .then((released) => {
        if (released !== true && ticket === version)
          change({
            ...next,
            notice: undefined,
            error: '无法核实旧命令是否已失效，请勿使用，并重新查询。',
          })
      })
  }
  async function act(from: GoalView, op: GoalOperation, scope: GoalScope) {
    if (from !== view || document.hidden) return
    const { session, facts, preview, status } = from
    const stamp = (preview ?? status)?.stamp
    const actions = goalActions(from, scope)
    if (!session || !stamp || !actions[op]) return
    const ticket = change({ ...from, sending: op, handoff: undefined })
    try {
      const reply = await invoke<ActionReply>('studio_goal_action', {
        ...target,
        session,
        stamp,
        op,
        ...(op !== 'cancel' && status ? { resume: actions.resume } : {}),
      })
      if (ticket !== version || document.hidden) return
      if (
        !reply ||
        !text(reply.message) ||
        (op === 'copy'
          ? !text(reply.command) || /[\r\n\0]/.test(reply.command!)
          : reply.command !== undefined) ||
        (reply.canCopy !== undefined && (op !== 'open' || reply.canCopy !== true))
      )
        throw Error('交接结果无法核实，请查询状态，勿重复操作。')
      const message = diagnostic(reply.message)
      if (op === 'cancel') {
        change({ facts, session, notice: message })
        return
      }
      const command = reply.command && !(await copyText(reply.command)) ? reply.command : undefined
      if (ticket !== version || document.hidden) return
      const next = change({ ...from, handoff: { op, message, command, canCopy: reply.canCopy } })
      watch(next, session)
      expiry = setTimeout(
        () => {
          if (next === version)
            change({ facts, session, error: '交接已过期，请查询状态后再操作。' })
        },
        5 * 60 * 1000,
      )
    } catch (error) {
      if (ticket !== version || document.hidden) return
      change({
        facts,
        session,
        error: diagnostic(error) || '交接结果未知，请查询状态，勿重复操作。',
      })
    }
  }
  return {
    refresh: () => request('facts'),
    status: () => request('status'),
    preview: (plan: GoalPlan) => request('preview', plan),
    select(session?: string) {
      const facts = view?.facts
      if (facts && !view?.sending)
        discard({ facts, session: facts.sessions.find((s) => s.id === session)?.id })
    },
    edit() {
      if (
        view?.session &&
        !view.sending &&
        (view.pending || view.status || view.preview || view.error || view.notice)
      )
        discard({ facts: view.facts, session: view.session })
    },
    editResume(fields: ResumeDraft) {
      if (!view?.status || view.sending) return
      if (view.handoff && !view.handoff.canCopy) {
        discard({
          facts: view.facts,
          session: view.session,
          notice: '恢复参数已变更，请重新查询状态后填写。',
        })
        return
      }
      view = { ...view, draft: { ...view.draft, ...fields } }
      publish(view)
    },
    act,
    close() {
      if (!view?.sending) change()
    },
    expire,
    observe,
  }
}

export type GoalQuery = ReturnType<typeof createGoalQuery>
