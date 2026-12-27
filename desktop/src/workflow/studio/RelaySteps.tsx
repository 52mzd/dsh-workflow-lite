import { useLayoutEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  Copy,
  GripVertical,
  PencilLine,
  CornerDownRight,
  LockKeyhole,
  Plus,
  Trash2,
} from 'lucide-react'
import { move, names, newNode, relayHosts, roleNames, uid, type Role } from '../../model'
import { Agent, IconButton } from '../../ui'
import { TextArea, useFlip } from '../motion'
import { MAX_STAGES, updateStage, type Flow, type Node } from './relayPlans'
import { RelayRoleMark } from './RelayRoleMark'
import css from './Relay.module.css'

type Props = { children: ReactNode; flow: Flow; update(flow: Flow): void }

export function RelaySteps({ flow, update, children }: Props) {
  const { nodes } = flow
  const imported = !!flow.source
  const [selection, select] = useState(nodes[0].id)
  const index = Math.max(
    0,
    nodes.findIndex((n) => n.id === selection),
  )
  const current = nodes[index]
  const list = useRef<HTMLOListElement>(null)
  const [drop, setDrop] = useState<{ from: number; to: number }>()
  const full = nodes.length >= MAX_STAGES
  useFlip(list, JSON.stringify(nodes.map((n) => n.id)))
  useLayoutEffect(() => {
    list.current?.children[index]?.scrollIntoView({ block: 'nearest' })
  }, [index, selection])

  function patch(changes: Partial<Node>) {
    update(updateStage(flow, current.id, changes))
  }
  function reorder(id: string, to: number) {
    if (imported || to < 0 || to >= nodes.length) return
    update({ ...flow, nodes: move(nodes, id, to) })
    select(id)
  }
  function add(at: number, copy = false) {
    if (full || imported) return
    const next = nodes.slice()
    const fresh = copy
      ? { ...current, id: 'step-' + uid(), title: current.title + ' 副本' }
      : newNode('implement', 'codex', '新步骤', '请结合任务目标和上一步的结果继续执行。')
    next.splice(at, 0, fresh)
    update({ ...flow, nodes: next })
    select(fresh.id)
  }
  function remove() {
    const next = nodes.filter((node) => node.id !== current.id)
    select(next[Math.min(index, next.length - 1)].id)
    update({ ...flow, nodes: next })
  }

  // Keep the drag inside the system WebView. Native HTML drag can cross the
  // window boundary and never deliver the final drop back to the source.
  const drag = useRef<{
    y: number
    scroll: number
    from: number
    to: number
    stride: number
  } | null>(null)
  function startDrag(event: PointerEvent<HTMLButtonElement>, from: number) {
    if (imported || nodes.length === 1 || !event.isPrimary || event.button !== 0) return
    event.currentTarget.setPointerCapture(event.pointerId)
    const stride = list.current!.children[0].getBoundingClientRect().height
    drag.current = {
      y: event.clientY,
      scroll: list.current!.parentElement!.scrollTop,
      from,
      to: from,
      stride,
    }
  }
  function moveDrag(event: PointerEvent<HTMLButtonElement>) {
    const button = event.currentTarget
    const anchor = drag.current
    if (!anchor || !button.hasPointerCapture(event.pointerId)) return
    const dy = event.clientY - anchor.y
    const row = button.parentElement!
    if (Math.abs(dy) < 5 && row.dataset.dragging === undefined) return
    const area = list.current!.parentElement!
    const bounds = area.getBoundingClientRect()
    if (event.clientY < bounds.top + 26) area.scrollTop -= 10
    else if (event.clientY > bounds.bottom - 26) area.scrollTop += 10
    const offset = dy + area.scrollTop - anchor.scroll
    button.style.transform = `translateY(${offset}px)`
    row.dataset.dragging = ''
    const to = Math.round(anchor.from + offset / anchor.stride)
    const next = Math.max(0, Math.min(to, nodes.length - 1))
    if (next !== anchor.to) {
      anchor.to = next
      setDrop({ from: anchor.from, to: next })
    }
  }
  function endDrag(event: PointerEvent<HTMLButtonElement>) {
    const anchor = drag.current
    if (!anchor) return
    const button = event.currentTarget
    button.style.removeProperty('transform')
    delete button.parentElement!.dataset.dragging
    drag.current = null
    if (event.type === 'pointerup' && anchor.to !== anchor.from) {
      reorder(nodes[anchor.from].id, anchor.to)
    }
    setDrop(undefined)
  }

  return (
    <div className={css.workspace}>
      <div className={css.paper}>
        <section className={css.canvas} aria-label={imported ? '工作流节点' : '接力步骤'}>
          <ol className={css.stages} ref={list} data-imported={imported}>
            {nodes.map((node, i) => (
              <li
                key={node.id}
                data-flip={node.id}
                data-role={node.role}
                data-drop={
                  drop?.to === i && i !== drop.from
                    ? i < drop.from
                      ? 'before'
                      : 'after'
                    : undefined
                }
              >
                <button
                  className={css.card}
                  aria-pressed={index === i}
                  onClick={() => select(node.id)}
                  onPointerDown={(e) => startDrag(e, i)}
                  onPointerMove={moveDrag}
                  onPointerUp={endDrag}
                  onPointerCancel={endDrag}
                  onLostPointerCapture={endDrag}
                  onKeyDown={(e) => {
                    if (imported || !e.altKey || (e.key !== 'ArrowDown' && e.key !== 'ArrowUp'))
                      return
                    e.preventDefault()
                    reorder(node.id, i + (e.key === 'ArrowDown' ? 1 : -1))
                  }}
                >
                  <span className={css.identity}>
                    <RelayRoleMark role={node.role} />
                    <span className={css.label}>
                      <small>
                        {imported ? '节点' : '步骤'} {String(i + 1).padStart(2, '0')} ·{' '}
                        {roleNames[node.role]}
                      </small>
                      <strong>{node.title || '未命名步骤'}</strong>
                    </span>
                    <Agent host={node.host} />
                    {!imported && <GripVertical size={15} className={css.grip} />}
                  </span>
                  <span className={css.excerpt}>{node.prompt || '填写执行指令'}</span>
                </button>
                {!imported && i < nodes.length - 1 && (
                  <div className={css.line}>
                    <svg viewBox="0 0 100 46" preserveAspectRatio="none" aria-hidden="true">
                      <path
                        d="M0 0 C0 35 100 11 100 46"
                        fill="none"
                        vectorEffect="non-scaling-stroke"
                      />
                    </svg>
                    <button
                      aria-label={`在第 ${i + 1} 步后插入步骤`}
                      title="在此插入步骤"
                      onClick={() => add(i + 1)}
                      disabled={full}
                    >
                      <ChevronDown size={14} />
                      <Plus size={14} />
                    </button>
                  </div>
                )}
              </li>
            ))}
            {!imported && (
              <li className={css.append}>
                <button disabled={full} onClick={() => add(nodes.length)}>
                  <Plus size={15} />
                  {full ? '已达 32 步上限' : '添加步骤'}
                </button>
              </li>
            )}
          </ol>
        </section>
        {children}
      </div>
      <aside className={css.inspector} data-role={current.role} aria-label="步骤详情">
        <div className={css.form}>
          <div className={css.identity}>
            <RelayRoleMark role={current.role} />
            <div className={css.label}>
              <small>
                {current.phase
                  ? 'SpecRune ' + current.phase.id
                  : imported
                    ? '原图节点'
                    : '步骤详情'}{' '}
                · {index + 1} / {nodes.length}
              </small>
              {imported ? (
                <strong>{current.title || '未命名步骤'}</strong>
              ) : (
                <label className={css.name}>
                  <input
                    aria-label="步骤名称"
                    value={current.title}
                    placeholder="输入步骤名称"
                    title="编辑步骤名称"
                    onChange={(event) => patch({ title: event.target.value })}
                  />
                  <PencilLine size={14} />
                </label>
              )}
            </div>
            {imported && <LockKeyhole size={16} />}
          </div>
          <div className={css.field}>
            {imported ? '整张图的执行客户端' : '执行客户端'}
            <div className={css.segment + ' ' + css.clients} role="group" aria-label="执行客户端">
              {relayHosts.map((host) => (
                <button
                  key={host}
                  aria-pressed={current.host === host}
                  onClick={() => patch({ host })}
                >
                  <Agent host={host} />
                </button>
              ))}
            </div>
          </div>
          <div className={css.field}>
            SpecRune 角色
            <div className={css.segment} role="group" aria-label="SpecRune 角色">
              {(Object.keys(roleNames) as Role[]).map((role) => (
                <button
                  key={role}
                  aria-pressed={current.role === role}
                  onClick={() => patch({ role })}
                >
                  {roleNames[role]}
                </button>
              ))}
            </div>
          </div>
          <label className={css.field}>
            执行指令
            <TextArea
              aria-label="执行指令"
              key={current.id}
              value={current.prompt}
              readOnly={imported}
              rows={6}
              placeholder={imported ? '该节点未设置执行指令' : '填写目标、约束与交付内容'}
              onChange={(event) => patch({ prompt: event.target.value })}
            />
          </label>
          <div className={css.handoff}>
            <CornerDownRight size={15} />
            {imported ? (
              <p>按原图连线交给同一客户端执行。包内资源和触发器不会安装。</p>
            ) : index + 1 < nodes.length ? (
              <p>
                <strong>下一步交给 {names[nodes[index + 1].host]}</strong>
                <button title="选择下一步" onClick={() => select(nodes[index + 1].id)}>
                  {nodes[index + 1].title || '未命名步骤'}
                </button>
                <br />
                传递本步回复末尾，最多 16,000 字节。
              </p>
            ) : (
              <p>最后一步。结果可在「运行记录」中查看。</p>
            )}
          </div>
        </div>
        {!imported && (
          <div className={css.stepTools}>
            <IconButton
              icon={ArrowUp}
              title="上移步骤"
              disabled={!index}
              onClick={() => reorder(current.id, index - 1)}
            />
            <IconButton
              icon={ArrowDown}
              title="下移步骤"
              disabled={index === nodes.length - 1}
              onClick={() => reorder(current.id, index + 1)}
            />
            <span className={css.spacer} />
            <IconButton
              icon={Copy}
              title="复制步骤"
              disabled={full}
              onClick={() => add(index + 1, true)}
            />
            <IconButton
              icon={Trash2}
              title="删除步骤"
              disabled={nodes.length === 1}
              onClick={remove}
            />
          </div>
        )}
      </aside>
    </div>
  )
}
