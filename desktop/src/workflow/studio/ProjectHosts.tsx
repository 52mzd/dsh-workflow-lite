import { useLayoutEffect, useRef, useState } from 'react'
import {
  CheckCircle2,
  ChevronLeft,
  Folder,
  Globe2,
  LoaderCircle,
  Plug,
  RefreshCw,
  Terminal,
  X,
} from 'lucide-react'
import { errorMessage } from '../../../../src/client/rpc'
import { base } from '../../model'
import DshPlugin from '../../panel/DshPlugin'
import { ClientMark } from './ClientMark'
import {
  hostRows,
  inspectHosts,
  isRemoval,
  previewChange,
  titles,
  type Change,
  type Host,
  type HostRow,
  type Platforms,
  type Scope,
} from './ProjectHostModel'
import css from './ProjectHosts.module.css'

interface Props {
  root: string
  active: string
  platforms?: Platforms
  close: () => void
  changed: () => Promise<void>
}
type Plan = Awaited<ReturnType<typeof previewChange>>
const scopes = { project: '项目', global: '全局', dsh: 'DSH 配置' } as const
const globalDirs: Record<Host, string> = {
  codex: '~/.codex',
  pi: '~/.pi/agent',
  claude: '~/.claude',
  opencode: '~/.config/opencode',
}

function adapterLabel(row: HostRow, platforms?: Platforms) {
  if (row.error) return '检查失败'
  if (row.hookPlugin === 'legacy') return '旧版全局 Hooks'
  if (row.hookPlugin === 'repair' || (row.hookPlugin === 'missing' && row.installed))
    return '插件待修复'
  if (row.incomplete) return '全局配置不完整'
  if (row.otherInstalled) {
    if (row.installed) return '项目和全局均已接入'
    return row.dir ? '已全局安装' : '仅当前项目已接入'
  }
  if (row.hookPlugin === 'ready') return row.installed ? '原生插件已安装' : '仅有原生插件'
  if (row.hookPlugin === 'missing') return '未安装原生插件'
  if (row.installed !== undefined) return row.installed ? '已接入' : '未接入'
  return row.dir && platforms?.[row.host] ? '检测到目录' : '待检查'
}

export function ProjectHosts(props: Props) {
  return <HostSettings key={JSON.stringify([props.root, props.active])} {...props} />
}

function actionLabel(change: Change) {
  if (change.kind === 'skills') return '更新'
  if (isRemoval(change)) return '卸载'
  if (change.update) {
    if (change.hookPlugin === 'legacy') return '迁移'
    if (change.incomplete || change.hookPlugin !== 'ready') return '修复'
    return '更新'
  }
  return '安装'
}

export function ChangeSummary({ change }: Pick<Plan, 'change'>) {
  const host = change.kind === 'host' ? change : undefined
  const target = host && (host.dir ? host.dir + '/.' + host.host : globalDirs[host.host])
  const codex = host?.host === 'codex'
  const globalCodex = codex && !host.dir
  const removal = isRemoval(change)
  const legacy = globalCodex && host.hookPlugin === 'legacy'
  const plugin = globalCodex && !(removal && legacy)
  return (
    <>
      <h3>
        {actionLabel(change)} {titles[change.host]}{' '}
        {plugin ? '原生插件' : host ? '宿主' : '全局 Skills'}
      </h3>
      <dl className={css.targets}>
        <dt>{globalCodex ? 'Hooks' : '宿主配置'}</dt>
        <dd>
          {plugin ? (
            <>
              {removal ? '卸载' : '当前用户全局'} · SpecRune 原生插件
              <code>SessionStart · UserPromptSubmit · SubagentStart</code>
            </>
          ) : host ? (
            <>
              {host.dir ? '仅当前项目' : '当前用户全局'}
              {codex ? (
                <>
                  {!host.dir && ' · 默认位置'}
                  <code>{target}/hooks.json</code>
                  <code>{target}/agents/</code>
                </>
              ) : (
                <code>{target}</code>
              )}
            </>
          ) : (
            '不更改'
          )}
        </dd>
        {plugin && (
          <>
            <dt>子代理</dt>
            <dd>
              {removal ? '随宿主卸载' : '全局共享'}
              <code>{target}/agents/</code>
            </dd>
          </>
        )}
        <dt>Skills</dt>
        <dd>
          {removal ? (
            '保留现有 Skills'
          ) : (
            <>
              {legacy ? '保留全局位置' : host ? '随宿主安装，全局共享' : '更新全局 Skills'}
              <code>~/.agents/skills</code>
              {change.host === 'claude' && <code>~/.claude/skills</code>}
            </>
          )}
        </dd>
      </dl>
      {host?.dir && <p>宿主安装记录会同步更新到项目的 .specrune 目录。</p>}
      {globalCodex && (
        <>
          {legacy && !removal && (
            <p>仅从 ~/.codex/hooks.json 移除 SpecRune Hooks。Skills 和子代理仍使用原全局目录。</p>
          )}
          <p>已设置 CODEX_HOME 时，Codex 配置和子代理使用该目录。</p>
          {!removal && (
            <>
              <p>若其他项目也配置了 SpecRune Hooks，请检查是否会重复触发。</p>
              <p>首次使用请在 Codex 中审阅并信任插件的三个 Hooks，再新开会话。</p>
            </>
          )}
        </>
      )}
    </>
  )
}

