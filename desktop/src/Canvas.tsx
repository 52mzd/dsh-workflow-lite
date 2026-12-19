import { lazy, Suspense, useEffect, useState, useRef, useMemo, useLayoutEffect } from 'react'
import {
  ArrowDown,
  ArrowUp,
  ArrowDownToLine,
  Copy,
  Focus,
  GripVertical,
  Minus,
  Plus,
  Trash2,
  ChevronDown,
  BookOpenText,
  FileInput,
  FileOutput,
  PanelsTopLeft,
  ScanLine,
  Route,
  LockKeyhole,
} from 'lucide-react'
import {
  type Flow,
  type Node,
  type Role,
  type Host,
  move,
  uid,
  roleNames,
  newNode,
  documentOf,
} from './model'
import { Agent, Badge, IconButton, Field, Segment, Dialog } from './ui'
import {
  motion,
  Streaks,
  Inspector,
  TextArea,
  holdCanvasMove,
  resetCanvasMoving,
  RollingNumber,
  useFlip,
} from './workflow/motion'
import { workflowPrompt } from './workflow'

const OriginalView = lazy(() => import('./workflow/OriginalView'))
type Props = {
  covered: boolean
  flow: Flow
  update: (flow: Flow) => void
  inspector: boolean
  toggle: () => void
  load: () => void
  save: () => void
  notify: (s: string) => void
  remove: () => void
  duplicate: () => void
}
const WIDTH = 336,
  HEIGHT = 100,
  GAP = 56
