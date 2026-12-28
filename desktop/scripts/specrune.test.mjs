import { execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { expect, it } from 'vitest'

it('verifies the bundled service independently and compares only an explicit source', () => {
  const root = mkdtempSync(join(tmpdir(), 'desktop-panel-'))
  const script = join(root, 'repo/desktop/scripts/specrune.mjs')
  const panel = join(root, 'repo/desktop/panel')
  const source = join(root, 'SpecRune')
  const run = (...args) =>
    execFileSync(process.execPath, [script, ...args], { encoding: 'utf8', stdio: 'pipe' })
  try {
    mkdirSync(dirname(script), { recursive: true })
    copyFileSync(new URL('./specrune.mjs', import.meta.url), script)
    mkdirSync(join(panel, 'vendor/panel/lib'), { recursive: true })
    copyFileSync(new URL('../panel/README.md', import.meta.url), join(panel, 'README.md'))
    const files = ['LICENSE', 'package.json', 'state-dir.mjs', 'panel/lib/index.js']
    for (const file of files)
      copyFileSync(new URL('../panel/vendor/' + file, import.meta.url), join(panel, 'vendor', file))

    // The current sibling checkout may already have moved its panel service.
    mkdirSync(join(source, 'plugins/dsh/panel/lib'), { recursive: true })
    expect(run()).toContain('校验通过')
    expect(() => run('--check', source)).toThrow(/LICENSE/)
    for (const file of files) {
      const dest = file === 'LICENSE' ? source : join(source, 'plugins/dsh')
      copyFileSync(join(panel, 'vendor', file), join(dest, file))
    }
    expect(run('--check', source)).toContain('校验通过')
    const service = join(panel, 'vendor/panel/lib/index.js')
    writeFileSync(service, 'changed')
    expect(() => run('--check')).toThrow(/index.js/)
    expect(run('--sync', source)).toContain('校验通过')
    writeFileSync(join(source, 'plugins/dsh/state-dir.mjs'), 'diverged')
    expect(() => run('--check', source)).toThrow(/state-dir.mjs/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
