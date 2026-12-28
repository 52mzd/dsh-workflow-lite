import { expect, it, vi } from 'vitest'
import { createHash } from 'node:crypto'
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { hostArchives, receiptArchives } from './go-hosts.mjs'

const readLock = () =>
  JSON.parse(
    readFileSync(new URL('../../native/internal/hostkit/packages.json', import.meta.url), 'utf8'),
  )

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
  const { receipts } = readLock()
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

it('selects a complete release for each target and never skips a partial default cache', async () => {
  const root = mkdtempSync(join(tmpdir(), 'offline-hosts-'))
  const script = join(root, 'desktop/scripts/go-hosts.mjs')
  const lock = join(root, 'native/internal/hostkit/packages.json')
  const fixture = readLock()
  const { receipts } = fixture
  const cache = join(root, 'native/.nsgo/hosts', receipts.version)
  const file = (name) => join(cache, name + '-' + receipts.version + '.tgz')
  vi.stubEnv('WL_SPECRUNE_RECEIPT_PACKAGES', undefined)
  try {
    // Use the real package selection and digest verification without requiring
    // a private release on CI or exposing an override in the build script.
    expect(Object.keys(receipts.packages)).toHaveLength(11)
    for (const name of Object.keys(receipts.packages)) {
      expect(receipts.packages[name]).toMatch(/^sha512-[A-Za-z0-9+/]{86}==$/)
      receipts.packages[name] = 'sha512-' + createHash('sha512').update(name).digest('base64')
    }
    mkdirSync(dirname(script), { recursive: true })
    mkdirSync(dirname(lock), { recursive: true })
    copyFileSync(new URL('./go-hosts.mjs', import.meta.url), script)
    writeFileSync(lock, JSON.stringify(fixture))
    const { receiptArchives: select } = await import(pathToFileURL(script).href)
    expect(select('macos_x64')).toBeUndefined()
    mkdirSync(cache, { recursive: true })
    expect(() => select('macos_x64')).toThrow(/缺少/)
    for (const name of Object.keys(receipts.packages)) writeFileSync(file(name), name)
    for (const arch of ['arm64', 'x64']) {
      for (const system of ['windows', 'linux', 'macos']) {
        const target = (system === 'macos' ? 'darwin' : system) + '-' + arch
        const names = ['specrune-pi', 'specrune-opencode', 'specrune-' + target]
        if (system !== 'windows') names.push('specrune', 'specrune-codex', 'specrune-dsh-host')
        expect([...select(system + '_' + arch).keys()].sort()).toEqual(names.sort())
      }
    }
    writeFileSync(file('specrune-linux-x64'), 'specrune-linux-arm64')
    expect(() => select('linux_x64')).toThrow(/校验失败.*specrune-linux-x64/)
    rmSync(file('specrune-dsh-host'))
    expect(() => select('macos_arm64')).toThrow(/缺少.*specrune-dsh-host/)
    expect(select('windows_arm64').size).toBe(3)
  } finally {
    vi.unstubAllEnvs()
    rmSync(root, { recursive: true, force: true })
  }
})
