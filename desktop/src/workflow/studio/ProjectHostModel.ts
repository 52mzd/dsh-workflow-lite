import { hostTitles as titles, request, type HostStatus } from '../../panel/bridge'
import {
  diagnostic,
  failureResult,
  readStatus,
  versionText,
  type HostSource,
  type RecordActivity,
} from '../../panel/HostActivity'

export type Host = HostStatus['host']
export type Scope = 'project' | 'global'
export type { HostSource }
export type Platforms = Record<string, boolean>
export { titles }
const hosts = Object.keys(titles) as Host[]

export interface HostRow extends Pick<
  HostStatus,
  'onlineVersion' | 'receiptKit' | 'receiptInstalled' | 'previousReceiptInstalled'
> {
  host: Host
  dir: string
  installed?: boolean
  incomplete?: boolean
  error?: string
  otherInstalled?: boolean
  hookPlugin?: HostStatus['hookPlugin']
  localVersion?: string
  installedVersion?: string
  pluginVersion?: string
  goal?: HostStatus['goal']
  installBlocked?: string
}

export type HostSnapshot = Partial<Record<Host, HostStatus[]>>

export async function inspectHost(active: string, root: string, host: Host) {
  const q = new URLSearchParams({ host })
  if (root) {
    q.set('dir', root)
    q.set('pscope', '1')
  }
  const reply = await readStatus(request(active, '/specrune/hosts?' + q))
  if (reply.error || reply.ok === false)
    throw Error(reply.error || reply.err || '无法读取宿主状态。')
  return reply.hosts?.filter((item) => item.host === host) ?? []
}

function normalizeStatus(
  rows: HostStatus[],
  host: Host,
  dir: string,
  failure?: string,
): HostStatus {
  const scope = dir ? 'project' : 'global'
  const matching = rows.filter((s) => s.scope === scope && s.dir === dir && s.manageable === true)
  const row = matching.length === 1 ? matching[0] : undefined
  if (!row || typeof row.installed !== 'boolean')
    return {
      host,
      dir,
      scope,
      installed: false,
      manageable: false,
      error: failure || diagnostic(row?.error) || '无法确认宿主安装状态。',
    }
  return {
    ...row,
    error: row.error ? diagnostic(row.error) || '无法确认宿主安装状态。' : undefined,
    goal: row.goal?.error
      ? { ...row.goal, error: diagnostic(row.goal.error) || 'Goal 检查失败。' }
      : row.goal,
  }
}

function statusDescription(row: HostStatus) {
  if (row.error) return row.error
  const installed = row.installed ? '已安装 ' + versionText(row.installedVersion) : '未安装宿主'
  const plugin =
    row.hookPlugin && row.hookPlugin !== 'missing' && row.hookPlugin !== 'legacy'
      ? '原生插件 ' + versionText(row.pluginVersion)
      : undefined
  return [installed, plugin, row.incomplete && '配置不完整', row.goal?.error]
    .filter(Boolean)
    .join(' · ')
}

// A result belongs to one host in one workspace. A refresh supersedes earlier
// reads of that host only, including a read that started before a write.
export function createHostChecks(
  active: string,
  root: string,
  publish: (host: Host, rows?: HostStatus[]) => void,
  record: RecordActivity,
) {
  const pending = new Map<Host, symbol>()
  async function check(host: Host) {
    const ticket = Symbol(host)
    pending.set(host, ticket)
    publish(host)
    let rows: HostStatus[] = []
    let failure: string | undefined
    try {
      rows = await inspectHost(active, root, host)
    } catch (error) {
      failure = diagnostic(error) || '无法读取宿主状态。'
    }
    if (pending.get(host) !== ticket) return
    pending.delete(host)
    const statuses = (root ? [root, ''] : ['']).map((dir) =>
      normalizeStatus(rows, host, dir, failure),
    )
    publish(host, statuses)
    const detail = statuses
      .map((row) => (row.dir ? '项目' : '全局') + ' · ' + statusDescription(row))
      .join('\n')
    record({
      target: titles[host],
      action: '检查',
      source: 'local',
      result: statuses.some((s) => s.error || s.goal?.error) ? failureResult(detail) : '成功',
      detail,
    })
  }
  return {
    check,
    refresh: () => hosts.forEach((host) => void check(host)),
    stop: () => pending.clear(),
  }
}

