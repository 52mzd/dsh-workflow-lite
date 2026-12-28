import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import {
  Archive,
  ArrowRightLeft,
  ArrowUpRight,
  BookOpen,
  Check,
  Circle,
  CircleCheck,
  CircleDashed,
  CircleDot,
  FolderOpen,
  Link2,
  MessagesSquare,
  Radio,
  Search,
  X,
} from 'lucide-react'
import { invoke } from '../../shell'
import { clientName } from '../../model'
import { LibraryArt } from './StudioArtwork'
import { TaskDocuments } from './TaskDocuments'
import { TaskGoal } from './TaskGoal'
import { autoTask, canLink, isAutoTask, receiptText, taskStatus, type TaskRow } from './model'
import css from './Library.module.css'

interface Props {
  root: string
  tasks: TaskRow[]
  fresh?: boolean
  initialId?: string
  linked: TaskRow | undefined
  follow: (ref: string, auto: boolean) => void
  link: (row: TaskRow) => void
  choose: () => void
  relay?: (row: TaskRow) => void
  sessions?: (row: TaskRow) => void
  changed?: () => Promise<void>
  busy: boolean
  running?: boolean
}

const shortDate = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric' })
const fullDate = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })
const status = (t: TaskRow) => (t.archived ? 'archive' : t.status)
const taskKey = (t: TaskRow) => t.generation + ':' + t.id

const statusIcons = new Map([
  ['archive', Archive],
  ['completed', CircleCheck],
  ['in_progress', CircleDot],
  ['planning', CircleDashed],
])

function StatusIcon({ task }: { task: TaskRow }) {
  const Icon = statusIcons.get(status(task)) ?? Circle
  return <Icon className={css.statusIcon} size={17} aria-hidden />
}

function TaskInspector({
  root,
  task,
  fresh,
  busy,
  running,
  linked,
  follow,
  relay,
  sessions,
  link,
  read,
  archive,
  archiving,
}: Pick<
  Props,
  'root' | 'follow' | 'relay' | 'sessions' | 'link' | 'busy' | 'running' | 'linked'
> & {
  task: TaskRow
  fresh: boolean
  read(): void
  archive(): void
  archiving: boolean
}) {
  const receipt = fresh && receiptText(task)
  return (
    <aside className={css.inspector} aria-label="任务详情" data-status={status(task)}>
      <div className={css.art}>
        <LibraryArt kind="task" className={css.book} />
      </div>
      <header>
        <div className={css.status}>
          <StatusIcon task={task} />
          {taskStatus(task)}
        </div>
        <h2>{task.title}</h2>
      </header>
      <dl className={css.metadata}>
        <dt>客户端</dt>
        <dd>
          {fresh ? clientName(task.host) || (receipt ? '暂无有效活动' : '未绑定') : '正在重新核实…'}
          {fresh && isAutoTask(task) && <span className={css.current}>当前会话</span>}
        </dd>
        {receipt && (
          <>
            <dt>工作流回执</dt>
            <dd role="status">{receipt}</dd>
          </>
        )}
        {task.updated > 0 && (
          <>
            <dt>最后更新</dt>
            <dd>{fullDate.format(task.updated)}</dd>
          </>
        )}
        <dt>任务目录</dt>
        <dd>
          <code>{task.ref}</code>
        </dd>
      </dl>
      <div className={css.commands}>
        <button disabled={busy} className={css.primary} onClick={() => follow(task.ref, false)}>
          查看任务流 <ArrowUpRight size={15} />
        </button>
        <button onClick={read} disabled={archiving || !fresh}>
          <BookOpen className={css.documentIcon} size={15} />
          任务文档
        </button>
        {!task.archived && (
          <TaskGoal
            key={JSON.stringify([root, task.id, task.ref, task.generation])}
            root={root}
            task={task}
            running={running}
            disabled={!root || !task.generation || busy}
          />
        )}
        {canLink(task) && (
          <>
            {sessions && (
              <button disabled={busy} onClick={() => sessions(task)}>
                <MessagesSquare size={15} />
                查看会话
              </button>
            )}
            {relay && (
              <button disabled={busy} onClick={() => relay(task)}>
                <ArrowRightLeft size={15} />
                多端接力
              </button>
            )}
            <button
              disabled={busy}
              aria-pressed={linked === task}
              aria-label={linked === task ? '取消关联' : '关联到画布'}
              title={linked === task ? '取消关联' : undefined}
              onClick={() => link(task)}
            >
              {linked === task ? <Check size={15} /> : <Link2 size={15} />}
              {linked === task ? '已关联' : '关联到画布'}
            </button>
          </>
        )}
        {!task.archived && (
          <button className={css.archive} onClick={archive} disabled={busy}>
            <Archive size={15} />
            {archiving ? '正在归档…' : '归档任务'}
          </button>
        )}
      </div>
    </aside>
  )
}

