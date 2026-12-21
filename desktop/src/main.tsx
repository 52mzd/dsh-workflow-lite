import { createRoot } from 'react-dom/client'
import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react'
import {
  ArrowRightLeft,
  FolderGit2,
  Link2,
  PackagePlus,
  PanelLeft,
  PanelRight,
  Plus,
  ChevronDown,
  FolderOpen,
  Folder,
  Settings2,
  GitFork,
  Layers3,
  History,
  MonitorDot,
  FileInput,
  Play,
  RefreshCw,
  Waypoints,
  X,
  Check,
  ChevronsUpDown,
  AlertCircle,
} from 'lucide-react'
import { api, native, useSaved, useProject } from './client'
import { attachShellActions, hasOverlayTitleBar, rememberLocation, workflowEntry } from './shell'
import { useClose } from './close'
import type { StageRef } from './sessions'
import {
  type Host,
  withModels,
  type Task,
  type Flow,
  type Page,
  type Profile,
  type Settings,
  type Run,
  base,
  defaults,
  documentOf,
  imported,
  starter,
  uid,
  matches,
  pending,
  newNode,
} from './model'
import { serializeWorkflow, parsePackage, parseWorkflow } from './workflow'
import type { EditorActions, EditorLocation, StudioLaunch } from './workflow/Studio'
import { IconButton, Dialog, Segment } from './ui'
import { motion, RollingNumber, SwapText } from './workflow/motion'
import { Canvas } from './Canvas'
import { Clients, Tasks, Runs, type Editor } from './Monitor'
import { Preferences, Launch, TaskForm } from './Forms'
import icon from '../icon.svg'
import './style.css'
import './canvas.css'

