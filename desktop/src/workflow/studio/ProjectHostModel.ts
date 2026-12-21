import { request, type HostStatus } from '../../panel/bridge'

export type Host = HostStatus['host']
export type Scope = 'project' | 'global'
export type Platforms = Record<string, boolean>
export const titles = { codex: 'Codex', claude: 'Claude Code', opencode: 'OpenCode', pi: 'Pi' }
const hosts = Object.keys(titles) as Host[]

export interface HostRow {
  host: Host
  dir: string
  installed?: boolean
  incomplete?: boolean
  error?: string
  otherInstalled?: boolean
  hookPlugin?: HostStatus['hookPlugin']
  installBlocked?: string
}

export async function inspectHosts(active: string, root: string) {
  const q = new URLSearchParams(root ? { dir: root, pscope: '1' } : undefined)
  q.set('codex', '1')
  const status = await request(active, '/specrune/hosts?' + q)
  if (!status.hosts?.length) throw Error(status.error || '未读取到宿主列表。')
  return status.hosts
}

export function hostRows(scope: Scope, root: string, snapshot?: HostStatus[]): HostRow[] {
  const project = scope === 'project'
  if (project && !root) return []
  return hosts.map((host) => {
    const dir = project ? root : ''
    if (!snapshot) return { host, dir }
    // Retained Skills can keep a project directory alive after host removal.
    const find = (target: Scope) =>
      snapshot.find(
        (s) =>
          s.host === host &&
          s.scope === target &&
          s.dir === (target === 'project' ? root : '') &&
          s.manageable,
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
        }
    }
    // Removing an existing copy must stay possible even when the other
    // scope is broken. Never add another set of Codex lifecycle hooks.
    let installBlocked: string | undefined
    if (host === 'codex' && !project && root) {
      if (other?.error || typeof other?.installed !== 'boolean')
        installBlocked = '无法确认当前项目的 Hooks，请先在「项目」页重新检查。'
      else if (other.installed)
        installBlocked = '请先在「项目」页卸载 Codex 项目副本，避免 Hooks 重复触发。'
    }
    return {
      host,
      dir,
      installed: status.installed,
      incomplete: status.incomplete,
      otherInstalled,
      hookPlugin: status.hookPlugin,
      installBlocked,
    }
  })
}

type HostChange = HostRow & { kind: 'host'; update?: boolean; force?: boolean }
export type Change = { kind: 'skills'; host: Host } | HostChange

export function isRemoval(
  change: Change,
): change is HostChange & { installed: true; update?: false } {
  return change.kind === 'host' && !!change.installed && !change.update
}

function changePath(change: Change) {
  const { host } = change
  if (change.kind === 'skills')
    return '/specrune/skills?' + new URLSearchParams({ host, scope: 'global', verb: 'install' })

  const { dir, installed, force } = change
  const remove = isRemoval(change)
  if (installed === undefined || change.error || (dir && !installed && change.otherInstalled))
    throw Error('请先检查宿主状态。')
  if (change.update && (dir || host !== 'codex' || !installed))
    throw Error('仅支持更新已安装的 Codex 全局宿主。')
  if (!remove && change.installBlocked) throw Error(change.installBlocked)
  const q = new URLSearchParams({ host, verb: remove ? 'uninstall' : 'install' })
  if (dir) {
    q.set('dir', dir)
    q.set('pscope', '1')
  }
  // Skills are shared across projects and remain in place on host removal.
  q.set('skills', remove ? 'none' : 'global')
  if (force) q.set('force', '1')
  return '/specrune/host?' + q
}

async function post(active: string, path: string) {
  const reply = await request(active, path, 'POST')
  const output = [reply.out, reply.err].filter(Boolean).join('\n').trim()
  if (!reply.ok || reply.error)
    throw Error([reply.error, output].filter(Boolean).join('\n') || '操作未完成。')
  return output
}

// Only a successful preview can supply the exact request for confirmation.
export async function previewChange(active: string, selection: Change) {
  const change = Object.freeze<Change>(
    selection.kind === 'skills'
      ? { ...selection }
      : { ...selection, force: isRemoval(selection) && !!selection.force },
  )
  const path = changePath(change)
  const output = await post(active, path + '&dry=1')
  let result: Promise<string> | undefined
  return { change, output, apply: () => (result ??= post(active, path)) } as const
}
