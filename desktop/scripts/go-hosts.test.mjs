import { expect, it } from 'vitest'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { hostArchives, receiptArchives } from './go-hosts.mjs'

it.each(['x64', 'arm64'])('ships only supported host installers for %s', (arch) => {
  for (const [target, platform] of [
    ['windows', 'windows'],
    ['macos', 'darwin'],
    ['linux', 'linux'],
  ]) {
    expect(hostArchives(target + '_' + arch).sort()).toEqual(
      [
        'pnpm',
        'specrune-codex',
        'specrune-dsh-host',
        'specrune-dsh-host-compat',
        'specrune-opencode',
        'specrune-pi',
        'specrune-' + platform + '-' + arch,
      ].sort(),
    )
  }
})

it('requires a complete verified offline release for an explicitly selected directory', () => {
  const dir = mkdtempSync(join(tmpdir(), 'receipt-archives-'))
  const { receipts } = JSON.parse(
    readFileSync(new URL('../../native/internal/hostkit/packages.json', import.meta.url), 'utf8'),
  )
  try {
    const pi = join(dir, 'specrune-pi-' + receipts.version + '.tgz')
    expect(() => receiptArchives('linux_arm64', '')).toThrow(/目录/)
    expect(() => receiptArchives('linux_arm64', join(dir, 'missing'))).toThrow(/目录/)
    expect(() => receiptArchives('linux_arm64', dir)).toThrow(/缺少.*specrune-pi/)
    writeFileSync(pi, 'corrupt')
    expect(() => receiptArchives('linux_arm64', dir)).toThrow(/校验失败.*specrune-pi/)
    rmSync(pi)
    mkdirSync(pi)
    expect(() => receiptArchives('linux_arm64', dir)).toThrow(/缺少.*specrune-pi/)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})
