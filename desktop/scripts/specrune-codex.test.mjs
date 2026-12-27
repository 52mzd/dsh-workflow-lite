import { execFileSync } from 'node:child_process'
import {
  copyFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, it } from 'vitest'

it('stages a pinned Codex snapshot without using checkout binaries or running upstream code', () => {
  const tmp = mkdtempSync(join(tmpdir(), 'codex-stage-'))
  try {
    const script = join(tmp, 'desktop/scripts/specrune-codex.mjs')
    const source = join(tmp, 'SpecRune')
    const plugin = join(source, 'plugins/codex')
    const panel = join(tmp, 'desktop/panel')
    const copy = join(panel, 'vendor/codex')
    const run = (...args) =>
      execFileSync(process.execPath, [script, ...args], { encoding: 'utf8', stdio: 'pipe' })
    mkdirSync(panel, { recursive: true })
    mkdirSync(join(tmp, 'desktop/scripts'))
    mkdirSync(join(source, 'npm/cli'), { recursive: true })
    copyFileSync(fileURLToPath(new URL('./specrune-codex.mjs', import.meta.url)), script)
    const vendor = fileURLToPath(new URL('../panel/vendor/codex', import.meta.url))
    cpSync(vendor, plugin, { recursive: true, filter: (path) => path !== join(vendor, 'native') })
    renameSync(join(plugin, 'lib'), join(source, 'npm/cli/lib'))
    renameSync(join(plugin, 'LICENSE'), join(source, 'LICENSE'))
    mkdirSync(join(plugin, 'native'))
    writeFileSync(join(plugin, 'native/unverified'), 'stale')
    const pkg = JSON.parse(readFileSync(join(plugin, 'package.json')))
    writeFileSync(join(plugin, 'package.json'), JSON.stringify({ ...pkg, version: '0.1.0' }))
    // A Windows short temp path and its long form can name the same entry point.
    // Exercise an alias on every OS while keeping the package root unchanged.
    const alias = join(tmp, 'desktop/cli')
    symlinkSync(join(tmp, 'desktop/scripts'), alias, 'junction')
    const entry = join(alias, 'specrune-codex.mjs')
    expect(
      execFileSync(process.execPath, ['--preserve-symlinks-main', entry, '--sync', source], {
        encoding: 'utf8',
        stdio: 'pipe',
      }),
    ).toContain(pkg.version)
    expect(existsSync(join(copy, 'native'))).toBe(false)
    expect(JSON.parse(readFileSync(join(copy, 'package.json'))).version).toBe(pkg.version)
    expect(run('--check', source)).toContain(pkg.version)

    // A partial checkout cannot publish a mixture of new and previous inputs.
    writeFileSync(join(plugin, 'README.md'), 'new')
    rmSync(join(source, 'npm/cli/lib/platforms.cjs'))
    expect(() => run('--sync', source)).toThrow(/platforms.cjs/)
    expect(run('--check')).toContain(pkg.version)
    writeFileSync(join(copy, 'goal-runtime/extra.go'), 'package main')
    expect(() => run('--build')).toThrow(/extra.go/)
    writeFileSync(join(copy, 'src/bundle.mjs'), 'modified')
    expect(() => run('--check')).toThrow(/specrune-codex.lock.json/)
  } finally {
    rmSync(tmp, { recursive: true, force: true })
  }
})
