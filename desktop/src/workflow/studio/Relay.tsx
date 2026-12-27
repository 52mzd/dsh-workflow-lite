import { lazy, Suspense, useEffect, useLayoutEffect, useRef, useState } from 'react'
import {
  BookOpenText,
  Check,
  ChevronDown,
  FolderOpen,
  ListTree,
  Play,
  Plus,
  Route,
  Workflow as WorkflowIcon,
  X,
} from 'lucide-react'
import { toBase64 } from '../../../../src/client/model/pack'
import { errorMessage } from '../../../../src/client/rpc'
import { names, roleNames, uid } from '../../model'
import { invoke } from '../../shell'
import { IconButton } from '../../ui'
import { serializeWorkflow, type Workflow } from '..'
import { canLink, currentLink, type TaskRow } from './model'
import { RelayMenu } from './RelayMenu'
import { RelaySteps } from './RelaySteps'
import { SpecRunePicker } from './SpecRunePicker'
import {
  flowFromSteps,
  preparePlan,
  readGuide,
  usesGuide,
  type Guide,
  type RelayPlan,
} from './specRuneRelay'
import {
  addFlow,
  blankFlow,
  exportGraph,
  initialLibrary,
  readFlow,
  removeCurrent,
  restoreLibrary,
  type Flow,
  type Library,
  type Stage,
} from './relayPlans'
import css from './Relay.module.css'

const OriginalView = lazy(() => import('../OriginalView'))
const storageKey = 'workflow-lite.relay.v1'

function savedPlanLabel(flow: Flow) {
  const stages = flow.source ? flow.nodes.slice(0, 1) : flow.nodes
  const clients = new Set(stages.map((stage) => names[stage.host]))
  return (flow.name || '未命名方案') + ' · ' + [...clients].join(' / ')
}

// Keep an unsaved draft across page switches if the WebView runs out of
// local storage. Never overwrite an unreadable library on initial mount.
let volatile: Library | undefined
function openLibrary() {
  if (volatile) return { library: volatile, error: '方案仅保留至应用退出。请导出需要的工作流。' }
  try {
    return { library: restoreLibrary(localStorage.getItem(storageKey)), error: '' }
  } catch {
    return { library: initialLibrary(), error: '未能读取本机方案。当前显示默认方案。' }
  }
}

type Props = {
  root: string
  tasks: TaskRow[]
  linked?: TaskRow
  busy: boolean
  manage?(task: TaskRow | undefined, goal: string): void
  start: (plan: RelayPlan, auto: boolean, task?: TaskRow) => Promise<void>
  choose: () => void
}
type Modal =
  | {
      type: 'preview'
      steps: Stage[]
      task?: TaskRow
      auto: boolean
      guide?: Guide
      guideChanged: boolean
    }
  | { type: 'remove' }
  | { type: 'graph'; graph: Workflow }
  | { type: 'specrune'; guide: Guide }

