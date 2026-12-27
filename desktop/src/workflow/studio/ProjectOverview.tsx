import { useCallback, useEffect, useState } from 'react'
import { createPortal } from 'react-dom'
import {
  Archive,
  ArrowUpRight,
  BookOpen,
  ChevronRight,
  CircleCheck,
  CircleDashed,
  CircleDot,
  FileText,
  FolderOpen,
  GitBranch,
  PackagePlus,
  Radio,
  RefreshCw,
  FolderMinus,
  Workflow,
} from 'lucide-react'
import { errorMessage } from '../../../../src/client/rpc'
import { base, clientName } from '../../model'
import { invoke } from '../../shell'
import { request } from '../../panel/bridge'
import type { Project } from '../../projects/catalog'
import { isAutoTask, type TaskRow, taskStatus } from './model'
import { DocReader, TaskDocuments } from './TaskDocuments'
import { LibraryArt } from './StudioArtwork'
import { ProjectHosts } from './ProjectHosts'
import { titles } from './ProjectHostModel'
import { ProjectTools } from './ProjectTools'
import { ProjectSetup } from './ProjectSetup'
import { inspectProject, type ProjectInfo } from './ProjectSetupModel'
import css from './ProjectOverview.module.css'

interface Props {
  active: string
  project: Project
  registered: boolean
  tasks?: TaskRow[]
  changed?: () => Promise<void>
  busy: boolean
  open: (path: string) => void
  activate?: (path: string) => void
  openTask?: (path: string, id: string) => void
}
type Sheet = 'setup' | 'guide' | 'hosts' | 'tools' | TaskRow

export function WorkflowGuide({ root, close }: { root: string; close: () => void }) {
  const load = useCallback(
    async () => [
      {
        group: '项目',
        label: '工作流指南',
        path: '.specrune/workflow.md',
        content: await invoke<string>('studio_workflow_doc', { root }),
      },
    ],
    [root],
  )
  return (
    <DocReader title="工作流指南" subtitle={base(root)} root={root} load={load} close={close} />
  )
}

const date = new Intl.DateTimeFormat('zh-CN', { month: 'short', day: 'numeric' })
function TaskLine({
  row,
  open,
  read,
  archive,
  disabled,
}: {
  row: TaskRow
  open: () => void
  read: () => void
  archive: () => void
  disabled: boolean
}) {
  const host = clientName(row.host)
  const Icon = row.archived
    ? Archive
    : row.status === 'completed'
      ? CircleCheck
      : row.status === 'in_progress'
        ? CircleDot
        : CircleDashed
  return (
    <li className={css.row} data-status={row.archived ? 'archived' : row.status}>
      <button onClick={open} className={css.task} title={row.ref} disabled={disabled}>
        <span className={css.glyph}>
          <Icon size={17} />
        </span>
        <span className={css.summary}>
          <strong>{row.title}</strong>
          <small>
            {taskStatus(row)}
            {host && ' · ' + host}
            {row.archived && ' · ' + row.id.split('/')[1]}
            {row.updated > 0 && !row.archived && ' · ' + date.format(row.updated)}
          </small>
        </span>
        {isAutoTask(row) && !row.archived && (
          <span className={css.live} title="当前会话">
            <Radio size={14} />
          </span>
        )}
      </button>
      <button title="任务文档" aria-label={'任务文档 · ' + row.title} onClick={read}>
        <FileText size={16} />
        <span>文档</span>
      </button>
      {!row.archived && (
        <button
          title="归档任务"
          aria-label={'归档任务 · ' + row.title}
          onClick={archive}
          disabled={disabled}
        >
          <Archive size={16} />
        </button>
      )}
      <button
        title="查看任务详情"
        aria-label={'查看任务详情 · ' + row.title}
        onClick={open}
        disabled={disabled}
      >
        <ChevronRight size={15} />
      </button>
    </li>
  )
}

