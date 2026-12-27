import { expect, it } from 'vitest'
import {
  canManageDsh,
  dshAction,
  dshCheckResult,
  dshGuidance,
  dshPluginPlan,
  dshResult,
  dshStatusLabel,
  installedVersions,
  normalizeProfile,
} from './DshPluginModel'

const revision = 'a'.repeat(64)
const localVersion = '0.18.0+bridge.82828ce1.1'
const profile = {
  revision,
  localVersion,
  profile: '开发',
  directory: '/home/用户/DSH 配置/开发',
  initialized: false,
  available: true,
  declared: false,
  selected: false,
  desktop: false,
}

it.each(['local', 'online'] as const)('binds the DSH install confirmation to %s', (source) => {
  const plan = dshPluginPlan(profile, source)
  expect(plan.args).toEqual({
    profile: '开发',
    install: true,
    source,
    version: localVersion,
    revision,
  })
  expect(plan.message).toContain(source === 'local' ? '内置' : 'GitHub')
  expect(plan.message).toContain('校验')
  expect(plan.message).toContain(localVersion)
  expect(plan.message).toContain('宿主桥')
  expect(plan.message).toContain('implement、check、research')
  expect(plan.detail).toBe('dsh plugin --profile 开发 add --offline --ignore-scripts link:.')
  expect(plan.detail).not.toContain('panel')
})

const installed = {
  ...profile,
  revision: 'b'.repeat(64),
  initialized: true,
  declared: true,
  selected: true,
  bridgeOnly: true,
  installedVersion: localVersion,
}

it('preserves an independent panel both ways and never downloads to uninstall', () => {
  const independent = { ...profile, initialized: true, panelDeclared: true }
  const install = dshPluginPlan(independent, 'local')
  expect(install.message).toContain('保留独立安装的面板')
  expect(install.detail).not.toContain('panel')
  const ready = { ...installed, panelDeclared: true }
  expect(dshResult(ready, install)).toContain('重启')
  const remove = dshPluginPlan(ready, 'online')
  expect(remove.args).toEqual({ profile: '开发', install: false, revision: ready.revision })
  expect(remove.detail).toBe('dsh plugin --profile 开发 remove specrune-dsh-host')
  expect(remove.message).toContain('保留独立安装的面板')
  expect(remove.message).not.toContain('下载')
  expect(dshResult(independent, remove)).toContain('重启')
  expect(() => dshResult(profile, remove)).toThrow()
  expect(() => dshResult({ ...independent, selected: true }, remove)).toThrow()
  expect(() => dshResult(installed, install)).toThrow()
})

it.each(['local', 'online'] as const)('checks the result against the %s preview', (source) => {
  const plan = dshPluginPlan(profile, source)
  expect(dshResult(installed, plan)).toContain('重启')
  expect(dshStatusLabel(installed, source)).toContain('已选用')
  expect(dshStatusLabel(installed, source)).not.toMatch(/已加载|运行中/)
  expect(dshGuidance(installed, source)).toContain('重启')
  for (const invalid of [
    { selected: false },
    { initialized: false },
    { localVersion: '9.9.9' },
    { bridgeOnly: false },
    { installedVersion: undefined },
    { localVersion: '9.9.9', installedVersion: '9.9.9' },
    { profile: 'another' },
    { panelDeclared: true },
    { managementError: '安装后链接发生变化' },
  ]) {
    expect(() => dshResult({ ...installed, ...invalid }, plan)).toThrow()
  }
})

it('blocks stale, ambiguous and unverified previews with a safe explanation', () => {
  for (const invalid of [
    { revision: undefined },
    { revision: 'x'.repeat(64) },
    { revision: 'a'.repeat(63) },
    { pairedPanel: true },
    { localVersion: undefined },
    { localVersion: 'latest' },
  ]) {
    const broken = { ...profile, ...invalid }
    expect(canManageDsh(broken, profile.profile, 'local')).toBe(false)
    expect(dshGuidance(broken, 'local')).toContain('重新检查')
  }
  const conflict = { ...installed, managementError: '请核对链接。 TOKEN=private-value' }
  expect(canManageDsh(conflict, conflict.profile, 'online')).toBe(false)
  expect(dshStatusLabel(conflict, 'local')).not.toContain('已选用')
  expect(dshGuidance(conflict, 'online')).toContain('请核对链接')
  expect(dshGuidance(conflict, 'online')).not.toContain('private-value')
})

