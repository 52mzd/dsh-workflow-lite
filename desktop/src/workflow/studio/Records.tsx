import { Fragment, memo, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import {
  Activity,
  ArrowDown,
  ArrowUpRight,
  Check,
  ChevronDown,
  CircleAlert,
  CircleCheck,
  CirclePause,
  Clock3,
  FolderOpen,
  History,
  MessageCirclePlus,
  Search,
  ShieldQuestion,
  Square,
  WrapText,
} from 'lucide-react'
import { clientName, isRelayHost, roleNames } from '../../model'
import { ClientMark } from './ClientMark'
import { Compose, sameDestination, SessionID, sessionTitle, type Thread } from './Sessions'
import { Decision } from './Decisions'
import { ManagedControls } from './ManagedControls'
import { runWaiting, waitingLabel, type LiveRun, type Continue, type SessionRun } from './execution'
import { canLink, type TaskRow } from './model'
import { invoke } from '../../shell'
import { useRunHistory, type Entry, type RecordTarget } from './history'
import css from './Records.module.css'

type Props = {
  root: string
  run?: LiveRun
  runs?: SessionRun[]
  tasks?: TaskRow[]
  loading?: boolean
  requested?: RecordTarget
  resume?: Continue
  refresh?(): Promise<void>
  openInstance(id: string): void
  openTask?(ref: string): void
  notify(message: string): void
}

const labels: Record<string, string> = {
  done: '已完成',
  cancelled: '已取消',
  pending: '未执行',
  running: '执行中',
  waiting: '等待确认',
  finished: '已结束',
  failed: '执行失败',
  interrupted: '已中断',
  stopped: '已停止',
}
const clock = new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit' })
const date = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium' })
const fullStamp = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'medium' })

export function recordClients(entry: Entry) {
  const clients = entry.hosts?.length ? entry.hosts : [entry.host]
  return clients.map(clientName).filter(Boolean).join(' · ') || '未知客户端'
}

const stateIcons: Record<string, typeof Activity> = {
  done: CircleCheck,
  finished: CircleCheck,
  running: Activity,
  failed: CircleAlert,
  interrupted: CircleAlert,
  stopped: CirclePause,
  waiting: ShieldQuestion,
}

function Status({ value, label }: { value: string; label?: string }) {
  const Icon = stateIcons[value] ?? Clock3
  return (
    <span className={css.state} data-state={value}>
      <Icon size={13} aria-hidden />
      {label || labels[value] || value}
    </span>
  )
}

function Empty({ workspace }: { workspace: boolean }) {
  const Icon = workspace ? History : FolderOpen
  return (
    <div className={css.empty}>
      <svg className={css.art} viewBox="0 0 108 98" aria-hidden="true">
        <rect
          x="14"
          y="12"
          width="62"
          height="73"
          rx="11"
          transform="rotate(-13 45 46)"
          fill="var(--ribbon)"
        />
        <g transform="rotate(7 59 46)">
          <rect
            x="28"
            y="7"
            width="62"
            height="78"
            rx="11"
            fill="var(--symbol-base)"
            stroke="var(--panel)"
            strokeWidth="3"
          />
          <path fill="var(--brass)" d="M67 8h11v19l-5.5-4-5.5 4Z" />
          <path
            fill="var(--symbol-detail)"
            d="M40 27h20l-3 4H40Zm0 11h37l-3 4H40Zm0 11h27l-3 4H40Z"
          />
        </g>
        <circle cx="84" cy="73" r="21" fill="var(--ribbon)" stroke="var(--panel)" strokeWidth="3" />
        <Icon x={72} y={61} size={24} color="var(--symbol-detail)" />
      </svg>
      <h2>{workspace ? '还没有运行记录' : '请先打开工作区'}</h2>
      <p>
        {workspace
          ? '在画布中执行工作流后，可在这里查看客户端输出。'
          : '在侧栏选择项目，查看该项目的运行记录。'}
      </p>
    </div>
  )
}

export function Records(props: Props) {
  return props.root ? <HistoryBrowser key={props.root} {...props} /> : <Empty workspace={false} />
}

