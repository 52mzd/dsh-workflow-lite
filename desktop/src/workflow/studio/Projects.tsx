import { useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import {
  ArrowDown,
  ArrowDownWideNarrow,
  ArrowUp,
  Check,
  FolderOpen,
  FolderPlus,
  GripVertical,
  LayoutGrid,
  List,
  PanelRightClose,
  PanelRightOpen,
  RefreshCw,
  Search,
  Trash2,
} from 'lucide-react'
import { base } from '../../model'
import { invoke } from '../../shell'
import {
  findProjects,
  projectIndex,
  qualifiedNames,
  type ProjectFolder,
  type ProjectScope,
} from '../../projects/catalog'
import {
  moveProject,
  projectTimeField,
  readProjectOrder,
  saveProjectOrder,
  sortProjects,
  type ProjectOrder,
  type ProjectSort,
} from '../../projects/order'
import css from './Library.module.css'
import layout from './ProjectOverview.module.css'
import { FolderMark } from './StudioArtwork'
import { ProjectOverview } from './ProjectOverview'
import { ProjectDate, useProjectTimes } from './ProjectDates'
import { ProjectSplit } from './ProjectSplit'
import { useProjectDrag } from './useProjectDrag'
import { useProjectPreference } from './useProjectPreference'
import type { TaskRow } from './model'

interface Props {
  root: string
  recent: string[]
  busy: boolean
  open: (path?: string) => void
  tasks?: TaskRow[]
  changed?: () => Promise<void>
  activate?: (path: string) => void
  openTask?: (path: string, id: string) => void
  add?: () => void
}

export function Projects({
  root,
  recent,
  busy,
  open,
  tasks,
  changed,
  activate,
  openTask,
  add,
}: Props) {
  const [folders, update] = useState<ProjectFolder[]>([])
  const [scope, change] = useState<ProjectScope>('all')
  const [query, search] = useState('')
  const [pending, wait] = useState('list')
  const [message, report] = useState('')
  const [confirm, ask] = useState(false)
  const [cursor, setCursor] = useState(root)
  const [display, setDisplay] = useProjectPreference('display')
  const [details, setDetails] = useProjectPreference('details')
  const [order, setOrder] = useState(readProjectOrder)
  const grid = display === 'grid'
  const expanded = details !== 'hidden'
  const toggleLabel = expanded ? '隐藏项目详情' : '显示项目详情'
  const list = useRef<HTMLDivElement>(null)
  const index = useMemo(() => projectIndex(recent, folders), [recent, folders])
  const names = useMemo(() => qualifiedNames(folders.map((f) => f.root)), [folders])
  const field = projectTimeField(order.sort)
  const { times, loading, refresh } = useProjectTimes(
    pending === 'list' ? undefined : index.all,
    field,
  )
  const sorted = useMemo(() => sortProjects(index.all, order, times), [index, order, times])
  const Direction = order.sort.endsWith('-asc') ? ArrowUp : ArrowDown
  const rows = useMemo(
    () => findProjects(index.inScope(scope, sorted), query),
    [index, scope, sorted, query],
  )
  const parents = useMemo(
    () => qualifiedNames([...new Set(index.all.map((p) => p.parent))]),
    [index],
  )
  const folder = typeof scope === 'object' ? scope : undefined
  useEffect(() => {
    let disposed = false
    invoke<ProjectFolder[]>('project_folders')
      .then((result) => {
        if (!disposed) update(result ?? [])
      })
      .catch((err) => {
        if (!disposed) report(String(err))
      })
      .finally(() => {
        if (!disposed) wait('')
      })
    return () => {
      disposed = true
    }
  }, [])
  function choose(next: ProjectScope) {
    change(next)
    search('')
    setCursor('')
    ask(false)
    report('')
  }
  async function scan(current?: ProjectFolder) {
    if (pending) return
    wait('scan')
    report('')
    ask(false)
    try {
      const next = current
        ? await invoke<ProjectFolder>('refresh_project_folder', { root: current.root })
        : await invoke<ProjectFolder | null>('add_project_folder')
      if (!next) return
      update([next, ...folders.filter((f) => f.root !== next.root)])
      choose(next)
      report(
        '找到 ' +
          next.projects.length +
          ' 个项目' +
          (next.skipped ? '，跳过 ' + next.skipped + ' 个不可用目录' : ''),
      )
    } catch (e) {
      report(String(e))
    } finally {
      wait('')
    }
  }
  async function remove(target: ProjectFolder) {
    wait('remove')
    try {
      await invoke('remove_project_folder', { root: target.root })
      update(folders.filter((f) => f.root !== target.root))
      choose('all')
    } catch (e) {
      report(String(e))
    } finally {
      wait('')
    }
  }
  const disabled = !!pending || busy
  const position = Math.max(
    0,
    rows.findIndex((item) => item.root === cursor),
  )
  const selected = rows[position]
  function changeOrder(next: ProjectOrder) {
    // Search and scope changes can leave the first match selected implicitly.
    if (selected) setCursor(selected.root)
    setOrder(next)
    saveProjectOrder(next)
  }
  function reorder(from: number, to: number) {
    if (from !== to) changeOrder(moveProject(sorted, rows, from, to))
  }
  const scroll = useRef<'selection' | 'start' | 'keep'>('selection')
  const startDrag = useProjectDrag(rows, (from, to) => {
    // Do not jump back to an offscreen preview after dragging in a long list.
    scroll.current = 'keep'
    reorder(from, to)
  })
  useLayoutEffect(() => {
    // Follow explicit navigation, not changes in rank when file times arrive.
    if (scroll.current === 'start') list.current?.parentElement?.scrollTo(0, 0)
    if (scroll.current === 'selection')
      list.current?.querySelector('[data-cursor="true"]')?.scrollIntoView({ block: 'nearest' })
    scroll.current = 'selection'
  }, [cursor, grid, expanded, order, query, scope])

  function move(e: KeyboardEvent, from: number, inSearch: boolean) {
    if (e.nativeEvent.isComposing) return
    if (inSearch && e.key === 'Escape') {
      search('')
      setCursor('')
      return
    }
    if (e.key === 'Enter' && rows[from] && !disabled) {
      e.preventDefault()
      open(rows[from].root)
      return
    }
    const el = list.current
    if (!el || !rows.length) return
    // Keep left/right for the search caret. Inside the gallery, follow visual columns.
    if (!e.key.startsWith('Arrow')) return
    const stride = inSearch ? 1 : getComputedStyle(el).gridTemplateColumns.split(' ').length
    const delta =
      e.key === 'ArrowDown'
        ? stride
        : e.key === 'ArrowUp'
          ? -stride
          : !inSearch && e.key === 'ArrowLeft'
            ? -1
            : !inSearch && e.key === 'ArrowRight'
              ? 1
              : 0
    if (!delta) return
    e.preventDefault()
    const next = Math.min(rows.length - 1, Math.max(0, from + delta))
    if (!inSearch && e.altKey) {
      reorder(from, next)
      setCursor(rows[from].root)
      return
    }
    setCursor(rows[next].root)
    const target = el.children[next] as HTMLButtonElement
    if (!inSearch) target.focus({ preventScroll: true })
  }
  return (
    <section className={css.page + ' ' + layout.manager} aria-label="项目管理">
      <div className={css.bar + ' ' + css.projectBar}>
        <select
          aria-label="按项目目录筛选"
          value={folder?.root ?? String(scope)}
          onChange={(e) => {
            const v = e.target.value
            choose(v === 'recent' ? 'recent' : (folders.find((f) => f.root === v) ?? 'all'))
          }}
          disabled={!!pending}
        >
          <option value="all">全部项目</option>
          <option value="recent">最近打开</option>
          {folders.map((f) => (
            <option key={f.root} value={f.root}>
              {names.get(f.root) ?? base(f.root)}
            </option>
          ))}
        </select>
        <label className={layout.sort}>
          <ArrowDownWideNarrow size={15} aria-hidden />
          <select
            aria-label="项目排序"
            title="项目排序"
            value={order.sort}
            onChange={(e) => {
              scroll.current = 'start'
              changeOrder({ ...order, sort: e.target.value as ProjectSort })
            }}
          >
            <option value="recent">最近打开优先</option>
            <option value="created-desc">创建时间 · 新到旧</option>
            <option value="created-asc">创建时间 · 旧到新</option>
            <option value="modified-desc">修改时间 · 新到旧</option>
            <option value="modified-asc">修改时间 · 旧到新</option>
            <option value="name">名称升序</option>
            <option value="name-desc">名称降序</option>
            <option value="path">按路径排序</option>
            <option value="custom">自定义顺序</option>
          </select>
        </label>
        <div className={css.segment} role="group" aria-label="项目显示方式">
          <button
            aria-label="图标视图"
            title="图标视图"
            aria-pressed={grid}
            onClick={() => setDisplay('grid')}
          >
            <LayoutGrid size={15} />
          </button>
          <button
            aria-label="列表视图"
            title="列表视图"
            aria-pressed={!grid}
            onClick={() => setDisplay('list')}
          >
            <List size={16} />
          </button>
        </div>
        <label className={css.search}>
          <Search size={15} />
          <input
            type="search"
            placeholder="搜索项目名或路径"
            aria-label="搜索项目"
            value={query}
            onChange={(e) => {
              search(e.target.value)
              setCursor('')
            }}
            onKeyDown={(e) => move(e, position, true)}
          />
        </label>
        <button onClick={() => void scan()} disabled={disabled} className={css.live}>
          <FolderPlus size={15} />
          扫描目录
        </button>
        <button
          className={layout.toggle}
          title={toggleLabel}
          aria-label={toggleLabel}
          aria-expanded={expanded && !!selected}
          disabled={!selected}
          onClick={() => setDetails(expanded ? 'hidden' : 'shown')}
        >
          {expanded ? <PanelRightClose size={17} /> : <PanelRightOpen size={17} />}
        </button>
      </div>
      {folder && !confirm && (
        <div className={css.notice}>
          <FolderOpen size={15} />
          <span className={css.path} title={folder.root}>
            {folder.root}
          </span>
          <button
            disabled={disabled}
            aria-label="重新扫描目录"
            title="重新扫描目录"
            onClick={() => void scan(folder)}
          >
            <RefreshCw size={14} />
          </button>
          <button
            disabled={disabled}
            aria-label="移除项目目录"
            title="移除项目目录"
            onClick={() => ask(true)}
          >
            <Trash2 size={14} />
          </button>
        </div>
      )}
      {folder && confirm && (
        <div className={css.notice}>
          <span>
            移除「{names.get(folder.root) ?? base(folder.root)}」入口？保留项目文件和最近打开记录。
          </span>
          <button onClick={() => ask(false)} disabled={disabled}>
            取消
          </button>
          <button disabled={disabled} className={css.danger} onClick={() => void remove(folder)}>
            确认移除
          </button>
        </div>
      )}
      {pending === 'scan' && (
        <div className={css.notice}>
          <span role="status">正在扫描项目…</span>
          <button
            onClick={() => void invoke('cancel_project_scan').catch((e) => report(String(e)))}
          >
            停止扫描
          </button>
        </div>
      )}
      {message && (
        <div className={css.notice} role="status">
          {message}
        </div>
      )}
      {rows.length ? (
        <ProjectSplit
          detail={
            expanded &&
            selected && (
              <ProjectOverview
                key={selected.root}
                active={root}
                project={selected}
                registered={recent.includes(selected.root)}
                tasks={tasks}
                changed={changed}
                busy={disabled}
                open={open}
                activate={activate}
                openTask={openTask}
              />
            )
          }
        >
          <div
            className={css.projects + ' ' + layout.directory}
            data-list={!grid}
            data-date={field}
          >
            <div className={css.heading}>
              <div className={css.projectTitle}>
                <h2>
                  {query.trim() ? '搜索结果' : '工作区'}
                  <span>{rows.length}</span>
                </h2>
                {rows.length > 1 && (
                  <span className={css.dragHint} title="也可按住 Option 或 Alt 并按方向键移动项目">
                    <GripVertical size={13} />
                    拖动排序
                  </span>
                )}
              </div>
              {!grid && <span className={css.parentColumn}>所在目录</span>}
              {field && (
                <div className={css.dateHeading} aria-busy={loading}>
                  {!grid && (
                    <span
                      title={
                        field === 'created'
                          ? '项目目录的创建时间'
                          : '项目及子目录中文件的最近修改时间'
                      }
                    >
                      {field === 'created' ? '创建时间' : '修改时间'}
                      <Direction size={13} aria-hidden />
                    </span>
                  )}
                  {field === 'modified' && (
                    <button
                      onClick={refresh}
                      disabled={loading}
                      aria-label="刷新修改时间"
                      title={loading ? '正在读取文件修改时间…' : '刷新修改时间'}
                    >
                      <RefreshCw size={13} />
                    </button>
                  )}
                </div>
              )}
            </div>
            <div ref={list} className={css.files} data-grid={grid}>
              {rows.map((p, i) => (
                <button
                  className={css.project}
                  key={p.root}
                  disabled={!!pending}
                  title={p.root}
                  data-cursor={i === position}
                  aria-current={p.root === root}
                  aria-pressed={p.root === selected?.root}
                  aria-keyshortcuts="Alt+ArrowLeft Alt+ArrowRight Alt+ArrowUp Alt+ArrowDown"
                  onPointerDown={(e) => startDrag(e, i)}
                  onClick={() => setCursor(p.root)}
                  onDoubleClick={() => {
                    if (!disabled) open(p.root)
                  }}
                  onKeyDown={(e) => move(e, i, false)}
                >
                  <FolderMark className={css.folder} current={p.root === root} />
                  <div className={css.copy}>
                    <strong>{p.name}</strong>
                    {p.root === root ? (
                      <span className={css.current} title="当前项目">
                        <Check size={14} />
                      </span>
                    ) : null}
                  </div>
                  {!grid && (
                    <small className={css.parentColumn}>
                      <bdi>{parents.get(p.parent) ?? base(p.parent)}</bdi>
                    </small>
                  )}
                  {!grid && field && <ProjectDate field={field} value={times?.[p.root]?.[field]} />}
                </button>
              ))}
            </div>
          </div>
        </ProjectSplit>
      ) : (
        !pending && (
          <div className={css.empty}>
            <FolderMark className={css.folder} />
            <strong>{query ? '未找到匹配项目' : '暂无项目'}</strong>
            {query ? (
              <button
                onClick={() => {
                  search('')
                  setCursor('')
                }}
              >
                清除搜索
              </button>
            ) : (
              <>
                <p>打开单个工作区，或添加一个目录来查找包含 .specrune/workflow.md 的项目。</p>
                <button
                  className={css.primary}
                  onClick={() => (add ? add() : open())}
                  disabled={disabled}
                >
                  <FolderOpen size={15} />
                  添加项目
                </button>
              </>
            )}
          </div>
        )
      )}
    </section>
  )
}
