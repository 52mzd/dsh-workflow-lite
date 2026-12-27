import { useEffect, useState } from 'react'
import { FolderOpen, RefreshCw, RotateCcw, ShieldCheck, Check } from 'lucide-react'
import {
  isRelayHost,
  isWorkflowHost,
  names,
  workflowHosts,
  type Host,
  type RelayHost,
} from '../../model'
import { invoke } from '../../shell'
import { ClientMark } from './ClientMark'
import css from './Clients.module.css'

type SDK = { model: string; provider: string }
type SDKSettings = SDK & { source: 'sdk' | 'override'; sdkError?: string; sdkNotice?: string }

type Client = {
  host: RelayHost
  available: boolean
  custom: boolean
  path: string
  model: string
  provider?: string
  source?: SDKSettings['source']
  sdkError?: string
  sdkNotice?: string
  error?: string
}

type Change =
  | { command: 'studio_clients' }
  | { command: 'studio_pick_client' | 'studio_reset_client'; host: RelayHost }
  | { command: 'studio_set_model'; host: Exclude<RelayHost, 'dsh'>; model: string }
  | ({ command: 'studio_sdk' } & SDK)

type Props = {
  host: Host
  running: boolean
  changeHost(host: Host): void
  notify(message: string): void
}

async function inspect() {
  // Refresh desktop installation records before probing the selected DSH.
  const clients = await invoke<Client[]>('studio_clients')
  return [
    clients.filter((client) => isRelayHost(client.host)),
    await invoke<SDKSettings>('studio_sdk'),
  ] as const
}

export function Clients({ host, running, changeHost, notify }: Props) {
  const [clients, setClients] = useState<Client[]>()
  // A native executable picker returns new paths, never SDK preferences.
  const [sdk, setSDK] = useState<SDKSettings>()
  const [pending, setPending] = useState(true)
  const [error, setError] = useState('')
  useEffect(() => {
    let disposed = false
    inspect()
      .then(([rows, config]) => {
        if (disposed) return
        setClients(rows)
        setSDK(config)
      })
      .catch((err) => {
        if (!disposed) setError(String(err))
      })
      .finally(() => {
        if (!disposed) setPending(false)
      })
    return () => {
      disposed = true
    }
  }, [])

  async function update(change: Change) {
    const { command, ...args } = change
    if (pending || (running && command !== 'studio_clients')) return false
    setPending(true)
    setError('')
    try {
      if (command === 'studio_sdk') {
        const config = await invoke<SDKSettings>(command, args)
        setSDK(config)
        notify(
          config.sdkError ||
            (config.source === 'sdk' ? '已恢复跟随本机 DSH SDK' : '已保存 DSH 模型和提供方'),
        )
      } else if (command === 'studio_clients') {
        const [rows, config] = await inspect()
        setClients(rows)
        setSDK(config)
      } else {
        const rows = await invoke<Client[]>(command, args)
        setClients(rows.filter((client) => isRelayHost(client.host)))
        if ('host' in change && change.host === 'dsh')
          setSDK(await invoke<SDKSettings>('studio_sdk'))
        if (change.command === 'studio_set_model')
          notify('已保存 ' + names[change.host] + ' 模型设置')
      }
      return true
    } catch (err) {
      setError(String(err))
      return false
    } finally {
      setPending(false)
    }
  }
  return (
    <div className={css.settings}>
      <div className={css.form}>
        <section className={css.preference}>
          <div>
            <h2>默认执行客户端</h2>
            <p>
              {running
                ? '本次执行结束后可更改设置。'
                : '画布执行和会话托管仅支持 Codex 和 DSH。多端接力可为每一步单独选择客户端。'}
            </p>
          </div>
          <div className={css.segment} role="group" aria-label="默认执行客户端">
            {workflowHosts.map((value) => (
              <button
                key={value}
                disabled={running || pending}
                aria-pressed={host === value}
                onClick={() => {
                  if (value !== host) changeHost(value)
                }}
              >
                {names[value]}
              </button>
            ))}
          </div>
        </section>
        <div className={css.heading}>
          <h2>本地客户端</h2>
          {clients && (
            <span className={css.count}>
              {clients.filter((c) => c.available).length} / {clients.length} 可用
            </span>
          )}
          <button
            className={css.detect}
            disabled={pending}
            onClick={() => void update({ command: 'studio_clients' })}
          >
            <RefreshCw size={13} />
            重新检测
          </button>
        </div>
        {!clients && pending && <p role="status">正在检测客户端…</p>}
        <div className={css.services}>
          {clients?.map((client) => (
            <ClientGroup
              key={client.host + ':' + client.path}
              client={client.host === 'dsh' ? { ...client, ...sdk } : client}
              disabled={running || pending}
              update={update}
            />
          ))}
        </div>
        {error && (
          <p className={css.error} role="alert">
            {error}
          </p>
        )}
        <p className={css.footnote}>
          <ShieldCheck size={14} />
          只选择可信的本机程序。登录和密钥由各自的客户端管理。
        </p>
      </div>
    </div>
  )
}

