import { diagnostic, versionText, type Activity, type HostSource as Source } from './HostActivity'

export interface DshPluginStatus {
  profile: string
  directory: string
  initialized: boolean
  available: boolean
  declared: boolean
  selected: boolean
  desktop: boolean
  revision?: string
  bridgeOnly?: boolean
  clientMismatch?: boolean
  bridgeUnverified?: boolean
  managementError?: string
  panelDeclared?: boolean
  pairedPanel?: boolean
  residual?: boolean
  legacy?: boolean
  legacyRevision?: string
  legacyEntries?: number
  legacyHostLink?: boolean
  legacyPanelLink?: boolean
  legacyLauncherLink?: boolean
  legacyHostRegistration?: boolean
  legacyPanelRegistration?: boolean
  legacyBundle?: boolean
  installedVersion?: string
  panelVersion?: string
  localVersion?: string
  unavailableReason?: string
  output?: string
}

const revisionPattern = /^[a-f0-9]{64}$/
const desktopReminder = '操作前请完全退出 DeepSeek Harness Desktop。'
const initializeDesktop =
  '请先打开一次 DeepSeek Harness Desktop，完成初始化后完全退出，再重新检查。'
export const profiles = { web: 'Web', tui: '终端', desktop: '桌面版' } as const

export function normalizeProfile(name: string) {
  return name.toLowerCase() === 'desktop' ? 'desktop' : name
}

function isDesktop(status: DshPluginStatus) {
  return status.desktop || normalizeProfile(status.profile) === 'desktop'
}

// A legacy preview authorizes just the listed cleanup, never a normal removal.
function managementIssue(status: DshPluginStatus) {
  if (status.managementError)
    return diagnostic(status.managementError) || '无法确认插件归属，请重新检查。'
  if (status.legacy)
    return revisionPattern.test(status.legacyRevision ?? '') ? '' : '无法核实旧版配置，请重新检查。'
  if (status.pairedPanel) return '请重新检查旧版宿主和配套面板的卸载范围。'
  if (!revisionPattern.test(status.revision ?? '')) return '无法确认当前配置，请重新检查。'
  if (!status.declared && versionText(status.localVersion) === '版本未知')
    return '无法确认宿主桥版本，请重新检查。'
  return ''
}

export function canManageDsh(status: DshPluginStatus, name: string) {
  if (normalizeProfile(status.profile) !== normalizeProfile(name) || managementIssue(status))
    return false
  // The verified local cleanup works even if the DSH launcher is missing.
  return !!status.legacy || (status.available && (!isDesktop(status) || status.initialized))
}

export function dshAction(status?: DshPluginStatus) {
  if (status?.legacy) return '卸载旧版'
  return status?.declared ? '卸载' : '安装'
}

function legacyTargets(status: DshPluginStatus) {
  const links = [
    status.legacyHostLink && '宿主',
    status.legacyPanelLink && '面板',
    status.legacyLauncherLink && 'specrune-dsh 命令',
  ]
  const registrations = [
    status.legacyHostRegistration && '宿主',
    status.legacyPanelRegistration && '面板',
    status.legacyBundle && '组合包',
  ]
  return [
    status.legacyEntries && `旧版注入配置 · ${status.legacyEntries} 项`,
    links.some(Boolean) && '移除链接 · ' + links.filter(Boolean).join('、'),
    registrations.some(Boolean) && '移除登记 · ' + registrations.filter(Boolean).join('、'),
  ]
    .filter(Boolean)
    .join('\n')
}

export function dshPluginPlan(status: DshPluginStatus, source: Source) {
  const profile = normalizeProfile(status.profile)
  const reminder = isDesktop(status) ? desktopReminder : ''
  if (status.legacy) {
    return {
      args: { profile, install: false, legacyRevision: status.legacyRevision },
      message:
        reminder +
        '将先备份当前配置，再移除已核实的旧版 SpecRune 项。其他插件、模型设置和共享文件保留。' +
        (status.panelDeclared && !status.legacyPanelRegistration ? '保留已登记的面板。' : '') +
        (status.declared && !status.legacyHostRegistration
          ? '保留已登记的宿主。'
          : '卸载后可在这里重新安装。'),
      detail: legacyTargets(status),
    }
  }
  const install = !status.declared
  const args = {
    profile,
    install,
    revision: status.revision,
    ...(install && { source, version: status.localVersion }),
  }
  const expected = { version: status.localVersion, panel: !!status.panelDeclared }
  const preserve = status.panelDeclared ? '保留独立安装的面板。' : ''
  const command = `dsh plugin --profile ${profile}`
  if (!install) {
    return {
      args,
      expected,
      message:
        reminder +
        'DSH 将移除此配置的 SpecRune 宿主桥。重启后，该配置将失去角色工具和上下文注入。' +
        preserve,
      detail: `${command} remove specrune-dsh-host`,
    }
  }
  const origin = source === 'local' ? '将校验应用内置的' : '将从 GitHub 在线下载并校验'
  return {
    args,
    expected,
    message:
      reminder +
      `${origin}宿主桥 ${versionText(status.localVersion)}。仅启用宿主桥和 implement、check、research 三个子代理工具。${preserve}` +
      '插件可在本机运行代码，重启 DSH 后生效。',
    detail: `${command} add --offline --ignore-scripts link:.`,
  }
}