export function ProjectOverview({
  active,
  project,
  registered,
  tasks,
  busy,
  changed,
  open,
  activate,
  openTask,
}: Props) {
  const { root, name } = project
  const [sheet, show] = useState<Sheet>()
  const close = () => show(undefined)
  const [version, reload] = useState(0)
  const [info, setInfo] = useState<ProjectInfo>()
  const [other, setOther] = useState<TaskRow[]>([])
  const [history, setHistory] = useState<boolean>()
  const [removing, ask] = useState(false)
  const [saving, save] = useState(false)
  const [error, fail] = useState('')
  const current = active === root
  const rows = (current ? tasks : other) ?? []
  const archived = rows.filter((t) => t.archived)
  const live = rows.filter((t) => !t.archived)
  const archive = history ?? (!live.length && !!archived.length)
  const displayed = archive ? archived : live
  const installed = Object.entries(titles)
    .filter(([id]) => info?.platforms?.[id])
    .map(([, title]) => title)
  const refresh = async () => {
    reload((n) => n + 1)
    await changed?.()
  }
  useEffect(() => {
    if (!registered) return
    let disposed = false
    fail('')
    inspectProject(active, root)
      .then((result) => {
        if (!disposed) setInfo(result)
      })
      .catch((err) => {
        if (!disposed) fail(errorMessage(err))
      })
    if (!current)
      invoke<TaskRow[]>('studio_project_tasks', { root })
        .then((result) => {
          if (!disposed) setOther(result ?? [])
        })
        .catch((err) => {
          if (!disposed) fail(errorMessage(err))
        })
    return () => {
      disposed = true
    }
  }, [active, root, registered, current, version])
  async function perform(action: () => Promise<void>) {
    if (saving) return
    save(true)
    fail('')
    try {
      await action()
    } catch (err) {
      fail(errorMessage(err))
    } finally {
      save(false)
    }
  }
  async function changeProject(remove: boolean) {
    const q: Record<string, string> = remove ? { dir: root } : { repo: root, path: root }
    const route = remove ? '/specrune/project/remove' : '/specrune/open'
    const r = await request(active, route + '?' + new URLSearchParams(q), remove ? 'POST' : 'GET')
    if (r.error || r.ok === false) throw Error(r.error || r.err || '操作失败')
    if (remove) await changed?.()
  }
  async function archiveTask(row: TaskRow) {
    const { ref, generation } = row
    if (await invoke<boolean>('studio_archive', { root, ref, generation })) {
      setHistory(true)
      await refresh()
    }
  }
  const blocked = busy || saving
  return (
    <article className={css.detail} aria-label="项目详情">
      <header className={css.cover}>
        <LibraryArt kind={current ? 'current-project' : 'project'} className={css.art} />
        <div className={css.identity}>
          <div className={css.kicker}>
            <span />
            {current ? '当前工作区' : registered ? '已登记项目' : '扫描结果'}
          </div>
          <h2 title={name}>{name}</h2>
          <button
            disabled={!registered}
            title={root}
            onClick={() => void perform(() => changeProject(false))}
          >
            <FolderOpen size={13} />
            <span dir="rtl">
              <bdi>
                {project.parent.split(/[\\/]/).filter(Boolean).slice(-2).join(' / ') ||
                  project.parent}
              </bdi>
            </span>
          </button>
        </div>
      </header>
      <div className={css.actions}>
        <button className={css.launch} disabled={blocked} onClick={() => open(root)}>
          打开画布
          <ArrowUpRight size={15} />
        </button>
        {registered && (
          <>
            {info?.hasSpecrune && (
              <button onClick={() => show('guide')}>
                <BookOpen className={css.guide} size={16} />
                工作流指南
              </button>
            )}
            <button onClick={() => show('tools')} title="分支、工作树与模板更新">
              <GitBranch className={css.tools} size={16} />
              项目工具
            </button>
            <button
              title="从最近项目移除"
              aria-label="从最近项目移除"
              disabled={blocked}
              onClick={() => ask(!removing)}
            >
              <FolderMinus size={15} />
            </button>
          </>
        )}
      </div>
      {error && (
        <div className={css.hint} role="alert">
          {error}
          <button onClick={() => reload((n) => n + 1)}>
            <RefreshCw size={14} />
            重试
          </button>
        </div>
      )}
      {removing && (
        <div className={css.hint}>
          从最近项目移除？磁盘文件和会话将保留。<button onClick={() => ask(false)}>取消</button>
          <button disabled={blocked} onClick={() => void perform(() => changeProject(true))}>
            移除
          </button>
        </div>
      )}
      {!registered ? (
        <div className={css.placeholder}>
          <FolderOpen />
          <strong>打开项目以查看工作流</strong>
          <button disabled={blocked} onClick={() => activate?.(root)}>
            设为工作区
          </button>
        </div>
      ) : (
        <>
          <button className={css.hosts} aria-label="宿主安装" onClick={() => show('hosts')}>
            <PackagePlus size={17} />
            <strong>宿主安装</strong>
            <span>
              {installed.length
                ? '检测到配置目录 · ' + installed.join(' · ')
                : '管理项目适配器与 DSH'}
            </span>
            <ChevronRight size={15} />
          </button>
          {info && !info.hasSpecrune && (
            <div className={css.hint}>
              此项目还未配置 SpecRune
              <button disabled={blocked} onClick={() => show('setup')}>
                配置项目
              </button>
            </div>
          )}
          {(info?.hasSpecrune || !!rows.length) && (
            <>
              <div className={css.switcher} role="group" aria-label="项目工作流">
                <button aria-pressed={!archive} onClick={() => setHistory(false)}>
                  <Workflow size={15} />
                  工作流 <small>{live.length}</small>
                </button>
                <button aria-pressed={archive} onClick={() => setHistory(true)}>
                  <Archive size={15} />
                  归档 <small>{archived.length}</small>
                </button>
                <button
                  title="刷新项目"
                  aria-label="刷新项目"
                  onClick={() => void perform(refresh)}
                >
                  <RefreshCw size={14} />
                </button>
              </div>
              {displayed.length ? (
                <ul className={css.list}>
                  {displayed.map((row) => (
                    <TaskLine
                      key={row.ref}
                      row={row}
                      disabled={blocked}
                      open={() => openTask?.(root, row.id)}
                      read={() => show(row)}
                      archive={() => void perform(() => archiveTask(row))}
                    />
                  ))}
                </ul>
              ) : (
                <div className={css.placeholder}>
                  {archive ? <Archive /> : <Workflow />}
                  {archive ? '暂无归档任务' : '暂无进行中的工作流'}
                </div>
              )}
            </>
          )}
        </>
      )}
      {sheet &&
        createPortal(
          sheet === 'hosts' ? (
            <ProjectHosts
              active={active}
              root={root}
              platforms={info?.platforms}
              close={close}
              changed={refresh}
            />
          ) : sheet === 'tools' ? (
            <ProjectTools active={active} root={root} open={open} close={close} changed={refresh} />
          ) : sheet === 'guide' ? (
            <WorkflowGuide root={root} close={close} />
          ) : sheet === 'setup' ? (
            <ProjectSetup active={active} path={root} close={close} done={refresh} />
          ) : (
            <TaskDocuments root={root} task={sheet} close={close} />
          ),
          document.body,
        )}
    </article>
  )
}
