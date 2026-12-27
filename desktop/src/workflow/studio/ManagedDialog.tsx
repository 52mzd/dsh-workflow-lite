import { useEffect, useMemo, useRef, useState } from 'react'
import {
  Check,
  ChevronDown,
  CodeXml,
  Copy,
  MessagesSquare,
  RefreshCw,
  ShieldCheck,
  Workflow,
  X,
} from 'lucide-react'
import { copyText } from '../../../../src/client/ui/kit/clipboard'
import { errorMessage } from '../../../../src/client/rpc'
import { names } from '../../model'
import { TextArea } from '../motion'
import { codexGoal } from './codexGoal'
import { useBoundSessions, type SessionRun } from './execution'
import {
  candidates,
  canManage,
  freshClients,
  roles,
  sessionKey,
  type ManagedPlan,
} from './ManagedPlan'
import { currentLink, type TaskRow } from './model'
import { threads, type Thread } from './Sessions'
import css from './ManagedDialog.module.css'

export type ManagedSelection = { task?: TaskRow; origin?: Thread; goal?: string }

type Props = {
  root: string
  tasks: TaskRow[]
  runs: SessionRun[]
  initial: ManagedSelection
  busy: boolean
  loading: boolean
  error?: string
  refreshSessions(): void
  start(plan: ManagedPlan): Promise<void>
  close(): void
}

type PickerProps = {
  icon: typeof CodeXml
  label: string
  rows: Thread[]
  selected: string
  onChange(key: string): void
  existingOnly?: boolean
  origin?: Thread
  disabled?: boolean
}

function sessionLabel(row: Thread) {
  const id =
    row.session.length > 16 ? row.session.slice(0, 6) + '…' + row.session.slice(-6) : row.session
  return [names[row.host], id, row.title].filter(Boolean).join(' · ')
}

function Picker({
  icon: Icon,
  label,
  rows,
  selected,
  onChange,
  existingOnly,
  origin,
  disabled,
}: PickerProps) {
  const current = rows.find((s) => sessionKey(s) === selected)
  return (
    <label className={css.row}>
      <span>
        <Icon size={15} />
        {label}
      </span>
      <select
        aria-label={label}
        value={selected}
        title={current && current.title + ' · ' + current.session}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="" disabled>
          {rows.length ? '选择已绑定的会话' : '暂无可用会话'}
        </option>
        {rows.map((s) => (
          <option key={sessionKey(s)} value={sessionKey(s)}>
            {origin === s ? '沿用原会话 · ' + names[s.host] : sessionLabel(s)}
          </option>
        ))}
        {!existingOnly &&
          freshClients.map((key) => (
            <option key={key} value={key}>
              新建 {names[key.slice(4)]} 会话
            </option>
          ))}
      </select>
      <ChevronDown size={14} />
    </label>
  )
}

