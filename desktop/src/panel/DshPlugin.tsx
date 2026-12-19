import { invoke, isTauri } from '@tauri-apps/api/core'
import { useEffect, useId, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import './DshPlugin.css'

interface DshPluginStatus {
  profile: string
  directory: string
  initialized: boolean
  available: boolean
  declared: boolean
  selected: boolean
  desktop: boolean
}

function label(status: DshPluginStatus) {
  if (!status.initialized) return '未初始化'
  if (!status.declared) return status.selected ? '缺少依赖' : '未安装'
  return status.selected ? '已配置' : '已安装 · 未选用'
}

function guidance(status: DshPluginStatus) {
  if (status.desktop) return '请在 DeepSeek Harness Desktop 的插件页管理此配置。'
  if (!status.available) return '未找到 dsh，请在客户端设置中选择可执行文件。'
  if (status.declared && !status.selected) return '请到 DSH 的插件页启用 SpecRune。'
  return '仅管理选定的 DSH 配置。桌面工作流可独立运行。'
}

export default function DshPlugin() {
  const choices = useId()
  const [profile, setProfile] = useState('web')
  const [status, setStatus] = useState<DshPluginStatus>()
  const [refresh, setRefresh] = useState(0)
  const [confirming, setConfirming] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const native = isTauri()

  function reload(name: string) {
    setConfirming(false)
    setStatus(undefined)
    setError('')
    setNote('')
    setProfile(name)
    setRefresh((n) => n + 1)
  }

  useEffect(() => {
    if (!native || !profile) return
    let live = true
    const timer = window.setTimeout(() => {
      invoke<DshPluginStatus>('dsh_plugin_status', { profile }).then(
        (info) => {
          if (live) setStatus(info)
        },
        (failure) => {
          if (live) setError(String(failure))
        },
      )
    }, 180)
    return () => {
      live = false
      window.clearTimeout(timer)
    }
  }, [native, profile, refresh])

  const install = !status?.declared
  const action = install ? '安装' : '移除'
  const allowed = !!status?.available && !status.desktop && status.profile === profile

  async function apply() {
    if (!allowed || !confirming || busy) return
    setBusy(true)
    setConfirming(false)
    setError('')
    setNote('')
    try {
      const after = await invoke<DshPluginStatus>('dsh_plugin_apply', { profile, install })
      setStatus(after)
      setNote(
        install && !after.selected ? guidance(after) : '配置已更新，请重启对应的 DSH 客户端。',
      )
    } catch (failure) {
      // A package manager may have changed the manifest before reporting a failure.
      setStatus(undefined)
      setError(String(failure))
      setRefresh((n) => n + 1)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="wl-dsh-plugin" aria-label="DSH 宿主插件" aria-busy={busy}>
      <div className="wl-dsh-tools">
        <strong>DSH</strong>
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
              if (e.key === 'Enter') e.preventDefault()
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
          className="icon"
          aria-label="刷新 DSH 插件状态"
          title="刷新 DSH 插件状态"
          disabled={busy || !native || !profile}
          onClick={() => reload(profile)}
        >
          <RefreshCw size={14} />
        </button>
        <span role="status" data-ready={status?.declared && status.selected}>
          {busy
            ? action + '中…'
            : status
              ? label(status)
              : native && profile && !error
                ? '读取中…'
                : ''}
        </span>
        {!confirming && (
          <button
            type="button"
            className="srp-button"
            data-variant="outline"
            disabled={!allowed || busy}
            onClick={() => setConfirming(true)}
          >
            {action}
          </button>
        )}
      </div>
      {confirming && status && allowed ? (
        <div className="wl-dsh-confirm" role="group" aria-label={`确认${action} DSH 插件`}>
          <p>
            {install
              ? 'DSH 将联网下载插件并更新配置。插件可在本机运行代码，重启 DSH 后生效。'
              : 'DSH 将移除此配置的 SpecRune 插件。重启后，该配置将失去任务面板、角色工具和上下文注入。'}
          </p>
          {install && !status.initialized && <p>该配置尚未初始化，DSH 将创建它。</p>}
          <code>
            dsh plugin --profile {profile} {install ? 'add' : 'remove'} specrune-dsh-host
          </code>
          <small>{status.directory}</small>
          <div>
            <button type="button" className="srp-button" onClick={() => setConfirming(false)}>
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
        <p aria-live="polite">
          {error ? (
            <span role="alert">{error}</span>
          ) : (
            note ||
            (status
              ? guidance(status)
              : !native
                ? '请在桌面应用中管理 DSH 插件。'
                : '请输入 DSH 配置名。')
          )}
        </p>
      )}
    </section>
  )
}