export function Relay({ root, tasks, linked, busy, start, choose, manage }: Props) {
  const [initial] = useState(openLibrary)
  const [library, setLibrary] = useState(initial.library)
  const [warning, setWarning] = useState(initial.error)
  const [message, notify] = useState('')
  const [pending, setPending] = useState(false)
  const [modal, show] = useState<Modal>()
  const [task, pick] = useState(linked)
  const [auto, setAuto] = useState(false)
  const [goal, setGoal] = useState('')
  // Only a project selection or an explicitly completed preview accepts
  // a revision. Never carry that decision across workspaces or restarts.
  const revisions = useRef(new Map<string, string>())
  const name = useRef<HTMLInputElement>(null)
  const upload = useRef<HTMLInputElement>(null)
  const available = tasks.filter(canLink)
  const target = currentLink(available, task)
  const changed = !!task && !target
  const flow = library.flows.find((f) => f.id === library.current)!
  const multi = !flow.source && flow.nodes.length > 1
  const guided = usesGuide(flow)
  const needsTask = guided && !target
  useEffect(() => {
    if (library === initial.library) return
    try {
      localStorage.setItem(storageKey, JSON.stringify(library))
      volatile = undefined
      setWarning('')
    } catch {
      volatile = library
      setWarning('无法保存到本机。请导出需要的工作流，退出应用后未保存的改动会丢失。')
    }
  }, [library, initial])

  function change(next: Library, rename = false) {
    setLibrary(next)
    setGoal('')
    setAuto(false)
    notify('')
    show(undefined)
    if (rename) requestAnimationFrame(() => name.current?.select())
  }
  function update(next: Flow) {
    setLibrary({ ...library, flows: library.flows.map((f) => (f.id === next.id ? next : f)) })
    if (next.nodes.length < 2) setAuto(false)
    if (!usesGuide(next)) setGoal('')
    notify('')
  }

  async function perform(action: () => void | Promise<void>) {
    if (pending) return
    setPending(true)
    notify('')
    try {
      await action()
    } catch (err) {
      notify(errorMessage(err))
    } finally {
      setPending(false)
    }
  }
  async function save() {
    const graph = exportGraph(flow)
    const data = toBase64(new TextEncoder().encode(serializeWorkflow(graph)))
    if (await invoke('workflow_save', { name: graph.name + '.json', data }))
      notify('已导出工作流 JSON。客户端和角色分配保留在本机。')
  }
  async function selectSteps() {
    if (!root) return choose()
    if (!available.length) throw Error('请先在当前项目创建一个可接力的 SpecRune 任务。')
    show({ type: 'specrune', guide: await readGuide(root) })
  }
  async function prepare(preview: boolean) {
    if (changed) throw Error('已关联的任务发生变化，请重新选择。')
    const expectedRevision = revisions.current.get(flow.id)
    const { plan, guide } = await preparePlan(
      flow,
      target,
      goal,
      () => readGuide(root),
      preview ? 'preview' : { expectedRevision },
    )
    if (!preview) return start(plan, multi && auto, target)
    show({
      type: 'preview',
      steps: plan.stages,
      task: target,
      auto: multi && auto,
      guide,
      guideChanged: !!expectedRevision && expectedRevision !== guide?.revision,
    })
  }
  return (
    <section className={css.relay} aria-label="多端接力" inert={pending}>
      <header className={css.toolbar}>
        <div className={css.picker}>
          <Route size={17} />
          <input
            ref={name}
            aria-label="方案名称"
            placeholder="方案名称"
            value={flow.name}
            onChange={(e) => update({ ...flow, name: e.target.value })}
          />
          <label title="切换接力方案">
            <ChevronDown size={15} />
            <select
              aria-label="切换接力方案"
              value={library.current}
              onChange={(e) => change({ ...library, current: e.target.value })}
            >
              {library.flows.map((f) => (
                <option value={f.id} key={f.id}>
                  {savedPlanLabel(f)}
                </option>
              ))}
            </select>
          </label>
        </div>
        <IconButton
          icon={Plus}
          title="新建方案"
          onClick={() => change(addFlow(library, blankFlow()), true)}
        />
        <button
          className={css.spec}
          aria-label="从 SpecRune 工作流选步骤"
          title="从项目工作流选步骤"
          onClick={() => void perform(selectSteps)}
        >
          <ListTree size={16} />
          SpecRune
        </button>
        <RelayMenu
          pending={pending}
          graph={() => void perform(() => show({ type: 'graph', graph: exportGraph(flow) }))}
          copy={() =>
            change(addFlow(library, { ...flow, id: uid(), name: flow.name + ' 副本' }), true)
          }
          remove={() => show({ type: 'remove' })}
          upload={() => upload.current?.click()}
          save={() => void perform(save)}
        />
        <span className={css.spacer} />
        <input
          ref={upload}
          type="file"
          accept=".json,.zip"
          hidden
          onChange={(e) => {
            const file = e.currentTarget.files?.[0]
            e.currentTarget.value = ''
            if (file)
              void perform(async () => {
                const imported = await readFlow(file)
                setLibrary((latest) => addFlow(latest, imported))
                setGoal('')
                setAuto(false)
                notify('已导入原图，保留原有连线，自动触发器保持关闭。')
              })
          }}
        />
        {manage && (
          <button
            className={css.manage}
            disabled={!root || busy || pending || changed}
            onClick={() => manage(target, guided ? goal : '')}
            title="用当前目标设置独立的托管流程，不执行下方接力方案"
          >
            <WorkflowIcon size={16} />
            会话托管
          </button>
        )}
        <button
          className={css.preview}
          disabled={changed || needsTask}
          onClick={() => void perform(() => prepare(true))}
        >
          <BookOpenText size={16} />
          预览计划
        </button>
        <button
          className={css.primary}
          disabled={!root || busy || pending || changed || needsTask}
          onClick={() => void perform(() => prepare(false))}
        >
          <Play size={14} fill="currentColor" />
          运行
        </button>
      </header>
      {guided && (
        <label className={css.goal}>
          <span>本次目标</span>
          <input
            placeholder="可选，随每一步发送，不保存到方案"
            value={goal}
            onChange={(event) => setGoal(event.target.value)}
          />
          <small>
            {!target
              ? '请选择关联任务'
              : multi
                ? auto
                  ? '自动交接'
                  : '交接前逐步确认'
                : '执行单步'}
          </small>
        </label>
      )}
      {(warning || message || changed) && (
        <div role="status" className={css.notice}>
          <span>
            {[warning, message, changed && '之前选择的任务已变更，请重新选择。']
              .filter(Boolean)
              .join(' ')}
          </span>
          {message && <IconButton icon={X} title="关闭接力提示" onClick={() => notify('')} />}
        </div>
      )}
      <RelaySteps key={flow.id} flow={flow} update={update}>
        <footer className={css.bottom}>
          {root ? (
            <select
              className={css.task}
              title={target?.title ?? '关联 SpecRune 任务'}
              aria-label="关联任务"
              value={changed ? '/stale' : (target?.id ?? '')}
              onChange={(e) => {
                setGoal('')
                setAuto(false)
                pick(available.find((t) => t.id === e.target.value))
              }}
            >
              <option value="" disabled={guided}>
                {guided ? '请选择关联任务' : '独立执行'}
              </option>
              {changed && (
                <option value="/stale" disabled>
                  任务已变更
                </option>
              )}
              {available.map((t) => (
                <option key={t.generation + t.id} value={t.id}>
                  {t.title} · {t.id}
                </option>
              ))}
            </select>
          ) : (
            <button disabled={busy} onClick={choose}>
              <FolderOpen size={16} />
              打开工作区
            </button>
          )}
          {multi && (
            <label className={css.auto} title="无需逐步确认，客户端发起的审批仍需处理">
              <input type="checkbox" checked={auto} onChange={(e) => setAuto(e.target.checked)} />
              <span>自动交接</span>
            </label>
          )}
        </footer>
      </RelaySteps>

      {modal?.type === 'specrune' ? (
        <SpecRunePicker
          steps={modal.guide.steps}
          tasks={available}
          initial={target}
          close={() => show(undefined)}
          create={(selected, steps) => {
            const current = currentLink(available, selected)
            if (!current || !steps.length) return
            pick(current)
            const next = flowFromSteps(steps)
            revisions.current.set(next.id, modal.guide.revision)
            change(addFlow(library, next))
          }}
        />
      ) : modal?.type === 'graph' ? (
        <Suspense
          fallback={
            <div role="status" className={css.notice}>
              正在打开原版画布…
            </div>
          }
        >
          <OriginalView workflow={modal.graph} close={() => show(undefined)} />
        </Suspense>
      ) : (
        modal && (
          <RelayDialog
            modal={modal}
            name={flow.name}
            close={() => show(undefined)}
            complete={() => {
              if (modal.type === 'preview' && modal.guide)
                revisions.current.set(flow.id, modal.guide.revision)
              show(undefined)
            }}
            remove={() => {
              revisions.current.delete(flow.id)
              change(removeCurrent(library))
            }}
          />
        )
      )}
    </section>
  )
}