function geometry(flow: Flow) {
  const doc = flow.source ? documentOf(flow).document : null
  const raw = flow.nodes.map(
    (node, i) =>
      doc?.nodes.find((n) => n.id === node.id)?.position ?? { x: 0, y: i * (HEIGHT + GAP) },
  )
  const minX = Math.min(...raw.map((p) => p.x)),
    minY = Math.min(...raw.map((p) => p.y))
  let points = raw.map((p) => ({
    x: (p.x - minX) * (doc ? 1.5 : 1),
    y: (p.y - minY) * (doc ? 1.15 : 1),
  }))
  if (
    doc &&
    points.some((a, i) =>
      points
        .slice(0, i)
        .some((b) => Math.abs(a.x - b.x) < WIDTH + 8 && Math.abs(a.y - b.y) < HEIGHT + 10),
    )
  )
    points = points.map((_, i) => ({ x: 0, y: i * (HEIGHT + GAP) }))
  const ids = flow.nodes.map((n) => n.id.toLowerCase())
  const edges = doc
    ? doc.edges
        .map((e) => [ids.indexOf(e.source.toLowerCase()), ids.indexOf(e.target.toLowerCase())])
        .filter(([a, b]) => a >= 0 && b >= 0)
    : points.slice(1).map((_, i) => [i, i + 1])
  return {
    points,
    edges,
    width: Math.max(0, ...points.map((p) => p.x)) + WIDTH,
    height: Math.max(0, ...points.map((p) => p.y)) + HEIGHT,
  }
}
function connection(a: { x: number; y: number }, b: { x: number; y: number }) {
  if (Math.abs(a.x - b.x) > WIDTH) {
    const d = Math.sign(b.x - a.x),
      x = a.x + (d === 1 ? WIDTH : 0),
      y = a.y + HEIGHT / 2,
      end = b.x + (d === 1 ? 0 : WIDTH),
      v = b.y + HEIGHT / 2
    return (
      'M' +
      x +
      ' ' +
      y +
      ' C' +
      (x + end) / 2 +
      ' ' +
      y +
      ' ' +
      (x + end) / 2 +
      ' ' +
      v +
      ' ' +
      end +
      ' ' +
      v
    )
  }
  const d = a.y < b.y ? 1 : -1,
    x = a.x + WIDTH / 2,
    y = a.y + (d === 1 ? HEIGHT : 0),
    end = b.x + WIDTH / 2,
    v = b.y + (d === 1 ? 0 : HEIGHT)
  return (
    'M' +
    x +
    ' ' +
    y +
    ' C' +
    x +
    ' ' +
    (y + v) / 2 +
    ' ' +
    end +
    ' ' +
    (y + v) / 2 +
    ' ' +
    end +
    ' ' +
    v
  )
}
export function Canvas({
  covered,
  flow,
  update,
  inspector,
  toggle,
  load,
  save,
  notify,
  remove,
  duplicate,
}: Props) {
  const [original, setOriginal] = useState<ReturnType<typeof documentOf>>()
  const [selected, select] = useState(flow.nodes[0].id),
    [preview, setPreview] = useState(''),
    [activeMenu, menu] = useState(false)
  const [zoom, setZoom] = useState(1),
    [pan, setPan] = useState({ x: 0, y: 0 }),
    [size, resize] = useState({ width: 720, height: 540 })
  const [hover, hovering] = useState(''),
    [dragging, drag] = useState(''),
    [over, setOver] = useState('')
  const canvas = useRef<HTMLDivElement>(null),
    pointer = useRef<{ x: number; y: number } | null>(null)
  const index = Math.max(
      0,
      flow.nodes.findIndex((n) => n.id === selected),
    ),
    node = flow.nodes[index],
    read = !!flow.source
  const shape = useMemo(() => geometry(flow), [flow])
  const { points, edges, width, height } = shape
  const list = useRef<HTMLDivElement>(null)
  const wires = edges.map(([a, b]) => ({
    key: JSON.stringify([flow.nodes[a].id, flow.nodes[b].id]),
    path: connection(points[a], points[b]),
    active: [a, b].some((i) => i === index || flow.nodes[i].id === hover),
  }))
  useFlip(list, JSON.stringify(flow.nodes.map((n) => n.id)))
  const ratio = Math.min((size.width - 112) / width, (size.height - 150) / height, 1)
  const fit = () => {
    setZoom(Math.min(1, Math.max(0.25, ratio)))
    setPan({ x: 0, y: 0 })
  }
  useLayoutEffect(() => {
    const el = canvas.current!
    const observer = new ResizeObserver(() =>
      resize({ width: el.clientWidth, height: el.clientHeight }),
    )
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  useEffect(() => {
    fit()
  }, [size.width, size.height, flow.id])
  useEffect(() => {
    const el = canvas.current!
    const wheel = (e: WheelEvent) => {
      e.preventDefault()
      holdCanvasMove(150)
      if (e.ctrlKey || e.metaKey)
        setZoom((z) => Math.max(0.15, Math.min(2, z * Math.exp(-e.deltaY * 0.007))))
      else setPan((p) => ({ x: p.x - e.deltaX, y: p.y - e.deltaY }))
    }
    el.addEventListener('wheel', wheel, { passive: false })
    return () => {
      resetCanvasMoving()
      el.removeEventListener('wheel', wheel)
    }
  }, [])
  function patch(p: Partial<Node>) {
    update({ ...flow, nodes: flow.nodes.map((n, i) => (i === index || read ? { ...n, ...p } : n)) })
  }
  function choose(id: string) {
    select(id)
    if (!inspector) toggle()
  }
  function reorder(id: string, to: number) {
    update({ ...flow, nodes: move(flow.nodes, id, to) })
    select(id)
  }
  function add(at: number, copy = false) {
    const fresh = copy
      ? { ...node, id: 'step-' + uid(), title: node.title + ' 副本' }
      : newNode('implement', 'codex', '新步骤', '请结合任务目标和上一步的结果继续执行。')
    const nodes = flow.nodes.slice()
    nodes.splice(at, 0, fresh)
    update({ ...flow, nodes })
    choose(fresh.id)
    const y = -(at - (nodes.length - 1) / 2) * (HEIGHT + GAP) * zoom
    setPan({ x: 0, y: Math.abs(y) > size.height / 2 - 130 ? y : 0 })
  }
  function showOriginal() {
    try {
      setOriginal(documentOf(flow))
    } catch (e) {
      notify(String(e))
    }
  }
  function showPlan() {
    try {
      setPreview(workflowPrompt(documentOf(flow)))
    } catch (e) {
      notify(String(e))
    }
  }
  function tab(delta: number) {
    const i = Math.max(0, Math.min(index + delta, flow.nodes.length - 1))
    select(flow.nodes[i].id)
    const { x, y } = points[i]
    setPan({ x: (width / 2 - x - WIDTH / 2) * zoom, y: (height / 2 - y - HEIGHT / 2) * zoom })
  }
  return (
    <div className="split">
      <div
        ref={canvas}
        className="canvas"
        onPointerDown={(e) => {
          if ((e.target as HTMLElement).closest('button,input,.popover')) return
          menu(false)
          pointer.current = { x: e.clientX - pan.x, y: e.clientY - pan.y }
          e.currentTarget.setPointerCapture(e.pointerId)
        }}
        onPointerMove={(e) => {
          const p = pointer.current
          if (p && e.currentTarget.hasPointerCapture(e.pointerId)) holdCanvasMove(160)
          if (p && e.currentTarget.hasPointerCapture(e.pointerId))
            setPan({ x: e.clientX - p.x, y: e.clientY - p.y })
        }}
        onLostPointerCapture={() => {
          pointer.current = null
        }}
        onPointerUp={() => {
          pointer.current = null
        }}
      >
        <div
          className="paper"
          style={{
            backgroundSize: Math.max(9, 20 * zoom) + 'px ' + Math.max(9, 20 * zoom) + 'px',
            backgroundPosition: pan.x + 'px ' + pan.y + 'px',
          }}
        />
        <div
          className="stage"
          ref={list}
          style={{
            width,
            height,
            transform:
              'translate(-50%,-50%) translate(' + pan.x + 'px,' + pan.y + 'px) scale(' + zoom + ')',
          }}
        >
          <svg className="links" width={width} height={height} aria-hidden="true">
            <defs>
              <marker id="arrow" markerWidth="7" markerHeight="7" refX="5" refY="3.5" orient="auto">
                <path
                  d="M1 1L4 3.5L1 6"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.3"
                  strokeLinecap="round"
                />
              </marker>
            </defs>
            {wires.map((w) => (
              <path
                key={w.key}
                d={w.path}
                className={motion.line}
                fill="none"
                stroke={w.active ? 'var(--wl-accent)' : 'currentColor'}
                strokeWidth="1.8"
                markerEnd="url(#arrow)"
              />
            ))}
          </svg>
          <Streaks
            wires={wires}
            dragging={!!dragging}
            covered={covered || !!preview || !!original}
          />
          {flow.nodes.map((n, i) => (
            <div
              className="position"
              key={n.id}
              data-flip={n.id}
              onPointerEnter={() => hovering(n.id)}
              onPointerLeave={() => hovering('')}
              style={{ left: points[i].x, top: points[i].y, width: WIDTH, height: HEIGHT }}
            >
              <button
                data-measured=""
                data-selected={index === i}
                className={
                  motion.node +
                  ' node ' +
                  (over === n.id ? 'over ' : '') +
                  (index === i ? 'selected' : '')
                }
                onClick={() => choose(n.id)}
                draggable={!read}
                onDragStart={(e) => {
                  e.dataTransfer.setData('text/plain', n.id)
                  drag(n.id)
                }}
                onDragEnd={() => {
                  drag('')
                  setOver('')
                }}
                onDragOver={(e) => {
                  if (dragging) {
                    e.preventDefault()
                    setOver(n.id)
                  }
                }}
                onDrop={(e) => {
                  if (dragging) {
                    e.preventDefault()
                    reorder(dragging, i)
                    drag('')
                    setOver('')
                  }
                }}
              >
                <div className="nodetop">
                  <Badge role={n.role} />
                  <div className="nodecopy">
                    <small>
                      {read ? '节点 ' : '步骤 '}
                      {String(i + 1).padStart(2, '0')}
                    </small>
                    <strong>{n.title || '未命名步骤'}</strong>
                  </div>
                  <Agent host={n.host} />
                  {!read && <GripVertical className="grip" size={15} />}
                </div>
                <div className="lede">{n.prompt || '查看步骤说明'}</div>
              </button>
              {!read && i !== points.length - 1 && (
                <IconButton
                  icon={Plus}
                  className="insert"
                  title="在此插入步骤"
                  onClick={() => add(i + 1)}
                />
              )}
            </div>
          ))}
        </div>
        <div className="floating top">
          <div className="glass flowtitle">
            <Route size={16} />
            <input
              aria-label="工作流名称"
              value={flow.name}
              onChange={(e) => update({ ...flow, name: e.target.value })}
              style={{ width: Math.min(18, Math.max(5, [...flow.name].length + 1)) + 'em' }}
            />
            <IconButton title="工作流操作" icon={ChevronDown} onClick={() => menu(!activeMenu)} />
          </div>
          {activeMenu && (
            <div className="popover" onClick={() => menu(false)}>
              <button onClick={showPlan}>
                <BookOpenText />
                预览编译计划
              </button>
              <button onClick={duplicate}>
                <Copy />
                复制工作流
              </button>
              <button onClick={load}>
                <FileInput />
                导入工作流
              </button>
              <button onClick={save}>
                <FileOutput />
                导出 JSON
              </button>
              <button className="danger" onClick={remove}>
                <Trash2 />
                删除工作流
              </button>
            </div>
          )}
          {read ? (
            <span className="glass">
              <LockKeyhole size={14} />
              原图模式
            </span>
          ) : (
            <button className="glass" onClick={() => add(flow.nodes.length)}>
              <Plus size={16} />
              添加步骤
            </button>
          )}
        </div>
        <div className="floating bottom">
          <div className="glass controls">
            <IconButton
              title="缩小"
              icon={Minus}
              onClick={() => setZoom(Math.max(0.15, zoom - 0.1))}
            />
            <button
              onClick={() => {
                setPan({ x: 0, y: 0 })
                setZoom(1)
              }}
            >
              <RollingNumber value={Math.round(zoom * 100)} />%
            </button>
            <IconButton title="放大" icon={Plus} onClick={() => setZoom(Math.min(2, zoom + 0.1))} />
            <i />
            <IconButton title="适应窗口" icon={Focus} onClick={fit} />
          </div>
          <div className="inline">
            <button className="glass" title="原版画布" onClick={showOriginal}>
              <PanelsTopLeft size={16} />
              原版画布
            </button>
            <button className="glass" onClick={showPlan}>
              <ScanLine size={16} />
              预览计划
            </button>
          </div>
        </div>
      </div>
      {inspector && (
        <Inspector id={node.id} index={index}>
          <div className="inshead">
            <h3>步骤详情</h3>
            <div className="inline">
              <IconButton title="上一步" icon={ArrowUp} disabled={!index} onClick={() => tab(-1)} />
              <IconButton
                title="下一步"
                icon={ArrowDown}
                disabled={index === flow.nodes.length - 1}
                onClick={() => tab(1)}
              />
            </div>
          </div>
          <div className="scroll pad">
            <div className="stephead">
              <Badge role={node.role} />
              <div>
                <h2>{node.title || '未命名步骤'}</h2>
                <small>
                  <RollingNumber value={index + 1} /> / <RollingNumber value={flow.nodes.length} />{' '}
                  个步骤
                </small>
              </div>
            </div>
            {!read && (
              <Field label="步骤名称">
                <input value={node.title} onChange={(e) => patch({ title: e.target.value })} />
              </Field>
            )}
            <div className="field">
              <span>{read ? '整张图的执行客户端' : '执行客户端'}</span>
              <Segment<Host>
                value={node.host}
                change={(host) => patch({ host })}
                items={['dsh', 'codex'].map((h) => [h as Host, <Agent host={h} />])}
              />
            </div>
            <Field label="SpecRune 角色">
              <select value={node.role} onChange={(e) => patch({ role: e.target.value as Role })}>
                {Object.entries(roleNames).map(([key, val]) => (
                  <option key={key} value={key}>
                    {val} · {key}
                  </option>
                ))}
              </select>
            </Field>
            <Field label="执行指令">
              <TextArea
                readOnly={read}
                rows={6}
                value={node.prompt}
                onChange={(e) => patch({ prompt: e.target.value })}
              />
            </Field>
            {read ? (
              <p className="hint">
                导入的图按原有连线编译，交给一个客户端执行。资源和触发器不会自动安装。
              </p>
            ) : (
              <div className="notice">
                <ArrowDownToLine size={16} />
                <div>
                  {index ? '接收上一步的结果' : '从此步骤开始'}
                  <p>
                    {index < flow.nodes.length - 1
                      ? '下一步 · ' + flow.nodes[index + 1].title
                      : '执行结束后保留本轮记录'}
                  </p>
                </div>
              </div>
            )}
          </div>
          {!read && (
            <div className="foot">
              <IconButton
                icon={ArrowUp}
                title="上移步骤"
                disabled={!index}
                onClick={() => reorder(node.id, index - 1)}
              />
              <IconButton
                icon={ArrowDown}
                title="下移步骤"
                disabled={index === flow.nodes.length - 1}
                onClick={() => reorder(node.id, index + 1)}
              />
              <div className="grow" />
              <IconButton icon={Copy} title="复制步骤" onClick={() => add(index + 1, true)} />
              <IconButton
                icon={Trash2}
                title="删除步骤"
                disabled={flow.nodes.length === 1}
                onClick={() => {
                  select(flow.nodes[index ? index - 1 : 1].id)
                  update({ ...flow, nodes: flow.nodes.filter((n) => n !== node) })
                }}
              />
            </div>
          )}
        </Inspector>
      )}
      {original && (
        <Suspense fallback={<div className="toast">正在打开原版画布…</div>}>
          <OriginalView workflow={original} close={() => setOriginal(undefined)} />
        </Suspense>
      )}
      {preview && (
        <Dialog title="Workflow Lite 编译计划" close={() => setPreview('')}>
          <p className="hint">
            这是完整图的通用计划。分步运行时会将每个步骤的指令单独交给指定客户端。
          </p>
          <pre>{preview}</pre>
        </Dialog>
      )}
    </div>
  )
}