export function Tasks({
  root,
  tasks,
  fresh = true,
  initialId,
  linked,
  follow,
  link,
  choose,
  busy: working,
  running,
  relay,
  sessions,
  changed,
}: Props) {
  const busy = working || !fresh
  const initial = initialId ? tasks.find((t) => t.id === initialId) : undefined
  const [query, search] = useState('')
  const [chosen, pick] = useState(initial ? (initial.archived ? 'archive' : 'current') : undefined)
  const [selection, select] = useState(initial?.generation)
  const [reading, read] = useState<string>()
  const [archiving, setArchiving] = useState<string>()
  const [error, fail] = useState('')
  const list = useRef<HTMLDivElement>(null)
  const documentTask = tasks.find((t) => t.generation === reading)
  const archives = tasks.filter((t) => t.archived).length
  const onlyArchives = tasks.length > 0 && tasks.length === archives
  const filter = chosen ?? (onlyArchives ? 'archive' : 'current')
  const active = fresh && autoTask(tasks)
  const term = query.trim().toLowerCase()
  const rows = tasks.filter(
    (t) =>
      (filter === 'all' || (filter === 'archive' ? t.archived : !t.archived)) &&
      [t.title, t.id, t.host, taskStatus(t)].join(' ').toLowerCase().includes(term),
  )
  const selected = rows.find((t) => t.generation === selection) ?? autoTask(rows) ?? rows[0]
  useEffect(() => {
    if (selection && selected?.generation === selection)
      list.current?.querySelector('[data-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [selection, selected?.generation, filter])

  async function archive(task: TaskRow) {
    if (archiving || busy || task.archived) return
    setArchiving(task.generation)
    fail('')
    try {
      const { ref, generation } = task
      if (!(await invoke<boolean>('studio_archive', { root, ref, generation }))) return
      // The CLI moves the folder. Its identity survives the changed task ref.
      search('')
      pick('archive')
      select(generation)
      await changed?.()
    } catch (err) {
      fail(String(err))
    } finally {
      setArchiving(undefined)
    }
  }
  const tabs = [
    ['current', '当前', tasks.length - archives],
    ['archive', '已归档', archives],
    ['all', '全部', tasks.length],
  ] as const
  function navigate(e: KeyboardEvent, focus: boolean) {
    if (!selected || e.nativeEvent.isComposing) return
    if (e.key === 'Enter' && !busy) {
      e.preventDefault()
      follow(selected.ref, false)
      return
    }
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
    e.preventDefault()
    const index = rows.indexOf(selected) + (e.key === 'ArrowUp' ? -1 : 1)
    if (!rows[index]) return
    select(rows[index].generation)
    const row = list.current?.children[index]
    if (focus) row?.querySelector('button')?.focus({ preventScroll: true })
  }
  return (
    <>
      <section className={css.page} aria-label="任务列表">
        <div className={css.bar}>
          <div className={css.segment} role="group" aria-label="任务范围">
            {tabs.map(([key, label, count]) => (
              <button key={key} aria-pressed={filter === key} onClick={() => pick(key)}>
                {label}
                <span>{count}</span>
              </button>
            ))}
          </div>
          <label className={css.search}>
            <Search size={15} />
            <input
              type="search"
              placeholder="搜索任务或客户端"
              aria-label="搜索任务"
              value={query}
              onChange={(e) => search(e.target.value)}
              onKeyDown={(e) => navigate(e, false)}
            />
          </label>
          {active && (
            <button
              className={css.live}
              data-testid="follow-auto"
              title={'自动跟随当前会话 · ' + active.title}
              disabled={busy}
              onClick={() => follow(active.ref, true)}
            >
              <Radio size={16} />
              自动跟随
            </button>
          )}
        </div>
        {error && (
          <div className={css.notice} role="alert">
            <span className={css.danger}>{error}</span>
            <button aria-label="关闭提示" onClick={() => fail('')}>
              <X size={14} />
            </button>
          </div>
        )}
        {linked && linked !== selected && (
          <div className={css.notice}>
            <Link2 size={15} />
            <span className={css.path} title={linked.title}>
              画布已关联 · {linked.title}
            </span>
            <button onClick={() => link(linked)} disabled={busy}>
              取消关联
            </button>
          </div>
        )}
        {!selected ? (
          <div className={css.empty}>
            <LibraryArt kind="task" className={css.book} />
            <strong>
              {!root
                ? '先选择工作区'
                : term
                  ? '没有匹配的任务'
                  : onlyArchives && filter === 'current'
                    ? '当前任务已全部归档'
                    : filter === 'archive'
                      ? '没有归档任务'
                      : '没有 SpecRune 任务'}
            </strong>
            {term && <button onClick={() => search('')}>清除搜索</button>}
            {onlyArchives && !term && filter === 'current' && (
              <button onClick={() => pick('archive')}>查看 {tasks.length} 个归档任务</button>
            )}
            {!onlyArchives && !term && filter !== 'archive' && (
              <>
                <p>选择带有 .specrune 目录的项目，查看任务和客户端进度。</p>
                <button onClick={choose} disabled={busy} className={css.primary}>
                  <FolderOpen size={15} />
                  打开工作区
                </button>
              </>
            )}
          </div>
        ) : (
          <div className={css.browser}>
            <div className={css.taskList} ref={list}>
              {rows.map((task) => (
                <div
                  className={css.task}
                  key={taskKey(task)}
                  data-selected={selected === task}
                  data-status={status(task)}
                >
                  <button
                    className={css.preview}
                    aria-pressed={selected === task}
                    tabIndex={selected === task ? 0 : -1}
                    onKeyDown={(e) => navigate(e, true)}
                    onClick={() => select(task.generation)}
                  >
                    <StatusIcon task={task} />
                    <div className={css.copy}>
                      <strong title={task.title}>{task.title}</strong>
                      <small title={task.ref}>
                        {task === active && <Radio size={13} aria-label="当前会话" />}
                        {[
                          taskStatus(task),
                          fresh && clientName(task.host),
                          task.id.replace(/^archive\//, ''),
                        ]
                          .filter(Boolean)
                          .join(' · ')}
                      </small>
                    </div>
                    {linked === task && (
                      <Link2 size={14} color="var(--accent)" aria-label="已关联" />
                    )}
                    {task.updated > 0 && (
                      <time title={fullDate.format(task.updated)}>
                        {shortDate.format(task.updated)}
                      </time>
                    )}
                  </button>
                  <button
                    className={css.jump}
                    disabled={busy}
                    title="查看任务流"
                    aria-label={'查看任务流 · ' + task.title}
                    onClick={() => follow(task.ref, false)}
                  >
                    <ArrowUpRight size={15} />
                  </button>
                </div>
              ))}
            </div>
            <TaskInspector
              task={selected}
              {...{ root, linked, follow, relay, sessions, link, fresh, running }}
              busy={busy || !!archiving}
              archiving={archiving === selected.generation}
              archive={() => archive(selected)}
              read={() => read(selected.generation)}
            />
          </div>
        )}
      </section>
      {documentTask && (
        <TaskDocuments
          key={taskKey(documentTask)}
          root={root}
          task={documentTask}
          close={() => read(undefined)}
        />
      )}
    </>
  )
}
