import { useState } from 'react'
import {
  Activity,
  Orbit,
  ArrowUpRight,
  ChevronRight,
  Clock3,
  FolderOpen,
  Folder,
  Layers,
  BookCheck,
  Plus,
  Radio,
  Play,
  CircleCheck,
  CircleAlert,
  MessagesSquare,
  Workflow,
  Waypoints,
  AudioLines,
} from 'lucide-react'
import { folderName } from '../../../../src/client/model/hostPath'
import type { WorkflowEntry } from '../../../../src/shared/types'
import { clientName, labels, timeText } from '../../model'
import { receiptText, taskStatus, type Page, type TaskRow } from './model'
import { useRunHistory } from './history'
import type { LiveRun } from './execution'
import { WorkbenchMascot } from './WorkbenchMascot'
import { FolderMark } from './StudioArtwork'
import { WorkbenchSymbol } from './WorkbenchSymbol'
import css from './WorkbenchHome.module.css'

const landingKey = 'workflow-lite.go.landing'
export function landingPage(): Page {
  try {
    return localStorage.getItem(landingKey) === 'studio' ? 'studio' : 'home'
  } catch {
    return 'home'
  }
}
export function rememberLanding(page: Page) {
  if (page !== 'home' && page !== 'studio') return
  try {
    localStorage.setItem(landingKey, page)
  } catch {
    /* The native workspace remains available in private mode. */
  }
}

type Props = {
  root: string
  templates: WorkflowEntry[]
  tasks: TaskRow[]
  run?: LiveRun
  recent: string[]
  active?: TaskRow
  running: boolean
  waiting: string
  busy: boolean
  openRun(id?: string, stage?: number): void
  act(action: string, value?: string): void
}
const filters = { all: '全部', studio: '工作流', tasks: '任务', runs: '运行' }
type Filter = keyof typeof filters

