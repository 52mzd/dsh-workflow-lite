import { invoke, isNative } from '../shell'
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { AppWindow, RefreshCw } from 'lucide-react'
import {
  canManageDsh,
  dshAction,
  dshCheckResult,
  dshGuidance,
  dshPluginPlan,
  dshResult,
  dshStatusLabel,
  hasDshLoadingIssue,
  installedVersions,
  normalizeProfile,
  profiles,
  type DshPluginStatus,
} from './DshPluginModel'
import {
  diagnostic,
  failureResult,
  readStatus,
  versionText,
  type HostSource as Source,
  type RecordActivity,
} from './HostActivity'
import './DshPlugin.css'

interface Props {
  source?: Source
  record?: RecordActivity
  begin?: () => boolean
  finish?: () => void
}

export default function DshPlugin({ source, record, begin, finish }: Props) {
  const choices = useId()
  const [profile, setProfile] = useState('web')
  const [status, setStatus] = useState<DshPluginStatus>()
  const [refresh, setRefresh] = useState(0)
  const [plan, setPlan] = useState<ReturnType<typeof dshPluginPlan>>()
  const [busy, setBusy] = useState(false)
  const [readError, setReadError] = useState('')
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const writing = useRef(false)
  const generation = useRef(0)
  const native = isNative()
  const managed = !!source
  const target = /^[\p{L}\p{N}][\p{L}\p{N}._-]*$/u.test(profile)
    ? 'DSH · ' + profile
    : 'DSH · 自定义配置'
  const action = dshAction(status, source)
  const install = action === '安装'
  const legacy = action === '卸载旧版'
  const allowed = !!status && canManageDsh(status, profile, source)
  const origin = install && source ? source : 'local'
  const loading = native && !!profile && !status && !readError

  useLayoutEffect(() => {
    setPlan(undefined)
  }, [source])

  function reload(name: string) {
    if (writing.current) return
    generation.current++
    setPlan(undefined)
    setStatus(undefined)
    setError('')
    setReadError('')
    setNote('')
    setProfile(managed ? normalizeProfile(name) : name)
    setRefresh((n) => n + 1)
  }

  useEffect(() => {
    if (!native || !profile) return
    const id = ++generation.current
    async function check() {
      try {
        const info = await readStatus(invoke<DshPluginStatus>('dsh_plugin_status', { profile }))
        if (id !== generation.current) return
        if ((managed ? normalizeProfile(info.profile) : info.profile) !== profile)
          throw Error('DSH 返回的配置名与当前选择不一致，请重新检查。')
        setStatus(info)
        record?.({
          target,
          source: 'local',
          action: '检查',
          ...dshCheckResult(info, profile, managed ? 'local' : undefined),
        })
      } catch (failure) {
        if (id !== generation.current) return
        const detail = diagnostic(failure) || '无法读取 DSH 插件状态。'
        setReadError(detail)
        record?.({ target, source: 'local', action: '检查', result: failureResult(detail), detail })
      }
    }
    const timer = window.setTimeout(() => void check(), 180)
    return () => {
      generation.current++
      window.clearTimeout(timer)
    }
  }, [native, profile, refresh, record, managed, target])

  function preview() {
    if (!status || !allowed || writing.current) return
    const next = dshPluginPlan(status, source)
    setPlan(next)
    setNote('')
    setError('')
    record?.({
      target,
      source: origin,
      action: '预览' + action,
      result: '成功',
      detail: legacy ? next.message + '\n' + next.detail : next.message,
    })
  }

  async function apply() {
    if (!allowed || !plan || writing.current || (begin && !begin())) return
    writing.current = true
    setBusy(true)
    setPlan(undefined)
    setError('')
    setNote('')
    try {
      const after = await invoke<DshPluginStatus>('dsh_plugin_apply', plan.args)
      const message = dshResult(after, plan)
      setStatus(after)
      setNote(message)
      record?.({
        target,
        source: origin,
        action,
        result: '成功',
        detail: [message, installedVersions(after), !legacy && after.output]
          .filter(Boolean)
          .join('\n'),
      })
    } catch (failure) {
      const detail = diagnostic(failure) || '未收到 DSH 的执行结果。'
      const result = failureResult(detail)
      record?.({ target, source: origin, action, result, detail })
      if (result === '已取消') setNote('已取消，未应用变更。')
      else {
        // A package manager may have changed the manifest before reporting a failure.
        setStatus(undefined)
        setError(action + '未完成。' + detail)
        setRefresh((n) => n + 1)
      }
    } finally {
      writing.current = false
      setBusy(false)
      finish?.()
    }
  }

  return (
    <section className="wl-dsh-plugin" aria-label="DSH 宿主插件" aria-busy={busy}>
      {managed && (
        <>
          <div className="wl-dsh-heading">
            <strong>SpecRune 宿主</strong>
            <span>内置宿主桥 {loading ? '读取中…' : versionText(status?.localVersion)}</span>
          </div>
          <div className="wl-dsh-profiles" role="group" aria-label="常用 DSH 配置">
            {Object.entries(profiles).map(([key, name]) => (
              <button
                type="button"
                key={key}
                aria-pressed={key === profile}
                disabled={busy || !native}
                onClick={() => reload(key)}
              >
                {key === 'desktop' && <AppWindow size={14} />}
                {name}
              </button>
            ))}
          </div>
        </>
      )}
      <div className="wl-dsh-tools">
        {!managed && <strong>DSH</strong>}
        <label>
          配置
          <input
            list={choices}
            value={profile}
            autoComplete="off"
            spellCheck={false}
            maxLength={128}
            placeholder="web"
            disabled={busy || !native}
            onChange={(event) => reload(event.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                if (profile) reload(profile)
              }
            }}
          />
        </label>
        <datalist id={choices}>
          <option value="web" />
          <option value="tui" />
          <option value="desktop" />
        </datalist>
        <button
          type="button"
          className={managed ? undefined : 'icon'}
          aria-label="刷新 DSH 插件状态"
          title="刷新 DSH 插件状态"
          disabled={busy || !native || !profile || (managed && loading)}
          onClick={() => reload(profile)}
        >
          <RefreshCw size={14} />
          {managed && (readError || error ? '重试' : '重新检查')}
        </button>
        <span
          role="status"
          data-ready={
            !legacy &&
            !status?.residual &&
            status?.declared &&
            status.selected &&
            (!managed || (allowed && status.bridgeOnly && !hasDshLoadingIssue(status)))
          }
        >
          {busy
            ? action + '中…'
            : status
              ? dshStatusLabel(status, source)
              : loading
                ? '检查中…'
                : readError
                  ? '检查失败'
                  : ''}
        </span>
        {!plan && (
          <button
            type="button"
            className="srp-button"
            data-variant={managed && install ? 'primary' : 'outline'}
            disabled={!allowed || busy}
            onClick={preview}
          >
            {action}
          </button>
        )}
      </div>
      {managed && status && installedVersions(status) && (
        <p className="wl-dsh-versions">{installedVersions(status)}</p>
      )}
      {plan && status && allowed ? (
        <div className="wl-dsh-confirm" role="group" aria-label={`确认${action} DSH 插件`}>
          <p>{plan.message}</p>
          {install && !status.initialized && <p>该配置尚未初始化，DSH 将创建它。</p>}
          {source && !legacy && <p>使用随附的 pnpm，已有配置中的其他依赖须已缓存。</p>}
          {legacy ? (
            <div className="wl-dsh-targets">{plan.detail}</div>
          ) : (
            <code>{plan.detail}</code>
          )}
          <small>{status.directory}</small>
          <div>
            <button
              type="button"
              className="srp-button"
              onClick={() => {
                record?.({
                  target,
                  source: origin,
                  action,
                  result: '已取消',
                  detail: '已关闭预览，未应用变更。',
                })
                setPlan(undefined)
              }}
            >
              取消
            </button>
            <button
              type="button"
              className={install ? 'srp-button' : 'srp-button danger'}
              data-variant={install ? 'primary' : 'outline'}
              onClick={apply}
            >
              确认{action}
            </button>
          </div>
        </div>
      ) : (
        <>
          {error && <p role="alert">{error}</p>}
          {readError && <p role="alert">{readError}</p>}
          <p aria-live="polite">
            {note ||
              (status
                ? dshGuidance(status, source)
                : !native
                  ? '请在桌面应用中管理 DSH 插件。'
                  : !profile
                    ? '请输入 DSH 配置名。'
                    : readError
                      ? '排查后请重新检查。'
                      : '')}
          </p>
        </>
      )}
    </section>
  )
}