// The stream can refresh several times per second. Keep date grouping and
// the history list independent of the output currently being read.
const HistoryRows = memo(function HistoryRows({
  rows,
  selected,
  select,
}: {
  rows: Entry[]
  selected?: string
  select(id: string): void
}) {
  const active = useRef<HTMLButtonElement>(null)
  useLayoutEffect(() => {
    active.current?.scrollIntoView({ block: 'nearest' })
  }, [selected])
  const now = new Date()
  const today = date.format(now)
  const yesterday = date.format(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1))
  let lastDay = ''
  return (
    <div
      className={css.rows}
      onKeyDown={(event) => {
        if (event.altKey || event.ctrlKey || event.metaKey) return
        const buttons = event.currentTarget.querySelectorAll('button')
        const i = rows.findIndex((entry) => entry.id === selected)
        const next = { ArrowUp: i - 1, ArrowDown: i + 1, Home: 0, End: rows.length - 1 }[event.key]
        if (next == null) return
        event.preventDefault()
        if (!rows[next]) return
        select(rows[next].id)
        buttons[next].focus()
      }}
    >
      {rows.map((entry, index) => {
        const day = date.format(entry.started)
        const group = day !== lastDay
        lastDay = day
        const current = entry.id === selected
        return (
          <Fragment key={entry.id}>
            {group && <h3>{day === today ? '今天' : day === yesterday ? '昨天' : day}</h3>}
            <button
              ref={current ? active : undefined}
              className={css.item}
              aria-current={current}
              tabIndex={current || (!selected && index === 0) ? 0 : -1}
              onClick={() => select(entry.id)}
            >
              <strong title={entry.name}>{entry.name}</strong>
              <time title={fullStamp.format(entry.started)}>{clock.format(entry.started)}</time>
              <span className={css.summary}>
                <Status value={entry.status} label={entry.waiting} />
                <small>{recordClients(entry)}</small>
              </span>
              {entry.managed && (
                <span className={css.managedRow}>
                  {['托管', entry.round ? '第 ' + entry.round + ' 轮' : '', entry.phase]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              )}
            </button>
          </Fragment>
        )
      })}
    </div>
  )
})

function HistoryBrowser(props: Props) {
  const { root, run, requested } = props
  const { entries, error, retry } = useRunHistory(root, run)
  const [selection, select] = useState<string | undefined>(requested?.report)
  useEffect(() => {
    select(requested?.report)
    search('')
  }, [requested, run?.id])
  const [query, search] = useState('')
  const filter = query.toLowerCase().trim()
  const activeHost =
    run?.state === 'running' || run?.state === 'waiting'
      ? run.steps?.[run.index ?? 0]?.host
      : undefined
  const waiting = runWaiting(run)
  const visible = useMemo(() => {
    // History identifies the client that started the run. During a handoff,
    // the active step can belong to a different client.
    const rows =
      entries?.map((entry) =>
        run?.id === entry.id
          ? {
              ...entry,
              status: run.state,
              managed: run.managed,
              phase: run.phase,
              round: run.round,
              host: activeHost ?? entry.host,
              hosts: activeHost ? [activeHost] : entry.hosts,
              waiting,
            }
          : entry,
      ) ?? []
    if (!filter) return rows
    return rows.filter((entry) =>
      [
        entry.name,
        recordClients(entry),
        entry.waiting,
        labels[entry.status],
        entry.model,
        (entry.managed && '托管') || '',
        entry.phase,
      ].some((value) => value?.toLowerCase().includes(filter)),
    )
  }, [
    entries,
    filter,
    run?.id,
    run?.state,
    run?.phase,
    run?.round,
    run?.managed,
    activeHost,
    waiting,
  ])
  if (error)
    return (
      <div className={css.empty} role="alert">
        <h2>无法读取运行记录</h2>
        <p>{error}</p>
        <button className={css.action} onClick={retry}>
          重试
        </button>
      </div>
    )
  if (!entries)
    return (
      <div className={css.empty} role="status">
        正在读取运行记录…
      </div>
    )
  if (!entries.length) return <Empty workspace />
  const match = visible.find((entry) => entry.id === (selection ?? run?.id))
  // A report opened from a session can disappear between the two reads.
  // Never offer a different record's Continue button in its place.
  const missing = requested && selection === requested.report && !filter && !match
  const selected = missing ? undefined : (match ?? visible[0])
  return (
    <div className={css.browser}>
      <aside className={css.list} aria-label="运行记录">
        <label className={css.search}>
          <Search size={15} />
          <input
            type="search"
            aria-label="搜索运行记录"
            placeholder="搜索运行记录"
            value={query}
            onChange={(e) => search(e.currentTarget.value)}
          />
        </label>
        {run && waiting && selected?.id !== run.id && (
          <button
            className={css.jump}
            onClick={() => {
              search('')
              select(run.id)
            }}
          >
            {waiting} <ArrowUpRight size={14} />
          </button>
        )}
        <HistoryRows rows={visible} selected={selected?.id} select={select} />
      </aside>
      {missing ? (
        <div className={css.empty} role="status">
          <h2>原运行记录已不存在</h2>
          <p>请选择其他记录，或返回客户端会话刷新。</p>
        </div>
      ) : selected ? (
        <RecordReader key={selected.id} entry={selected} {...props} />
      ) : (
        <div className={css.empty}>
          <h2>没有匹配的记录</h2>
          <p>试试工作流名称、客户端或执行状态。</p>
        </div>
      )}
    </div>
  )
}

