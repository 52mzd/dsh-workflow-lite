import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { codexPlugin } from './codex-plugin.mjs'

const { test } = process.env.VITEST ? await import('vitest') : await import('node:test')
const real = process.env.WF_CODEX

function fixture(run) {
  const dir = realpathSync.native(mkdtempSync(join(tmpdir(), 'workflow-codex-plugin-')))
  const root = join(dir, 'Codex 家目录 & spaces')
  const config = join(root, 'config.toml')
  const source = join(root, 'workflow-lite-marketplace')
  const cli = join(dir, 'bin', 'specrune')
  const version = '0.14.0'
  const cache = join(root, 'plugins/cache/workflow-lite-local/specrune', version)
  const group = {
    hooks: [{ type: 'command', command: JSON.stringify(cli) + ' codex-hook', timeout: 3 }],
  }
  const hooks = {
    hooks: {
      SessionStart: [group],
      UserPromptSubmit: [group],
      SubagentStart: [{ ...group, matcher: '^specrune_(implement|check|research)$' }],
    },
  }
  const codex = process.platform === 'win32' ? join(dir, 'codex.cmd') : join(dir, 'codex')
  const script =
    process.platform === 'win32' ? join(dir, 'node_modules/@openai/codex/bin/codex.js') : codex
  const options = { root, cli, version, hooks, codex }
  const get = (overrides) => codexPlugin({ ...options, ...overrides })
  const homeKeys = ['HOME', 'USERPROFILE', 'CFFIXED_USER_HOME']
  const saved = homeKeys.map((key) => [key, process.env[key]])
  try {
    for (const key of homeKeys) process.env[key] = dir
    return run({ dir, root, config, source, cache, get, script, hooks })
  } finally {
    for (const [key, value] of saved) {
      if (value === undefined) delete process.env[key]
      else process.env[key] = value
    }
    rmSync(dir, { recursive: true, force: true })
  }
}

function write(path, text) {
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, text, { mode: 0o700 })
}

// The CLI shim models the files written by Codex without starting any
// conversation or running the commands registered by the plugin.
const shim = `#!/usr/bin/env node
const fs=require('node:fs'), {join}=require('node:path')
const root=process.env.CODEX_HOME
const config=join(root,'config.toml')
const cache=join(root,'plugins/cache/workflow-lite-local/specrune')
const [plugin,cmd,key,source]=process.argv.slice(2)
if(plugin!=='plugin')process.exit(1)
let out
if(cmd==='marketplace' && key==='add'){
  const current=fs.existsSync(config) ? fs.readFileSync(config,'utf8'):''
  const prefix=current ? current.replaceAll('\\r\\n','\\n').replace(/\\n?$/, '\\n\\n') : ''
  if(!current.includes('marketplaces.workflow-lite-local'))fs.writeFileSync(config,prefix+'[marketplaces.workflow-lite-local]\\nsource_type = "local"\\nsource = '+JSON.stringify(source)+'\\n')
  out={marketplaceName:'workflow-lite-local',installedRoot:source}
}else if(cmd==='marketplace' && key==='remove'){
  fs.writeFileSync(config,fs.readFileSync(config,'utf8').split('[marketplaces.workflow-lite-local]')[0])
  out={marketplaceName:'workflow-lite-local'}
}else{
  fs.rmSync(cache,{recursive:true,force:true})
  const current=fs.readFileSync(config,'utf8').split('[plugins."specrune@workflow-lite-local"]')[0]
  fs.writeFileSync(config,current)
  if(cmd==='add'){
    const from=join(root,'workflow-lite-marketplace/plugins/specrune')
    const version=JSON.parse(fs.readFileSync(join(from,'.codex-plugin/plugin.json'))).version
    fs.cpSync(from,join(cache,version),{recursive:true})
    fs.appendFileSync(config,'[plugins."'+key+'"]\\nenabled = true\\n')
    out={pluginId:key,version}
  }else if(cmd==='remove'){out={pluginId:key}}
  else process.exit(2)
}
const fail=join(root,'fail-'+cmd)
if(fs.existsSync(fail)){
  fs.appendFileSync(config,fs.readFileSync(fail))
  process.exit(3)
}
console.log(JSON.stringify(out))
`

