import { createRoot } from 'react-dom/client'
import {
  lazy,
  startTransition,
  Suspense,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { X } from 'lucide-react'
import { folderName } from '../../../src/client/model/hostPath'
import { shareSame } from '../../../src/client/model/samePlain'
import { errorMessage } from '../../../src/client/rpc'
import { useClose } from '../close'
import { isReceiptHost } from '../clientHosts'
import type { Host } from '../model'
import type { RelayPlan } from './studio/specRuneRelay'
import type { WorkflowEntry } from '../../../src/shared/types'
import { WorkbenchHome, landingPage, rememberLanding } from './studio/WorkbenchHome'
import { Relay } from './studio/Relay'
import { Sessions } from './studio/Sessions'
import { ManagedDialog, type ManagedSelection } from './studio/ManagedDialog'
import { canManage, type ManagedPlan } from './studio/ManagedPlan'
import { useSessionIndex, runWaiting, type Resume } from './studio/execution'
import type { RecordTarget } from './studio/history'
import { attachShellActions, invoke, onStudioAction } from '../shell'
import Studio, { type EditorActions, type EditorLocation, type StudioLaunch } from './Studio'
import { returnToEditor, saveBeforeLeaving, showProgress, taskSource } from './goTasks'
import css from './GoStudio.module.css'

import { Projects } from './studio/Projects'
import { Tasks } from './studio/Tasks'
import { Clients } from './studio/Clients'
import { Records } from './studio/Records'
import { pollWorkbench } from './studio/workbenchPoll'
import {
  autoTask,
  canvasObservation,
  followAction,
  followedTask,
  previewTask,
  location,
  currentLink,
  type FollowSelection,
  type TaskRow,
  type Workbench,
  type Page,
  type Source,
} from './studio/model'

import { WorkflowGuide } from './studio/ProjectOverview'
import { ProjectHosts } from './studio/ProjectHosts'
import { ProjectSetup } from './studio/ProjectSetup'
import { launcherTask, launcherTarget, type LauncherTarget } from './studio/launcher'

import { ringPreferred, rememberRing } from './ring/preference'

import { studioTools } from './studio/commands'
import { useEclipse } from './ring/useEclipse'
import { RingConsole, RingMenu } from './ring/RingConsole'
import './ring/console.css'

const loadRing = () => import('./ring/RingHome')
const RingHome = lazy(loadRing)

type Destination = {
  path: string
  page: 'projects' | 'tasks' | 'studio'
  id?: string
  launcher?: { target: LauncherTarget; mode: 'browse' | 'manage' | 'sessions' }
}
type Sheet =
  | { kind: 'hosting' | 'guide' }
  | { kind: 'setup'; path?: string }
  | ({ kind: 'manage' } & ManagedSelection)

const empty = { workflow: null, instance: null, readOnly: false }

type SceneBridge = {
  ring: boolean
  setRing(value: boolean): void
  setCovered(value: boolean): void
  dispatch: React.RefObject<((action: string) => void) | null>
}
function App() {
  // Switching projects remounts the editor, never the camera or the task reader.
  const [ring, setRing] = useState(ringPreferred)
  const [covered, setCovered] = useState(false)
  const dispatch = useRef<SceneBridge['dispatch']['current']>(null)
  const editor = useRef<EditorActions | null>(null)
  const [message, notify] = useState('')
  const [connectionError, setConnectionError] = useState('')
  const [state, update] = useState<Workbench>()
  const [fresh, setFresh] = useState(false)
  const serial = useRef(0)
  const destination = useRef<Destination | undefined>(undefined)
  const lastRun = useRef<Workbench['run']>(undefined)
  const readWorkbench = useCallback(async () => {
    const ticket = ++serial.current
    const known = lastRun.current
    const { cached, ...next } = await invoke<Workbench & { cached?: boolean }>('studio_state', {
      id: known?.id,
      revision: known?.revision,
    })
    if (cached) next.run = known
    next.tasks ??= []
    if (serial.current === ticket && !document.hidden) {
      lastRun.current = next.run
      update((previous) => shareSame(previous, next))
      setFresh(true)
      setConnectionError('')
    }
    return next
  }, [])
  useEffect(() => {
    const stop = pollWorkbench(
      readWorkbench,
      () => {
        serial.current++
        setFresh(false)
      },
      (error) => {
        setFresh(false)
        setConnectionError('连接中断，正在重试。' + errorMessage(error))
      },
    )
    return () => {
      stop()
      serial.current++
    }
  }, [readWorkbench])
  useEffect(() => attachShellActions(notify), [])
  useClose(editor, notify)
  return (
    <main className={css.window}>
      <Suspense fallback={!covered ? <div className={css.loading}>正在打开符文星环…</div> : null}>
        {ring && state && (
          <RingHome active={!covered} navigate={(action) => dispatch.current?.(action)} />
        )}
      </Suspense>
      {state ? (
        <Workspace
          key={state.root}
          {...{
            state,
            fresh,
            editor,
            notify,
            readWorkbench,
            destination,
            ring,
            setRing,
            setCovered,
            dispatch,
          }}
        />
      ) : (
        <div className={css.loading}>正在打开工作流…</div>
      )}
      {(message || connectionError) && (
        <div className={css.message} role="alert">
          {message || connectionError}
          <button
            aria-label="关闭提示"
            onClick={() => (message ? notify('') : setConnectionError(''))}
          >
            <X size={15} />
          </button>
        </div>
      )}
    </main>
  )
}

interface Props extends SceneBridge {
  state: Workbench
  fresh: boolean
  destination: React.RefObject<Destination | undefined>
  editor: React.RefObject<EditorActions | null>
  notify(text: string): void
  readWorkbench(): Promise<Workbench>
}

function Workspace({
  state,
  fresh,
  editor,
  notify,
  readWorkbench,
  destination,
  ring,
  setRing,
  setCovered,
  dispatch,
}: Props) {
  const refresh = useCallback(async () => {
    await readWorkbench()
  }, [readWorkbench])
  const { root, host, tasks, run } = state
  const active = fresh ? autoTask(tasks) : undefined
  const latest = useRef(tasks)
  useLayoutEffect(() => {
    latest.current = tasks
  }, [tasks])
  const [view, setView] = useState<EditorLocation>(empty)
  const [source, select] = useState<FollowSelection>()
  const [busy, setBusy] = useState(false)
  // Workspace is keyed by path. Carry a panel or launcher link across one remount.
  const pending = destination.current?.path === root ? destination.current : undefined
  const pendingLauncher = useRef(pending?.launcher)
  const [menu, openMenu] = useState(false)
  const [page, display] = useState<Page>(() => pending?.page ?? (ring ? 'home' : landingPage()))
  const { eclipse, transitionTo } = useEclipse((next) => {
    rememberRing(next)
    // Let the first visit resolve RingHome under the eclipse. Committing
    // the Suspense fallback here would reveal a loading label mid-fade.
    startTransition(() => {
      setRing(next)
      display('home')
    })
  })
  const [initialId, focusTask] = useState(pending?.id)
  useLayoutEffect(() => {
    document.body.toggleAttribute('data-ring-shell', ring)
    return () => document.body.removeAttribute('data-ring-shell')
  }, [ring])
  const [projectRevision, resetProjects] = useState(0)
  const [sheet, showSheet] = useState<Sheet>()
  useLayoutEffect(() => {
    destination.current = undefined
  }, [root, destination])
  useEffect(() => {
    if (page !== 'tasks') focusTask(undefined)
  }, [page])
  const [recent, setRecent] = useState<string[]>([])
  const [templates, setTemplates] = useState<WorkflowEntry[]>([])
  useEffect(() => {
    if (!ring) rememberLanding(page)
  }, [page, ring])
  const [selection, setSelection] = useState<TaskRow>()
  const linked = currentLink(tasks, selection)
  const locked = useRef(false)
  const running = run?.state === 'running' || run?.state === 'waiting'
  const [requested, showReport] = useState<RecordTarget>()
  const [relayTask, pickRelayTask] = useState<TaskRow>()
  const [sessionTask, pickSessionTask] = useState<TaskRow>()
  const waiting = runWaiting(run)
  useEffect(() => {
    if (selection && !linked) {
      setSelection(undefined)
      notify('已取消关联。任务已完成、归档或目录已变更。')
    }
  }, [selection, linked, notify])

  const previous = useRef<string | undefined>(undefined)
  const previousRun = useRef<string | null>(null)
  // An instance can cover a receipt graph while other runs take over the
  // selection. Returning to the same template can reuse its mounted document.
  const coveredGraph = useRef<FollowSelection | undefined>(undefined)
  useLayoutEffect(() => {
    if (
      !view.instance &&
      view.view !== 'definition' &&
      source?.confirmed &&
      source.key === view.sourceKey
    )
      coveredGraph.current = source.confirmed.receiptRevision === undefined ? undefined : source
  }, [source, view])
  // Returning to a run's own workflow keeps the source key. Cancel the
  // pending follow even before the editor finishes loading that workflow.
  const manualPick = useRef(0)
  useLayoutEffect(() => {
    if (!fresh) {
      manualPick.current++
      select((picked) =>
        picked &&
        (picked.confirmed?.receiptRevision !== undefined || isReceiptHost(picked.confirmed?.host))
          ? { ...picked, confirmed: null }
          : picked,
      )
    }
  }, [fresh])
  useLayoutEffect(
    () => () => {
      manualPick.current++
    },
    [],
  )
  const onUserNavigation = useCallback(() => {
    manualPick.current++
    select((picked) => picked && { ...picked, mode: 'browse' })
  }, [])
  const onLocation = useCallback((next: EditorLocation) => {
    setView(next)
    if (!next.instance && !next.readOnly && next.workflow) previous.current = next.workflow
    // WorkflowView loses the source of a vanished run on its next list refresh.
    // Keep our selection in that case. A different run or template is a user pick.
    if (!next.instance || next.instance !== previousRun.current || next.sourceKey) {
      const covered = previousRun.current && !next.instance ? coveredGraph.current : undefined
      select((picked) => {
        if (!picked || picked.key !== next.sourceKey) return
        if (
          covered?.key === picked.key &&
          covered.confirmed?.receiptRevision !== picked.confirmed?.receiptRevision
        )
          return { ...picked, confirmed: null }
        return picked
      })
    }
    previousRun.current = next.instance
  }, [])
  const report = useCallback((error: unknown) => notify(errorMessage(error)), [notify])
  const sessionIndex = useSessionIndex(root, run, tasks, report)
  const { runs } = sessionIndex
  const navigate = useCallback(
    async (change: (canvas: EditorActions) => Promise<void>) => {
      if (locked.current) return
      locked.current = true
      setBusy(true)
      notify('')
      try {
        await change(await saveBeforeLeaving(editor.current))
      } catch (error) {
        report(error)
      } finally {
        locked.current = false
        setBusy(false)
      }
    },
    [editor, report, notify],
  )

  useEffect(() => {
    let disposed = false
    invoke<string[]>('recent_projects')
      .then((rows) => {
        if (!disposed) setRecent(rows)
      })
      .catch(report)
    return () => {
      disposed = true
    }
  }, [root, report])

  useEffect(() => {
    let disposed = false
    void editor.current
      ?.workflows()
      .then((rows) => {
        if (!disposed)
          setTemplates(
            rows
              .filter((row) => !row.readonly && !row.invalid)
              .sort((a, b) => b.updatedAt - a.updatedAt),
          )
      })
      .catch(report)
    return () => {
      disposed = true
    }
  }, [editor, view.workflow, root, report, page === 'home'])

  const registryChanged = useCallback(async () => {
    setRecent(await invoke<string[]>('recent_projects'))
    await refresh()
  }, [refresh])

  async function switchProject(path?: string, retainTemplate = false, target?: Destination) {
    if (running) {
      notify('请在执行结束后切换工作区。')
      return null
    }
    if (path === root) {
      focusTask(target?.id)
      display(target?.page ?? 'studio')
      return root
    }
    let selected: string | null = null
    await navigate(async (canvas) => {
      destination.current = target ?? (path ? { path, page: 'studio' } : undefined)
      try {
        selected = path
          ? await invoke<string>('open_project', { root: path })
          : await invoke<string | null>('choose_project')
      } finally {
        if (!selected) destination.current = undefined
      }
      if (!selected) return
      // The new workspace mounts before a state change on the old one
      // can take effect. Use the canonical path returned by the picker.
      destination.current =
        selected === root
          ? undefined
          : { ...target, path: selected, page: target?.page ?? 'studio' }
      if (selected !== root && retainTemplate) canvas.preferTemplate(selected)
      await refresh()
      display(target?.page ?? 'studio')
    })
    return selected
  }

  const openTask = useCallback(
    (
      request: TaskRow | LauncherTarget,
      mode: Source['mode'] | 'manage' | 'sessions',
      prior?: FollowSelection,
    ) => {
      if ('path' in request) manualPick.current++
      const ticket = manualPick.current
      let row: TaskRow | undefined
      const current = () => {
        if (!editor.current || document.hidden || manualPick.current !== ticket) return false
        if (!row) return true
        const target = prior
          ? followedTask(latest.current, prior, view.view)
          : (mode === 'auto' && autoTask(latest.current)) ||
            latest.current.find((task) => task.generation === request.generation)
        return (
          target?.generation === row.generation &&
          target.ref === row.ref &&
          target.receiptRevision === row.receiptRevision &&
          (mode === 'browse' || target.host === row.host)
        )
      }
      return navigate(async (canvas) => {
        if ('path' in request) {
          const snapshot = await readWorkbench()
          if (!current()) return
          row = launcherTask(request, snapshot)
          if (!row) {
            focusTask(undefined)
            display('tasks')
            if (request.ref) notify('启动器中的任务已变更，请从任务列表重新选择。')
            return
          }
        } else row = request
        if (mode === 'sessions') {
          pickSessionTask(row)
          display('sessions')
          return
        }
        if (mode === 'manage') {
          if (!canManage(row)) throw Error('只能托管进行中的 SpecRune 任务。')
          showSheet({ kind: 'manage', task: row })
          return
        }
        const { ref, generation, updated } = row
        const target = taskSource(await canvas.workflows(), root, ref, generation)
        if (!current()) return
        // The native directory scan and graph/list are separate snapshots.
        // Do not associate the previous run with a replacement directory.
        if (prior && prior.generation !== generation && prior.key === target.key) return
        if (
          prior &&
          prior.generation === generation &&
          prior.ref === ref &&
          prior.key !== target.key
        )
          return
        const preview = previewTask(row, mode, prior ?? source)
        let opened: boolean
        if (prior && view.view === 'definition' && target.hasDefinition)
          opened = await canvas.openTemplate(target.name, target.key, 'definition', current)
        else if (preview) {
          if (prior?.key === target.key && prior.name === target.name && !view.instance)
            opened = await canvas.refreshProgress(target.key, current)
          else opened = await canvas.openTemplate(target.name, target.key, 'progress', current)
        } else opened = await showProgress(canvas, root, target, current, true)
        if (!opened || !current()) return
        if (preview) coveredGraph.current = undefined
        select({ ...target, generation, updated, mode, confirmed: row })
        display('studio')
      })
    },
    [navigate, root, editor, view.instance, view.view, source, readWorkbench, notify],
  )
  // The destination editor owns its own save barrier and navigation lock.
  // Wait until its imperative actions are mounted before opening the graph.
  useEffect(() => {
    const target = pendingLauncher.current
    if (!target) return
    pendingLauncher.current = undefined
    void openTask(target.target, target.mode)
  }, [openTask])
  function follow(ref: string, auto: boolean) {
    const row = fresh && (auto ? active : tasks.find((task) => task.ref === ref))
    if (row) void openTask(row, auto ? 'auto' : 'browse')
    else notify('该任务已变更，请重新选择。')
  }

  // Restore navigation when the editor opened a saved location itself or a task
  // was picked from Workflow Lite's own menu. Never navigate by title.
  useEffect(() => {
    const key = view.sourceKey
    if (!key || !fresh || busy || source || !editor.current) return
    let disposed = false
    let timer = 0
    const restore = async () => {
      if (disposed || !editor.current || document.hidden) return
      try {
        const entries = await editor.current.workflows()
        if (disposed) return
        const row = entries.find((entry) => entry.sourceKey === key && entry.workspace === root)
        const task = tasks.find((entry) => entry.ref === row?.sourceRef)
        if (!row || !task) return
        const { ref, generation, updated } = task
        select({
          ...taskSource([row], root, ref, generation),
          generation,
          updated,
          mode: 'browse',
          confirmed: view.instance && task.receiptRevision === undefined ? task : null,
        })
      } catch (error) {
        if (disposed) return
        report(error)
        timer = window.setTimeout(restore, 2400)
      }
    }
    void restore()
    return () => {
      disposed = true
      clearTimeout(timer)
    }
  }, [fresh, busy, source, view.sourceKey, view.instance, editor, root, tasks, report])

  // A pinned task can move into the archive. Only automatic following may
  // switch to a different directory, even when it reuses the same task ref.
  const watched = fresh ? followedTask(tasks, source, view.view) : undefined
  useEffect(() => {
    if (page !== 'studio' || busy || !source || !watched) return
    const action = followAction(source, watched, view)
    if (!action) return
    let disposed = false
    let timer = 0
    const ticket = manualPick.current
    const current = () =>
      !disposed &&
      !document.hidden &&
      !locked.current &&
      ticket === manualPick.current &&
      followedTask(latest.current, source, view.view) === watched
    const check = async () => {
      if (current() && document.visibilityState !== 'hidden' && editor.current) {
        try {
          if (action === 'resolve') await openTask(watched, source.mode, source)
          else if (action === 'refresh') {
            const confirmed = await editor.current.refreshProgress(source.key, current)
            if (confirmed && current() && source.confirmed !== watched)
              select((picked) => (picked === source ? { ...picked, confirmed: watched } : picked))
          } else await showProgress(editor.current, root, source, current, false)
        } catch (error) {
          if (!disposed) report(error)
        }
      }
      if (!disposed) timer = window.setTimeout(check, 2400)
    }
    // A receipt can change without touching task.json. Refresh the mounted
    // graph on a changed snapshot and retain the slower fallback for idle data.
    const changed = action === 'refresh' && source.confirmed !== watched
    timer = window.setTimeout(check, action === 'resolve' ? 500 : changed ? 0 : 2400)
    return () => {
      disposed = true
      clearTimeout(timer)
    }
  }, [page, busy, source, view, editor, watched, openTask, root, report])

  function openRun(report?: string, stage?: number) {
    const id = report ?? (running ? run?.id : undefined)
    showReport(id ? { report: id, stage } : undefined)
    display('runs')
  }
  function started() {
    openRun()
    void refresh().catch(report)
  }
  async function launch(input: StudioLaunch) {
    if (input.root !== root) throw Error('工作区已切换，请重新执行。')
    if (!input.resume && input.task && input.task !== linked?.id)
      throw Error('关联任务已变更，请重新选择。')
    const generation = tasks.find((t) => t.id === input.task)?.generation
    await invoke('studio_launch', { input: { ...input, interactive: true, generation } })
    started()
  }
  async function startRelay(plan: RelayPlan, auto: boolean, task?: TaskRow) {
    await saveBeforeLeaving(editor.current)
    await invoke('studio_relay', {
      root,
      task: task?.id,
      generation: task?.generation,
      ...plan,
      auto,
    })
    started()
  }
  async function manage(plan: ManagedPlan) {
    await saveBeforeLeaving(editor.current)
    await invoke('studio_manage', { root, ...plan })
    showSheet(undefined)
    started()
  }
  async function resume(from: Resume, prompt: string) {
    await saveBeforeLeaving(editor.current)
    await invoke('studio_continue', { root, ...from, prompt })
    started()
  }
  function changeHost(next: Host) {
    if (next === host || running) return
    void invoke('set_host', { host: next }).then(refresh).catch(report)
  }
  function openInstance(id: string) {
    void navigate(async (canvas) => {
      onUserNavigation()
      if (!(await canvas.openInstance(id))) throw Error('当前工作区内未找到该实例。')
      display('studio')
    })
  }
  function link(task: TaskRow) {
    if (task === linked) {
      setSelection(undefined)
      return
    }
    void navigate(async (canvas) => {
      display('studio')
      if (view.instance || view.readOnly || source || !view.workflow)
        await returnToEditor(canvas, previous.current)
      setSelection(task)
    })
  }
  // Native window controls only submit navigation intents. Reuse Studio's
  // own saved locations, instance checks and save barrier in every direction.
  function performAction(action: string, value = '') {
    if (action === 'run-update') {
      void refresh().catch(report)
      return
    }
    if (eclipse || locked.current || document.body.inert) {
      if (action.startsWith('launcher-')) notify('工作台正忙，请稍后从启动器重新打开。')
      return
    }
    if (document.querySelector('dialog[open]')) {
      notify('请先处理画布中打开的对话框。')
      return
    }
    notify('')
    switch (action) {
      case 'ring':
      case 'classic':
        if (ring !== (action === 'ring')) {
          if (!ring) void loadRing().catch(report)
          transitionTo(!ring)
        }
        break
      case 'console':
        openMenu(true)
        break
      case 'search':
      case 'monitor':
        void invoke(action === 'search' ? 'studio_search' : 'studio_monitor').catch(report)
        break
      case 'home':
      case 'studio':
      case 'settings':
      case 'tasks':
      case 'projects':
        display(action)
        break
      case 'sessions':
        pickSessionTask(undefined)
        display('sessions')
        break
      case 'runs':
        openRun()
        break
      case 'relay':
        pickRelayTask(undefined)
        display('relay')
        break
      case 'add-project':
        showSheet({ kind: 'setup' })
        break
      case 'launcher-setup':
        if (value.trim()) showSheet({ kind: 'setup', path: value })
        else notify('未找到项目目录，请从启动器重新选择。')
        break
      case 'manage':
        if (!root) notify('请先打开工作区。')
        else if (running) openRun()
        else showSheet({ kind: 'manage' })
        break
      case 'launcher-sessions':
      case 'launcher-manage':
      case 'launcher-open': {
        const mode =
          action === 'launcher-manage'
            ? 'manage'
            : action === 'launcher-sessions'
              ? 'sessions'
              : 'browse'
        const target = launcherTarget(value)
        if (!target || (mode !== 'browse' && !target.ref))
          notify('启动器中的项目或任务信息无效，请重新选择。')
        else if (target.path === root) void openTask(target, mode)
        else
          void switchProject(target.path, false, {
            path: target.path,
            page: 'tasks',
            launcher: { target, mode },
          })
        break
      }
      case 'guide':
        if (!root) notify('请先打开工作区。')
        else showSheet({ kind: 'guide' })
        break
      case 'hosting':
        showSheet({ kind: 'hosting' })
        break
      case 'library':
        display('projects')
        break
      case 'task':
        follow(value, false)
        break
      case 'auto':
        if (active) void openTask(active, 'auto')
        break
      case 'choose':
        void switchProject()
        break
      case 'project':
        void switchProject(value)
        break
      case 'host':
        if (value === 'codex' || value === 'dsh') changeHost(value)
        break
      case 'unlink':
        setSelection(undefined)
        break
      case 'new':
        void navigate(async (canvas) => {
          display('studio')
          await canvas.create()
        })
        break
      case 'template':
        void navigate(async (canvas) => {
          await canvas.openTemplate(value)
          display('studio')
        })
        break
      case 'edit':
        void navigate((canvas) => returnToEditor(canvas, previous.current))
        break
      case 'definition':
        if (source?.hasDefinition)
          void navigate(async (canvas) => {
            await canvas.openTemplate(source.name, source.key, 'definition')
          })
        break
      case 'progress': {
        const row = fresh && followedTask(tasks, source)
        if (source && row) void openTask(row, source.mode === 'auto' ? 'auto' : 'follow')
        else notify('该任务已变更，请重新选择。')
        break
      }
    }
  }
  useLayoutEffect(() => {
    dispatch.current = performAction
    return () => {
      dispatch.current = null
    }
  })
  useLayoutEffect(() => {
    setCovered(page !== 'home')
  }, [setCovered, page])
  useLayoutEffect(() => onStudioAction(performAction))

  const rootName = root ? folderName(root) : ''
  const { unavailable, followSource, receipt } = canvasObservation(tasks, source, view, fresh)
  const info = location(page, view, source, linked, rootName)
  const note = page === 'studio' && (receipt || (fresh && info.auto && !active && '等待客户端活动'))
  const tools = studioTools({ ...info, root, running, waiting })
  const panel = {
    page,
    rootName,
    title: note ? info.title + ' · ' + note : info.title,
    host,
    tools,
    busy,
    running,
    navigate: performAction,
  }
  useLayoutEffect(() => {
    void invoke('studio_chrome', {
      ...info,
      subtitle: note ? info.subtitle + ' · ' + note : info.subtitle,
      ring,
      eclipse,
      tools,
      root,
      host,
      busy,
      running,
      waiting,
      active: active?.title ?? '',
      recent,
      templates: templates.map((row) => row.name),
    }).catch(report)
  }, [
    root,
    page,
    ring,
    eclipse,
    host,
    busy,
    running,
    waiting,
    view,
    source,
    note,
    linked,
    active?.title,
    recent,
    templates,
    report,
  ])
  const visible = page === 'studio' && !unavailable
  return (
    <>
      {ring && menu && <RingMenu {...panel} dismiss={() => openMenu(false)} />}
      <RingConsole enabled={ring} {...panel}>
        {page === 'studio' && unavailable && (
          <div className={css.loading} role="status">
            {!fresh
              ? '正在重新核实任务…'
              : watched
                ? '正在重新核实任务进度…'
                : '原任务已移除或变更，请在「SpecRune 任务」中重新选择。'}
          </div>
        )}
        <div
          className={css.editor}
          hidden={!visible}
          inert={!visible}
          data-follow={source?.mode === 'auto' ? 'auto' : undefined}
          data-view={view.view}
        >
          <Studio
            active={visible}
            followSource={followSource}
            root={root}
            host={host}
            runs={runs}
            openRun={openRun}
            recent={recent}
            actions={editor}
            onLocation={onLocation}
            onUserNavigation={onUserNavigation}
            linkedTask={linked?.id}
            openWorkspace={(path) => switchProject(path, true)}
            launch={launch}
            notify={notify}
          />
        </div>
        {page === 'home' && !ring && (
          <WorkbenchHome
            {...{ root, templates, tasks, run, recent, active, busy, running, waiting, openRun }}
            act={performAction}
          />
        )}
        {page === 'tasks' && (
          <Tasks
            root={root}
            running={running}
            tasks={tasks}
            fresh={fresh}
            initialId={initialId}
            changed={refresh}
            linked={linked}
            follow={follow}
            link={link}
            sessions={(task) => {
              pickSessionTask(task)
              display('sessions')
            }}
            relay={(task) => {
              pickRelayTask(task)
              display('relay')
            }}
            busy={busy}
            choose={() => void switchProject()}
          />
        )}
        {page === 'projects' && (
          <Projects
            key={projectRevision}
            root={root}
            recent={recent}
            busy={busy || running}
            tasks={tasks}
            changed={registryChanged}
            open={(path) => void switchProject(path)}
            activate={(path) => void switchProject(path, false, { path, page: 'projects' })}
            openTask={(path, id) => void switchProject(path, false, { path, page: 'tasks', id })}
            add={() => showSheet({ kind: 'setup' })}
          />
        )}
        {page === 'settings' && <Clients {...{ host, changeHost, running, notify }} />}
        {page === 'relay' && (
          <Relay
            root={root}
            tasks={tasks}
            linked={relayTask ?? linked}
            busy={busy || running}
            start={startRelay}
            manage={(task, goal) => showSheet({ kind: 'manage', task, goal })}
            choose={() => void switchProject()}
          />
        )}
        {page === 'sessions' && (
          <Sessions
            {...sessionIndex}
            {...{ root, tasks, resume, openRun }}
            taskFilter={sessionTask}
            manage={(task, origin) => showSheet({ kind: 'manage', task, origin })}
            openTask={(ref) => follow(ref, false)}
            clearTaskFilter={() => pickSessionTask(undefined)}
            busy={busy || running}
            choose={() => void switchProject()}
          />
        )}
        {page === 'runs' && (
          <Records
            {...sessionIndex}
            {...{ tasks, root, run, openInstance, notify, requested, resume, refresh }}
            openTask={(ref) => follow(ref, false)}
          />
        )}
      </RingConsole>
      {sheet?.kind === 'setup' && (
        <ProjectSetup
          active={root}
          path={sheet.path}
          close={() => {
            showSheet(undefined)
            // Create and clone register a path before optional initialization.
            void registryChanged().catch(report)
          }}
          done={async (path) => {
            if (path === root) resetProjects((revision) => revision + 1)
            await switchProject(path, false, { path, page: 'projects' })
          }}
        />
      )}
      {sheet?.kind === 'hosting' && (
        <ProjectHosts
          active={root}
          root={root}
          close={() => showSheet(undefined)}
          changed={registryChanged}
        />
      )}
      {sheet?.kind === 'manage' && (
        <ManagedDialog
          {...sessionIndex}
          {...{ root, tasks }}
          initial={sheet}
          busy={busy || running}
          start={manage}
          close={() => showSheet(undefined)}
        />
      )}
      {sheet?.kind === 'guide' && <WorkflowGuide root={root} close={() => showSheet(undefined)} />}
    </>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