// The home view only issues existing shell commands. Project authorization,
// workflow saves and source identity checks are shared with the native menu.
export function WorkbenchHome({
  root,
  templates,
  tasks,
  run,
  recent,
  active,
  running,
  waiting,
  busy,
  openRun,
  act,
}: Props) {
  const { entries: runs = [], error: historyError, retry } = useRunHistory(root, run)
  const [filter, choose] = useState<Filter>('all')
  const current = tasks.filter((t) => !t.archived)
  const rows = [
    ...templates.map((w) => ({
      key: 'flow:' + w.name,
      title: w.name,
      type: 'studio' as const,
      at: w.updatedAt,
      description: w.nodeCount + ' 张卡片',
      open: () => act('template', w.name),
    })),
    ...current.map((t) => ({
      key: 'task:' + t.ref,
      title: t.title,
      type: 'tasks' as const,
      at: t.updated,
      description: taskStatus(t),
      open: () => act('task', t.ref),
    })),
    ...runs.map((r) => ({
      key: 'run:' + r.id,
      title: r.name,
      type: 'runs' as const,
      at: r.updated,
      description: r.paused ? '托管已暂停' : (labels[r.status] ?? r.status),
      state: r.status,
      open: () => openRun(r.id),
    })),
  ].sort((a, b) => b.at - a.at)
  const subset = rows.filter((r) => filter === 'all' || r.type === filter).slice(0, 7)
  const quick = [
    { kind: 'studio', title: '工作流画布', note: '编辑步骤与连线' },
    { kind: 'relay', title: '多端接力', note: '安排跨客户端协作' },
    { kind: 'tasks', title: 'SpecRune 任务', note: '跟随项目进度' },
  ] as const
  const projects = recent.filter((path) => path !== root).slice(0, 4)
  const stage = run?.steps?.[run.index ?? 0]
  const liveTask =
    run?.task && run.generation
      ? current.find((t) => t.id === run.task && t.generation === run.generation)
      : undefined
  const liveStatus = run?.managed ? '托管中' : '正在执行'
  const pending =
    waiting || (run?.returning ? '本轮结束后交还' : run?.pauseRequested ? '本轮结束后暂停' : '')
  const phase = [
    clientName(stage?.host),
    run?.managed && run.round ? '第 ' + run.round + ' 轮' : '',
    run?.phase || stage?.name,
  ]
    .filter(Boolean)
    .join(' · ')
  const label = running ? liveTask?.title || stage?.name || '查看运行进度' : active?.title
  const receipt = !running && active && receiptText(active)
  return (
    <section className={css.home} aria-label="工作台">
      <div className={css.inner}>
        <header className={css.scene}>
          <WorkbenchMascot />
          <button
            className={css.ring}
            onClick={() => act('ring')}
            data-testid="home-ring"
            title="切换到符文星环，查看项目和会话进度"
          >
            <Orbit size={15} /> 符文星环
          </button>
          <div className={css.lead}>
            <div className={css.kicker}>
              <Waypoints size={15} />
              {root ? '当前项目' : '工作流与任务'}
            </div>
            <h1 title={root || undefined}>{root ? folderName(root) : 'SpecRune'}</h1>
            <div className={css.actions}>
              <button
                className={css.primary}
                disabled={busy}
                onClick={() => act(root ? 'new' : 'choose')}
                data-testid={root ? 'home-new' : 'home-choose'}
              >
                {root ? <Plus size={16} /> : <FolderOpen size={16} />}
                {root ? '新建工作流' : '打开工作区'}
              </button>
              <button disabled={busy} onClick={() => act(root ? 'projects' : 'new')}>
                {root ? <Folder size={15} /> : <Plus size={16} />}
                {root ? '切换项目' : '新建工作流'}
              </button>
            </div>
          </div>
        </header>
        <nav className={css.quick} aria-label="常用入口">
          {quick.map(({ kind, title, note }) => (
            <button key={kind} data-kind={kind} onClick={() => act(kind)}>
              <WorkbenchSymbol kind={kind} />
              <span>
                <strong>{title}</strong>
                <small>{note}</small>
              </span>
              <ArrowUpRight size={15} />
            </button>
          ))}
        </nav>
        <div className={css.content}>
          <section className={css.recent}>
            <div className={css.heading}>
              <h2>最近使用</h2>
              {rows.length > 0 && (
                <div className={css.filters} aria-label="筛选最近使用">
                  {(Object.keys(filters) as Filter[]).map((f) => (
                    <button key={f} aria-pressed={filter === f} onClick={() => choose(f)}>
                      {filters[f]}
                    </button>
                  ))}
                </div>
              )}
            </div>
            {subset.map((r) => {
              const Icon =
                r.type === 'runs'
                  ? r.state === 'failed'
                    ? CircleAlert
                    : r.state === 'finished'
                      ? CircleCheck
                      : Play
                  : r.type === 'studio'
                    ? Layers
                    : BookCheck
              return (
                <button
                  key={r.key}
                  className={css.row}
                  data-kind={r.type}
                  data-state={r.type === 'runs' ? r.state : undefined}
                  onClick={r.open}
                >
                  <span className={css.icon}>
                    <Icon size={17} />
                  </span>
                  <strong>{r.title}</strong>
                  <small>{r.description}</small>
                  <time>{timeText(r.at)}</time>
                  <ChevronRight size={14} />
                </button>
              )
            })}
            {historyError && (filter === 'runs' || filter === 'all') && (
              <button className={css.row} onClick={retry}>
                运行记录读取失败，点此重试
              </button>
            )}
            {!subset.length && !(historyError && (filter === 'runs' || filter === 'all')) && (
              <div className={css.empty}>
                <Clock3 size={23} />
                <span>
                  {filter === 'all'
                    ? '打开工作流、任务或运行记录后，可以在这里继续。'
                    : '还没有相关' + filters[filter] + '。'}
                </span>
              </div>
            )}
          </section>
          <aside className={css.side}>
            {(running || active) && (
              <section data-waiting={running && !!pending}>
                <h2>
                  <i />
                  {running ? pending || liveStatus : '当前任务'}
                </h2>
                <div className={css.live}>
                  <strong title={label}>{label}</strong>
                  {running && phase && phase !== label && <small title={phase}>{phase}</small>}
                  {receipt && <small title={receipt}>{receipt}</small>}
                  <footer>
                    <button onClick={() => (running ? openRun() : act('auto'))}>
                      {running ? <Activity size={15} /> : <Radio size={15} />}
                      {running ? '运行记录' : '自动跟随'}
                      <ChevronRight size={13} />
                    </button>
                    {running && liveTask && (
                      <button onClick={() => act('task', liveTask.ref)}>
                        <Workflow size={15} />
                        查看流程图
                      </button>
                    )}
                  </footer>
                </div>
              </section>
            )}
            <section>
              <h2>会话</h2>
              <button
                className={css.link}
                disabled={running && !run?.managed}
                onClick={() => {
                  if (running) openRun()
                  else act(root ? 'manage' : 'choose')
                }}
              >
                <AudioLines size={16} />
                <span>{running && run?.managed ? '查看托管进度' : '会话托管'}</span>
                <ChevronRight size={14} />
              </button>
              <button className={css.link} onClick={() => act('sessions')}>
                <MessagesSquare size={16} />
                <span>继续会话</span>
                <ChevronRight size={14} />
              </button>
              {!projects.length && (
                <button className={css.link} onClick={() => act('runs')}>
                  <Clock3 size={16} />
                  <span>运行记录</span>
                  <ChevronRight size={14} />
                </button>
              )}
            </section>
            {projects.length > 0 && (
              <section>
                <h2>最近项目</h2>
                {projects.map((path) => (
                  <button
                    key={path}
                    className={css.link}
                    title={path}
                    onClick={() => act('project', path)}
                    disabled={running}
                  >
                    <FolderMark className={css.projectIcon} />
                    <span>{folderName(path)}</span>
                  </button>
                ))}
              </section>
            )}
          </aside>
        </div>
      </div>
    </section>
  )
}