test('Codex status needs no CLI, has no side effects and rejects an extra hook', () =>
  fixture(({ get, root, hooks }) => {
    const state = get({ codex: undefined })
    assert.equal(state.installed, false)
    assert.equal(state.incomplete, false)
    assert.throws(() => state.install(), /CLI/)
    assert.throws(() => get({ codex: '//fileserver/bin/codex' }).install(), /CLI/)
    assert.throws(() => get({ root: '//fileserver/profile' }), /CODEX_HOME/)
    assert.throws(() => get({ cli: '//fileserver/bin/specrune' }), /模板/)
    state.uninstall()
    hooks.hooks.PostToolUse = hooks.hooks.SessionStart
    assert.throws(() => get(), /模板/)
    assert.equal(existsSync(root), false)
  }))

test('Codex plugin guards foreign config, symlinks and unmanaged directories', () =>
  fixture(({ get, root, config, source, dir }) => {
    write(
      config,
      '[marketplaces.workflow-lite-local]\nsource_type = "local"\nsource = "/foreign"\n',
    )
    assert.throws(() => get(), /同名插件市场/)
    write(config, 'marketplaces = { "workflow-lite-local" = { source = "/foreign" } }\n')
    assert.throws(() => get(), /无法核对/)
    rmSync(config)
    mkdirSync(source)
    assert.throws(() => get(), /未受管理/)
    rmSync(source, { recursive: true })
    const target = join(dir, 'elsewhere')
    mkdirSync(target)
    symlinkSync(target, join(root, 'plugins'), 'junction')
    assert.throws(() => get(), /路径不安全/)
    assert.deepEqual(readdirSync(target), [])
  }))

const userConfig = '[plugins."personal@elsewhere"]\nenabled = true\n'
function checkMarketUpgrade(source, plugin) {
  const file = '.agents/plugins/marketplace.json'
  const path = join(source, file)
  const market = JSON.parse(readFileSync(path))
  assert.equal(market.name, 'workflow-lite-local')
  assert.equal(market.interface.displayName, 'SpecRune')

  // Recreate a managed install with only the previous label, at the same version.
  const ownerPath = join(source, '.workflow-lite.json')
  const owner = JSON.parse(readFileSync(ownerPath))
  market.interface.displayName = 'Workflow Lite'
  const legacy = JSON.stringify(market, null, 2) + '\n'
  write(path, legacy)
  owner.hashes[file] = createHash('sha256').update(legacy).digest('hex')
  write(ownerPath, JSON.stringify(owner, null, 2) + '\n')

  assert.equal(plugin().incomplete, true)
  plugin().install()
  assert.equal(plugin().incomplete, false)
  assert.equal(JSON.parse(readFileSync(path)).interface.displayName, 'SpecRune')
}

function lifecycle({ get, root, config, cache, source, hooks, script }, codex) {
  if (!codex) write(script, shim)
  const options = codex ? { codex } : {}
  const plugin = () => get(options)
  write(config, userConfig)
  plugin().install()
  const original = plugin()
  assert.equal(original.installed, true)
  assert.equal(original.incomplete, false)
  assert.deepEqual(JSON.parse(readFileSync(original.path)), hooks)
  assert.deepEqual(readdirSync(join(source, 'plugins/specrune')).sort(), ['.codex-plugin', 'hooks'])
  const text = readFileSync(config, 'utf8')
  assert.doesNotMatch(text, /trusted_hash/)
  checkMarketUpgrade(source, plugin)
  assert.equal(readFileSync(config, 'utf8'), text)
  original.install()
  assert.equal(readFileSync(config, 'utf8'), text)
  const file = join(cache, 'hooks/hooks.json')
  const old = readFileSync(file, 'utf8')
  write(file, 'user edit')
  assert.throws(() => original.uninstall(), /缓存已修改/)
  assert.equal(readFileSync(file, 'utf8'), 'user edit')
  rmSync(file)
  assert.equal(plugin().incomplete, true)
  plugin().install()
  assert.equal(readFileSync(file, 'utf8'), old)
  write(
    config,
    readFileSync(config, 'utf8').replace(
      /(\[plugins\."specrune@workflow-lite-local"\]\s*enabled = )true/,
      '$1false',
    ),
  )
  assert.equal(plugin().incomplete, true)
  plugin().install()
  assert.equal(plugin().incomplete, false)
  write(original.path, 'edited')
  assert.throws(() => original.install(), /文件已修改/)
  assert.throws(() => original.uninstall(), /文件已修改/)
  rmSync(original.path)
  plugin().install()
  options.version = '0.15.0'
  assert.equal(plugin().incomplete, true)
  plugin().install()
  assert.equal(plugin().incomplete, false)
  assert.equal(existsSync(cache), false)
  assert.ok(existsSync(join(dirname(cache), options.version, 'hooks/hooks.json')))
  plugin().uninstall()
  plugin().uninstall()
  assert.equal(plugin().installed, false)
  assert.equal(existsSync(source), false)
  assert.equal(readFileSync(config, 'utf8').trim(), userConfig.trim())
  assert.ok(!readdirSync(root).some((name) => name.startsWith('.workflow-lite-install-')))
}
test('install, repair, update and remove only the owned plugin', { timeout: 30_000 }, () =>
  fixture((ctx) => lifecycle(ctx)),
)