export function bundledVersions(scope: Scope, snapshot: HostSnapshot) {
  const versions = new Map<string, string[]>()
  for (const host of hosts) {
    const target = snapshot[host]?.find((s) => s.scope === scope)
    if (!target?.localVersion) continue
    const version = versionText(target.localVersion)
    versions.set(version, [...(versions.get(version) ?? []), titles[host]])
  }
  if (!versions.size) return hosts.some((host) => !snapshot[host]) ? '读取中…' : '版本未知'
  if (versions.size === 1 && [...versions.values()][0].length === hosts.length)
    return [...versions.keys()][0]
  return [...versions].map(([version, names]) => names.join('、') + ' ' + version).join(' · ')
}

export function hostRows(scope: Scope, root: string, snapshot?: HostStatus[]): HostRow[] {
  const project = scope === 'project'
  if (project && !root) return []
  return hosts.map((host) => {
    const dir = project ? root : ''
    // No response yet. Never treat an absent row as an uninstalled host.
    if (!snapshot?.some((s) => s.host === host)) return { host, dir }
    // Retained Skills can keep a project directory alive after host removal.
    const find = (target: Scope) =>
      snapshot.find(
        (s) =>
          s.host === host &&
          s.scope === target &&
          s.dir === (target === 'project' ? root : '') &&
          (s.manageable || !!s.error),
      )
    const status = find(scope)
    if (status?.error || typeof status?.installed !== 'boolean')
      return { host, dir, error: status?.error || '无法确认宿主安装状态。' }
    // An installed project copy must remain removable even if the global
    // adapter is present or its status could not be determined.
    const other = root ? find(project ? 'global' : 'project') : undefined
    // The native plugin can outlive the global host manifest.
    const otherInstalled =
      !other?.error &&
      (!!other?.installed || (!!other?.hookPlugin && other.hookPlugin !== 'missing'))
    if (project && !status.installed) {
      if (other?.error || typeof other?.installed !== 'boolean')
        return { host, dir, error: other?.error || '无法确认全局宿主安装状态。' }
      if (otherInstalled)
        return {
          host,
          dir,
          otherInstalled: true,
          incomplete: !other.installed || other.incomplete,
          hookPlugin: other.hookPlugin,
          localVersion: status.localVersion,
          onlineVersion: other.onlineVersion,
          receiptKit: status.receiptKit,
          receiptInstalled: other.receiptInstalled,
          previousReceiptInstalled: other.previousReceiptInstalled,
          installedVersion: other.installedVersion,
          pluginVersion: other.pluginVersion,
          goal: other.goal,
        }
    }
    // Removing an existing copy must stay possible even when the other
    // scope is broken. Never add another set of Codex lifecycle hooks.
    let installBlocked: string | undefined
    if (host === 'codex' && root) {
      if (other?.error || typeof other?.installed !== 'boolean')
        installBlocked = project
          ? '无法确认全局 Hooks，请先在「全局」页重新检查。'
          : '无法确认当前项目的 Hooks，请先在「项目」页重新检查。'
      else if (otherInstalled)
        installBlocked = project
          ? 'Codex 已全局接入，请卸载项目副本，避免 Hooks 重复触发。'
          : '请先在「项目」页卸载 Codex 项目副本，避免 Hooks 重复触发。'
    }
    return {
      host,
      dir,
      installed: status.installed,
      incomplete: status.incomplete,
      otherInstalled,
      hookPlugin: status.hookPlugin,
      localVersion: status.localVersion,
      onlineVersion: status.onlineVersion,
      receiptKit: status.receiptKit,
      receiptInstalled: status.receiptInstalled,
      previousReceiptInstalled: status.previousReceiptInstalled,
      installedVersion: status.installedVersion,
      pluginVersion: status.pluginVersion,
      goal: status.goal,
      installBlocked,
    }
  })
}

type HostChange = HostRow & { kind: 'host'; update?: boolean; force?: boolean; source?: HostSource }
export type Change = { kind: 'skills'; host: Host } | HostChange

export function isRemoval(
  change: Change,
): change is HostChange & { installed: true; update?: false } {
  return change.kind === 'host' && !!change.installed && !change.update
}

export function installerVersion(change: HostChange) {
  return !change.dir && change.source === 'online' && !isRemoval(change)
    ? (change.onlineVersion ?? change.localVersion)
    : change.localVersion
}