// Completed runs can still be served from memory. Match their unfiltered step
// IDs against the verified index. Older reports carry per-step checks instead,
// including reports outside the recent-session limit.
function recordedSession(
  entry: Entry,
  data: LiveRun | undefined,
  index: number,
  { run, runs, tasks, loading }: Pick<Props, 'run' | 'runs' | 'tasks' | 'loading'>,
): Thread | undefined {
  const step = data?.steps?.[index]
  if (!data || !step?.session) return
  const inMemory = run?.id === entry.id
  const report = inMemory ? runs?.find((r) => r.id === entry.id) : undefined
  const generation = data.generation ?? report?.generation
  const task =
    data.task && generation
      ? tasks?.find((t) => t.id === data.task && t.generation === generation)
      : undefined
  const host = step.host ?? entry.host
  if (!isRelayHost(host)) return
  let unavailable = step.unavailable
  if (!unavailable) {
    if (run?.state === 'running' || run?.state === 'waiting')
      unavailable = '当前执行结束后可继续其他会话。'
    else if (inMemory && loading) unavailable = '正在核对会话…'
    else if (data.task && tasks && generation && (!task || !canLink(task)))
      unavailable = '关联任务已变更或结束。'
    else if (
      inMemory &&
      runs &&
      (report?.outputs[index]?.session !== step.session ||
        report.plan.stages[index]?.host !== host ||
        report.plan.task !== (data.task ?? null) ||
        report.generation !== generation)
    )
      unavailable = '无法核实该步骤的会话归属，请在客户端会话中刷新。'
  }
  return {
    title: sessionTitle(entry.name, index, step.name, step.role),
    task: data.task,
    taskTitle: task?.title,
    generation,
    host,
    session: step.session,
    updated: entry.updated,
    endedAt: step.endedAt,
    from: { report: entry.id, stage: index },
    unavailable,
  }
}