test('failure during first registration keeps concurrent settings when no config existed', () =>
  fixture(({ get, root, config, script, cache, source }) => {
    write(script, shim)
    const edit = '\n[features]\nmulti_agent = true\n'
    write(join(root, 'fail-marketplace'), edit)
    assert.throws(() => get().install(), /同时被修改.*config\.toml/)
    assert.ok(existsSync(config), 'must not delete config.toml created by another writer')
    assert.ok(readFileSync(config, 'utf8').endsWith(edit))
    assert.equal(existsSync(source), false)
    assert.equal(existsSync(cache), false)
  }))

test(
  'failure after cache replacement keeps concurrent edits and restores the previous plugin',
  { timeout: 30_000 },
  () =>
    fixture(({ get, root, config, script, cache }) => {
      write(script, shim)
      write(config, userConfig)
      get().install()
      const original = readFileSync(config, 'utf8')
      const edit = '\n[plugins."other@provider"]\nenabled = false\n'
      write(join(root, 'fail-add'), edit)
      assert.throws(() => get({ version: '0.15.1' }).install(), /同时被修改.*config\.toml/)
      assert.equal(readFileSync(config, 'utf8'), original + edit)
      assert.equal(get().incomplete, false)
      assert.equal(existsSync(join(cache, 'hooks/hooks.json')), true)
    }),
)

test('preserve unrecognized settings adjacent to the managed plugin keys', () =>
  fixture(({ get, root, config, script }) => {
    write(script, shim)
    write(config, userConfig)
    const edit = 'custom_setting = "keep"\n'
    write(join(root, 'fail-add'), edit)
    assert.throws(() => get().install(), /同时被修改.*config\.toml/)
    assert.ok(readFileSync(config, 'utf8').endsWith(edit))
    const stage = readdirSync(root).find((name) => name.startsWith('.workflow-lite-install-'))
    assert.equal(readFileSync(join(root, stage, 'config.toml'), 'utf8'), userConfig)
  }))

test(
  'restore the original bytes after CLI-only edits, including CRLF and added separators',
  { timeout: 30_000 },
  () => {
    for (const original of [null, '', '# custom\r\nmodel = "local"']) {
      fixture(({ get, root, config, script }) => {
        write(script, shim)
        if (original !== null) write(config, original)
        write(join(root, 'fail-marketplace'), '')
        assert.throws(() => get().install(), /操作失败/)
        assert.equal(existsSync(config) ? readFileSync(config, 'utf8') : null, original)
      })
    }
  },
)

test(
  'restore the previous marketplace, cache and unrelated config if Codex fails',
  { timeout: 30_000 },
  () =>
    fixture(({ get, config, root, script, source, cache }) => {
      write(script, shim)
      write(config, userConfig)
      const fail = join(root, 'fail-add')
      write(fail, '')
      assert.throws(() => get().install(), /操作失败/)
      assert.equal(existsSync(source), false)
      assert.equal(existsSync(cache), false)
      assert.equal(readFileSync(config, 'utf8'), userConfig)
      rmSync(fail)
      get().install()
      const installed = readFileSync(config, 'utf8')
      write(fail, '')
      assert.throws(() => get({ version: '0.19.1' }).install(), /操作失败/)
      assert.equal(get().incomplete, false)
      assert.equal(readFileSync(config, 'utf8'), installed)
      write(join(root, 'fail-marketplace'), '')
      assert.throws(() => get().uninstall(), /操作失败/)
      assert.equal(readFileSync(config, 'utf8'), installed)
      assert.equal(get().incomplete, false)
      assert.equal(existsSync(join(cache, 'hooks/hooks.json')), true)
    }),
)

test(
  'real Codex CLI discovers an isolated local market and supports repair',
  { skip: !real, timeout: 30_000 },
  () => fixture((ctx) => lifecycle(ctx, real)),
)