export function receiptHint(change: HostChange) {
  if (
    change.receiptKit === false ||
    (change.onlineVersion && installerVersion(change) === change.onlineVersion)
  )
    return '该版本不支持工作流回执。可查看静态任务图，无法自动跟随。'
  if (!change.receiptKit) return '未核实此版本的回执能力。请先检查插件和 CLI 版本。'
  return '请重启客户端，核实插件加载和当前任务的活动回执。'
}

export function installIssue(change: HostChange) {
  if (isRemoval(change)) return
  if (change.installBlocked) return change.installBlocked
  if (change.receiptKit && !change.dir && change.source === 'online' && !change.onlineVersion)
    return '无法确认在线版本，请重新检查。'
  if (
    change.host !== 'codex' &&
    !change.dir &&
    change.source === 'online' &&
    change.onlineVersion &&
    change.installed &&
    change.installedVersion !== change.onlineVersion
  )
    return '在线版本与已装版本不一致，无法覆盖。请切回本地安装。'
}

export function actionLabel(change: Change) {
  if (change.kind === 'skills') return '更新'
  if (isRemoval(change)) return '卸载'
  if (!change.update) return '安装'
  if (change.host === 'codex' && !change.dir) {
    if (change.hookPlugin === 'legacy') return '迁移'
    if (change.hookPlugin === 'update') return '更新'
    if (change.hookPlugin !== 'ready') return '修复'
  }
  return change.incomplete ? '修复' : '更新'
}

function changePath(change: Change) {
  const { host } = change
  if (change.kind === 'skills')
    return '/specrune/skills?' + new URLSearchParams({ host, scope: 'global', verb: 'install' })

  const { dir, installed, force } = change
  const remove = isRemoval(change)
  if (installed === undefined || change.error || (dir && !installed && change.otherInstalled))
    throw Error('请先检查宿主状态。')
  if (change.update && !installed) throw Error('仅支持更新已安装的宿主。')
  const issue = installIssue(change)
  if (issue) throw Error(issue)
  const q = new URLSearchParams({ host, verb: remove ? 'uninstall' : 'install' })
  if (dir) {
    q.set('dir', dir)
    q.set('pscope', '1')
  }
  // Skills are shared across projects and remain in place on host removal.
  q.set('skills', remove ? 'none' : 'global')
  if (!remove && !dir) q.set('source', change.source ?? 'local')
  // A receipt kit may be newer than the published installer. Use the same
  // selection for preview and apply, leaving older transports unchanged.
  if (!remove && host !== 'codex' && (change.onlineVersion || change.receiptKit !== undefined)) {
    const version = installerVersion(change)
    if (!version) throw Error('无法确认安装器版本，请重新检查。')
    q.set('version', version)
  }
  if (force) q.set('force', '1')
  return '/specrune/host?' + q
}

async function post(active: string, path: string) {
  const reply = await request(active, path, 'POST')
  if (!reply.ok || reply.error) {
    const code =
      typeof reply.exitCode === 'number' && Number.isInteger(reply.exitCode) && reply.exitCode > 0
        ? '安装器退出码 ' + reply.exitCode
        : undefined
    throw Error(
      diagnostic([code, reply.error, reply.err, reply.out].filter(Boolean).join('\n')) ||
        '操作未完成。',
    )
  }
  return reply
}

// Only a successful preview can supply the exact request for confirmation.
export async function previewChange(active: string, selection: Change) {
  const change = Object.freeze<Change>(
    selection.kind === 'skills'
      ? { ...selection }
      : { ...selection, force: isRemoval(selection) && !!selection.force },
  )
  const path = changePath(change)
  const preview = await post(active, path + '&dry=1')
  // Only the confirmation view receives the file plan (bounded by the
  // installer collector). Keep its paths out of the shareable record.
  const output = diagnostic([preview.out, preview.err].filter(Boolean).join('\n'), 1024 * 1024)
  const detail = ['预览已生成，尚未应用变更。', diagnostic(preview.err)].filter(Boolean).join('\n')
  const apply = async () => {
    const { out, err } = await post(active, path)
    return diagnostic([err, out].filter(Boolean).join('\n'), 6400)
  }
  let result: Promise<string> | undefined
  return { change, output, detail, apply: () => (result ??= apply()) } as const
}