export function RecordReader({
  root,
  run,
  runs,
  tasks,
  loading,
  openInstance,
  openTask,
  notify,
  entry,
  requested,
  resume,
  refresh,
}: Props & { entry: Entry }) {
  const [content, read] = useState<LiveRun>()
  const [error, fail] = useState('')
  const [stopping, stop] = useState(false)
  const [composing, compose] = useState<Thread>()
  const [chosen, choose] = useState<number | undefined>(() =>
    requested?.report === entry.id ? requested.stage : undefined,
  )
  const track = useRef<HTMLElement>(null)
  const { id, instance } = entry
  const current = run?.id === id ? run : undefined
  const inMemory = !!current
  const status = current?.state ?? entry.status
  const live = current && (status === 'running' || status === 'waiting')
  const data = current ?? content
  const task = data?.generation
    ? tasks?.find((row) => row.id === data.task && row.generation === data.generation)
    : undefined
  const steps = data?.steps
  const index = chosen ?? data?.index ?? 0
  const step = steps?.[index]
  const text = step?.host ? (step.output ?? '') : data?.output
  const failure =
    error || (current ? current.failure : [entry.error, data?.failure].filter(Boolean).join('\n'))
  const question = current?.question
  const lastQuestion = useRef(question?.id)
  const host = step?.host ?? entry.host
  const currentStep = current?.index ?? 0
  const destination = recordedSession(entry, data, index, { run, runs, tasks, loading })
  const taskTitle = task?.title ?? destination?.taskTitle
  const reason = destination?.unavailable
  const resumable = destination && !reason && resume
  useEffect(() => {
    choose(requested?.report === id ? requested.stage : undefined)
  }, [requested, id])
  useLayoutEffect(() => {
    track.current?.children[index]?.scrollIntoView({ inline: 'nearest', block: 'nearest' })
  }, [index, steps?.length])
  useEffect(() => {
    // Respect a deep link into an earlier step. Only a newly arrived
    // request should bring the live step back into view.
    if (question && lastQuestion.current !== question.id) choose(undefined)
    lastQuestion.current = question?.id
  }, [question?.id])
  useEffect(() => {
    if (inMemory) return
    let disposed = false
    invoke<LiveRun>('studio_history_detail', { root, id })
      .then((row) => {
        if (!disposed) read(row)
      })
      .catch((err) => {
        if (!disposed) fail(String(err))
      })
    return () => {
      disposed = true
    }
  }, [root, id, inMemory])
  async function cancel() {
    if (!live || stopping) return
    stop(true)
    try {
      await invoke('studio_stop', { id })
    } catch (err) {
      stop(false)
      notify(String(err))
    }
  }
  return (
    <article className={css.detail}>
      <div className={css.reader}>
        <header className={css.head}>
          <div className={css.identity}>
            <div className={css.title}>
              <h2 title={entry.name}>{entry.name}</h2>
              <Status value={status} label={runWaiting(current)} />
            </div>
            <div className={css.meta}>
              <time>{fullStamp.format(entry.started)}</time>
              {data?.task && (
                <span title={data.task}>
                  {taskTitle && taskTitle + ' · '}
                  {data.task}
                </span>
              )}
              {data?.instanceStatus && (
                <span>实例 · {labels[data.instanceStatus] ?? data.instanceStatus}</span>
              )}
              {steps && steps.length > 1 && (
                <span>
                  第 {index + 1} / {steps.length} 步
                </span>
              )}
            </div>
            {destination && (
              <div className={css.meta}>
                <SessionID key={destination.session} id={destination.session} />
              </div>
            )}
            {destination && !live && reason && (
              <div className={css.meta} role="status">
                {reason}
              </div>
            )}
          </div>
          {(instance || live || resumable || (task && openTask)) && (
            <div className={css.actions}>
              {task && openTask && (
                <button className={css.action} onClick={() => openTask(task.ref)}>
                  查看任务流
                  <ArrowUpRight size={14} />
                </button>
              )}
              {instance && (
                <button className={css.action} onClick={() => openInstance(instance)}>
                  查看实例
                  <ArrowUpRight size={14} />
                </button>
              )}
              {live && (
                <button className={css.stop} disabled={stopping} onClick={() => void cancel()}>
                  <Square size={10} fill="currentColor" />
                  {stopping ? '正在停止…' : current?.managed ? '立即停止' : '停止执行'}
                </button>
              )}
              {resumable && (
                <button className={css.resume} onClick={() => compose(destination)}>
                  <MessageCirclePlus size={15} />
                  继续会话
                </button>
              )}
            </div>
          )}
        </header>
        {(data?.managed || entry.managed) && (
          <ManagedControls
            {...{ root, id, stopping, refresh }}
            progress={data?.managed ? data : entry}
            live={!!live}
          />
        )}
        {steps && steps.length > 1 && (
          <nav ref={track} className={css.rail} aria-label="接力步骤">
            {steps.map((s, i) => (
              <button
                key={i}
                type="button"
                aria-current={i === index}
                data-status={
                  i === currentStep && question && question.kind !== 'handoff'
                    ? 'waiting'
                    : s.status
                }
                disabled={s.status === 'pending'}
                title={s.name}
                onClick={() => choose(i === data?.index ? undefined : i)}
              >
                <span className={css.marker}>
                  {s.status === 'finished' ? (
                    <Check size={13} strokeWidth={2.6} aria-hidden />
                  ) : (
                    i + 1
                  )}
                </span>
                <strong>{s.name}</strong>
                <small>
                  {s.host && (clientName(s.host) || '未知客户端') + ' · '}
                  {i === currentStep && question
                    ? waitingLabel(question)
                    : (labels[s.status] ?? s.status)}
                </small>
              </button>
            ))}
          </nav>
        )}
        {step?.activities?.length ? (
          <details className={css.activity} key={index}>
            <summary>
              <Activity size={14} />
              客户端活动 · {step.activities.length}
              <span>{step.activities.at(-1)}</span>
              <ChevronDown size={14} />
            </summary>
            <ol>
              {step.activities.map((line, i) => (
                <li key={i}>{line}</li>
              ))}
            </ol>
          </details>
        ) : null}
        <div className={css.console}>
          <h3>
            <ClientMark host={host} size={26} />
            {clientName(host) || '未知客户端'}
            {step?.role && ' · ' + roleNames[step.role]}
            <small>客户端输出</small>
          </h3>
          {failure && <p role="alert">{failure}</p>}
          {!error && (
            <Transcript key={index} text={text} streaming={!!live && index === currentStep} />
          )}
        </div>
      </div>
      {question && (
        <Decision
          key={question.id}
          {...{ id, root, question, refresh }}
          host={steps?.[currentStep]?.host ?? entry.host}
          stage={
            steps && steps.length > 1
              ? {
                  title: '第 ' + (currentStep + 1) + ' 步 · ' + steps[currentStep]?.name,
                  reveal: index === currentStep ? undefined : () => choose(undefined),
                }
              : undefined
          }
        />
      )}
      {composing && resume && (
        <Compose
          thread={composing}
          blocked={
            reason ||
            (!destination || !sameDestination(destination, composing)
              ? '会话归属已变更，请重新选择。'
              : undefined)
          }
          resume={resume}
          close={() => compose(undefined)}
        />
      )}
    </article>
  )
}