function RelayDialog({
  modal,
  name,
  close,
  complete,
  remove,
}: {
  modal: Exclude<Modal, { type: 'graph' | 'specrune' }>
  name: string
  close(): void
  complete(): void
  remove(): void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    return () => el.close()
  }, [])
  const deleting = modal.type === 'remove'
  const title = deleting ? '删除接力方案？' : '执行计划'
  return (
    <dialog
      ref={dialog}
      className={css.dialog}
      data-delete={deleting}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
    >
      <header>
        <h2>{title}</h2>
        <IconButton icon={X} title="关闭" onClick={close} />
      </header>
      {deleting ? (
        <p>从本机移除「{name || '未命名方案'}」。已导出的文件和运行记录会保留。</p>
      ) : (
        <div className={css.details}>
          <p>
            {modal.task ? modal.task.title + ' · ' + modal.task.id : '独立执行'}
            {modal.steps.length > 1 && (modal.auto ? ' · 自动交接' : ' · 交接前逐步确认')}
          </p>
          {modal.guide && (
            <>
              {modal.guideChanged && (
                <p role="status">工作流已变更。请核对项目原文，点击「完成」采用新版本。</p>
              )}
              <details className={css.guide}>
                <summary>查看项目工作流原文</summary>
                <pre>{modal.guide.markdown}</pre>
              </details>
            </>
          )}
          {modal.steps.map((step, i) => (
            <article key={i}>
              <strong>
                {i + 1}. {step.title}
              </strong>
              <small>
                {names[step.host]} · {roleNames[step.role]}
              </small>
              <pre>{step.prompt}</pre>
            </article>
          ))}
        </div>
      )}
      <footer>
        {deleting ? (
          <>
            <button onClick={close}>取消</button>
            <button className={css.danger} onClick={remove}>
              删除方案
            </button>
          </>
        ) : (
          <button className={css.primary} onClick={complete}>
            <Check size={15} />
            完成
          </button>
        )}
      </footer>
    </dialog>
  )
}