export function hasDshLoadingIssue(status: DshPluginStatus) {
  return status.clientMismatch || status.bridgeUnverified
}

export function dshStatusLabel(status: DshPluginStatus) {
  if (managementIssue(status)) return '需核对配置'
  if (status.legacy) return '检测到旧版'
  if (status.clientMismatch) return '宿主桥与客户端不匹配'
  if (status.bridgeUnverified) return '宿主桥 · 未确认加载'
  if (status.residual) return '检测到残留链接'
  if (!status.initialized) return '未初始化'
  if (!status.declared) return status.selected ? '缺少依赖' : '未安装'
  const selected = status.selected ? '已选用' : '未选用'
  return status.bridgeOnly ? '宿主桥 · ' + selected : '已登记 · ' + selected
}

export function dshGuidance(status: DshPluginStatus) {
  const desktop = isDesktop(status)
  const issue = managementIssue(status)
  if (issue) return issue
  if (status.legacy) return '请先卸载旧版。确认前可查看移除范围，卸载时会自动备份。'
  const reason = diagnostic(status.unavailableReason)
  if (desktop && !status.initialized) return [reason, initializeDesktop].filter(Boolean).join(' ')
  if (!status.available)
    return (
      reason ||
      (desktop
        ? '未找到桌面版专用客户端，请安装或更新 DeepSeek Harness Desktop 后重新检查。'
        : '未找到 dsh，请在客户端设置中选择可执行文件。')
    )
  const reminder = desktop ? desktopReminder : ''
  if (status.clientMismatch)
    return reminder + '请切换到与已装宿主桥匹配的 DSH 客户端，或先卸载宿主桥再重新安装。'
  if (status.bridgeUnverified)
    return reminder + '请核对当前 DSH 客户端的来源和全局同名插件，再重新检查宿主桥。'
  if (status.residual) {
    const next = status.declared
      ? '宿主已登记，本应用的面板链接尚未登记。请在 DSH 插件页核对面板配置。'
      : '已核实残留链接来自本应用，点击「安装」即可重新登记。'
    return reminder + next
  }
  if (status.declared && !status.selected) return reminder + '请到 DSH 的插件页启用 SpecRune。'
  if (status.declared && status.bridgeOnly)
    return reminder + '重启 DSH 后，宿主桥和三个子代理工具生效。'
  if (!status.declared)
    return reminder + '仅安装宿主桥和三个子代理工具。可在 SpecRune 应用中查看任务进度。'
  return reminder || '仅管理选定的 DSH 配置。桌面工作流可独立运行。'
}

export function installedVersions(info: DshPluginStatus) {
  return [
    (info.declared || info.legacyHostLink) && '宿主 ' + versionText(info.installedVersion),
    (info.panelDeclared || info.legacyPanelLink) && '面板 ' + versionText(info.panelVersion),
  ]
    .filter(Boolean)
    .join(' · ')
}

export function dshCheckResult(
  info: DshPluginStatus,
  profile: string,
): Pick<Activity, 'result' | 'detail'> {
  const available = canManageDsh(info, profile) && !hasDshLoadingIssue(info)
  const guidance = !available || info.residual ? dshGuidance(info) : ''
  return {
    result: available ? '成功' : '不可用',
    detail: [dshStatusLabel(info), installedVersions(info), guidance].filter(Boolean).join(' · '),
  }
}

export function dshResult(after: DshPluginStatus, plan: ReturnType<typeof dshPluginPlan>) {
  const { args, expected } = plan
  const legacy = !expected
  const profile = normalizeProfile(after.profile)
  if (profile !== args.profile || after.legacy || (!legacy && after.declared !== args.install))
    throw Error('DSH 配置未按预期更新，请核对插件状态。')
  if (legacy) {
    const next =
      !after.declared && !after.residual && canManageDsh(after, profile)
        ? '点击「安装」即可重新安装。'
        : dshGuidance(after)
    return [diagnostic(after.output) || '旧版已卸载。', next].join(' ')
  }
  const issue = managementIssue(after)
  if (issue) throw Error(issue)
  if (!!after.panelDeclared !== expected.panel) throw Error('面板依赖已变化，请在 DSH 中核对配置。')
  if (!args.install && after.selected) throw Error('DSH 仍选用了已卸载的宿主桥，请重新检查。')
  if (
    args.install &&
    (!after.initialized ||
      !after.bridgeOnly ||
      hasDshLoadingIssue(after) ||
      !after.selected ||
      after.localVersion !== expected.version ||
      after.installedVersion !== expected.version)
  )
    throw Error('未能确认已选用预览中的宿主桥，请重新检查。')
  return after.residual ? dshGuidance(after) : '配置已更新，请重启对应的 DSH 客户端。'
}
