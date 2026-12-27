import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { codexAdapter, codexChange, inspectCodexHome } from './codex-host.mjs'
import * as core from './vendor/codex/lib/installer-core.mjs'
import * as desktop from './vendor/codex/src/install.mjs'

const { test } = process.env.VITEST ? await import('vitest') : await import('node:test')

// The 0.18.0 adapter drops even event arrays that were empty before cleanup.
const plugin = {
  ...desktop,
  scrubHooks(raw, ...args) {
    const doc = JSON.parse(raw)
    for (const [event, groups] of Object.entries(doc.hooks))
      if (Array.isArray(groups) && !groups.length) delete doc.hooks[event]
    return desktop.scrubHooks(JSON.stringify(doc), ...args)
  },
}

test('Codex global status distinguishes the recorded host version and the owned plugin', () => {
  const root = mkdtempSync(join(tmpdir(), 'wl-status-'))
  const previous = process.umask()
  try {
    for (const [version, pluginVersion] of [
      ['0.16.0', '0.13.1'],
      [null, undefined],
    ]) {
      const state = { files: [], version }
      const home = {
        targets: { root, scope: 'global' },
        templates: [],
        state,
        native: { installed: !!pluginVersion, pluginVersion },
        hookPlugin: pluginVersion ? 'update' : 'missing',
      }
      const adapter = codexAdapter(plugin, { args: ['status', '--scope', 'global'] }, home)
      const payload = adapter.statusPayload(home.targets, state, {}, state)
      assert.equal(payload.version, state.version)
      assert.equal(payload.pluginVersion, pluginVersion)
      assert.equal(Object.hasOwn(payload, 'pluginVersion'), !!pluginVersion)
    }
  } finally {
    if (process.platform !== 'win32') process.umask(previous)
    rmSync(root, { recursive: true, force: true })
  }
})

test('Codex preview checks global Skills without changing a disabled registration', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'wl-preview-'))
  const root = mkdtempSync(join(dir, 'codex-'))
  const previous = process.env.CODEX_HOME
  const cwd = process.cwd()
  const mask = process.umask()
  try {
    process.env.CODEX_HOME = root
    process.chdir(dir)
    const config = join(root, 'config.toml')
    const text = '[plugins."specrune@specrune"]\nenabled = false\n'
    writeFileSync(config, text)
    const loaded = { adapter: plugin.adapter, core, plugin }
    const request = {
      args: ['install', '--scope', 'global', '--dry-run'],
      cli: process.execPath,
      codex: join(dir, 'unused-codex'),
    }
    const home = inspectCodexHome(loaded, request, 'install')
    assert.equal(home.hookPlugin, 'missing')
    const adapter = codexAdapter(loaded, request, home)
    const calls = []
    const installer = core.createInstaller(adapter, {
      locateBinary: () => request.cli,
      spawnSkills(_binary, args) {
        calls.push(args)
        return { status: 0, stdout: '{"scope":"global"}' }
      },
    })
    const execute = () => installer.main(request.args)
    assert.equal(await codexChange(loaded, home, request, execute), 0)
    assert.deepEqual(calls, [
      ['skills', 'install', '--adapter', 'codex', '--scope', 'global', '--dry-run', '--json'],
    ])
    assert.deepEqual(readdirSync(root), ['config.toml'])
    assert.equal(readFileSync(config, 'utf8'), text)
    assert.throws(
      () => codexAdapter(loaded, { args: ['uninstall', '--scope', 'global'] }, home),
      /找不到可管理/,
    )
  } finally {
    if (process.platform !== 'win32') process.umask(mask)
    process.chdir(cwd)
    if (previous === undefined) delete process.env.CODEX_HOME
    else process.env.CODEX_HOME = previous
    rmSync(dir, { recursive: true, force: true })
  }
})

for (const verb of ['install', 'uninstall']) {
  test(`Codex ${verb} preserves empty user events when removing legacy hooks`, async () => {
    const root = mkdtempSync(join(tmpdir(), 'wl-legacy-'))
    const previous = process.env.CODEX_HOME
    const cwd = process.cwd()
    try {
      const { adapter } = plugin
      const loaded = { adapter, core, plugin }
      const request = {
        args: [verb, '--scope', 'global'],
        cli: join(root, 'specrune'),
        codex: join(root, 'codex'),
      }
      const state = { host: 'codex', protocol: adapter.protocol, files: [] }
      writeFileSync(join(root, 'specrune-install.json'), JSON.stringify(state))
      const doc = JSON.parse(desktop.defaultHooks())
      doc.hooks.Stop = []
      const mine = { type: 'command', command: 'echo keep' }
      if (verb === 'uninstall') {
        doc.description = 'mine'
        doc.hooks.SessionStart[0].hooks.push(mine)
      }
      const file = join(root, 'hooks.json')
      writeFileSync(file, JSON.stringify(doc))
      process.env.CODEX_HOME = root
      process.chdir(root)
      const home = inspectCodexHome(loaded, request, verb)
      home.native[verb] = () => {}
      assert.equal(await codexChange(loaded, home, request, () => 0), 0)
      assert.ok(existsSync(file))
      assert.deepEqual(
        JSON.parse(readFileSync(file)),
        verb === 'install'
          ? { hooks: { Stop: [] } }
          : { description: 'mine', hooks: { Stop: [], SessionStart: [{ hooks: [mine] }] } },
      )
    } finally {
      process.chdir(cwd)
      if (previous === undefined) delete process.env.CODEX_HOME
      else process.env.CODEX_HOME = previous
      rmSync(root, { recursive: true, force: true })
    }
  })
}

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
