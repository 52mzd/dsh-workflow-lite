import { useLayoutEffect, useRef, useState } from 'react'
import { ListOrdered, Minus, Plus, X } from 'lucide-react'
import type { WorkflowStep } from '../../../../src/sources/specrune/stepDefinitions'
import { displayStepTitle, isStandardStep } from '../../../shared/specRuneSteps'
import { IconButton } from '../../ui'
import { currentLink, type TaskRow } from './model'
import { MAX_STAGES } from './relayPlans'
import relay from './Relay.module.css'
import css from './SpecRunePicker.module.css'

type Props = {
  steps: WorkflowStep[]
  tasks: TaskRow[]
  initial?: TaskRow
  close(): void
  create(task: TaskRow, steps: WorkflowStep[]): void
}

// A project can repurpose a standard step number. Only offer a shortcut
// when both of its steps still have their standard meaning.
function shortcuts(steps: WorkflowStep[]) {
  const find = (id: string) => steps.find((step) => step.id === id && isStandardStep(step))
  const review = find('2.2')
  if (!review) return []
  const implement = find('2.1')
  const fix = find('2.3')
  const pairs = []
  if (implement) pairs.push({ label: '实现与审查', steps: [implement, review] })
  if (fix) pairs.push({ label: '修复与复审', steps: [fix, review] })
  return pairs
}

export function SpecRunePicker({ steps, tasks, initial, close, create }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const list = useRef<HTMLOListElement>(null)
  const added = useRef(false)
  const [selection, select] = useState(initial)
  const [queue, setQueue] = useState<WorkflowStep[]>([])
  const task = currentLink(tasks, selection)
  const pairs = shortcuts(steps)
  const full = queue.length >= MAX_STAGES

  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    el.querySelector('select')?.focus()
    return () => el.close()
  }, [])

  useLayoutEffect(() => {
    if (added.current && list.current) list.current.scrollTop = list.current.scrollHeight
    added.current = false
  }, [queue])

  function append(items: WorkflowStep[]) {
    if (queue.length + items.length > MAX_STAGES) return
    added.current = true
    setQueue([...queue, ...items])
  }

  return (
    <dialog
      className={relay.dialog + ' ' + css.picker}
      aria-label="从 SpecRune 工作流选步骤"
      ref={dialog}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
    >
      <header>
        <h2>从 SpecRune 工作流选步骤</h2>
        <IconButton icon={X} title="关闭" onClick={close} />
      </header>
      <label className={css.task}>
        接力任务
        <select
          aria-label="接力任务"
          title={task && task.title + ' · ' + task.id}
          value={task?.id ?? ''}
          disabled={!tasks.length}
          onChange={(e) => select(tasks.find((row) => row.id === e.target.value))}
        >
          <option value="" disabled>
            {selection && !task
              ? '任务已变更，请重新选择'
              : tasks.length
                ? '选择任务'
                : '暂无可关联的任务'}
          </option>
          {tasks.map((row) => (
            <option key={row.id} value={row.id}>
              {row.title} · {row.id}
            </option>
          ))}
        </select>
      </label>
      {pairs.length > 0 && (
        <div className={css.shortcuts} role="group" aria-label="快捷添加">
          快捷添加
          {pairs.map((pair) => (
            <button
              key={pair.label}
              aria-label={pair.label}
              disabled={queue.length + pair.steps.length > MAX_STAGES}
              onClick={() => append(pair.steps)}
            >
              <Plus size={14} />
              {pair.label}
            </button>
          ))}
        </div>
      )}
      <div className={css.columns}>
        <section>
          <h3>
            项目步骤 · {steps.length} <span>可重复添加</span>
          </h3>
          <div className={css.catalog}>
            {!steps.length && <p>项目未定义工作流步骤。</p>}
            {steps.map((step) => (
              <button
                key={step.id}
                data-step-id={step.id}
                aria-label={'添加 ' + step.id + ' ' + displayStepTitle(step)}
                disabled={full}
                onClick={() => append([step])}
              >
                <span className={css.code}>{step.id}</span>
                <span className={css.title}>{displayStepTitle(step)}</span>
                <Plus size={15} />
              </button>
            ))}
          </div>
        </section>
        <section>
          <h3>
            接力顺序
            <span role="status">
              {full && '已满 · '}
              {queue.length} / {MAX_STAGES}
            </span>
          </h3>
          <ol ref={list} className={css.queue} aria-label="接力顺序">
            {queue.map((step, index) => (
              <li key={index}>
                <span className={css.index}>{index + 1}</span>
                <span className={css.title}>
                  <span className={css.code}>{step.id}</span> {displayStepTitle(step)}
                </span>
                <IconButton
                  icon={Minus}
                  title={'移除第 ' + (index + 1) + ' 步'}
                  onClick={() => setQueue(queue.filter((_, i) => i !== index))}
                />
              </li>
            ))}
          </ol>
          {!queue.length && (
            <div className={css.empty}>
              <ListOrdered size={26} strokeWidth={1.5} />
              按执行顺序添加步骤
            </div>
          )}
        </section>
      </div>
      <footer>
        <p>
          生成后可逐步设置客户端和指令。
          <br />
          启动前需系统确认。
        </p>
        <button onClick={close}>取消</button>
        <button
          className={relay.primary}
          aria-label="生成接力方案"
          disabled={!task || !queue.length}
          onClick={() => task && queue.length && create(task, queue)}
        >
          生成接力方案
        </button>
      </footer>
    </dialog>
  )
}