export function ManagedDialog({
  root,
  tasks,
  runs,
  initial,
  busy,
  loading,
  error,
  refreshSessions,
  start,
  close,
}: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const manualCopy = useRef<HTMLTextAreaElement>(null)
  const available = tasks.filter(canManage)
  const [selection, select] = useState(
    () =>
      initial.task ??
      available.find((task) => task.active) ??
      (available.length === 1 ? available[0] : undefined),
  )
  const task = currentLink(available, selection)
  const [goal, edit] = useState(initial.goal ?? '')
  const [origin, pick] = useState(initial.origin ? sessionKey(initial.origin) : '')
  const [implement, assign] = useState('')
  const [review, check] = useState('')
  const [auto, automate] = useState(true)
  const [maxRepairs, limit] = useState(2)
  const [sending, setSending] = useState(false)
  const [failure, fail] = useState('')
  const [command, showCommand] = useState('')
  const [copied, confirmCopy] = useState(false)
  const { bound, checking, externalError, refresh } = useBoundSessions(root, busy, refreshSessions)
  const rows = useMemo(
    () => candidates(threads(runs, bound, tasks), task),
    [runs, bound, tasks, task],
  )
  const {
    original,
    author,
    worker,
    reviewers,
    check: reviewerKey,
    reviewer,
    plan,
  } = roles(rows, origin, implement, review)
  const syncing = loading || checking
  function validationMessage() {
    if (busy) return '当前执行结束后可以开始托管。'
    if (selection && !task) return '任务已变更或不在进行中，请重新选择。'
    if (!available.length) return '请先在客户端激活一个 SpecRune 子任务或未拆分的任务。'
    if (syncing) return '正在核对本机记录和客户端绑定…'
    if (externalError || error) return '无法完整核对会话，请重新检查。' + (externalError || error)
    if (task && !rows.length)
      return '托管仅支持 Codex 和 DSH。请先绑定任务并结束当前轮。要接管 OpenCode 或 Pi，请打开「客户端会话」。'
    if (origin && !plan) return '会话已不可用，请重新选择。'
    if (goal.length > 4096) return '本次目标最多 4096 字。'
    return ''
  }
  const notice = validationMessage()
  const ready = !!task && !!original && !notice && !sending && !!goal.trim()
  useEffect(() => {
    const el = dialog.current!
    el.showModal()
    el.querySelector('textarea')?.focus()
    return () => el.close()
  }, [])
  useEffect(() => {
    if (!origin && !syncing && rows.length === 1) pick(sessionKey(rows[0]))
  }, [origin, syncing, rows])
  useEffect(() => {
    if (command) manualCopy.current?.select()
  }, [command])
  function changeOrigin(key: string) {
    pick(key)
    assign('')
    check('')
    fail('')
  }
  async function launch(single: boolean) {
    if (!ready || !task || copied || command) return
    setSending(true)
    fail('')
    try {
      if (single && original?.host === 'codex') {
        const text = codexGoal(task, goal.trim(), maxRepairs)
        if (await copyText(text)) confirmCopy(true)
        else showCommand(text)
      } else if (!single && plan) {
        await start({
          task: task.id,
          generation: task.generation,
          goal: goal.trim(),
          ...plan,
          maxRepairs,
          auto,
        })
      }
    } catch (err) {
      fail(errorMessage(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <dialog
      ref={dialog}
      className={css.dialog}
      aria-labelledby="manage-title"
      onCancel={(e) => {
        e.preventDefault()
        if (!sending) close()
      }}
    >
      <header>
        <Workflow size={19} />
        <h2 id="manage-title">会话托管</h2>
        <button onClick={close} disabled={sending} aria-label="关闭">
          <X size={16} />
        </button>
      </header>
      {copied || command ? (
        <div className={css.copyResult} role="status">
          <strong>
            {copied && <Check size={17} />}
            {copied ? '已复制 /goal' : '请手动复制 /goal'}
          </strong>
          {command && (
            <TextArea
              ref={manualCopy}
              readOnly
              aria-label="Codex 目标指令"
              value={command}
              onChange={() => {}}
              rows={6}
            />
          )}
          <p>在 Codex 原会话中粘贴并发送。桌面托管未启动，请勿同时运行两者。</p>
          <button className={css.primary} onClick={close}>
            完成
          </button>
        </div>
      ) : (
        <>
          <div className={css.body} inert={sending}>
            <div className={css.target}>
              <label className={css.row}>
                <span>SpecRune 任务</span>
                <select
                  aria-label="SpecRune 任务"
                  value={task?.generation ?? ''}
                  title={task?.id}
                  onChange={(e) => {
                    select(available.find((t) => t.generation === e.target.value))
                    if (selection) edit('')
                    changeOrigin('')
                  }}
                >
                  <option disabled value="">
                    选择进行中的任务
                  </option>
                  {available.map((t) => (
                    <option value={t.generation} key={t.generation}>
                      {t.title} · {t.id}
                    </option>
                  ))}
                </select>
                <ChevronDown size={14} />
              </label>
              <button
                aria-label="重新检查会话"
                title="重新检查会话"
                disabled={syncing}
                onClick={() => {
                  fail('')
                  refresh((n) => n + 1)
                }}
              >
                <RefreshCw size={14} />
              </button>
            </div>
            <label className={css.goal}>
              本次目标
              <TextArea
                rows={2}
                maxLength={4096}
                value={goal}
                onChange={(e) => edit(e.target.value)}
                placeholder="例如，修复窗口缩放时的黑边，用宽窄两种尺寸验收。"
              />
            </label>
            <section className={css.group} aria-label="托管分工">
              <Picker
                label="原会话"
                icon={MessagesSquare}
                rows={rows}
                selected={original ? origin : ''}
                existingOnly
                onChange={changeOrigin}
                disabled={!task || syncing || !rows.length}
              />
              <Picker
                label="实现与回修"
                icon={CodeXml}
                rows={rows}
                selected={worker ? author : ''}
                origin={original}
                onChange={(key) => {
                  assign(key)
                  check('')
                }}
                disabled={!original || syncing}
              />
              <Picker
                label="独立审查"
                icon={ShieldCheck}
                rows={reviewers}
                selected={worker && reviewer ? reviewerKey : ''}
                onChange={check}
                disabled={!original || !worker || syncing}
              />
            </section>
            <p className={css.hint}>
              审查通过后，回到原会话总结并交给你验收。客户端仍占用会话时会停止托管。
            </p>
            <section className={css.group} aria-label="托管规则">
              <div className={css.rule}>
                推进方式
                <div role="group" aria-label="推进方式">
                  <button aria-pressed={auto} onClick={() => automate(true)}>
                    自动推进
                  </button>
                  <button aria-pressed={!auto} onClick={() => automate(false)}>
                    逐步确认
                  </button>
                </div>
              </div>
              <div className={css.rule}>
                最多回修
                <div role="group" aria-label="最多回修">
                  {[0, 1, 2].map((count) => (
                    <button
                      key={count}
                      aria-pressed={maxRepairs === count}
                      onClick={() => limit(count)}
                    >
                      {count} 次
                    </button>
                  ))}
                </div>
              </div>
            </section>
            <p className={css.hint}>
              {auto ? '自动交接，权限请求仍需你审批。' : '每次交接都需你确认，权限请求另行审批。'}
              最多审查 {maxRepairs + 1} 轮，按各客户端实际用量计费。
            </p>
            {original?.host === 'codex' && (
              <div className={css.single}>
                <p>仅在 Codex 原会话继续，勿与托管同时运行。</p>
                <button disabled={!ready} onClick={() => void launch(true)}>
                  <Copy size={13} />
                  复制 /goal
                </button>
              </div>
            )}
          </div>
          <footer>
            {(notice || failure) && <p role="status">{notice || failure}</p>}
            <button disabled={sending} onClick={close}>
              取消
            </button>
            <button
              className={css.primary}
              disabled={!ready || !plan}
              onClick={() => void launch(false)}
            >
              {sending ? '处理中…' : '开始托管'}
            </button>
          </footer>
        </>
      )}
    </dialog>
  )
}
