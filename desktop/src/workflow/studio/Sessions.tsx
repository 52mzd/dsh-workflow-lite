import { useEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowUpRight,
  Check,
  Copy,
  CornerDownLeft,
  FolderOpen,
  Link2,
  History,
  MessageCirclePlus,
  RefreshCw,
  Search,
  Workflow,
  X,
} from 'lucide-react'
import {
  isRelayHost,
  isWorkflowHost,
  names,
  relayHosts,
  roleNames,
  timeText,
  type RelayHost,
  type Role,
} from '../../model'
import { clientSessions } from '../../sessions'
import { TextArea } from '../motion'
import { ClientMark } from './ClientMark'
import {
  useBoundSessions,
  type Bound,
  type Continue,
  type Resume,
  type SessionRun,
} from './execution'
import { canManage, sessionKey } from './ManagedPlan'
import { canLink, currentLink, type TaskRow } from './model'
import { copyText } from '../../../../src/client/ui/kit/clipboard'
import library from './Library.module.css'
import css from './Sessions.module.css'

export interface Thread {
  title: string
  task?: string
  generation?: string
  taskTitle?: string
  taskRef?: string
  host: RelayHost
  session: string
  from: Resume
  updated?: number
  endedAt?: number
  unavailable?: string
}

export function sessionTitle(flow: string, index: number, name: string, role?: Role) {
  const stage = name && name !== flow ? ' ' + name : ''
  const label = role && roleNames[role]
  return [flow, '第 ' + (index + 1) + ' 步' + stage, label && !name.includes(label) && label]
    .filter(Boolean)
    .join(' · ')
}

export function threads(runs: SessionRun[], bound: Bound[], tasks?: TaskRow[]): Thread[] {
  const current = new Map(tasks?.filter(canLink).map((t) => [t.id, t]))
  const external = new Map(
    bound
      .filter((s) => isRelayHost(s.host) && s.session && s.task && s.generation)
      .map((s) => [sessionKey(s), s]),
  )
  const rows: Thread[] = []
  for (const item of clientSessions(runs, 'client')) {
    const { run, index, session, host } = item
    const key = sessionKey(item)
    const binding = external.get(key)
    const task = run.plan.task ?? undefined
    // The two indexes can finish either side of a rebind. A past report
    // must never claim the destination of a different task or generation.
    if (binding && (binding.task !== task || binding.generation !== run.generation)) continue
    const step = run.plan.stages[index]
    rows.push({
      host,
      session,
      title: sessionTitle(run.plan.name, index, step.title, step.role),
      task,
      generation: run.generation,
      updated: run.updated,
      endedAt: run.endedAt?.[index],
      unavailable: binding?.unavailable,
      from: { report: run.id, stage: index },
    })
    external.delete(key)
  }
  for (const s of external.values()) rows.push({ ...s, from: { external: s } })
  for (const row of rows) {
    if (!row.task || !tasks) continue
    const task = current.get(row.task)
    if (task && task.generation === row.generation) {
      row.taskTitle = task.title
      row.taskRef = task.ref
    } else row.unavailable ||= '任务已变更或结束，请刷新后重新选择。'
  }
  return rows
}

type ClientFilter = RelayHost | 'all'

export function filterThreads(rows: Thread[], query: string, filter: ClientFilter) {
  const terms = query.toLowerCase().trim().split(/\s+/)
  const matching = query.trim()
    ? rows.filter(({ title, host, task, taskTitle, session }) => {
        const text = [title, host, task, taskTitle, session].join(' ').toLowerCase()
        return terms.every((term) => text.includes(term))
      })
    : rows
  const counts: Record<ClientFilter, number> = {
    all: matching.length,
    dsh: 0,
    codex: 0,
    opencode: 0,
    pi: 0,
  }
  for (const row of matching) counts[row.host]++
  return {
    counts,
    rows: filter === 'all' ? matching : matching.filter((s) => s.host === filter),
  }
}