it('keeps the legacy desktop command and argument shape when no source is supplied', () => {
  const original = { ...profile, revision: undefined, localVersion: undefined }
  expect(canManageDsh(original, original.profile)).toBe(true)
  const plan = dshPluginPlan(original)
  expect(plan.args).toEqual({ profile: '开发', install: true })
  expect(plan.message).toContain('联网下载')
  expect(plan.detail).toBe('dsh plugin --profile 开发 add specrune-dsh-host')
  expect(dshResult({ ...original, declared: true, selected: true }, plan)).toContain('重启')
  const remove = dshPluginPlan({ ...original, declared: true })
  expect(remove.args).toEqual({ profile: '开发', install: false })
  expect(remove.message).toContain('任务面板')
})

const desktop = { ...profile, profile: 'desktop', desktop: true }

it.each(['desktop', 'Desktop', 'DESKTOP'] as const)(
  'normalizes the desktop profile and respects its client and initialization (%s)',
  (name) => {
    expect(normalizeProfile(name)).toBe('desktop')
    expect(normalizeProfile('Custom')).toBe('Custom')
    expect(canManageDsh(desktop, name, 'local')).toBe(false)
    expect(dshGuidance(desktop, 'online')).toContain('打开一次 DeepSeek Harness Desktop')
    const ready = { ...desktop, initialized: true }
    expect(canManageDsh(ready, name)).toBe(false)
    expect(canManageDsh(ready, name, 'online')).toBe(true)
    expect(canManageDsh(ready, 'web', 'online')).toBe(false)
    expect(canManageDsh({ ...ready, available: false }, name, 'online')).toBe(false)
    const install = dshPluginPlan({ ...ready, profile: name }, 'local')
    expect(install.args).toEqual({
      profile: 'desktop',
      install: true,
      source: 'local',
      version: localVersion,
      revision,
    })
    expect(install.message).toContain('完全退出 DeepSeek Harness Desktop')
    const removal = dshPluginPlan({ ...ready, declared: true, profile: name }, 'online')
    expect(removal.args).toEqual({ profile: 'desktop', install: false, revision })
    expect(removal.message).toContain('完全退出 DeepSeek Harness Desktop')
    expect(removal.message).not.toContain('下载')
  },
)

it('preserves native diagnostics and keeps the legacy desktop profile read-only', () => {
  const unavailable = {
    ...desktop,
    initialized: true,
    available: false,
    unavailableReason: '请更新桌面版专用客户端。 TOKEN=private-value',
  }
  expect(dshGuidance(unavailable, 'local')).toContain('请更新桌面版专用客户端')
  expect(dshGuidance(unavailable, 'local')).not.toContain('private-value')
  expect(dshGuidance(unavailable)).toContain('插件页管理')
  expect(canManageDsh(profile, profile.profile, 'local')).toBe(true)
  expect(canManageDsh(profile, profile.profile)).toBe(true)
})

const legacy = {
  ...desktop,
  initialized: true,
  legacy: true,
  legacyRevision: 'c'.repeat(64),
  legacyEntries: 5,
  legacyHostLink: true,
  legacyPanelLink: true,
  legacyLauncherLink: true,
  installedVersion: '0.9.4',
  panelVersion: '0.1.1',
}

