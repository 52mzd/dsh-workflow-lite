import { expect, it } from 'vitest'
import {
  activityText,
  appendActivity,
  diagnostic,
  failureResult,
  versionText,
  type ActivityEntry,
} from './HostActivity'

it('keeps diagnostic codes and strips credentials, terminal escapes and user names before shortening', () => {
  const output = diagnostic(
    [
      '\x1b[31mERR_PNPM_NO_OFFLINE_TARBALL\x1b[0m /Users/example/config',
      'C:\\Users\\example\\.dsh\\profiles\\desktop',
      'Authorization: Bearer private-access',
      'Cookie: sid=private-cookie',
      'registry=https://example:private-url@registry.invalid/path?key=private-query',
      "https://name:one,part!$&'()*+;=private-tail@host.invalid/auth EACCES",
      '--password "private,quoted value"',
      '--password "first\\\"private,quoted value" EPIPE',
      'npm_config_//registry.invalid/:_authToken=private-token',
      '--api-key private-cli',
      '"client_secret": "private string with spaces"',
      'API_PASSWORD=private-password',
      'TOKEN=private-truncated' + 'a'.repeat(2500),
    ].join('\n'),
    500,
  )
  expect(output).toContain('ERR_PNPM_NO_OFFLINE_TARBALL')
  expect(output).toContain('EACCES')
  expect(output).toContain('EPIPE')
  expect(output).toContain('desktop')
  expect(output).not.toMatch(/private|example|registry.invalid\/path|\x1b/)
  expect(output.length).toBeLessThanOrEqual(501)
})

it('renders the same bounded session history for viewing and copying, newest first', () => {
  let entries: ActivityEntry[] = []
  for (let i = 0; i < 45; i++) {
    entries = appendActivity(
      entries,
      {
        action: '安装',
        source: 'online',
        target: 'OpenCode · 全局',
        result: '失败',
        detail: '第' + i + '次 /work/private-project ENOSPC\n' + 'x'.repeat(2100),
      },
      '/work/private-project',
    )
  }
  expect(entries).toHaveLength(40)
  const text = activityText(entries[0])
  expect(text).toMatch(/\d+:\d+:\d+ · OpenCode · 全局 · 在线 · 安装 · 失败\n第44次 当前项目 ENOSPC/)
  expect(text).not.toContain('private-project')
  expect(text).toMatch(/…$/)
  expect(entries[39].detail).toContain('第5次')
})

it('summarizes private file lists without hiding the following diagnostic or /hooks', () => {
  const paths = Array(36).fill(
    '  C:\\Users\\Private Name\\Tools\\Plugins\\Codex\\SpecRune\\SKILL.md',
  )
  const [entry] = appendActivity(
    [],
    {
      action: '预览',
      source: 'local',
      target: 'Codex',
      result: '失败',
      detail: [...paths, 'EACCES。请在 /hooks 中检查。', '/hooks/Private'].join('\n'),
    },
    '/',
  )
  expect(entry.detail).toBe('[已隐藏 36 个本地路径]\nEACCES。请在 /hooks 中检查。\n[本地路径]')
})

it.each(['操作已取消。', '已取消安装。', '已取消移除。'])(
  'recognizes a native cancellation (%s)',
  (message) => {
    expect(failureResult(message)).toBe('已取消')
  },
)

it.each(['timeout', 'timed out', 'deadline exceeded', '检查超时'])(
  'identifies timeout diagnostics (%s)',
  (message) => {
    expect(failureResult(message)).toBe('超时')
  },
)

it('never presents a range, path or package declaration as a version', () => {
  expect(versionText('0.14.0-goal.1')).toBe('0.14.0-goal.1')
  expect(versionText('1.2.3-0.01a+build.001')).toBe('1.2.3-0.01a+build.001')
  for (const version of [
    undefined,
    'link:workspace',
    'latest',
    '^0.17.0',
    'file:/private',
    '0.17.0 --token=secret',
    '1.2.3-..',
    '1.2.3-01',
    '1.2.3-rc.01',
    '1.2.3+build..1',
    '01.2.3',
    '1.02.3',
    '1.2.03',
  ]) {
    expect(versionText(version)).toBe('版本未知')
  }
})