function SessionArt() {
  return (
    <svg className={css.art} viewBox="0 0 105 86" aria-hidden="true">
      <path
        fill="var(--ribbon)"
        transform="rotate(8 67 32)"
        d="M51 6h31q19 0 19 19v33q0 3-3 2l-14-6H51q-19 0-19-19V25Q32 6 51 6Z"
      />
      <g transform="rotate(-6 39 54)">
        <path
          fill="var(--symbol-base)"
          stroke="var(--panel)"
          strokeWidth="3"
          d="M23 27h32q19 0 19 19v9q0 19-19 19H21L7 80q-3 1-3-2V46q0-19 19-19Z"
        />
        <circle cx="23" cy="52" r="4" fill="var(--symbol-detail)" />
        <circle cx="39" cy="52" r="4" fill="var(--brass)" />
        <circle cx="55" cy="52" r="4" fill="var(--symbol-detail)" />
      </g>
    </svg>
  )
}

export function SessionID({ id }: { id: string }) {
  const value = useRef<HTMLElement>(null)
  const [notice, setNotice] = useState('')
  useEffect(() => {
    if (!notice) return
    const timeout = window.setTimeout(() => setNotice(''), 2200)
    return () => window.clearTimeout(timeout)
  }, [notice])
  async function copy() {
    if (await copyText(id)) {
      setNotice('已复制')
      return
    }
    // Some WebViews deny clipboard access on the app's private scheme.
    const selection = window.getSelection()
    if (selection && value.current) {
      selection.selectAllChildren(value.current)
      setNotice('已选中，请手动复制')
    }
  }
  return (
    <div className={css.id}>
      <code ref={value} title={id}>
        {id}
      </code>
      <button title="复制会话 ID" aria-label="复制会话 ID" onClick={() => void copy()}>
        {notice === '已复制' ? <Check size={14} /> : <Copy size={13} />}
      </button>
      <span role="status">{notice}</span>
    </div>
  )
}

function taskLabel(s: Thread) {
  if (!s.task) return '未关联 SpecRune 任务'
  return s.taskTitle && s.taskTitle !== s.title
    ? s.taskTitle + ' · ' + s.task
    : 'SpecRune · ' + s.task
}

function sessionTime(s: Thread) {
  if (s.endedAt) return '步骤结束 ' + timeText(s.endedAt)
  if (!s.updated) return ''
  return ('external' in s.from ? '最近活动 ' : '运行更新 ') + timeText(s.updated)
}

export function Compose({
  thread,
  resume,
  close,
  blocked,
}: {
  thread: Thread
  resume: Continue
  close(): void
  blocked?: string
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const prompt = useRef<HTMLTextAreaElement>(null)
  const [text, edit] = useState('')
  const [sending, setSending] = useState(false)
  const [error, fail] = useState('')
  useEffect(() => {
    const el = dialog.current!
    el.showModal()
    prompt.current?.focus()
    return () => el.close()
  }, [])
  const reason = thread.unavailable || blocked
  async function send() {
    if (reason || sending || !text.trim()) return
    setSending(true)
    fail('')
    try {
      await resume(thread.from, text.trim())
      close()
    } catch (error) {
      fail(String(error))
      setSending(false)
    }
  }
  const external = 'external' in thread.from
  return (
    <dialog
      ref={dialog}
      className={css.dialog}
      aria-labelledby="continue-title"
      onCancel={(e) => {
        e.preventDefault()
        if (!sending) close()
      }}
    >
      <header>
        <h2 id="continue-title">{external ? '接管已有会话' : '继续会话'}</h2>
        <button aria-label="关闭" disabled={sending} onClick={close}>
          <X size={16} />
        </button>
      </header>
      <div className={css.summary}>
        <ClientMark host={thread.host} size={40} />
        <div className={css.description}>
          <strong>
            {names[thread.host]} · {thread.title}
          </strong>
          <span className={css.context}>{taskLabel(thread)}</span>
          <span className={css.context}>
            {external ? '外部绑定' : '本机运行'}
            {thread.updated || thread.endedAt ? ' · ' + sessionTime(thread) : ''}
          </span>
          <SessionID id={thread.session} />
        </div>
      </div>
      <p id="continue-note">
        {external
          ? '请先在原客户端结束当前轮次。将使用当前 ' +
            names[thread.host] +
            ' 的模型设置，向原会话追加一轮。原客户端的审批仍需在原处处理。'
          : '沿用原步骤的模型设置，只在这个会话追加一轮，不会重新执行后续步骤。'}
        {thread.host === 'codex' &&
          '如能连接原会话的共享服务，将沿用原会话权限。请勿在两端同时发送。'}
        {!isWorkflowHost(thread.host) && '不会启动会话托管。请勿在两端同时发送。'}
      </p>
      <TextArea
        aria-label="本轮指令"
        aria-describedby="continue-note"
        ref={prompt}
        value={text}
        placeholder="希望这个会话继续做什么？"
        onChange={(e) => edit(e.currentTarget.value)}
        disabled={sending}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.nativeEvent.isComposing) {
            e.preventDefault()
            void send()
          }
        }}
      />
      {(reason || error) && <p role="alert">{reason || error}</p>}
      <footer>
        <button disabled={sending} onClick={close}>
          取消
        </button>
        <button
          className={css.primary}
          aria-keyshortcuts="Meta+Enter Control+Enter"
          disabled={!!reason || sending || !text.trim()}
          onClick={() => void send()}
        >
          {sending ? '等待确认…' : '发送到原会话'} <CornerDownLeft size={13} />
        </button>
      </footer>
    </dialog>
  )
}
type Props = {
  root: string
  runs: SessionRun[]
  tasks?: TaskRow[]
  taskFilter?: TaskRow
  manage?(task: TaskRow, origin: Thread): void
  openTask?(ref: string): void
  clearTaskFilter?(): void
  refreshSessions?(): void
  loading?: boolean
  error?: string
  busy: boolean
  resume: Continue
  openRun(id: string, stage: number): void
  choose(): void
}