it.each(['local', 'online'] as const)(
  'offers direct registration only for verified app links in %s mode',
  (source) => {
    const empty = { ...profile, profile: 'web', initialized: true }
    const residual = { ...empty, residual: true }
    expect(dshStatusLabel(empty, source)).toBe('未安装')
    expect(dshStatusLabel(residual, source)).toContain('残留链接')
    expect(dshGuidance(residual, source)).toContain('点击「安装」即可重新登记')
    expect(dshAction(residual, source)).toBe('安装')
    expect(dshPluginPlan(residual, source).args).toEqual({
      profile: 'web',
      install: true,
      source,
      revision,
      version: localVersion,
    })
    expect(dshCheckResult(empty, 'web', source)).toEqual({ result: '成功', detail: '未安装' })
    const check = dshCheckResult(residual, 'web', source)
    expect(check.result).toBe('成功')
    expect(check.detail).toContain('残留链接')
    expect(check.detail).toContain('点击「安装」即可重新登记')
    expect(check.detail).not.toContain(residual.directory)
    const mixed = { ...legacy, residual: true }
    expect(dshStatusLabel(mixed, source)).toBe('检测到旧版')
    expect(dshAction(mixed, source)).toBe('卸载旧版')
    expect(dshGuidance(mixed, source)).toContain('先卸载旧版')
  },
)

it('preserves desktop prerequisites and existing registrations with residual links', () => {
  const residual = { ...desktop, initialized: true, residual: true }
  expect(dshGuidance(residual, 'local')).toContain('完全退出')
  const unavailable = { ...residual, available: false, unavailableReason: '请更新。TOKEN=private' }
  const check = dshCheckResult(unavailable, 'desktop', 'local')
  expect(check.result).toBe('不可用')
  expect(check.detail).toContain('请更新')
  expect(check.detail).not.toMatch(/private|点击「安装」/)
  const registered = { ...residual, declared: true }
  expect(dshAction(registered, 'local')).toBe('卸载')
  expect(dshGuidance(registered, 'local')).toContain('面板链接尚未登记')
  expect(dshGuidance(registered, 'local')).not.toContain('点击「安装」')
})

it('reports the next step immediately when removal leaves verified app links', () => {
  const residual = { ...desktop, initialized: true, residual: true }
  const current = { ...desktop, initialized: true, declared: true }
  const removed = dshResult(residual, dshPluginPlan(current, 'local'))
  expect(removed).toContain('点击「安装」即可重新登记')
  const after = { ...residual, output: '备份保存在 .specrune-backup-481。' }
  const cleaned = dshResult(after, dshPluginPlan(legacy, 'local'))
  expect(cleaned).toContain('.specrune-backup-481')
  expect(cleaned).toContain('点击「安装」即可重新登记')
})

it.each(['local', 'online'] as const)(
  'requires a separate local removal even in %s mode',
  (source) => {
    expect(dshStatusLabel(legacy, source)).toBe('检测到旧版')
    expect(dshAction(legacy, source)).toBe('卸载旧版')
    expect(installedVersions(legacy)).toBe('宿主 0.9.4 · 面板 0.1.1')
    expect(dshGuidance(legacy, source)).toContain('先卸载旧版')
    expect(dshGuidance(legacy, source)).not.toContain('启用')
    const plan = dshPluginPlan(legacy, source)
    expect(plan.args).toEqual({
      profile: 'desktop',
      install: false,
      legacyRevision: 'c'.repeat(64),
    })
    expect(plan.detail).toContain('5 项')
    expect(plan.detail).toContain('移除链接 · 宿主、面板、specrune-dsh 命令')
    expect(plan.detail).not.toContain('登记')
    expect(plan.message).toContain('先备份')
    expect(plan.message).toContain('完全退出')
    expect(plan.message).not.toMatch(/下载|pnpm/)
    const after = { ...desktop, initialized: true, output: '备份保存在 .specrune-backup-481。' }
    const result = dshResult(after, plan)
    expect(result).toContain('.specrune-backup-481')
    expect(result).toContain('点击「安装」')
    expect(dshAction(after, source)).toBe('安装')
    expect(dshPluginPlan(after, source).args).toEqual({
      profile: 'desktop',
      install: true,
      source,
      version: localVersion,
      revision,
    })
  },
)

it('can clean a verified local remnant independently of DSH and cannot reuse a stale profile', () => {
  const offline = { ...legacy, available: false, initialized: false }
  expect(canManageDsh(offline, 'desktop', 'local')).toBe(true)
  expect(canManageDsh(offline, 'tui', 'local')).toBe(false)
  expect(canManageDsh(offline, 'desktop')).toBe(false)
  const missing = { ...legacy, legacyRevision: '' }
  expect(canManageDsh({ ...legacy, legacyRevision: 'invalid' }, 'desktop', 'online')).toBe(false)
  expect(canManageDsh(missing, 'desktop', 'local')).toBe(false)
  expect(dshGuidance(missing, 'local')).toContain('重新检查')
  const plan = dshPluginPlan(offline, 'local')
  expect(dshResult({ ...desktop, available: false }, plan)).toContain('请先打开一次')
  expect(() => dshResult(offline, plan)).toThrow('未按预期更新')
  expect(() => dshResult(profile, plan)).toThrow('未按预期更新')
})