// Only pin an active transcript to its newest line while the reader is
// following it. Reviewing an earlier step always starts at its first line.
function Transcript({ text, streaming }: { text?: string; streaming: boolean }) {
  const output = useRef<HTMLPreElement>(null)
  const [following, follow] = useState(true)
  const [wrap, setWrap] = useState(true)
  useLayoutEffect(() => {
    const target = output.current
    if (target && streaming && following) target.scrollTop = target.scrollHeight
  }, [text, streaming, following, wrap])
  return (
    <>
      {text && (
        <button
          className={css.wrap}
          aria-pressed={wrap}
          aria-label="自动换行"
          title={wrap ? '关闭自动换行' : '打开自动换行'}
          onClick={() => setWrap(!wrap)}
        >
          <WrapText size={15} />
        </button>
      )}
      <pre
        ref={output}
        tabIndex={0}
        aria-label="客户端输出"
        data-wrap={wrap}
        onScroll={(e) => {
          const el = e.currentTarget
          if (streaming) follow(el.scrollHeight - el.scrollTop - el.clientHeight < 24)
        }}
      >
        {text || (
          <span>{text == null ? '正在读取…' : streaming ? '正在等待客户端输出…' : '没有输出'}</span>
        )}
      </pre>
      {streaming && !following && (
        <button className={css.latest} onClick={() => follow(true)}>
          <ArrowDown size={14} />
          回到最新
        </button>
      )}
    </>
  )
}
