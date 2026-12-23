import { TextArea } from './workflow/motion'
import { useState } from 'react'
import { FolderOpen, RotateCcw, Play } from 'lucide-react'
import type { StageRef } from './sessions'
import {
  type Profile,
  type Plan,
  type Stage,
  type Settings,
  type Task,
  type Tool,
  type Host,
  type Flow,
  names,
  roleNames,
  pending,
  withModels,
  stagesOf,
} from './model'
import { Dialog, Segment, Field, Agent, IconButton } from './ui'
import { api, native } from './client'
import type { Editor } from './Monitor'

type Close = { close: () => void }
export function Preferences({
  settings,
  refresh,
  profile,
  set,
  close,
}: Close & {
  settings: Settings
  refresh: (s: Settings) => void
  profile: Profile
  set: (s: Profile) => void
}) {
  const [error, fail] = useState('')
  async function change(tool: Tool, reset = false) {
    try {
      refresh(await api.tool(tool, reset))
      fail('')
    } catch (e) {
      fail(String(e))
    }
  }
  return (
    <Dialog title="设置" close={close}>
      <div className="field">
        <span>外观</span>
        <Segment
          value={profile.theme}
          change={(theme) => set({ ...profile, theme })}
          items={[
            ['auto', '跟随系统'],
            ['light', '浅色'],
            ['dark', '深色'],
          ]}
        />
      </div>
      <h3>本地客户端</h3>
      {(['dsh', 'codex', 'specrune', 'node'] as Tool[]).map((tool) => (
        <div className="tool" key={tool}>
          <Agent host={tool} />
          <code>{settings.tools[tool] ?? '未找到'}</code>
          <IconButton
            title={'选择 ' + tool}
            disabled={!native}
            icon={FolderOpen}
            onClick={() => change(tool)}
          />
          <IconButton
            title="恢复自动检测"
            disabled={!native}
            icon={RotateCcw}
            onClick={() => change(tool, true)}
          />
        </div>
      ))}
      <p className="hint">仅选择可信的本机程序。登录和密钥由各自客户端管理。</p>
      <div className="fields">
        {(['provider', 'dsh', 'codex'] as const).map((key) => (
          <Field
            key={key}
            label={{ provider: 'DSH 提供方', dsh: 'DSH 模型', codex: 'Codex 模型' }[key]}
          >
            <input
              value={profile[key]}
              placeholder={
                { dsh: 'deepseek-flash', provider: 'deepseek-official', codex: '沿用客户端配置' }[
                  key
                ]
              }
              onChange={(e) => set({ ...profile, [key]: e.target.value })}
            />
          </Field>
        ))}
      </div>
      {error && <p className="warning">{error}</p>}
      <footer>
        <small>
          SpecRune v{import.meta.env.DESKTOP_VERSION} · Workflow Lite v
          {import.meta.env.WORKFLOW_VERSION}
        </small>
        <div className="grow" />
        <button className="primary" onClick={close}>
          完成
        </button>
      </footer>
    </Dialog>
  )
}
export function TaskForm({
  mode,
  id,
  root,
  done,
  close,
}: Close & { mode: Editor; id: string; root: string; done: (id: string) => void }) {
  const [text, write] = useState(''),
    [reason, set] = useState(''),
    [role, choose] = useState('implement'),
    [busy, wait] = useState(false),
    [error, fail] = useState('')
  const title = {
    create: '新建 SpecRune 任务',
    context: '添加任务上下文',
    explain: '填写不拆分理由',
  }[mode]
  async function submit() {
    wait(true)
    try {
      if (mode === 'explain') await api.explain(root, id, text)
      if (mode === 'context') await api.context(root, id, role, text, reason)
      done(mode === 'create' ? await api.create(root, text) : id)
    } catch (e) {
      fail(String(e))
      wait(false)
    }
  }
  return (
    <Dialog
      title={title}
      close={() => {
        if (!busy) close()
      }}
    >
      <form
        onSubmit={(e) => {
          e.preventDefault()
          submit()
        }}
      >
        {mode === 'context' && (
          <Segment
            value={role}
            change={choose}
            items={[
              ['implement', '实现'],
              ['check', '审查'],
            ]}
          />
        )}
        <Field
          label={
            {
              create: '任务标题',
              context: '工作区内的相对文件路径',
              explain: '为什么该任务可以独立完成',
            }[mode]
          }
        >
          {mode === 'explain' ? (
            <TextArea required rows={4} value={text} onChange={(e) => write(e.target.value)} />
          ) : (
            <input required value={text} onChange={(e) => write(e.target.value)} />
          )}
        </Field>
        {mode === 'context' && (
          <Field label="选择依据（可选）">
            <input value={reason} onChange={(e) => set(e.target.value)} />
          </Field>
        )}
        <p className="hint">
          {mode === 'create'
            ? '通过 SpecRune CLI 创建，不自动开始。项目配置的钩子可能会同步创建远程事项。'
            : '通过 SpecRune CLI 写入当前任务。'}
        </p>
        {error && <p className="warning">{error}</p>}
        <footer>
          <button className="secondary" type="button" disabled={busy} onClick={close}>
            取消
          </button>
          <button className="primary" disabled={busy || !text.trim()}>
            {busy ? '正在保存…' : mode === 'create' ? '创建任务' : '保存'}
          </button>
        </footer>
      </form>
    </Dialog>
  )
}
type LaunchProps = Close & {
  tasks: Task[]
  flows: Flow[]
  initial: string
  task: string
  root: string
  profile: Profile
  settings: Settings
  resume?: StageRef
  started: (s: string) => void
  edit: (mode: Editor, id: string) => void
  setup: () => void
}
export function Launch({
  flows,
  initial,
  tasks,
  task,
  root,
  profile,
  settings,
  resume,
  started,
  close,
  edit,
  setup,
}: LaunchProps) {
  const [target, choose] = useState(task),
    [flowId, setFlow] = useState(initial),
    [auto, setAuto] = useState(false)
  const [request, type] = useState(''),
    [overrides, assign] = useState<Record<number, Host>>({}),
    [busy, wait] = useState(false),
    [error, fail] = useState('')
  const flow = flows.find((f) => f.id === flowId) ?? flows[0],
    current = tasks.find((t) => t.id === target)
  let stages: Stage[] = [],
    problem = ''
  try {
    stages = resume
      ? [{ ...resume.run.plan.stages[resume.index], prompt: request.trim() }]
      : stagesOf(flow)
  } catch (e) {
    problem = String(e)
  }
  const name = resume ? resume.run.plan.name : flow.name
  const needs = !!current && pending(current)
  const available = tasks.filter((t) => !t.archived && !t.stale && t.status !== 'completed')
  const plan: Plan = {
    root,
    task: target || null,
    name,
    auto,
    resume: resume?.run.id,
    resumeStage: resume?.index,
    instance: resume?.run.plan.instance,
    stages: resume
      ? stages
      : withModels(
          stages.map((s, i) => ({
            ...s,
            host: overrides[i] || s.host,
            prompt:
              resume || !request.trim() ? s.prompt : s.prompt + '\n\n本次目标\n' + request.trim(),
          })),
          profile,
        ),
  }
  const missing = Array.from(
    new Set<Tool>([...plan.stages.map((s) => s.host), ...(target ? ['specrune' as const] : [])]),
  ).filter((t) => !settings.tools[t])
  async function run() {
    wait(true)
    try {
      started(await api.start(plan))
    } catch (e) {
      fail(String(e))
      wait(false)
    }
  }
  return (
    <Dialog title={resume ? '继续会话' : '运行工作流'} close={close}>
      <code className="path">{root}</code>
      {resume && (
        <p className="hint">
          {name} · 第 {resume.index + 1} 步 · {resume.run.plan.stages[resume.index].title}
          <code className="path">{resume.run.outputs[resume.index]?.session}</code>
        </p>
      )}
      {!resume && (
        <Field label="工作流">
          <select
            value={flow.id}
            onChange={(e) => {
              setFlow(e.target.value)
              assign({})
            }}
          >
            {flows.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      <Field label="关联 SpecRune 任务">
        <select value={target} disabled={!!resume} onChange={(e) => choose(e.target.value)}>
          <option value="">独立执行</option>
          {available.map((t) => (
            <option key={t.id} value={t.id}>
              {t.title}
            </option>
          ))}
        </select>
      </Field>
      {target && !available.some((t) => t.id === target) && (
        <p className="warning">任务已结束或不可用，请刷新工作区。</p>
      )}
      {current && needs && (
        <p className="warning">
          请先拆分任务或<button onClick={() => edit('explain', current.id)}>填写不拆分理由</button>
        </p>
      )}
      {current && current.bindings.length > 0 && (
        <p className="warning">任务已有会话绑定。请确认其他客户端没有同时修改这个工作区。</p>
      )}
      <Field label={resume ? '追加指令' : target ? '补充目标（可选）' : '本次目标'}>
        <TextArea
          rows={3}
          placeholder="描述本次要完成的工作和约束"
          value={request}
          onChange={(e) => type(e.target.value)}
        />
      </Field>
      {problem && <p className="warning">{problem}</p>}
      {plan.stages.map((s, i) => (
        <div key={i} className="dispatch">
          <details>
            <summary>
              {i + 1}. {s.title} · {roleNames[s.role]}
            </summary>
            <pre>{s.prompt}</pre>
          </details>
          <select
            disabled={!!resume}
            aria-label={'步骤 ' + (i + 1) + ' 客户端'}
            value={s.host}
            onChange={(e) => assign({ ...overrides, [i]: e.target.value as Host })}
          >
            <option value="dsh">DSH</option>
            <option value="codex">Codex</option>
          </select>
        </div>
      ))}
      {stages.length > 1 && (
        <label className="line">
          <input type="checkbox" checked={auto} onChange={(e) => setAuto(e.target.checked)} />
          收到回复后自动交接，不逐步确认
        </label>
      )}
      {missing.length > 0 && (
        <p className="warning">
          未找到 {missing.map((t) => names[t]).join('、')}。
          <button onClick={setup}>配置客户端</button>
        </p>
      )}
      <p className="hint">
        {target ? '将编译任务上下文并绑定客户端会话。' : ''}
        指令、任务资料和上一步的回复将发送给所选模型，可能产生费用和文件更改。运行记录保存在本机。
      </p>
      {error && <div className="warning">{error}</div>}
      <footer>
        <button className="secondary" onClick={close}>
          取消
        </button>
        <button
          className="primary"
          disabled={
            !!problem ||
            !!missing.length ||
            busy ||
            needs ||
            !!(target && !available.some((t) => t.id === target)) ||
            !!((resume || !target) && !request.trim())
          }
          onClick={run}
        >
          <Play size={14} fill="currentColor" />
          开始执行
        </button>
      </footer>
    </Dialog>
  )
}
