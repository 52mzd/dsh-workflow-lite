import { LoaderCircle, RefreshCw } from 'lucide-react'
import { versionText } from '../../panel/HostActivity'
import { ClientMark } from './ClientMark'
import {
  actionLabel,
  hostRows,
  installIssue,
  titles,
  type Change,
  type Host,
  type HostRow,
  type HostSnapshot,
  type HostSource,
  type Platforms,
  type Scope,
} from './ProjectHostModel'
import css from './ProjectHosts.module.css'

function goalLabel({ goal, installed }: HostRow) {
  if (!goal) return
  if (goal.error) return 'Goal 检查失败'
  if (!goal.supported) return '此平台不支持 Goal'
  if (goal.runtime === 'python') return '旧版 Goal'
  if (goal.installed && goal.hook) return 'Goal 已安装'
  if (goal.installed || goal.hook) return 'Goal 待修复'
  if (installed) return 'Goal 未安装'
}

function adapterLabel(row: HostRow) {
  if (row.error) return '检查失败'
  if (row.hookPlugin === 'legacy') return '旧版全局 Hooks'
  if (row.hookPlugin === 'update') return row.installed ? '已安装 · 插件可更新' : '插件可更新'
  if (row.hookPlugin === 'repair' || (row.hookPlugin === 'missing' && row.installed))
    return '插件待修复'
  if (row.incomplete) return row.dir && row.installed ? '项目配置不完整' : '全局配置不完整'
  if (row.otherInstalled) {
    if (row.installed) return '项目和全局均已接入'
    return row.dir ? '已全局安装' : '仅当前项目已接入'
  }
  if (row.hookPlugin === 'ready' && !row.installed) return '仅有原生插件'
  return row.installed ? '已安装' : '未安装'
}

interface Props {
  scope: Scope
  source: HostSource
  root: string
  snapshot: HostSnapshot
  platforms?: Platforms
  busy: boolean
  retry: (host: Host) => void
  preview: (change: Change) => void
  showGlobal: () => void
}

export function ProjectHostList({
  scope,
  source,
  root,
  snapshot,
  platforms,
  busy,
  retry,
  preview,
  showGlobal,
}: Props) {
  const global = scope === 'global'
  const statuses = Object.values(snapshot).flatMap((rows) => rows ?? [])
  return (
    <ul className={css.rows} data-scope={scope} aria-label="平台">
      {hostRows(scope, root, statuses).map((row) => {
        const name = titles[row.host]
        const checking = !snapshot[row.host]
        const inherited = !global && !row.installed && row.otherInstalled
        const plugin = row.host === 'codex' && (global || inherited)
        const change: Change = {
          ...row,
          kind: 'host',
          update: !!row.installed,
          source: global ? source : 'local',
        }
        const action = actionLabel(change)
        const issue = installIssue(change)
        const goal = goalLabel(row)
        const warning =
          row.incomplete || issue || row.hookPlugin === 'update' || row.hookPlugin === 'repair'
        const ready = !warning && (row.installed || inherited)
        const hasPlugin =
          plugin && row.hookPlugin && !['legacy', 'missing'].includes(row.hookPlugin)
        return (
          <li key={row.host} aria-busy={checking}>
            <ClientMark host={row.host} size={32} />
            <div className={css.identity}>
              <div>
                <strong>{name}</strong>
                {checking ? (
                  <span role="status">
                    <LoaderCircle size={12} className={css.spin} />
                    {row.dir && platforms?.[row.host] ? '检测到目录，检查中…' : '检查中…'}
                  </span>
                ) : (
                  <span
                    className={
                      row.error
                        ? css.failure
                        : warning
                          ? css.warning
                          : ready
                            ? css.ready
                            : undefined
                    }
                  >
                    {adapterLabel(row)}
                  </span>
                )}
              </div>
              {(row.installed || inherited) && (
                <span>
                  {inherited ? '全局宿主' : '宿主'} {versionText(row.installedVersion)}
                </span>
              )}
              {hasPlugin && <span>原生插件 {versionText(row.pluginVersion)}</span>}
              {row.receiptKit !== undefined && (
                <span>
                  {row.receiptKit
                    ? '内置回执组件已校验 · 任务绑定与回执共用内置 CLI ' +
                      versionText(row.localVersion)
                    : '未附回执组件 · 任务绑定使用全局 CLI · 仅静态查看'}
                </span>
              )}
              {global && source === 'online' && row.onlineVersion && (
                <span>在线版 {versionText(row.onlineVersion)} · 仅静态查看</span>
              )}
              {(row.installed || inherited) && row.receiptInstalled !== undefined && (
                <span>
                  {row.receiptInstalled
                    ? '已装回执组件匹配 · 加载待核实'
                    : row.previousReceiptInstalled !== undefined
                      ? row.previousReceiptInstalled
                        ? '已核实上一版安装文件 · 加载待核实'
                        : '上一版安装文件有变化 · 请先检查'
                      : row.installedVersion && row.installedVersion === row.onlineVersion
                        ? '已装旧版 · 仅静态查看'
                        : '已装回执组件未核实'}
                </span>
              )}
              {goal && <span>{goal}</span>}
            </div>
            <div className={css.actions}>
              {row.error || row.goal?.error || (row.installBlocked && !row.otherInstalled) ? (
                <button
                  type="button"
                  disabled={busy}
                  aria-label={'重试检查 ' + name}
                  onClick={() => retry(row.host)}
                >
                  <RefreshCw size={12} />
                  重试
                </button>
              ) : null}
              {inherited ? (
                <button
                  type="button"
                  disabled={busy}
                  onClick={showGlobal}
                  aria-label={'管理全局 ' + name}
                >
                  管理全局
                </button>
              ) : (
                !row.error && (
                  <button
                    type="button"
                    aria-label={action + ' ' + name + (plugin && row.installed ? ' 原生插件' : '')}
                    disabled={busy || row.installed === undefined || !!issue}
                    onClick={() => preview(change)}
                  >
                    {action}
                    {plugin && row.installed ? '插件' : global && '宿主'}
                  </button>
                )
              )}
              {global && (
                <button
                  type="button"
                  className={css.skills}
                  aria-label={'更新 ' + name + ' 全局 Skills'}
                  disabled={busy}
                  onClick={() => preview({ kind: 'skills', host: row.host })}
                >
                  更新 Skills
                </button>
              )}
              {row.installed && (
                <button
                  type="button"
                  className={css.remove}
                  aria-label={'卸载 ' + name}
                  disabled={busy}
                  onClick={() => preview({ ...row, kind: 'host' })}
                >
                  卸载
                </button>
              )}
            </div>
            {row.error && <small role="alert">{row.error}</small>}
            {row.goal?.error && <small role="alert">{row.goal.error}</small>}
            {issue && <small role="alert">{issue}</small>}
          </li>
        )
      })}
    </ul>
  )
}