export function sameDestination(a: Thread, b: Thread) {
  if (sessionKey(a) !== sessionKey(b) || a.task !== b.task || a.generation !== b.generation)
    return false
  if ('external' in a.from) return 'external' in b.from
  return 'report' in b.from && a.from.report === b.from.report && a.from.stage === b.from.stage
}

export function Sessions({
  root,
  runs,
  tasks,
  busy,
  resume,
  openRun,
  choose,
  taskFilter,
  manage,
  openTask,
  clearTaskFilter,
  refreshSessions,
  loading: localLoading,
  error: localError,
}: Props) {
  const [query, search] = useState('')
  const [filter, pick] = useState<ClientFilter>('all')
  const [selection, select] = useState<Thread>()
  const { bound, checking, externalError, refresh } = useBoundSessions(root, busy, refreshSessions)
  const managedTasks = tasks?.filter(canManage)
  const all = useMemo(() => threads(runs, bound, tasks), [runs, bound, tasks])
  const scoped = taskFilter
    ? all.filter((row) => row.task === taskFilter.id && row.generation === taskFilter.generation)
    : all
  const { rows, counts } = filterThreads(scoped, query, filter)
  const filtered = !!query.trim() || filter !== 'all' || !!taskFilter
  const loading = checking || localLoading
  const error = [
    localError && '无法读取本机运行记录。' + localError,
    externalError && '无法核对外部绑定。' + externalError,
  ]
    .filter(Boolean)
    .join(' ')
  const active = selection && all.find((row) => sameDestination(row, selection))
  const blocked = busy ? '当前执行结束后可继续或接管会话。' : loading ? '正在核对会话…' : ''
  const filterTitle = taskFilter && currentLink(tasks ?? [], taskFilter)?.title
  return (
    <>
      <section className={library.page} aria-label="客户端会话" aria-busy={loading}>
        <div className={library.bar}>
          <div
            className={library.segment + ' ' + css.filters}
            role="group"
            aria-label="按客户端筛选"
          >
            {(['all', ...relayHosts] as const).map((key) => (
              <button key={key} aria-pressed={filter === key} onClick={() => pick(key)}>
                {key === 'all' ? '全部' : names[key]}
                <span>{counts[key]}</span>
              </button>
            ))}
          </div>
          <label className={library.search}>
            <Search size={15} />
            <input
              type="search"
              aria-label="搜索会话"
              placeholder="搜索任务、客户端或会话 ID"
              value={query}
              onChange={(e) => search(e.currentTarget.value)}
            />
          </label>
          <button
            disabled={loading || !root}
            className={library.live}
            onClick={() => refresh((n) => n + 1)}
          >
            <RefreshCw size={14} />
            刷新
          </button>
        </div>
        {taskFilter && (
          <div className={library.notice}>
            <span className={library.path}>
              {filterTitle ? '任务 · ' + filterTitle : '任务已变更或结束'} · {taskFilter.id}
            </span>
            <button onClick={clearTaskFilter}>查看全部会话</button>
          </div>
        )}
        {busy && (
          <div className={library.notice} role="status">
            {blocked}
          </div>
        )}
        {error && (
          <div className={library.notice} role="alert">
            <span className={library.danger}>{error}</span>
          </div>
        )}
        {rows.length === 0 ? (
          <div className={library.empty}>
            <SessionArt />
            <strong>
              {!root
                ? '先选择工作区'
                : loading
                  ? '正在核对会话…'
                  : error
                    ? '会话列表不完整，请重试'
                    : filtered
                      ? '没有匹配的会话'
                      : '还没有可继续的会话'}
            </strong>
            {!root ? (
              <button onClick={choose} className={library.primary}>
                <FolderOpen size={15} />
                打开工作区
              </button>
            ) : (
              !loading &&
              (error ? (
                <button onClick={() => refresh((n) => n + 1)}>重试</button>
              ) : filtered ? (
                <button
                  onClick={() => {
                    search('')
                    pick('all')
                    clearTaskFilter?.()
                  }}
                >
                  清除筛选
                </button>
              ) : (
                <p>
                  可继续已运行的接力步骤，或接管已绑定本项目 SpecRune
                  任务的会话。监控发现的未绑定对话仅供查看。
                </p>
              ))
            )}
          </div>
        ) : (
          <div className={css.list}>
            {[false, true].map((external) => (
              <SessionGroup
                key={String(external)}
                external={external}
                rows={rows.filter((s) => 'external' in s.from === external)}
                openRun={openRun}
                openTask={openTask}
                tasks={managedTasks}
                manage={manage}
                select={select}
                busy={!!blocked}
              />
            ))}
          </div>
        )}
      </section>
      {selection && (
        <Compose
          thread={selection}
          resume={resume}
          blocked={blocked || (active ? active.unavailable : '会话归属已变更，请重新选择。')}
          close={() => select(undefined)}
        />
      )}
    </>
  )
}

