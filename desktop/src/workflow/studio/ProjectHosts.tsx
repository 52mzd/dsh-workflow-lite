import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react'
import {
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  CloudDownload,
  HardDrive,
  Folder,
  Globe2,
  LoaderCircle,
  Plug,
  RefreshCw,
  Terminal,
  X,
} from 'lucide-react'
import {
  appendActivity,
  diagnostic,
  failureResult,
  versionText,
  type ActivityEntry,
  type RecordActivity,
} from '../../panel/HostActivity'
import { base } from '../../model'
import DshPlugin from '../../panel/DshPlugin'
import { ProjectHostLog } from './ProjectHostLog'
import { ProjectHostList } from './ProjectHostList'
import {
  actionLabel,
  bundledVersions,
  createHostChecks,
  installerVersion,
  isRemoval,
  previewChange,
  receiptHint,
  titles,
  type Change,
  type Host,
  type HostSnapshot,
  type HostSource,
  type Platforms,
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
  opencode: '~/.config/opencode',
}
const hookTrust =
  '首次安装或 Hook 命令变化时，请在 Codex 的 /hooks 中审阅并信任所需的 SpecRune Hooks，再新开会话。'

export function ProjectHosts(props: Props) {
  return <HostSettings key={JSON.stringify([props.root, props.active])} {...props} />
}

export function ChangeSummary({ change }: Pick<Plan, 'change'>) {
  const host = change.kind === 'host' ? change : undefined
  const version = host && installerVersion(host)
  const target = host && (host.dir ? host.dir + '/.' + host.host : globalDirs[host.host])
  const codex = host?.host === 'codex'
  const globalCodex = codex && !host.dir
  const removal = isRemoval(change)
  const removeHostGoal =
    removal &&
    host?.receiptKit &&
    (host.previousReceiptInstalled !== undefined ||
      (host.localVersion && host.installedVersion === host.localVersion))
  const legacy = globalCodex && host.hookPlugin === 'legacy'
  const plugin = globalCodex && !(removal && legacy)
  const goal = codex && host.goal
  const manageGoal =
    goal && (removal ? goal.installed || goal.hook || goal.runtime : goal.supported)
  return (
    <>
      <h3>
        {actionLabel(change)} {titles[change.host]}{' '}
        {plugin ? '原生插件' : host ? '宿主' : '全局 Skills'}
      </h3>
      <dl className={css.targets}>
        {host && (
          <>
            <dt>安装器</dt>
            <dd>
              {host.source === 'online' && !host.dir && !removal ? '在线校验' : '应用内置'}
              {version && ' · specrune-' + host.host + ' ' + versionText(version)}
            </dd>
          </>
        )}
        <dt>{globalCodex ? 'Hooks' : '宿主配置'}</dt>
        <dd>
          {plugin ? (
            <>{removal ? '卸载' : '当前用户全局'} · SpecRune 原生插件</>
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
        {codex && !removal && (
          <>
            <dt>会话</dt>
            <dd>
              <code>SessionStart · UserPromptSubmit · SubagentStart</code>
            </dd>
          </>
        )}
        {manageGoal ? (
          <>
            <dt>Goal</dt>
            <dd>
              {removal
                ? '仅移除受管的 Goal 技能和对应的 Hook'
                : plugin
                  ? '随原生插件安装，所有项目可用'
                  : '随宿主安装，仅当前项目可用'}
              <code>{plugin ? '$specrune:specrune-goal' : target + '/skills/specrune-goal/'}</code>
              <code>PreToolUse · Bash</code>
            </dd>
          </>
        ) : goal && !goal.supported && !removal ? (
          <>
            <dt>Goal</dt>
            <dd>当前平台不支持 Goal，本次仅安装基础组件。</dd>
          </>
        ) : null}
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
            codex || removeHostGoal ? (
              '保留现有共享 Skills'
            ) : (
              '保留现有 Skills（全局共享）'
            )
          ) : (
            <>
              {legacy ? '保留全局位置' : host ? '随宿主安装，全局共享' : '更新全局 Skills'}
              <code>~/.agents/skills</code>
            </>
          )}
        </dd>
      </dl>
      {host?.dir && <p>宿主安装记录会同步更新到项目的 .specrune 目录。</p>}
      {removeHostGoal && <p>此版本由宿主管理的 specrune-goal 技能随宿主卸载。</p>}
      {globalCodex && (
        <>
          {legacy && !removal && (
            <p>仅从 ~/.codex/hooks.json 移除 SpecRune Hooks。Skills 和子代理仍使用原全局目录。</p>
          )}
          <p>已设置 CODEX_HOME 时，Codex 配置和子代理使用该目录。</p>
          {!removal && <p>若其他项目也配置了 SpecRune Hooks，请检查是否会重复触发。</p>}
        </>
      )}
      {codex && !removal && <p>{hookTrust}</p>}
      {host && !codex && !removal && <p>{receiptHint(host)}</p>}
    </>
  )
}

