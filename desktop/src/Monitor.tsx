import { RunRail } from './RunRail'
import { ClientQuestions } from './ClientQuestions'
import { useState, useMemo, useEffect } from 'react'
import { clientSessions, type StageRef } from './sessions'
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  ChevronRight,
  CircleDot,
  ClipboardList,
  FileText,
  FolderOpen,
  History,
  Link2,
  ListChecks,
  OctagonAlert,
  Play,
  Plus,
  Search,
  Square,
} from 'lucide-react'
import {
  type Task,
  type Run,
  type Settings,
  type Tool,
  matches,
  pending,
  related,
  timeText,
  live,
  base,
  labels,
} from './model'
import { projectTask } from './workflow'
import { Agent, Badge, Empty, IconButton, Segment, Status } from './ui'
import { api } from './client'
export type Editor = 'explain' | 'context' | 'create'
type TasksProps = {
  tasks: Task[]
  runs: Run[]
  task?: Task
  select: (id: string) => void
  edit: (mode: Editor, id: string) => void
  launch: (task: Task) => void
  compose: (task: Task) => void
  follow: (task: Task) => void
  query: string
  search: (s: string) => void
  spec: boolean
  root: string
  pick: () => void
  filter: string
  setFilter: (s: string) => void
}
function taskEvidence(task: Task, runs: Run[]) {
  return runs
    .filter((r) => r.plan.task === task.id)
    .reverse()
    .flatMap((r) =>
      r.outputs.flatMap((o) =>
        o.activities.flatMap((msg) => {
          const id = msg.match(/^SpecRune · (\d+\.\d+)$/)?.[1]
          return id ? [id] : []
        }),
      ),
    )
}
export function Tasks({
  tasks,
  runs,
  task,
  edit,
  select,
  launch,
  compose,
  follow,
  query,
  search,
  spec,
  root,
  pick,
  filter,
  setFilter,
}: TasksProps) {
  const [tab, change] = useState('progress')
  const rows = tasks.filter((t) => matches(t, filter, query))
  const timeline = useMemo(
    () => (task ? projectTask(task, taskEvidence(task, runs)) : []),
    [task, runs],
  )
  const mutable = !!task && !task.stale && !task.archived && task.status !== 'completed'
  if (!spec)
    return (
      <Empty
        icon={FolderOpen}
        title={root ? '当前工作区没有 SpecRune 任务目录' : '打开 SpecRune 工作区'}
      >
        <p>选择包含 .specrune 的项目根目录，查看任务和客户端绑定。</p>
        <button className="primary" onClick={pick}>
          选择工作区
        </button>
      </Empty>
    )
  return (
    <div className="split">
      <aside className="listing">
        <div className="filters">
          <div className="inline">
            <div className="search">
              <Search size={15} />
              <input
                type="search"
                placeholder="搜索任务或会话"
                aria-label="搜索任务或会话"
                value={query}
                onChange={(e) => search(e.target.value)}
              />
            </div>
            <IconButton title="新建任务" icon={Plus} onClick={() => edit('create', '')} />
          </div>
          <Segment
            value={filter}
            change={setFilter}
            items={[
              ['active', '活跃'],
              ['bound', '已绑定'],
              ['all', '全部'],
              ['archive', '归档'],
            ]}
          />
        </div>
        <div className="scroll rows">
          {!rows.length && <Empty icon={ClipboardList} title="没有匹配的任务" />}
          {rows.map((t) => (
            <button
              key={t.id}
              className={task?.id === t.id ? 'entry current' : 'entry'}
              onClick={() => select(t.id)}
            >
              <div className="between">
                <Status value={t.status} />
                <small>{t.priority}</small>
              </div>
              <strong>{t.title}</strong>
              <div className="between">
                <small>{timeText(t.updated)}</small>
                <small>{t.bindings.length > 0 && t.bindings.length + ' 个会话'}</small>
              </div>
            </button>
          ))}
        </div>
      </aside>
      {task ? (
        <section className="document scroll" key={task.id}>
          <div className="between">
            <Status value={task.status} />
            {!task.stale && (
              <div className="inline task-actions">
                <button className="secondary" onClick={() => follow(task)}>
                  <ListChecks size={14} />
                  查看任务流
                </button>
                {mutable && (
                  <>
                    <button className="secondary" onClick={() => compose(task)}>
                      <Link2 size={14} />
                      关联到画布
                    </button>
                    <button className="primary" onClick={() => launch(task)}>
                      <Play size={14} fill="currentColor" />
                      编排执行
                    </button>
                  </>
                )}
              </div>
            )}
          </div>
          <h1>{task.title}</h1>
          <small className="mono">{task.id}</small>
          <p className="summary">{task.description}</p>
          {task.stale && (
            <div className="warning">会话指向的任务已失效，请检查 SpecRune 的任务绑定。</div>
          )}
          {!task.stale && (
            <Segment
              value={tab}
              change={change}
              items={[
                ['progress', '任务进度'],
                ['prd', '需求文档'],
                ['files', '上下文与依赖'],
              ]}
            />
          )}
          {tab === 'prd' && !task.stale ? (
            <pre>{task.prd || '此任务还没有 prd.md。'}</pre>
          ) : tab === 'files' && !task.stale ? (
            <div className="section">
              <div className="between">
                <h3>任务文件</h3>
                {mutable && (
                  <button onClick={() => edit('context', task.id)}>
                    <Plus size={14} />
                    添加上下文
                  </button>
                )}
              </div>
              {task.files.map((f) => (
                <div className="line" key={f}>
                  <FileText size={15} />
                  {f}
                  <small>{task.fileSizes[f] ?? 0} B</small>
                </div>
              ))}
              <h3>拆分与依赖</h3>
              {typeof task.raw.decompose_reason === 'string' && task.raw.decompose_reason && (
                <p>{task.raw.decompose_reason}</p>
              )}
              {related(task, tasks).map(({ ref, task: other }, i) => (
                <button
                  key={i}
                  className="line"
                  disabled={!other}
                  onClick={() => {
                    if (other) {
                      search('')
                      setFilter(other.archived ? 'archive' : 'all')
                      select(other.id)
                      change('progress')
                    }
                  }}
                >
                  <Link2 size={15} />
                  {task.dependsOn.includes(ref)
                    ? '依赖'
                    : ref === task.parent
                      ? '父任务'
                      : '子任务'}{' '}
                  · {other?.title || ref}
                  <ChevronRight size={15} />
                </button>
              ))}
              {!related(task, tasks).length && <p className="hint">暂无关联任务</p>}
              {pending(task) && mutable && (
                <button className="secondary" onClick={() => edit('explain', task.id)}>
                  填写不拆分理由
                </button>
              )}
            </div>
          ) : (
            <>
              {!task.stale && (
                <div className="section">
                  {mutable && pending(task) && (
                    <div className="warning">
                      启动前需拆分任务或说明不拆分的原因。
                      <button onClick={() => edit('explain', task.id)}>
                        填写理由
                        <ArrowRight size={13} />
                      </button>
                    </div>
                  )}
                  {mutable &&
                    ['implement.jsonl', 'check.jsonl'].some((n) => task.fileSizes[n] === 0) && (
                      <div className="warning">
                        上下文清单为空。
                        <button onClick={() => edit('context', task.id)}>
                          添加上下文
                          <ArrowRight size={13} />
                        </button>
                      </div>
                    )}
                  <h3>SpecRune 步骤</h3>
                  {timeline.map((s) => (
                    <div key={s.id} className={'milestone ' + (s.done ? 'done' : '')}>
                      <span>{s.done ? <Check size={13} /> : <CircleDot size={14} />}</span>
                      <div>
                        <strong>
                          {s.id} · {s.title}
                        </strong>
                        <p>{s.description}</p>
                      </div>
                    </div>
                  ))}
                  <p className="hint">
                    根据任务阶段、已有文件和本应用记录的步骤指令推导。未记录的历史可能缺失。
                  </p>
                </div>
              )}
              <div className="section">
                <h3>客户端绑定</h3>
                {!task.bindings.length && <p className="hint">还没有关联的 DSH 或 Codex 会话。</p>}
                {task.bindings.map((b) => (
                  <div className="binding" key={b.host + b.session}>
                    <Agent host={b.host} />
                    <code>{b.session}</code>
                    <small>{timeText(b.lastSeen)}</small>
                  </div>
                ))}
              </div>
            </>
          )}
        </section>
      ) : (
        <Empty icon={ListChecks} title="选择任务查看进度" />
      )}
    </div>
  )
}
export function Clients({
  tasks,
  runs,
  showRun,
  prefs,
  openSettings,
  showTask,
}: {
  tasks: Task[]
  runs: Run[]
  showRun: (run: Run, stage: number) => void
  prefs: Settings
  openSettings: () => void
  showTask: (id: string) => void
}) {
  const [expanded, setExpanded] = useState<Partial<Record<Tool, boolean>>>({})
  const sessions = useMemo(() => clientSessions(runs), [runs])
  return (
    <section className="document scroll">
      <div className="between">
        <h1>客户端</h1>
        <button className="secondary" onClick={openSettings}>
          配置客户端
        </button>
      </div>
      <p className="hint">选择会话查看运行记录。SpecRune 绑定会保留，可从绑定打开对应任务。</p>
      {(['dsh', 'codex', 'specrune'] as Tool[]).map((host) => {
        const bindings = tasks.flatMap((t) =>
          t.bindings.filter((b) => b.host === host).map((b) => ({ b, t })),
        )
        const recent = sessions.filter((row) => row.host === host)
        return (
          <div key={host} className="section">
            <div className="between">
              <Agent host={host} />
              <Status value={prefs.tools[host] ? '已检测到' : '未找到'} />
            </div>
            <code className="path">{prefs.tools[host] || '在设置中选择本机可执行文件'}</code>
            {host !== 'specrune' && (
              <>
                <p className="hint">
                  运行中{' '}
                  {recent.filter((row) => row.index === row.run.index && live(row.run)).length} ·
                  最近会话 {recent.length} · 任务绑定 {bindings.length}
                </p>
                {recent
                  .slice(0, expanded[host] ? recent.length : 5)
                  .map(({ run, index, title, status, session }) => (
                    <button
                      key={session}
                      className="clientrow"
                      data-kind="run"
                      onClick={() => showRun(run, index)}
                    >
                      <div>
                        <strong>{title}</strong>
                        <code>
                          {timeText(run.started)} · {session}
                        </code>
                      </div>
                      <Status value={status} />
                      <ChevronRight size={15} />
                    </button>
                  ))}
                {recent.length > 5 && (
                  <button
                    className="secondary"
                    aria-expanded={!!expanded[host]}
                    onClick={() => setExpanded((old) => ({ ...old, [host]: !old[host] }))}
                  >
                    {expanded[host] ? '收起会话' : '查看其余 ' + (recent.length - 5) + ' 个会话'}
                  </button>
                )}
                {bindings.length > 0 && <h3>SpecRune 任务绑定</h3>}
                {bindings.map(({ b, t }) => (
                  <button
                    key={t.id + ':' + b.session}
                    className="clientrow"
                    data-kind="task"
                    onClick={() => showTask(t.id)}
                  >
                    <div>
                      <strong>{t.title}</strong>
                      <code>{b.session}</code>
                    </div>
                    <Status value={t.status} />
                    <ArrowUpRight size={15} />
                  </button>
                ))}
              </>
            )}
          </div>
        )
      })}
    </section>
  )
}
export function Runs({
  showInstance,
  runs,
  selected,
  stage,
  select,
  reload,
  notify,
  resume,
  pick,
  root,
}: {
  runs: Run[]
  selected: string
  stage?: number
  select: (id: string) => void
  reload: () => void
  notify: (s: string) => void
  resume: (target: StageRef) => void
  showInstance: (id: string) => void
  pick: () => void
  root: string
}) {
  const r = runs.find((row) => row.id === selected) ?? runs[0]
  const request = r?.question
  const focus =
    r?.id === selected && stage !== undefined && r.outputs[stage]?.session ? stage : undefined
  const resumeIndex = focus ?? r?.index
  useEffect(() => {
    if (focus !== undefined)
      document.getElementById('stage-' + focus)?.scrollIntoView({ block: 'nearest' })
  }, [r?.id, focus])
  const action = async (p: Promise<unknown>) => {
    try {
      await p
      reload()
    } catch (e) {
      notify(String(e))
    }
  }
  if (!r)
    return (
      <Empty icon={History} title="还没有运行记录">
        <p>从工作流或任务发起执行后，可在这里查看结果、回答问题和处理审批请求。</p>
        {!root && (
          <button className="primary" onClick={pick}>
            选择工作区
          </button>
        )}
      </Empty>
    )
  return (
    <div className="split">
      <aside className="listing scroll rows">
        {runs.map((row) => (
          <button
            key={row.id}
            className={'entry ' + (row.id === r.id ? 'current' : '')}
            onClick={() => select(row.id)}
          >
            <div className="between">
              <Status value={row.status} />
              <small>
                {row.index + 1} / {row.plan.stages.length}
              </small>
            </div>
            <strong>{row.plan.name}</strong>
            <small>{timeText(row.started)}</small>
          </button>
        ))}
      </aside>
      <section className="document scroll" key={r.id}>
        <div className="between">
          <Status value={r.status} />
          <div className="inline">
            {r.plan.instance && (
              <button className="secondary" onClick={() => showInstance(r.plan.instance!)}>
                <ArrowUpRight size={14} />
                查看实例
              </button>
            )}
            {live(r) ? (
              <button className="danger secondary" onClick={() => action(api.stop(r.id))}>
                <Square size={13} />
                停止运行
              </button>
            ) : (
              r.outputs[resumeIndex]?.session && (
                <button
                  className="secondary"
                  onClick={() => resume({ run: r, index: resumeIndex })}
                >
                  <Play size={13} />
                  {r.plan.stages.length > 1
                    ? '继续第 ' + (resumeIndex + 1) + ' 步会话'
                    : '继续会话'}
                </button>
              )
            )}
          </div>
        </div>
        <h1>{r.plan.name}</h1>
        <small>
          {base(r.plan.root)} · {timeText(r.started)}
          {r.plan.task && ' · ' + r.plan.task}
        </small>
        <RunRail run={r} />
        {r.instanceWarning && <div className="warning">实例状态未同步 · {r.instanceWarning}</div>}
        {r.status === 'finished' && r.instanceStatus === 'waiting' && (
          <div className="hint">
            客户端已返回，实例等待确认。可查看实例核对步骤进度，或继续会话。
          </div>
        )}
        {r.status === 'finished' &&
          (r.instanceStatus === 'failed' || r.instanceStatus === 'cancelled') && (
            <div className="warning">
              客户端报告工作流{r.instanceStatus === 'failed' ? '失败' : '已取消'}，请查看实例。
            </div>
          )}
        {r.error && (
          <div className="warning">
            <OctagonAlert size={15} /> {r.error}
          </div>
        )}
        {request?.kind === 'input' ? (
          <ClientQuestions
            key={request.id}
            host={r.plan.stages[r.index].host}
            items={request.items}
            reply={(answer) => action(api.answer(r.id, request.id, answer))}
          />
        ) : (
          request && (
            <div className="approval">
              <h3>{request.kind === 'handoff' ? '确认交接' : '需要你的授权'}</h3>
              <pre>{request.message}</pre>
              <div className="inline">
                <button
                  className="secondary"
                  onClick={() => action(api.answer(r.id, request.id, false))}
                >
                  {request.kind === 'handoff' ? '停止后续步骤' : '拒绝'}
                </button>
                <button
                  className="primary"
                  onClick={() => action(api.answer(r.id, request.id, true))}
                >
                  {request.kind === 'handoff' ? '交给下一步' : '允许这一次'}
                </button>
              </div>
            </div>
          )
        )}
        {r.plan.stages.map((step, i) => {
          const out = r.outputs[i]
          return (
            <div
              className="section"
              id={'stage-' + i}
              key={i}
              data-focused={focus === i || undefined}
            >
              <div className="inline">
                <Badge role={step.role} />
                <strong>
                  {i + 1}. {step.title}
                </strong>
                <div className="grow" />
                <Agent host={step.host} />
                <small>{out?.ended ? '已返回' : i === r.index ? labels[r.status] : '未执行'}</small>
              </div>
              {out?.session && <code className="path">{out.session}</code>}
              {out?.inputWarning && <div className="warning">{out.inputWarning}</div>}
              <details>
                <summary>执行指令和活动</summary>
                <pre>{step.prompt}</pre>
                {out?.activities.map((msg, k) => (
                  <p className="hint" key={k}>
                    {msg}
                  </p>
                ))}
              </details>
              {out?.text && <pre>{out.text}</pre>}
              {r.plan.stages.length > 1 && !live(r) && out?.session && (
                <button className="secondary" onClick={() => resume({ run: r, index: i })}>
                  <Play size={13} />
                  继续此步会话
                </button>
              )}
              {live(r) && i === r.index && (
                <p className="hint">{out?.activities.at(-1) || '正在连接客户端…'}</p>
              )}
            </div>
          )
        })}
      </section>
    </div>
  )
}