export function ClientGroup({
  client,
  disabled,
  update,
}: {
  client: Client
  disabled: boolean
  update(change: Change): Promise<boolean>
}) {
  const { host, path, custom, available, model, provider = '', error } = client
  const dsh = host === 'dsh'
  const name = names[host]
  const [edits, edit] = useState<SDK>()
  const draft = edits ?? { model, provider }
  const dirty = draft.model.trim() !== model || draft.provider.trim() !== provider
  const incomplete = dsh && (!draft.model.trim() || !draft.provider.trim())
  const followsSDK = client.source === 'sdk'

  async function save(reset = false) {
    if (disabled || (!reset && (!dirty || incomplete))) return
    const model = reset ? '' : draft.model.trim()
    const ok = await update(
      dsh
        ? { command: 'studio_sdk', model, provider: reset ? '' : draft.provider.trim() }
        : { command: 'studio_set_model', host, model },
    )
    if (ok) edit(undefined)
  }

  const control = (key: keyof SDK, label: string, placeholder: string) => (
    <label className={css.field}>
      {label}
      <input
        id={host + '-' + key}
        aria-label={name + ' ' + label}
        autoComplete="off"
        spellCheck={false}
        maxLength={128}
        value={draft[key]}
        disabled={disabled}
        placeholder={placeholder}
        onChange={(event) => edit({ ...draft, [key]: event.currentTarget.value })}
        onKeyDown={(event) => {
          if (event.key === 'Escape' && !event.nativeEvent.isComposing) edit(undefined)
        }}
      />
    </label>
  )
  return (
    <section className={css.group} aria-label={name} data-host={host}>
      <div className={css.program}>
        <ClientMark host={host} size={45} />
        <div className={css.name}>
          <h3>{name}</h3>
          <span className={css.state} data-available={available}>
            {available ? (custom ? '已指定' : '已检测到') : '不可用'}
          </span>
        </div>
        {!isWorkflowHost(host) && <span className={css.scope}>接力与接管</span>}
      </div>
      <div className={css.row}>
        <div className={css.path}>
          <span>可执行文件</span>
          <code title={path}>
            <bdi>{path || '未检测到程序'}</bdi>
          </code>
        </div>
        <div className={css.actions}>
          {custom && (
            <button
              aria-label={'恢复自动检测 ' + name}
              title="恢复自动检测"
              disabled={disabled}
              onClick={() => void update({ command: 'studio_reset_client', host })}
            >
              <RotateCcw size={14} />
            </button>
          )}
          <button
            aria-label={'选择 ' + name + ' 可执行文件'}
            disabled={disabled}
            onClick={() => void update({ command: 'studio_pick_client', host })}
          >
            <FolderOpen size={14} />
            选择…
          </button>
        </div>
      </div>
      {error && <p className={css.error}>{error}</p>}
      {host === 'opencode' && (
        <div className={css.sdk}>
          <p>自动注入 SpecRune 请使用 OpenCode 2.x。1.x 仍可参与接力。</p>
        </div>
      )}
      <form
        className={css.fields}
        onSubmit={(event) => {
          event.preventDefault()
          void save()
        }}
      >
        {dsh && (
          <div className={css.sdk} role="status">
            {client.sdkNotice && <p>{client.sdkNotice}</p>}
            <p className={client.sdkError ? css.error : undefined}>
              {client.sdkError ||
                (followsSDK
                  ? '跟随本机 SDK，每次启动前自动读取。'
                  : '已手动指定，仅在本应用中生效。')}
            </p>
          </div>
        )}
        {control(
          'model',
          '模型',
          dsh
            ? '填写模型标识'
            : host === 'codex'
              ? '沿用客户端配置'
              : '提供方/模型，留空沿用客户端配置',
        )}
        {dsh && control('provider', '提供方', '填写提供方标识')}
        <div className={css.actions}>
          <button
            type="button"
            aria-label={dsh ? 'DSH 恢复跟随本机 SDK' : name + ' 恢复默认模型'}
            title={dsh ? '清除手动设置，跟随本机 DSH SDK' : '沿用客户端配置'}
            disabled={disabled || (!dirty && (dsh ? followsSDK && !client.sdkError : !model))}
            onClick={() => void save(true)}
          >
            恢复默认
          </button>
          <button
            className={css.apply}
            disabled={disabled || !dirty || incomplete}
            type="submit"
            aria-label={'保存 ' + name + ' 模型设置'}
          >
            {dirty && <Check size={13} />}保存
          </button>
        </div>
      </form>
    </section>
  )
}
