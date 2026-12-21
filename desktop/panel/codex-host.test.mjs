import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { codexChange } from './codex-host.mjs'

const { test } = process.env.VITEST ? await import('vitest') : await import('node:test')

for (const concurrent of [true, false]) {
  test(
    'failed Codex migration ' +
      (concurrent
        ? 'keeps concurrent edits and original backups'
        : 'restores only files written by the installer'),
    async () => {
      const root = mkdtempSync(join(tmpdir(), 'wl-host-'))
      try {
        const hooksPath = join(root, 'hooks.json')
        const statePath = join(root, 'specrune-install.json')
        const agentPath = join(root, 'managed.toml')
        const originals = new Map([
          [hooksPath, 'original hooks'],
          [statePath, 'original state'],
          [agentPath, 'original agent'],
        ])
        for (const [path, text] of originals) writeFileSync(path, text)
        const core = {
          readIfExists: (path) => (existsSync(path) ? readFileSync(path, 'utf8') : null),
          atomicWriteFile: writeFileSync,
        }
        const native = {
          path: join(root, 'plugin'),
          install() {
            assert.equal(core.readIfExists(hooksPath), 'unrelated hooks')
            if (concurrent)
              for (const path of originals.keys()) writeFileSync(path, 'edited during CLI call')
            throw Error('failed to register')
          },
        }
        const home = {
          targets: { root, statePath },
          templates: [{ rel: 'managed.toml' }, { rel: 'new.toml' }],
          hooksPath,
          raw: originals.get(hooksPath),
          scrub: { content: 'unrelated hooks' },
          hooked: true,
          native,
        }
        const execute = async () => {
          writeFileSync(statePath, 'installed')
          writeFileSync(agentPath, 'upgraded')
          writeFileSync(join(root, 'new.toml'), 'new')
          return 0
        }
        await assert.rejects(
          codexChange({ core }, home, { args: ['install'], codex: 'codex' }, execute),
          /failed to register/,
        )
        for (const [path, text] of originals)
          assert.equal(core.readIfExists(path), concurrent ? 'edited during CLI call' : text)
        assert.equal(existsSync(join(root, 'new.toml')), false)
        const backup = readdirSync(root).find((s) => s.startsWith('.workflow-lite-recovery-'))
        if (concurrent) {
          assert.ok(backup)
          for (const [path, text] of originals)
            assert.equal(core.readIfExists(join(root, backup, path.slice(root.length + 1))), text)
        } else assert.equal(backup, undefined)
      } finally {
        rmSync(root, { recursive: true, force: true })
      }
    },
  )
}