it('distinguishes old registrations from a current host and independent panel', () => {
  const both = {
    ...legacy,
    pairedPanel: true,
    declared: true,
    panelDeclared: true,
    selected: true,
    legacyHostRegistration: true,
    legacyPanelRegistration: true,
    legacyBundle: true,
  }
  expect(canManageDsh(both, both.profile, 'online')).toBe(true)
  const remove = dshPluginPlan(both, 'local')
  expect(remove.args).toEqual({
    profile: 'desktop',
    install: false,
    legacyRevision: both.legacyRevision,
  })
  expect(remove.detail).toContain('移除登记 · 宿主、面板、组合包')
  expect(remove.message).not.toContain('保留已登记')
  const mixed = {
    ...desktop,
    initialized: true,
    declared: true,
    panelDeclared: true,
    selected: true,
  }
  const partial = dshPluginPlan(
    { ...mixed, legacy: true, legacyEntries: 5, legacyRevision: 'd'.repeat(64) },
    'local',
  )
  expect(partial.detail).toBe('旧版注入配置 · 5 项')
  expect(partial.message).toContain('保留已登记的面板')
  expect(partial.message).toContain('保留已登记的宿主')
  expect(dshResult(mixed, partial)).not.toContain('点击「安装」')
  expect(dshAction(mixed, 'local')).toBe('卸载')
  expect(() => dshResult(mixed, dshPluginPlan(mixed, 'local'))).toThrow('未按预期更新')
})

it.each(['local', 'online'] as const)(
  'keeps removal available for a verified bridge after changing DSH clients in %s mode',
  (source) => {
    const changed = {
      ...installed,
      clientMismatch: true,
      localVersion: '0.18.0+bridge.948a38e0',
      panelDeclared: true,
    }
    expect(dshStatusLabel(changed, source)).toContain('客户端不匹配')
    expect(dshGuidance(changed, source)).toMatch(/切换.*客户端.*卸载.*重新安装/)
    expect(dshGuidance(changed, source)).not.toContain('重启')
    const check = dshCheckResult(changed, changed.profile, source)
    expect(check.result).toBe('不可用')
    expect(check.detail).toContain('客户端不匹配')
    expect(check.detail).toContain('卸载')
    expect(canManageDsh(changed, changed.profile, source)).toBe(true)
    expect(dshAction(changed, source)).toBe('卸载')
    const removal = dshPluginPlan(changed, source)
    expect(removal.args).toEqual({
      profile: changed.profile,
      install: false,
      revision: changed.revision,
    })
    expect(removal.message).toContain('保留独立安装的面板')
    const plan = dshPluginPlan(profile, source)
    expect(() => dshResult({ ...installed, clientMismatch: true }, plan)).toThrow()
  },
)

it.each(['local', 'online'] as const)(
  'warns about unverified DSH loading without blocking removal in %s mode',
  (source) => {
    const unverified = { ...installed, bridgeUnverified: true }
    expect(dshStatusLabel(unverified, source)).toContain('未确认加载')
    const hint = dshGuidance(unverified, source)
    expect(hint).toMatch(/客户端.*全局同名插件/)
    expect(hint).not.toMatch(/重启|重新安装/)
    const result = dshCheckResult(unverified, unverified.profile, source)
    expect(result.result).toBe('不可用')
    expect(result.detail).toContain('全局同名插件')
    expect(canManageDsh(unverified, unverified.profile, source)).toBe(true)
    expect(dshAction(unverified, source)).toBe('卸载')
    expect(dshPluginPlan(unverified, source).args.install).toBe(false)
    expect(() => dshResult(unverified, dshPluginPlan(profile, source))).toThrow()
  },
)
