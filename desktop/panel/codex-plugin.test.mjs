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
  const source = join(root, 'specrune-desktop-marketplace')
  const cli = join(dir, 'bin', 'specrune')
  const version = '0.14.0'
  const cache = join(root, 'plugins/cache/specrune/specrune', version)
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
const [plugin,cmd,key,source]=process.argv.slice(2)
if(plugin!=='plugin')process.exit(1)
const market=cmd==='marketplace' ? (key==='add' ? JSON.parse(fs.readFileSync(join(source,'.agents/plugins/marketplace.json'))).name : source) : key.split('@')[1]
const cache=join(root,'plugins/cache',market,'specrune')
const section='[marketplaces.'+market+']'
let out
if(cmd==='marketplace' && key==='add'){
  const current=fs.existsSync(config) ? fs.readFileSync(config,'utf8'):''
  const prefix=current ? current.replaceAll('\\r\\n','\\n').replace(/\\n?$/, '\\n\\n') : ''
  if(!current.includes(section))fs.writeFileSync(config,prefix+section+'\\nsource_type = "local"\\nsource = '+JSON.stringify(source)+'\\n')
  out={marketplaceName:market,installedRoot:source}
}else if(cmd==='marketplace' && key==='remove'){
  fs.writeFileSync(config,fs.readFileSync(config,'utf8').split(section)[0])
  out={marketplaceName:market}
}else{
  fs.rmSync(cache,{recursive:true,force:true})
  const current=fs.readFileSync(config,'utf8').split('[plugins."'+key+'"]')[0]
  fs.writeFileSync(config,current)
  if(cmd==='add'){
    const from=join(root,'specrune-desktop-marketplace/plugins/specrune')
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
    for (const name of ['specrune', 'workflow-lite-local']) {
      write(config, '[marketplaces.' + name + ']\nsource_type = "local"\nsource = "/foreign"\n')
      assert.throws(() => get(), /同名插件市场/)
    }
    write(config, 'marketplaces = { "specrune" = { source = "/foreign" } }\n')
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

function checkMarket(source) {
  const market = JSON.parse(readFileSync(join(source, '.agents/plugins/marketplace.json')))
  assert.equal(market.name, 'specrune')
  assert.equal(market.interface.displayName, 'SpecRune')
  const manifest = JSON.parse(
    readFileSync(join(source, 'plugins/specrune/.codex-plugin/plugin.json')),
  )
  assert.equal(manifest.interface.displayName, 'SpecRune')
  assert.equal(JSON.parse(readFileSync(join(source, '.specrune.json'))).id, 'specrune@specrune')
}

// Reproduce a managed same-version install, including the legacy source, cache and registration.
function legacyInstall({ root, config, hooks }) {
  const source = join(root, 'workflow-lite-marketplace')
  const cache = join(root, 'plugins/cache/workflow-lite-local/specrune/0.14.0')
  const id = 'specrune@workflow-lite-local'
  const version = '0.14.0'
  const files = {
    '.agents/plugins/marketplace.json': {
      name: 'workflow-lite-local',
      interface: { displayName: 'Workflow Lite' },
      plugins: [
        {
          name: 'specrune',
          source: { source: 'local', path: './plugins/specrune' },
          policy: { installation: 'AVAILABLE', authentication: 'ON_USE' },
          category: 'Productivity',
        },
      ],
    },
    'plugins/specrune/.codex-plugin/plugin.json': {
      name: 'specrune',
      version,
      description: 'SpecRune 会话上下文与工作流 Hooks',
    },
    'plugins/specrune/hooks/hooks.json': hooks,
  }
  const hashes = {}
  for (const [name, data] of Object.entries(files)) {
    const bytes = JSON.stringify(data, null, 2) + '\n'
    write(join(source, name), bytes)
    hashes[name] = createHash('sha256').update(bytes).digest('hex')
    if (name.startsWith('plugins/specrune/'))
      write(join(cache, name.slice('plugins/specrune/'.length)), bytes)
  }
  write(
    join(source, '.workflow-lite.json'),
    JSON.stringify({ id, version, hashes }, null, 2) + '\n',
  )
  const prefix = existsSync(config) ? readFileSync(config, 'utf8') : userConfig
  const before =
    prefix +
    '\n[marketplaces.workflow-lite-local]\nsource_type = "local"\nsource = ' +
    JSON.stringify(source) +
    '\n\n[plugins."' +
    id +
    '"]\nenabled = true\n'
  write(config, before)
  return { source, cache, before }
}

function migrate(ctx, codex) {
  const { get, config, source, cache, script } = ctx
  if (!codex) write(script, shim)
  const plugin = () => get(codex ? { codex } : {})
  const old = legacyInstall(ctx)
  const hooks = readFileSync(join(old.cache, 'hooks/hooks.json'))
  assert.equal(plugin().installed, true)
  assert.equal(plugin().incomplete, true)
  plugin().install()
  assert.equal(plugin().incomplete, false)
  assert.equal(plugin().installed, true)
  assert.equal(existsSync(old.source), false)
  assert.equal(existsSync(old.cache), false)
  assert.deepEqual(readFileSync(join(cache, 'hooks/hooks.json')), hooks)
  checkMarket(source)
  const text = readFileSync(config, 'utf8')
  assert.ok(text.includes(userConfig.trim()))
  assert.match(text, /\[plugins\."specrune@specrune"\]\s*enabled = true/)
  assert.doesNotMatch(text, /workflow-lite-local|trusted_hash/)
  plugin().install()
  assert.equal(readFileSync(config, 'utf8'), text)
}

test('repair migrates the owned legacy plugin once without changing its hooks', () =>
  fixture((ctx) => migrate(ctx)))

test('migration failure restores the legacy registration, cache and source', () =>
  fixture((ctx) => {
    const { script, get, root, source, cache, config } = ctx
    write(script, shim)
    const old = legacyInstall(ctx)
    write(join(root, 'fail-add'), '')
    assert.throws(() => get().install(), /操作失败/)
    assert.equal(existsSync(source), false)
    assert.equal(existsSync(cache), false)
    assert.equal(readFileSync(config, 'utf8'), old.before)
    assert.equal(get().installed, true)
    assert.equal(get().incomplete, true)
    for (const path of [join(old.source, 'plugins/specrune'), old.cache])
      assert.deepEqual(JSON.parse(readFileSync(join(path, 'hooks/hooks.json'))), ctx.hooks)
  }))

test('refuse ambiguous marketplace keys and other enabled providers while preserving MCP settings', () =>
  fixture(({ get, config, script }) => {
    write(script, shim)
    const pending = get()
    for (const text of [
      '["marketplaces".specrune]\nsource_type = "local"\nsource = "/foreign"\n',
      '[marketplaces."specr\\u0075ne"]\nsource = "/foreign"\n',
      'marketplaces.specrune.source = "/foreign"\n',
      '[marketplaces]\nspecrune = {source = "/foreign"}\n',
      '[plugins."specrune@other-supplier"]\nenabled = true\n',
      'plugins = { "specrune@other" = { enabled = true } }\n',
    ]) {
      write(config, text)
      assert.throws(() => pending.install(), /其他来源|无法核对|同名插件市场/)
      assert.equal(readFileSync(config, 'utf8'), text)
    }
    const unrelated =
      '[plugins."specrune@other-supplier"]\nenabled = false\n[mcp_servers.specrune.env]\nspecrune = "keep"\n'
    write(config, unrelated)
    pending.install()
    assert.ok(readFileSync(config, 'utf8').startsWith(unrelated))
  }))

test('migration never discards custom plugin or marketplace settings', () =>
  fixture((ctx) => {
    const { get, config, script } = ctx
    write(script, shim)
    legacyInstall(ctx)
    const original = readFileSync(config, 'utf8')
    const pending = get()
    const custom = 'custom_setting = "personal"\n'
    for (const text of [
      original.replace('source_type', custom + 'source_type'),
      original + custom,
      original + '[plugins."specrune@workflow-lite-local".settings]\n' + custom,
    ]) {
      write(config, text)
      assert.throws(() => pending.install(), /无法核对|同名插件市场/)
      assert.equal(readFileSync(config, 'utf8'), text)
    }
  }))

test('legacy registration without an ownership record cannot be migrated', () =>
  fixture((ctx) => {
    const old = legacyInstall(ctx)
    rmSync(old.source, { recursive: true })
    assert.throws(() => ctx.get(), /未受管理/)
    assert.equal(readFileSync(ctx.config, 'utf8'), old.before)
    assert.ok(existsSync(old.cache))
  }))

test('legacy uninstall never installs a replacement or removes edited files', () =>
  fixture((ctx) => {
    const { script, get, config, source } = ctx
    write(script, shim)
    const old = legacyInstall(ctx)
    const path = join(old.cache, 'hooks/hooks.json')
    const saved = readFileSync(path)
    write(path, 'edited')
    assert.throws(() => get().install(), /缓存已修改/)
    assert.throws(() => get().uninstall(), /缓存已修改/)
    assert.equal(readFileSync(config, 'utf8'), old.before)
    write(path, saved)
    get().uninstall()
    assert.equal(get().installed, false)
    assert.equal(existsSync(source), false)
    assert.equal(existsSync(old.source), false)
    assert.equal(existsSync(old.cache), false)
    assert.equal(readFileSync(config, 'utf8').trim(), userConfig.trim())
  }))

test('refuse to overwrite an existing registration when both IDs are present', () =>
  fixture((ctx) => {
    const { script, get, source, config } = ctx
    write(script, shim)
    get().install()
    const old = legacyInstall(ctx)
    assert.throws(() => get().install(), /同时存在新旧 SpecRune 市场/)
    assert.equal(readFileSync(config, 'utf8'), old.before)
    assert.ok(existsSync(old.source) && existsSync(source))
  }))

test('recheck independent CLI registrations between preview and install', () =>
  fixture(({ get, config, source }) => {
    const pending = get()
    const foreign = '[plugins."specrune@specrune-local"]\nenabled = true\n'
    write(config, foreign)
    assert.throws(() => pending.install(), /其他来源/)
    assert.equal(readFileSync(config, 'utf8'), foreign)
    assert.equal(existsSync(source), false)
    write(config, '[plugins."specrune@workflow-lite-local"]\nenabled = false\n')
    assert.equal(get().installed, false)
  }))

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
  checkMarket(source)
  assert.doesNotMatch(text, /workflow-lite/)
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
      /(\[plugins\."specrune@specrune"\]\s*enabled = )true/,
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
  assert.ok(!readdirSync(root).some((name) => name.startsWith('.specrune-install-')))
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
    const stage = readdirSync(root).find((name) => name.startsWith('.specrune-install-'))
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

test(
  'real Codex CLI migrates a same-version legacy market in an isolated home',
  { skip: !real, timeout: 30_000 },
  () => fixture((ctx) => migrate(ctx, real)),
)