const Studio = lazy(() => import('./workflow/Studio'))
const ProjectPanel = lazy(() => import('./panel'))
const Hosting = lazy(() => import('./panel/Hosting'))
const nav = [
  ['studio', '工作流', Waypoints],
  ['tasks', 'SpecRune 任务', Layers3],
  ['runs', '运行记录', History],
  ['clients', '客户端', MonitorDot],
  ['flow', '多端接力', ArrowRightLeft],
  ['panel', '项目管理', FolderGit2],
] as const
const mac = /Mac/.test(navigator.platform)
const overlay = hasOverlayTitleBar()
const drag = overlay ? { 'data-tauri-drag-region': '' } : {}
type Modal = 'hosts' | 'settings' | 'run' | 'delete' | Editor
function App() {
  const [host, setHost] = useSaved<Host>('wl.studio.host', () => 'codex')
  const editor = useRef<EditorActions | null>(null)
  const initialWorkflow = useRef(workflowEntry?.Workflow)
  useEffect(() => {
    if (workflowEntry?.Host) setHost(workflowEntry.Host)
  }, [setHost])
  const [view, setView] = useState<EditorLocation>({
    workflow: null,
    instance: null,
    readOnly: false,
  })
  const [ready, setReady] = useState(false)
  const [flows, setFlows] = useSaved<Flow[]>('wl.flows.v1', () => [starter()])
  const [profile, setProfile] = useSaved<Profile>('wl.profile', () => defaults)
  const [current, focus] = useSaved('wl.flow', () => flows[0].id)
  const [root, setRoot] = useState(''),
    [settings, prefs] = useState<Settings>({ tools: {}, recent: [] })
  const [page, go] = useState<Page>(workflowEntry?.Page ?? 'studio'),
    [query, search] = useState(''),
    [filter, setFilter] = useState('active')
  const [sidebar, showSide] = useState(true),
    [inspector, inspect] = useState(true),
    [workspace, popup] = useState(false)
  const [modal, display] = useState<Modal>(),
    [selected, select] = useState(''),
    [selection, setSelection] = useState<{ id: string; stage?: number }>({ id: '' }),
    [actionId, action] = useState(''),
    [resume, setResume] = useState<StageRef>()
  const selectRun = (id: string, stage?: number) => setSelection({ id, stage })
  const [panelRevision, revise] = useState(0)
  const [toast, note] = useState(''),
    [busy, setBusy] = useState(false)
  const upload = useRef<HTMLInputElement>(null),
    timeout = useRef(0)
  const notify = useCallback((text: string) => {
    note(text)
    clearTimeout(timeout.current)
    timeout.current = window.setTimeout(() => note(''), 6500)
  }, [])
  useEffect(() => {
    const name = initialWorkflow.current
    if (!name || !editor.current) return
    initialWorkflow.current = undefined
    if (name !== view.workflow || view.instance || view.readOnly)
      void editor.current.openTemplate(name).catch((error) => notify(String(error)))
  }, [view, notify])
  useEffect(() => {
    if (view.workflow)
      rememberLocation(view.workflow, host)?.catch((error) => notify(String(error)))
  }, [view.workflow, host, notify])
  useClose(editor, notify)
  useEffect(() => attachShellActions(notify), [notify])
  const flow = flows.find((f) => f.id === current) ?? flows[0]
  const [linked, link] = useState('')
  useEffect(() => link(''), [root])
  const [detailId, showDetail] = useState('')
  const project = useProject(root, detailId, notify)
  const { tasks, spec, runs, live, refresh, error } = project
  const choices = tasks.filter((t) => !t.stale && !t.archived && t.status !== 'completed')
  const linkedTask = choices.find((t) => t.id === linked)
  const rows = tasks.filter((t) => matches(t, filter, query))
  const visible = rows.find((t) => t.id === selected) ?? rows[0]
  const task = project.detail?.id === visible?.id ? project.detail : visible
  const waiting = live.find((r) => r.question)
  const active = live.filter((r) => r.plan.root === root)
  const counts = {
    studio: 0,
    flow: flows.length,
    tasks: choices.length,
    runs: active.length,
    clients: 0,
    panel: 0,
  }
  useEffect(() => showDetail(page === 'tasks' ? visible?.id || '' : ''), [page, visible?.id])
  useEffect(() => {
    if (native) api.clients(host, profile).catch((e) => notify(String(e)))
  }, [host, profile, notify])
  useEffect(() => {
    api
      .prefs()
      .then((s) => {
        prefs(s)
        setRoot(s.recent[0] || '')
      })
      .catch((e) => notify(String(e)))
      .finally(() => setReady(true))
    const warn = () => notify('空间不足，当前更改无法保存。请先导出工作流。')
    window.addEventListener('storage-error', warn)
    return () => window.removeEventListener('storage-error', warn)
  }, [notify])
  useEffect(() => {
    const dark = matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      document.documentElement.dataset.theme =
        profile.theme === 'auto' ? (dark.matches ? 'dark' : 'light') : profile.theme
      document.body.toggleAttribute(
        'data-ds-dark-theme',
        document.documentElement.dataset.theme === 'dark',
      )
    }
    apply()
    dark.addEventListener('change', apply)
    return () => dark.removeEventListener('change', apply)
  }, [profile.theme])
  function selectFlow(id: string) {
    focus(id)
    go('flow')
    popup(false)
  }
  function add(f: Flow) {
    setFlows((old) => [...old, f])
    selectFlow(f.id)
  }
  function create() {
    add({
      id: uid(),
      name: '新工作流 ' + (flows.length + 1),
      nodes: [
        newNode('research', 'codex', '分析任务', '梳理目标、约束和验收标准，列出下一步建议。'),
      ],
    })
  }
  function update(f: Flow) {
    setFlows((old) => old.map((v) => (v.id === f.id ? f : v)))
  }
  async function open(path?: string, forExecution = false) {
    popup(false)
    try {
      if (path !== root && editor.current && !(await editor.current.flush())) {
        notify('当前工作流未能保存，请先处理画布中的错误再切换工作区。')
        return null
      }
      const result = path ? await api.open(path) : await api.pick()
      if (result) {
        if (forExecution && result !== root) editor.current?.preferTemplate(result)
        setRoot(result)
        select('')
        search('')
        selectRun('')
        setFilter('active')
        prefs(await api.prefs())
        refresh()
      }
      return result
    } catch (e) {
      notify(String(e))
      return null
    }
  }
  async function registered() {
    const next = await api.prefs()
    prefs(next)
    setRoot((old) => (old && !next.recent.includes(old) ? next.recent[0] || '' : old))
    refresh()
  }
  async function selectProject(path: string, id?: string) {
    if (!(await open(path))) return
    if (!id) {
      go('studio')
      return
    }
    select(id)
    setFilter(id.startsWith('archive/') ? 'archive' : 'all')
    go('tasks')
  }
  const load = () => upload.current?.click()
  async function readFile(file: File) {
    try {
      if (file.size > 200 * 1024 * 1024) throw Error('文件超过 200 MB')
      const wf = /\.zip$/i.test(file.name)
        ? await parsePackage(new Uint8Array(await file.arrayBuffer()))
        : parseWorkflow(await file.text(), file.name.replace(/\.json$/i, ''))
      if (!wf.steps.length) throw Error('工作流没有可执行的步骤')
      add(imported(wf))
      notify('已导入原图，自动触发器保持关闭')
    } catch (e) {
      notify(String(e))
    }
  }
  async function save() {
    try {
      const text = serializeWorkflow(documentOf(flow))
      if (native) {
        if (await api.save(text)) notify('已导出工作流 JSON，不包含本机客户端分配')
      } else {
        const a = document.createElement('a')
        a.href = URL.createObjectURL(new Blob([text], { type: 'application/json' }))
        a.download = flow.name + '.json'
        a.click()
        setTimeout(() => URL.revokeObjectURL(a.href), 1000)
      }
    } catch (e) {
      notify(String(e))
    }
  }
  function remove() {
    const list = flows.filter((f) => f !== flow)
    if (!list.length) list.push(starter())
    setFlows(list)
    selectFlow(list[0].id)
    close()
  }
  function close() {
    display(undefined)
  }
  function edit(mode: Editor, id: string) {
    action(id)
    display(mode)
  }
  async function launch(t?: Task, old?: StageRef) {
    if (busy) return
    setBusy(true)
    try {
      if (!root && !(await open())) return
      setResume(old)
      action(t?.id || old?.run.plan.task || '')
      display('run')
    } finally {
      setBusy(false)
    }
  }
  function showTask(id: string) {
    select(id)
    search('')
    setFilter(tasks.find((t) => t.id === id)?.archived ? 'archive' : 'all')
    go('tasks')
  }
  async function runWorkflow(input: StudioLaunch) {
    if (input.root !== root) throw Error('工作区已切换，请重新执行。')
    const name = input.workflow || 'Workflow Lite'
    if (input.instance && linked && !linkedTask) throw Error('任务已失效或归档，请重新选择关联任务')
    if (input.resume && linked && input.task !== linked)
      throw Error('会话与关联任务不匹配，请改用新会话')
    const bound = input.task ?? (input.instance && linkedTask ? linkedTask.id : null)
    if (bound) {
      const task = choices.find((row) => row.id === bound)
      if (!task) throw Error('任务已失效、归档或完成，请重新选择关联任务。')
      if (pending(task))
        throw Error('请先在「SpecRune 任务」中拆分「' + task.title + '」或填写不拆分理由。')
    }
    const id = await api.start({
      root: input.root,
      task: bound,
      name,
      resume: input.resume,
      resumeStage: input.resumeStage,
      instance: input.instance,
      stages: withModels(
        [{ title: name, role: 'implement', host: input.host, prompt: input.prompt }],
        profile,
      ),
      auto: false,
    })
    selectRun(id)
    refresh()
    go('runs')
  }
  async function showRun(run: Run, stage?: number) {
    if (root !== run.plan.root && !(await open(run.plan.root))) return
    selectRun(run.id, stage)
    go('runs')
  }
  async function taskCanvas(task: Task, mode: 'follow' | 'compose') {
    try {
      const canvas = editor.current
      if (!canvas) throw Error('画布还在加载，请稍后再试。')
      if (!(await canvas.flush())) throw Error('请先处理画布中的保存错误。')
      const entries = await canvas.workflows()
      if (mode === 'follow') {
        const source = entries.find(
          (entry) => entry.readonly && entry.sourceRef === '.specrune/tasks/' + task.id,
        )
        if (!source) throw Error('未找到任务流。请检查当前项目的 SpecRune 工作流和任务文件。')
        await canvas.openTemplate(source.name, source.sourceKey)
        link('')
      } else {
        const editable = entries.filter((entry) => !entry.readonly && !entry.invalid)
        const current = editable.find((entry) => entry.name === view.workflow)
        const target = current ?? editable.sort((a, b) => b.updatedAt - a.updatedAt)[0]
        if (!target) await canvas.create()
        else if (!current || view.instance || view.readOnly) await canvas.openTemplate(target.name)
        link(task.id)
        notify('已关联「' + task.title + '」。请在画布确认工作流，再点击「执行」。')
      }
      go('studio')
    } catch (e) {
      notify(String(e))
    }
  }
  async function showInstance(id: string) {
    try {
      if (!editor.current || !(await editor.current.openInstance(id))) {
        notify('未找到该工作流实例，可能已在工作流中心删除。')
        return
      }
      go('studio')
    } catch (e) {
      notify(String(e))
    }
  }
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (modal || document.querySelector('dialog[open]')) return
      if (e.key === 'Escape') popup(false)
      if (!(e.metaKey || e.ctrlKey)) return
      if (e.defaultPrevented) return
      if (
        (page === 'panel' || page === 'studio') &&
        e.key !== 'b' &&
        e.key !== ',' &&
        e.key !== 'o'
      )
        return
      const map: Record<string, () => unknown> = {
        o: () => open(),
        n: create,
        ',': () => display('settings'),
        b: () => showSide(!sidebar),
        Enter: () => launch(page === 'tasks' ? task : undefined),
        s: save,
      }
      const fn = map[e.key]
      if (fn) {
        e.preventDefault()
        fn()
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  })
  return (
    <div
      className={motion.root + ' app ' + (overlay ? 'mac ' : '') + (sidebar ? '' : 'collapsed')}
      onClick={() => popup(false)}
    >
      {sidebar && (
        <nav className="sidebar">
          <header {...drag}>
            <IconButton title="隐藏侧栏" icon={PanelLeft} onClick={() => showSide(false)} />
          </header>
          <div className="workspace">
            <button
              className="chooser"
              onClick={(e) => {
                e.stopPropagation()
                popup(!workspace)
              }}
              title={root || '打开工作区'}
            >
              <img src={icon} alt="" />
              <div>
                <strong>Workflow Lite</strong>
                <span>{root ? base(root) : '选择工作区'}</span>
              </div>
              <ChevronsUpDown size={15} />
            </button>
            {workspace && (
              <div className="popover">
                <button onClick={() => open()}>
                  <FolderOpen />
                  打开工作区
                </button>
                {settings.recent.map((p) => (
                  <button key={p} title={p} onClick={() => open(p)}>
                    <Folder />
                    <span>{base(p)}</span>
                    {p === root && <Check />}
                  </button>
                ))}
              </div>
            )}
          </div>
          <div className="nav">
            {nav.map(([id, title, Icon]) => (
              <button key={id} className={page === id ? 'chosen' : ''} onClick={() => go(id)}>
                <Icon className={id} />
                {title}
                {!!counts[id] && (
                  <small>
                    <RollingNumber value={counts[id]} />
                  </small>
                )}
              </button>
            ))}
          </div>
          {page === 'flow' ? (
            <>
              <div className="bucket">
                <span>接力方案</span>
                <div className="inline">
                  <IconButton title="导入工作流" icon={FileInput} onClick={load} />
                  <IconButton title="新建工作流" icon={Plus} onClick={create} />
                </div>
              </div>
              <div className="scroll library">
                {flows.map((f) => (
                  <button
                    key={f.id}
                    className={flow.id === f.id ? 'chosen' : ''}
                    onClick={() => selectFlow(f.id)}
                  >
                    <GitFork size={16} />
                    <span>{f.name || '未命名'}</span>
                  </button>
                ))}
              </div>
            </>
          ) : (
            <div className="grow" />
          )}
          <div className="sidebottom">
            {live.length > 0 && (
              <button className="live" onClick={() => showRun(waiting || live[0])}>
                <i />
                {waiting ? '有待确认的请求' : live.length + ' 项正在运行'}
              </button>
            )}
            <button onClick={() => display('settings')}>
              <Settings2 size={17} />
              设置<small>{mac ? '⌘' : 'Ctrl'} ,</small>
            </button>
          </div>
        </nav>
      )}
      <main>
        <header className="toolbar" {...drag}>
          {!sidebar && (
            <IconButton title="显示侧栏" icon={PanelLeft} onClick={() => showSide(true)} />
          )}
          <strong {...drag}>
            <SwapText text={nav.find((n) => n[0] === page)![1]} />
          </strong>
          <button className="crumb" title={root || '打开项目文件夹'} onClick={() => open()}>
            <Folder size={15} />
            <span>{root ? base(root) : '打开工作区'}</span>
            <ChevronDown size={13} />
          </button>
          <div className="grow" {...drag} />
          {page === 'studio' && (view.instance || view.readOnly) ? (
            <>
              <span className="hint studio-source">
                {view.instance
                  ? '运行实例'
                  : view.view
                    ? 'SpecRune · 只读'
                    : '跟随进度 · 暂无流程定义'}
              </span>
              {view.view && view.workflow && view.sourceKey && (
                <Segment
                  value={view.view}
                  change={(next) => {
                    if (next !== view.view && view.workflow)
                      void editor.current?.openTemplate(view.workflow, view.sourceKey, next)
                  }}
                  items={[
                    ['progress', '跟随进度'],
                    ['definition', '完整流程'],
                  ]}
                />
              )}
              {view.instance && view.workflow && (
                <button
                  className="secondary"
                  onClick={() => editor.current?.openTemplate(view.workflow!, view.sourceKey)}
                >
                  返回工作流
                </button>
              )}
              <button className="secondary" onClick={() => editor.current?.create()}>
                <Plus size={14} /> 新建工作流
              </button>
            </>
          ) : page === 'studio' ? (
            <>
              {(spec || linked) && (
                <label
                  className="studio-link"
                  title={linkedTask?.title || '选择原版画布运行时关联的 SpecRune 任务'}
                >
                  <Link2 size={14} />
                  <select
                    aria-label="关联 SpecRune 任务"
                    value={linked}
                    onChange={(e) => link(e.currentTarget.value)}
                  >
                    <option value="">不关联任务</option>
                    {linked && !linkedTask && <option value={linked}>任务不可用</option>}
                    {choices.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.title}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              <span className="studio-client">执行客户端</span>
              <Segment<Host>
                value={host}
                change={setHost}
                items={[
                  ['dsh', 'DSH'],
                  ['codex', 'Codex'],
                ]}
              />
            </>
          ) : page === 'flow' ? (
            <>
              <div className="counter">
                <RollingNumber value={flow.nodes.length} /> 个步骤
              </div>
              <button className="primary play" onClick={() => launch()}>
                <Play size={13} strokeWidth={2.7} fill="currentColor" />
                运行
              </button>
              <IconButton
                title={inspector ? '隐藏步骤详情' : '显示步骤详情'}
                icon={PanelRight}
                onClick={() => inspect(!inspector)}
              />
            </>
          ) : page === 'panel' ? (
            <>
              <IconButton
                icon={RefreshCw}
                title="刷新项目"
                onClick={() => {
                  refresh()
                  revise((n) => n + 1)
                }}
              />
              <button className="secondary" onClick={() => display('hosts')}>
                <PackagePlus size={16} />
                宿主安装
              </button>
            </>
          ) : (
            <>
              <small className="auto">{root && '自动刷新'}</small>
              <IconButton
                icon={RefreshCw}
                title="刷新"
                onClick={() => {
                  refresh()
                  notify('已请求刷新')
                }}
              />
              {page === 'tasks' && spec && (
                <button className="primary" onClick={() => edit('create', '')}>
                  <Plus size={15} />
                  新建任务
                </button>
              )}
            </>
          )}
        </header>
        {error && (
          <button className="banner" onClick={() => open()}>
            <AlertCircle size={15} />
            {error} · 重新选择工作区
          </button>
        )}
        {waiting &&
          (page !== 'runs' ||
            waiting.plan.root !== root ||
            waiting.id !== (selection.id || runs[0]?.id)) && (
            <button className="banner" onClick={() => showRun(waiting)}>
              {waiting.plan.name} 正在等待确认 · 查看请求
            </button>
          )}
        {ready && native && (
          <div className="studio-frame" hidden={page !== 'studio'} inert={page !== 'studio'}>
            <Suspense fallback={<div className="empty">正在打开工作流…</div>}>
              <Studio
                actions={editor}
                onLocation={setView}
                openWorkspace={(path) => open(path, true)}
                recent={settings.recent}
                root={root}
                active={page === 'studio'}
                host={host}
                linkedTask={linkedTask?.id}
                runs={runs}
                openRun={(id, stage) => {
                  selectRun(id, stage)
                  go('runs')
                }}
                launch={runWorkflow}
                notify={notify}
              />
            </Suspense>
          </div>
        )}
        {page === 'studio' && !native && (
          <div className="empty">
            <h2>在桌面应用中打开工作流</h2>
            <p>完整画布需要本机工作流服务。</p>
            <button className="secondary" onClick={() => go('flow')}>
              查看多端接力
            </button>
          </div>
        )}
        {page === 'flow' && (
          <Canvas
            covered={!!modal}
            key={flow.id}
            {...{ flow, update, load, save, notify, inspector }}
            toggle={() => inspect(!inspector)}
            remove={() => display('delete')}
            duplicate={() => add({ ...flow, id: uid(), name: flow.name + ' 副本' })}
          />
        )}
        {page === 'tasks' && (
          <Tasks
            follow={(t) => taskCanvas(t, 'follow')}
            compose={(t) => taskCanvas(t, 'compose')}
            {...{
              tasks,
              runs,
              task,
              select,
              edit,
              launch,
              query,
              search,
              root,
              spec,
              filter,
              setFilter,
            }}
            pick={() => open()}
          />
        )}
        {page === 'runs' && (
          <Runs
            {...{ runs, notify, root }}
            showInstance={showInstance}
            selected={selection.id}
            stage={selection.stage}
            select={selectRun}
            reload={refresh}
            resume={(r) => launch(undefined, r)}
            pick={() => open()}
          />
        )}
        {page === 'panel' && (
          <Suspense fallback={<div className="empty">正在载入项目…</div>}>
            <ProjectPanel
              key={root + panelRevision}
              root={root}
              available={!!settings.tools.node}
              open={selectProject}
              activate={async (path) => {
                await open(path)
              }}
              changed={registered}
              setup={() => display('settings')}
            />
          </Suspense>
        )}
        {page === 'clients' && (
          <Clients
            tasks={tasks}
            runs={runs}
            showRun={showRun}
            prefs={settings}
            openSettings={() => display('settings')}
            showTask={showTask}
          />
        )}
      </main>
      <input
        ref={upload}
        hidden
        type="file"
        accept=".json,.zip"
        onChange={(e) => {
          const file = e.target.files?.[0]
          if (file) readFile(file)
          e.target.value = ''
        }}
      />
      {modal === 'hosts' && (
        <Suspense fallback={null}>
          <Hosting root={spec ? root : ''} close={close} changed={() => revise((n) => n + 1)} />
        </Suspense>
      )}
      {modal === 'settings' && (
        <Preferences {...{ profile, settings, close }} set={setProfile} refresh={prefs} />
      )}
      {modal === 'run' && (
        <Launch
          {...{ tasks, flows, profile, root, settings, close, resume, edit }}
          initial={flow.id}
          task={actionId}
          setup={() => display('settings')}
          started={(id) => {
            selectRun(id)
            refresh()
            go('runs')
            close()
          }}
        />
      )}
      {modal === 'delete' && (
        <Dialog title="删除工作流？" close={close}>
          <p>将从本机移除「{flow.name}」，已导出的文件和运行记录会保留。</p>
          <footer>
            <button className="secondary" onClick={close}>
              取消
            </button>
            <button className="danger secondary" onClick={remove}>
              删除
            </button>
          </footer>
        </Dialog>
      )}
      {(modal === 'create' || modal === 'context' || modal === 'explain') && (
        <TaskForm
          mode={modal}
          root={root}
          id={actionId}
          close={close}
          done={(id) => {
            close()
            refresh()
            showTask(id)
            notify('任务已更新')
          }}
        />
      )}
      {toast && (
        <div className="toast" role="status">
          {toast}
          <IconButton title="关闭消息" icon={X} onClick={() => note('')} />
        </div>
      )}
    </div>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