function activityFor(change: Change) {
  const skills = change.kind === 'skills'
  const target =
    titles[change.host] + ' · ' + (skills ? '全局 Skills' : change.dir ? '项目' : '全局')
  const action = actionLabel(change)
  const source: HostSource =
    !skills && !change.dir && !isRemoval(change) && change.source === 'online' ? 'online' : 'local'
  return { target, action, source }
}

function HostSettings({ root, active, platforms, close, changed }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [scope, setScope] = useState<keyof typeof scopes>(root ? 'project' : 'global')
  const [source, setSource] = useState<HostSource>('local')
  const [snapshot, setSnapshot] = useState<HostSnapshot>({})
  const [entries, setEntries] = useState<ActivityEntry[]>([])
  const record = useCallback<RecordActivity>(
    (item) => {
      setEntries((previous) => appendActivity(previous, item, root))
    },
    [root],
  )
  const checks = useMemo(
    () =>
      createHostChecks(
        active,
        root,
        (host, rows) => setSnapshot((previous) => ({ ...previous, [host]: rows })),
        record,
      ),
    [active, root, record],
  )
  const locked = useRef(false)
  const revision = useRef(0)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [plan, setPlan] = useState<Plan>()
  const removal = plan && isRemoval(plan.change) ? plan.change : undefined
  const location = scope === 'project' ? root : '当前用户的所有项目'
  const Location = scope === 'project' ? Folder : Globe2
  useLayoutEffect(() => {
    const el = dialog.current!
    el.showModal()
    checks.refresh()
    return () => {
      revision.current++
      checks.stop()
      el.close()
    }
  }, [checks])
  useLayoutEffect(() => {
    const el = dialog.current!
    el.scrollTop = 0
    if (plan) el.querySelector<HTMLButtonElement>('footer button')?.focus({ preventScroll: true })
  }, [!!plan, scope])
  function begin(message: string) {
    if (locked.current) return false
    locked.current = true
    revision.current++
    setBusy(message)
    setError('')
    setNotice('')
    return true
  }
  function finish() {
    locked.current = false
    setBusy('')
  }
  function back() {
    if (locked.current) return
    if (plan) {
      const activity = activityFor(plan.change)
      record({ ...activity, result: '已取消', detail: '已关闭预览，未应用变更。' })
      setError('')
      setSource('local')
      setPlan(undefined)
    } else close()
  }
  function switchScope(next: keyof typeof scopes) {
    if (locked.current || next === scope) return
    revision.current++
    setScope(next)
    setSource('local')
    setError('')
    setNotice('')
  }
  async function preview(change: Change) {
    if (!begin('正在读取变更清单…')) return
    const activity = activityFor(change)
    activity.action = '预览' + activity.action
    try {
      const next = await previewChange(active, change)
      setPlan(next)
      record({ ...activity, result: '成功', detail: next.detail })
    } catch (err) {
      // Failed re-previews must also discard any previous forced removal.
      setPlan(undefined)
      setSource('local')
      const detail = diagnostic(err) || '安装器没有返回预览。'
      record({ ...activity, result: failureResult(detail), detail })
      setError('预览失败，未应用变更。请排查后重新预览。\n' + detail)
      if (change.kind === 'host' && dialog.current?.open) void checks.check(change.host)
    } finally {
      finish()
    }
  }
  async function confirmPlan({ change, apply }: Plan) {
    const activity = activityFor(change)
    const { action } = activity
    if (!begin('正在' + action + '…')) return
    const operation = revision.current
    let refresh = change.kind === 'host'
    try {
      const output = await apply()
      const name = titles[change.host]
      let message = name + ' 全局 Skills 已更新，宿主配置未更改。'
      if (change.kind === 'host') {
        const remove = isRemoval(change)
        const next = remove
          ? '重启对应客户端后生效。'
          : change.host === 'codex'
            ? hookTrust
            : receiptHint(change)
        const result = remove
          ? '宿主已卸载，共享 Skills 已保留。'
          : change.host === 'codex' && !change.dir
            ? '原生插件已' + action + '，Skills 和子代理全局共享。'
            : '宿主和全局 Skills 已' + action + '。'
        message = name + ' ' + result + next
      }
      setNotice(message)
      record({ ...activity, result: '成功', detail: [message, output].filter(Boolean).join('\n') })
    } catch (err) {
      const detail = diagnostic(err) || '未收到安装器的执行结果。'
      const result = failureResult(detail)
      record({ ...activity, result, detail })
      if (result === '已取消') {
        refresh = false
        setNotice('已取消，未应用变更。')
      } else {
        setError(action + '未完成，部分文件可能已更改。请核对状态后重试。\n' + detail)
      }
    } finally {
      setPlan(undefined)
      setSource('local')
      if (refresh && dialog.current?.open) {
        // A registry refresh may fail independently. Always recheck the
        // affected row, even when a write reported a partial failure.
        void checks.check(change.host)
        void Promise.resolve()
          .then(changed)
          .catch((err) => {
            const detail = diagnostic(err) || '无法刷新项目列表。'
            record({
              ...activity,
              source: 'local',
              action: '刷新项目',
              result: failureResult(detail),
              detail,
            })
            if (operation === revision.current)
              setError((previous) =>
                [previous, '项目列表刷新失败。' + detail].filter(Boolean).join('\n'),
              )
          })
      }
      finish()
    }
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
        <div className={css.heading}>
          <h2>宿主安装</h2>
          {scope !== 'dsh' && <span>内置安装器 {bundledVersions(scope, snapshot)}</span>}
        </div>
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
      {notice && (
        <p role="status" className={css.ready}>
          <CheckCircle2 size={14} />
          {notice}
        </p>
      )}
      {error && <p role="alert">{error}</p>}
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
              同时删除修改过的宿主适配器文件，保留共享 Skills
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
          {scope !== 'project' && (
            <div className={css.origin}>
              <div>
                <strong>安装来源</strong>
                <small>
                  {source === 'local'
                    ? '应用内置，可离线安装'
                    : scope === 'dsh'
                      ? 'GitHub，校验固定版本'
                      : 'npm 官方源，校验固定版本'}
                </small>
              </div>
              <div className={css.switcher} role="group" aria-label="安装来源">
                {(['local', 'online'] as const).map((value) => (
                  <button
                    type="button"
                    key={value}
                    aria-pressed={source === value}
                    disabled={!!busy}
                    onClick={() => {
                      if (source === value || locked.current) return
                      revision.current++
                      setError('')
                      setNotice('')
                      setSource(value)
                    }}
                  >
                    {value === 'local' ? <HardDrive size={14} /> : <CloudDownload size={14} />}
                    {value === 'local' ? '本地安装' : '在线安装'}
                  </button>
                ))}
              </div>
            </div>
          )}
          {scope === 'dsh' ? (
            <>
              <div className={css.scope}>
                <Terminal size={15} />
                DeepSeek Harness
              </div>
              <DshPlugin
                source={source}
                record={record}
                begin={() => begin('DSH')}
                finish={() => {
                  setSource('local')
                  finish()
                }}
              />
            </>
          ) : (
            <>
              <div className={css.scope}>
                <Location size={15} />
                <strong title={location}>{scope === 'project' ? base(root) : location}</strong>
                <button
                  type="button"
                  disabled={!!busy || !Object.values(snapshot).some(Boolean)}
                  onClick={() => {
                    revision.current++
                    setError('')
                    setNotice('')
                    checks.refresh()
                  }}
                >
                  <RefreshCw size={13} />
                  重新检查
                </button>
              </div>
              <ProjectHostList
                {...{ scope, root, source, snapshot, platforms, preview }}
                busy={!!busy}
                retry={checks.check}
                showGlobal={() => switchScope('global')}
              />
              <p>安装宿主会自动安装全局 Skills，卸载宿主时保留共享 Skills。</p>
              <p>
                {scope === 'global'
                  ? '检查、卸载和单独更新 Skills 均使用内置资源。'
                  : '项目宿主使用内置安装器。全局宿主可选择在线安装。'}
              </p>
              <details className={css.log}>
                <summary>
                  <Plug size={15} />
                  Pi 与 OpenCode · 核对加载和自动跟随
                  <ChevronRight size={15} />
                </summary>
                <p>
                  此处仅核对安装文件。请在客户端检查插件来源与版本。Pi 1.6.0
                  未信任项目时不会加载项目扩展。OpenCode 1.18.13 的入口不兼容，可使用已验证的
                  2.6.7。
                </p>
                <p>
                  应用通过内置 CLI 读取回执。插件依次查找 SPECRUNE_BIN 和 PATH，再用记录的 CLI。
                  临时设置 SPECRUNE_PLUGIN_DEBUG=1，重启后发一条消息，核对日志中是否有「注入
                  STABLE」和「注入易变段」，检查后关闭调试。
                </p>
                <p>
                  首次活动可能早于任务绑定。激活后在同一主会话继续一轮，在「SpecRune
                  任务」核对回执。 旧插件、旧 CLI 或缺少有效活动时只能查看静态任务图。
                </p>
              </details>
            </>
          )}
        </>
      )}
      {busy && scope !== 'dsh' && (
        <p role="status">
          <LoaderCircle className={css.spin} size={14} />
          {busy}
        </p>
      )}
      {!plan && <ProjectHostLog entries={entries} />}
    </dialog>
  )
}
