import { useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { ListChecks, RefreshCw, X } from 'lucide-react'
import { clientName } from '../../clientHosts'
import { GoalHandoff } from './GoalHandoff'
import { GoalPlanForm } from './GoalPlanForm'
import { createGoalQuery, type GoalQuery, type GoalView } from './GoalQuery'
import { PreviewResult, StatusResult, TaskFacts } from './GoalResults'
import { taskStatus, type TaskRow } from './model'
import shared from './ManagedDialog.module.css'
import css from './TaskGoal.module.css'

const updated = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'medium' })
const loading = {
  facts: '正在核对材料、依赖和会话…',
  preview: '正在生成验收预览…',
  status: '正在查询共享运行…',
}

type Props = { task: TaskRow; disabled: boolean; running?: boolean }

export function GoalDialog({
  task,
  disabled,
  running = false,
  view,
  query,
}: Props & { view: GoalView; query: GoalQuery }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const { facts, session, pending, error, preview, status, sending, handoff, notice } = view
  const sessions = facts?.sessions ?? []
  const index = sessions.findIndex((s) => s.id === session)
  useLayoutEffect(() => {
    const node = dialog.current!
    node.showModal()
    return () => node.close()
  }, [])
  useLayoutEffect(() => {
    const selector = error || handoff || notice ? '.' + css.notice : '[role="status"]'
    if (status || preview || error || handoff || notice)
      dialog.current?.querySelector(selector)?.scrollIntoView({ block: 'nearest' })
  }, [status, preview, error, handoff, notice])
  return (
    <dialog
      ref={dialog}
      aria-label="依赖与 Goal"
      className={`${shared.dialog} ${css.dialog}`}
      onCancel={(event) => {
        event.preventDefault()
        query.close()
      }}
    >
      <header>
        <ListChecks size={19} />
        <h2>依赖与 Goal</h2>
        <button
          aria-label="刷新依赖和会话"
          title="刷新依赖和会话"
          onClick={query.refresh}
          disabled={disabled || pending === 'facts' || !!sending}
        >
          <RefreshCw size={15} />
        </button>
        <button aria-label="关闭" title="关闭" disabled={!!sending} onClick={query.close}>
          <X size={17} />
        </button>
      </header>
      <div className={shared.body} tabIndex={0} aria-label="任务依赖和共享 Goal">
        <strong>{task.title}</strong>
        <p>
          {taskStatus(task)} · {task.id}
        </p>
        {facts && (
          <>
            <TaskFacts task={task.id} facts={facts} />
            <fieldset className={css.section} disabled={disabled || !!sending}>
              <h3>共享 Goal · 外部运行</h3>
              <p>共享 Goal 每步使用新会话。桌面托管可沿用原会话，两者的进度和授权分别管理。</p>
              {!facts.unavailable && sessions.length > 0 && (
                <p>刷新或重新查询会作废尚未使用的交接命令。</p>
              )}
              {facts.unavailable ? (
                <p className={css.warn}>{facts.unavailable}</p>
              ) : !sessions.length ? (
                <p className={css.warn}>暂无可核实的绑定会话。请在原客户端核对任务后刷新。</p>
              ) : (
                <div className={css.controls}>
                  <label>
                    绑定会话
                    <select
                      value={index}
                      onChange={(e) => query.select(sessions[Number(e.target.value)]?.id)}
                    >
                      <option value={-1}>选择已绑定的会话</option>
                      {sessions.map((s, i) => (
                        <option key={s.id} value={i}>
                          {clientName(s.host)} ·{' '}
                          {s.updated ? updated.format(s.updated) : '更新时间未知'} · {i + 1}
                        </option>
                      ))}
                    </select>
                  </label>
                  <button disabled={index < 0 || !!pending} onClick={query.status}>
                    查询状态
                  </button>
                </div>
              )}
              {facts.block && <p className={css.warn}>暂不能预览 · {facts.block}</p>}
              {!facts.unavailable && !facts.block && index >= 0 && (
                <details key={session} className={css.details}>
                  <summary>配置验收预览</summary>
                  <GoalPlanForm query={query} pending={!!pending} />
                </details>
              )}
              {status && <StatusResult result={status} />}
              {preview && (
                <PreviewResult result={preview} handedOff={!!handoff && !handoff.canCopy} />
              )}
              {index >= 0 && !facts.unavailable && !disabled && (
                <GoalHandoff
                  query={query}
                  view={view}
                  scope={{ running, taskStatus: task.status }}
                />
              )}
            </fieldset>
          </>
        )}
        {pending && (
          <p className={css.notice} role="status">
            {loading[pending]}
          </p>
        )}
        {error && (
          <p className={css.notice} role="alert">
            {error}
          </p>
        )}
        {notice && (
          <p className={css.notice} role="status">
            {notice}
          </p>
        )}
      </div>
    </dialog>
  )
}

export function TaskGoal({ root, task, disabled, running }: Props & { root: string }) {
  const [view, publish] = useState<GoalView>()
  const [query] = useState(() =>
    createGoalQuery({ root, task: task.id, generation: task.generation }, publish),
  )
  useLayoutEffect(query.observe, [query])
  // A list refresh is not a request for another snapshot. Invalidate only when
  // the task, its binding evidence or the workspace connection has changed.
  useLayoutEffect(() => {
    query.expire()
  }, [
    query,
    disabled,
    task.status,
    task.updated,
    task.host,
    task.receiptHost,
    task.receiptRevision,
  ])
  return (
    <>
      <button disabled={disabled} aria-haspopup="dialog" onClick={query.refresh}>
        <ListChecks size={15} />
        依赖与 Goal
      </button>
      {view &&
        createPortal(<GoalDialog {...{ task, disabled, running, view, query }} />, document.body)}
    </>
  )
}