type GroupProps = Pick<Props, 'busy' | 'openRun' | 'openTask' | 'manage' | 'tasks'> & {
  rows: Thread[]
  external: boolean
  select(thread: Thread): void
}

function SessionGroup({
  rows,
  external,
  openRun,
  openTask,
  select,
  busy,
  tasks,
  manage,
}: GroupProps) {
  if (rows.length === 0) return null
  return (
    <section className={css.group}>
      <h2>
        {external ? <Link2 size={16} /> : <History size={16} />}
        {external ? '已绑定的外部会话' : '最近执行'} <span>{rows.length}</span>
        <small>{external ? '使用当前客户端设置' : '本机运行 · 沿用原步骤模型设置'}</small>
      </h2>
      <ul>
        {rows.map((s) => {
          const { from, session, host, taskRef } = s
          const label = taskLabel(s)
          const task = tasks?.find((t) => t.id === s.task && t.generation === s.generation)
          return (
            <li className={css.row} key={sessionKey(s)}>
              <ClientMark host={host} size={40} />
              <div className={css.description}>
                <strong title={s.title}>{s.title}</strong>
                {openTask && taskRef ? (
                  <button
                    className={css.task}
                    title={'查看任务 · ' + label}
                    onClick={() => openTask(taskRef)}
                  >
                    <span>{label}</span>
                    <ArrowUpRight size={12} />
                  </button>
                ) : (
                  <span className={css.context} title={label}>
                    {label}
                  </span>
                )}
                <div className={css.meta}>
                  <span>{names[host]}</span>
                  <SessionID id={session} />
                </div>
                {s.unavailable && <span className={css.reason}>{s.unavailable}</span>}
              </div>
              {!!(s.updated || s.endedAt) && <time>{sessionTime(s)}</time>}
              {'report' in from && (
                <button onClick={() => openRun(from.report, from.stage)}>
                  查看记录 <ArrowUpRight size={13} />
                </button>
              )}
              {task && manage && isWorkflowHost(host) && !s.unavailable && (
                <button
                  disabled={busy}
                  onClick={() => manage(task, s)}
                  title="将当前任务交给桌面应用实现、审查，再回到本会话验收"
                >
                  <Workflow size={14} />
                  会话托管
                </button>
              )}
              <button
                className={css.start}
                disabled={busy || !!s.unavailable}
                title={s.unavailable}
                onClick={() => select(s)}
              >
                <MessageCirclePlus size={14} />
                {s.unavailable ? '暂不可用' : external ? '接管会话' : '继续会话'}
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