function HostSettings({ root, active, platforms, close, changed }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [scope, setScope] = useState<keyof typeof scopes>(root ? 'project' : 'global')
  const [status, setStatus] = useState<Awaited<ReturnType<typeof inspectHosts>>>()
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState<{ message: string; output?: string }>()
  const [plan, setPlan] = useState<Plan>()
  const removal = plan && isRemoval(plan.change) ? plan.change : undefined
  const location = scope === 'project' ? root : '当前用户的所有项目'
  const Location = scope === 'project' ? Folder : Globe2
  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    return () => el.close()
  }, [])
  function back() {
    if (busy || dialog.current?.querySelector('[aria-busy="true"]')) return
    if (plan) {
      setError('')
      setPlan(undefined)
    } else close()
  }
  function switchScope(next: keyof typeof scopes) {
    if (busy || dialog.current?.querySelector('[aria-busy="true"]')) return
    setScope(next)
    setError('')
    setNotice(undefined)
  }
  async function check() {
    if (busy) return
    setBusy('正在检查适配器…')
    setError('')
    setNotice(undefined)
    setStatus(undefined)
    try {
      setStatus(await inspectHosts(active, root))
    } catch (err) {
      setError('检查失败，请排查后重新检查。\n' + errorMessage(err))
    } finally {
      setBusy('')
    }
  }
  async function preview(change: Change) {
    if (busy) return
    setBusy('正在读取变更清单…')
    setError('')
    setNotice(undefined)
    try {
      setPlan(await previewChange(active, change))
    } catch (err) {
      // Failed re-previews must also discard any previous forced removal.
      setPlan(undefined)
      setError('预览失败，未应用变更。请排查后重新预览。\n' + errorMessage(err))
    } finally {
      setBusy('')
    }
  }
  async function confirmPlan({ change, apply }: Plan) {
    if (busy) return
    const action = actionLabel(change)
    setBusy('正在' + action + '…')
    try {
      const output = await apply()
      setPlan(undefined)
      const name = titles[change.host]
      if (change.kind === 'skills') {
        setNotice({ message: name + ' 全局 Skills 已更新，宿主配置未更改。', output })
      } else {
        setStatus(undefined)
        const remove = isRemoval(change)
        const next =
          change.host === 'codex' && !remove
            ? '请在 Codex 中核对三个 SpecRune Hooks 的信任状态，再新开会话。'
            : '重启对应客户端后生效。'
        const result = remove
          ? '宿主已卸载，全局 Skills 已保留。'
          : change.host === 'codex' && !change.dir
            ? '原生插件已' + action + '，Skills 和子代理全局共享。'
            : '宿主和全局 Skills 已安装。'
        setNotice({ message: name + ' ' + result + next, output })
        setBusy('正在刷新宿主状态…')
        try {
          await changed()
          setStatus(await inspectHosts(active, root))
        } catch (err) {
          setError('无法刷新宿主状态，请重新检查。\n' + errorMessage(err))
        }
      }
    } catch (err) {
      setPlan(undefined)
      const message = errorMessage(err)
      if (/^操作已取消。?$/.test(message)) {
        setNotice({ message: '已取消，未应用变更。' })
      } else {
        if (change.kind === 'host') setStatus(undefined)
        const retry = change.kind === 'host' ? '重新检查宿主后再试' : '重新预览后再试'
        setError(action + '未完成，部分文件可能已更改。请' + retry + '。\n' + message)
      }
    } finally {
      setBusy('')
    }
  }
  function renderRows(scope: Scope) {
    const global = scope === 'global'
    return (
      <ul className={css.rows} data-scope={scope} aria-label="平台">
        {hostRows(scope, root, status).map((row) => {
          const name = titles[row.host]
          const plugin = global && row.host === 'codex' && row.installed
          const change: Change = { ...row, kind: 'host', update: !!plugin }
          const action = actionLabel(change)
          return (
            <li key={row.host}>
              <ClientMark host={row.host} size={30} />
              <div className={css.identity}>
                <strong>{name}</strong>
                <span
                  className={
                    !row.incomplete &&
                    !row.installBlocked &&
                    (row.installed || (row.dir && row.otherInstalled))
                      ? css.ready
                      : undefined
                  }
                >
                  {adapterLabel(row, platforms)}
                </span>
              </div>
              <div className={css.actions} data-plugin={!!plugin}>
                <button
                  type="button"
                  aria-label={action + ' ' + name + (plugin ? ' 原生插件' : '')}
                  disabled={!!busy || row.installed === undefined || !!row.installBlocked}
                  onClick={() => void preview(change)}
                >
                  {action}
                  {plugin ? '插件' : global && '宿主'}
                </button>
                {global && (
                  <button
                    type="button"
                    className={css.skills}
                    aria-label={'更新 ' + name + ' 全局 Skills'}
                    disabled={!!busy}
                    onClick={() => void preview({ kind: 'skills', host: row.host })}
                  >
                    更新 Skills
                  </button>
                )}
                {plugin && (
                  <button
                    type="button"
                    className={css.remove}
                    aria-label="卸载 Codex"
                    disabled={!!busy}
                    onClick={() => void preview({ ...row, kind: 'host' })}
                  >
                    卸载
                  </button>
                )}
              </div>
              {row.error && <small role="alert">{row.error}</small>}
              {row.installBlocked && <small role="alert">{row.installBlocked}</small>}
              {row.incomplete && !row.installBlocked && !plugin && (
                <small role="alert">
                  {row.host === 'codex'
                    ? '请到「全局」检查 Codex 原生插件。'
                    : '请先备份自定义配置，再到「全局」卸载并重新安装宿主。'}
                </small>
              )}
            </li>
          )
        })}
      </ul>
    )
  }
  return (
    <dialog
      ref={dialog}
      className={css.sheet}
      aria-label="宿主安装"
      onCancel={(e) => {
        e.preventDefault()
        back()
      }}
    >
      <header>
        <span className={css.mark}>
          <Plug size={20} />
        </span>
        <h2>宿主安装</h2>
        <button
          type="button"
          className={css.close}
          disabled={!!busy}
          aria-label={plan ? '返回宿主列表' : '关闭宿主安装'}
          onClick={back}
        >
          {plan ? <ChevronLeft size={16} /> : <X size={15} />}
        </button>
      </header>
      {plan ? (
        <div className={css.preview}>
          <ChangeSummary change={plan.change} />
          <pre>{plan.output || '未提供文件清单。'}</pre>
          {removal && (
            <label>
              <input
                type="checkbox"
                disabled={!!busy}
                checked={removal.force}
                onChange={(e) => void preview({ ...removal, force: e.currentTarget.checked })}
              />
              同时删除修改过的宿主适配器文件，保留全部 Skills
            </label>
          )}
          <footer>
            <button type="button" disabled={!!busy} onClick={back}>
              取消
            </button>
            <button
              type="button"
              className={css.primary}
              data-danger={!!removal}
              disabled={!!busy}
              onClick={() => void confirmPlan(plan)}
            >
              确认{actionLabel(plan.change)}
            </button>
          </footer>
        </div>
      ) : (
        <>
          <div role="group" aria-label="安装范围" className={css.switcher}>
            {(Object.keys(scopes) as (keyof typeof scopes)[]).map((name) =>
              name === 'project' && !root ? null : (
                <button
                  key={name}
                  type="button"
                  aria-pressed={scope === name}
                  disabled={!!busy}
                  onClick={() => switchScope(name)}
                >
                  {scopes[name]}
                </button>
              ),
            )}
          </div>
          {scope === 'dsh' ? (
            <>
              <div className={css.scope}>
                <Terminal size={15} />
                DeepSeek Harness
              </div>
              <DshPlugin />
            </>
          ) : (
            <>
              <div className={css.scope}>
                <Location size={15} />
                <strong title={location}>{scope === 'project' ? base(root) : location}</strong>
                <button
                  type="button"
                  className={status ? undefined : css.primary}
                  disabled={!!busy}
                  onClick={() => void check()}
                >
                  <RefreshCw size={13} />
                  {status ? '重新检查' : '检查适配'}
                </button>
              </div>
              {renderRows(scope)}
              <p>安装宿主会自动安装全局 Skills，卸载宿主时保留。</p>
              {scope === 'global' && <p>如需单独补装或更新技能，可点「更新 Skills」。</p>}
              <p>检查会通过 npx 下载并运行 SpecRune 安装器。应用前可预览变更。</p>
            </>
          )}
        </>
      )}
      {busy && (
        <p role="status">
          <LoaderCircle className={css.spin} size={14} />
          {busy}
        </p>
      )}
      {notice && (
        <>
          <p role="status" className={notice.output !== undefined ? css.ready : undefined}>
            {notice.output !== undefined && <CheckCircle2 size={14} />}
            {notice.message}
          </p>
          {notice.output && (
            <details>
              <summary>查看操作结果</summary>
              <pre>{notice.output}</pre>
            </details>
          )}
        </>
      )}
      {error && <p role="alert">{error}</p>}
    </dialog>
  )
}
