import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  renameSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, toNamespacedPath } from 'node:path'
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
  const saved = [...homeKeys, 'WF_TEST_NODE'].map((key) => [key, process.env[key]])
  try {
    for (const key of homeKeys) process.env[key] = dir
    if (process.platform === 'win32') {
      process.env.WF_TEST_NODE = process.execPath
      write(codex, '@"%WF_TEST_NODE%" "%~dp0node_modules\\@openai\\codex\\bin\\codex.js" %*\r\n')
    }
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
const cache=join(root,'plugins/cache',key.split('@')[1] || 'specrune','specrune')
if(plugin!=='plugin')process.exit(1)
let out
if(cmd==='marketplace' && key==='add'){
  const current=fs.existsSync(config) ? fs.readFileSync(config,'utf8'):''
  const prefix=current ? current.replaceAll('\\r\\n','\\n').replace(/\\n?$/, '\\n\\n') : ''
  if(!current.includes('marketplaces.specrune'))fs.writeFileSync(config,prefix+'[marketplaces.specrune]\\nsource_type = "local"\\nsource = '+JSON.stringify(source)+'\\n')
  out={marketplaceName:'specrune',installedRoot:source}
}else if(cmd==='marketplace' && key==='remove'){
  const current=fs.readFileSync(config,'utf8')
  const table='[marketplaces.'+source+']'
  fs.writeFileSync(config,current.replace(/^\\[marketplaces\\.[^\\]]+\\]\\nsource_type = "local"\\nsource = .*\\n/gm,entry=>entry.startsWith(table)?'':entry))
  out={marketplaceName:source}
}else{
  fs.rmSync(cache,{recursive:true,force:true})
  const current=fs.readFileSync(config,'utf8')
  const entry=new RegExp('^(\\\\[plugins\\\\."'+key+'"\\\\]\\n(?:#.*\\n)*enabled *= *)(?:true|false)( *(?:#.*)?\\n)','m')
  const keep=cmd==='add'||fs.existsSync(join(root,'keep-disabled'))
  const next=keep ? '$1'+(cmd==='add')+'$2' : ''
  const added='[plugins."'+key+'"]\\nenabled = true\\n'
  fs.writeFileSync(config,entry.test(current)?current.replace(entry,next):current+(cmd==='add'?added:''))
  if(cmd==='add'){
    const from=join(root,'specrune-desktop-marketplace/plugins/specrune')
    const version=JSON.parse(fs.readFileSync(join(from,'.codex-plugin/plugin.json'))).version
    if(fs.existsSync(join(root,'empty-cache')))fs.mkdirSync(cache,{recursive:true})
    else fs.cpSync(from,join(cache,version),{recursive:true})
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
    write(config, '[marketplaces.specrune]\nsource_type = "local"\nsource = "/foreign"\n')
    assert.throws(() => get(), /同名插件市场/)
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
const pluginHeader = '[plugins."specrune@specrune"]'
const disabled = pluginHeader + '\nenabled = false\n'
const trust = '[hooks.state."plugin:specrune@specrune:SessionStart"]\ntrusted_hash = "keep"\n'

test('only an isolated, unambiguous disabled entry is inactive without an owner', () =>
  fixture(({ get, config, root }) => {
    for (const entry of [
      disabled,
      disabled.replace('specrune@specrune', 'specrune@workflow-lite-local'),
      "[ plugins . 'specrune@specrune' ] # old\r\n# disabled\r\n enabled=false # keep\r\n",
    ]) {
      const original =
        userConfig +
        entry +
        trust +
        '[hooks.state."specrune@specrune.more"]\ntrusted_hash = "other"\n'
      write(config, original)
      const state = get({ codex: undefined })
      assert.equal(state.installed, false)
      assert.equal(state.pluginVersion, undefined)
      state.uninstall()
      assert.equal(readFileSync(config, 'utf8'), original)
      assert.deepEqual(readdirSync(root), ['config.toml'])
    }
    const stale = get()
    for (const entry of [
      pluginHeader + '\n',
      pluginHeader + '\nenabled = true\n',
      pluginHeader + '\nenabled = "false"\n',
      disabled + 'enabled = false\n',
      disabled + 'custom = "keep"\n',
      disabled + disabled,
      disabled + '[plugins."specrune@specrune".settings]\nx = 1\n',
      disabled + '[[plugins."specrune@specrune".items]]\n',
      disabled + '[plugins."specrune\\u0040specrune".settings]\nx = 1\n',
      '[marketplaces."specr\\u0075ne"]\nsource = "/foreign"\n' + disabled,
      'plugins."specrune@specrune".enabled = true\n' + disabled,
      'plugins = { "specrune@specrune" = { enabled = false } }\n' + disabled,
      '[plugins.specrune@specrune]\nenabled = false\n',
      '[marketplaces.specrune]\nsource_type = "local"\nsource = "/foreign"\n' + disabled,
    ]) {
      write(config, entry)
      assert.throws(() => stale.install(), /其他来源|无法核对|同名插件市场/, entry)
      assert.equal(readFileSync(config, 'utf8'), entry)
      assert.deepEqual(readdirSync(root), ['config.toml'])
    }
  }))

test('market registration alone does not supply a version and a malformed owner is protected', () =>
  fixture(({ get, script, source }) => {
    write(script, shim)
    get().install()
    const file = join(source, '.specrune.json')
    const owner = JSON.parse(readFileSync(file))
    write(file, 'PRIVATE_CONFIG is not JSON')
    assert.throws(
      () => get(),
      (error) => {
        assert.doesNotMatch(error.message, /PRIVATE/)
        assert.match(error.message, /插件清单/)
        return true
      },
    )
    assert.equal(readFileSync(file, 'utf8'), 'PRIVATE_CONFIG is not JSON')
    for (const version of [undefined, 'unknown', [owner.version]]) {
      const text = JSON.stringify({ ...owner, version })
      write(file, text)
      assert.throws(() => get(), /未受管理/)
      assert.equal(readFileSync(file, 'utf8'), text)
    }
    rmSync(source, { recursive: true })
    const state = get()
    assert.equal(state.installed, true)
    assert.equal(state.incomplete, true)
    assert.equal(state.pluginVersion, undefined)
  }))

test('unknown ownership fields block inspection and both changes even after a valid preview', () =>
  fixture(({ get, script, source, config, cache }) => {
    write(script, shim)
    get().install()
    const preview = get()
    const path = join(source, '.specrune.json')
    const owner = JSON.parse(readFileSync(path))
    const hooks = join(cache, 'hooks/hooks.json')
    const original = [config, hooks].map((file) => readFileSync(file))
    const text = JSON.stringify({ ...owner, localNote: 'KEEP THIS' })
    write(path, text)
    for (const change of [get, preview.install, preview.uninstall]) {
      assert.throws(() => change(), /未受管理/)
      assert.equal(readFileSync(path, 'utf8'), text)
      assert.deepEqual(
        [config, hooks].map((file) => readFileSync(file)),
        original,
      )
    }
  }))

test('only complete known ownership records can authorize repair of missing files', () =>
  fixture(({ get, script, source, config }) => {
    write(script, shim)
    const preview = get()
    const path = join(source, '.specrune.json')
    const plugin = 'plugins/specrune/'
    const digest = 'f'.repeat(64)
    const bare = { id: 'specrune@specrune', version: '0.14.0' }
    const manifest = plugin + '.codex-plugin/plugin.json'
    const basic = {
      '.agents/plugins/marketplace.json': digest,
      [manifest]: digest,
      [plugin + 'hooks/hooks.json']: digest,
    }
    const icon = plugin + 'assets/specrune.svg'
    const moon = plugin + 'assets/moon-phase.svg'
    const goal = {
      ...basic,
      [icon]: digest,
      [plugin + 'skills/specrune-goal/SKILL.md']: digest,
      [plugin + 'skills/specrune-goal/agents/openai.yaml']: digest,
      [plugin + 'skills/specrune-goal/scripts/specrune-goal']: digest,
    }
    for (const invalid of [
      bare,
      ...[
        null,
        [],
        {},
        'invalid',
        { [manifest]: digest },
        { ...basic, [manifest]: [digest] },
        { ...basic, [manifest]: 'f'.repeat(63) },
        { ...basic, [manifest]: 'z'.repeat(64) },
        { ...basic, [moon]: digest },
        { ...basic, [plugin + 'skills/specrune-goal/SKILL.md']: digest },
        { ...goal, [moon]: digest },
        { ...goal, 'extra.txt': digest },
        Object.fromEntries(Object.entries(goal).filter(([key]) => key !== icon)),
      ].map((hashes) => ({ ...bare, hashes })),
      ...['1.2.3-..', '1.2.3-01', '1.02.3', '1.2.3+a..b', ['1.2.3']].map((version) => ({
        ...bare,
        hashes: basic,
        version,
      })),
    ]) {
      const text = JSON.stringify(invalid)
      write(path, text)
      for (const change of [get, preview.install, preview.uninstall]) {
        assert.throws(() => change(), /未受管理/)
        assert.equal(readFileSync(path, 'utf8'), text)
        assert.equal(existsSync(config), false)
      }
    }
    write(path, JSON.stringify({ ...bare, hashes: goal }))
    assert.equal(get().incomplete, true)
  }))

test('a disabled entry never claims an unowned cache, even with the same files', () =>
  fixture(({ get, script, source, config, cache }) => {
    write(script, shim)
    get().install()
    rmSync(source, { recursive: true })
    write(config, disabled)
    const file = join(cache, 'hooks/hooks.json')
    const original = readFileSync(file)
    assert.throws(() => get(), /其他来源/)
    assert.deepEqual(readFileSync(file), original)
    assert.equal(readFileSync(config, 'utf8'), disabled)
    rmSync(cache, { recursive: true })
    assert.throws(() => get(), /其他来源/)
  }))

test('failure restores a commented disabled flag without losing other settings', () =>
  fixture(({ get, script, root, config }) => {
    const original =
      userConfig + pluginHeader + '\r\n# Old registration\r\nenabled=false # keep\r\n' + trust
    write(script, shim)
    write(config, original)
    write(join(root, 'fail-add'), '')
    assert.throws(() => get().install(), /操作失败/)
    assert.equal(readFileSync(config, 'utf8'), original)
  }))

test('a failed registration cannot strand an empty cache that blocks the next attempt', () =>
  fixture(({ get, script, root, config, cache }) => {
    write(script, shim)
    write(config, disabled)
    write(join(root, 'empty-cache'), '')
    assert.throws(() => get().install(), /未启用完整/)
    assert.equal(existsSync(dirname(cache)), false)
    assert.equal(get().installed, false)
  }))

test('a managed registration cannot discard unrecognized settings or a second market', () =>
  fixture(({ get, script, config }) => {
    write(script, shim)
    get().install()
    const installed = get()
    const original = readFileSync(config, 'utf8')
    for (const text of [
      original + 'custom = "keep"\n',
      original + '[plugins."specrune@specrune".settings]\ncustom = "keep"\n',
      original + '[marketplaces.specrune]\nsource_type = "local"\nsource = "/foreign"\n',
      original.replace('source_type', 'custom = "keep"\nsource_type'),
    ]) {
      write(config, text)
      assert.throws(() => installed.uninstall(), /无法核对|同名插件市场/)
      assert.equal(readFileSync(config, 'utf8'), text)
    }
  }))

function recover({ get, root, config, script, source, cache }, codex) {
  if (!codex) {
    write(script, shim)
    write(join(root, 'keep-disabled'), '')
  }
  const plugin = () => get(codex ? { codex } : {})
  const original = userConfig + disabled + trust
  write(config, original)
  if (!codex) {
    const fail = join(root, 'fail-add')
    write(fail, '')
    assert.throws(() => plugin().install(), /操作失败/)
    assert.equal(readFileSync(config, 'utf8'), original)
    assert.equal(existsSync(source), false)
    assert.equal(existsSync(cache), false)
    rmSync(fail)
  }
  for (let i = 0; i < 2; i++) {
    assert.equal(plugin().installed, false)
    plugin().install()
    assert.equal(plugin().incomplete, false)
    assert.equal(plugin().pluginVersion, '0.14.0')
    const installed = readFileSync(config, 'utf8')
    assert.equal(installed.split(pluginHeader).length, 2)
    assert.ok(installed.includes(pluginHeader + '\nenabled = true'))
    assert.ok(installed.includes(userConfig) && installed.includes(trust))
    plugin().uninstall()
    assert.equal(plugin().installed, false)
    assert.equal(plugin().pluginVersion, undefined)
    assert.equal(existsSync(source), false)
    assert.equal(existsSync(cache), false)
    const removed = readFileSync(config, 'utf8')
    assert.ok(removed.includes(userConfig) && removed.includes(trust))
    if (!codex) assert.ok(removed.includes(disabled))
  }
}

test(
  'install, roll back and reinstall when Codex leaves enabled=false on removal',
  { timeout: 30_000 },
  () => fixture((ctx) => recover(ctx)),
)

test(
  'real Codex CLI recovers a disabled entry and retains trust and unrelated settings',
  { skip: !real, timeout: 30_000 },
  () => fixture((ctx) => recover(ctx, real)),
)

const selectedShim = `${shim}
if(process.env.NoDefaultCurrentDirectoryInExePath!=='1')throw Error('unsafe executable search')
fs.appendFileSync(join(root,'calls'),JSON.stringify(process.argv.slice(2))+'\\n')
`

for (const [ext, adjacent] of [
  ['bat', false],
  ['cmd', true],
]) {
  test(
    'Windows uses the selected .' + ext + (adjacent ? ' despite another npm CLI' : ' without npm'),
    { skip: process.platform !== 'win32', timeout: 30_000 },
    () =>
      fixture(({ get, dir, root, source, script }) => {
        const codex = join(dir, '自选 & (%TEMP%)! 客户端.' + ext)
        write(codex, '@"%WF_TEST_NODE%" "%~dp0selected.cjs" %*\r\n')
        write(join(dir, 'selected.cjs'), selectedShim)
        if (adjacent) write(script, 'throw Error("wrong npm client")')
        const plugin = get({ codex })
        assert.doesNotThrow(() => plugin.install())
        plugin.uninstall()
        const calls = readFileSync(join(root, 'calls'), 'utf8').trim().split('\n')
        assert.deepEqual(
          calls.map((line) => JSON.parse(line)),
          [
            ['plugin', 'marketplace', 'add', source, '--json'],
            ['plugin', 'add', 'specrune@specrune', '--json'],
            ['plugin', 'remove', 'specrune@specrune', '--json'],
            ['plugin', 'marketplace', 'remove', 'specrune', '--json'],
          ],
        )
      }),
  )
}

test('Windows refuses malformed batch paths', { skip: process.platform !== 'win32' }, () =>
  fixture(({ dir, get, source }) => {
    for (const codex of ['\\rooted.cmd', join(dir, 'bad"client.cmd'), join(dir, 'bad\nclient.bat')])
      assert.throws(() => get({ codex }).install(), /启动路径/)
    assert.equal(existsSync(source), false)
  }),
)

test('Codex accepts the extended Windows marketplace path only for its own directory', () =>
  fixture(({ get, config, script, source }) => {
    write(script, shim)
    get().install()
    const local = realpathSync.native(source)
    const saved = readFileSync(config, 'utf8')
    const replace = (path) =>
      write(config, saved.replace(/^source = .*$/m, "source = '" + toNamespacedPath(path) + "'"))
    replace(local)
    assert.equal(get().installed, true)
    replace(local + '-elsewhere')
    assert.throws(() => get(), /同名插件市场/)
  }))

function checkMarketplace(source) {
  const market = JSON.parse(readFileSync(join(source, '.agents/plugins/marketplace.json')))
  assert.equal(market.name, 'specrune')
  assert.equal(market.interface.displayName, 'SpecRune')
  const manifest = JSON.parse(
    readFileSync(join(source, 'plugins/specrune/.codex-plugin/plugin.json')),
  )
  assert.equal(manifest.interface.displayName, 'SpecRune')
  assert.equal(JSON.parse(readFileSync(join(source, '.specrune.json'))).id, 'specrune@specrune')
}

function checkIcon(dir) {
  const { interface: info } = JSON.parse(readFileSync(join(dir, '.codex-plugin/plugin.json')))
  for (const field of ['composerIcon', 'composerIconDark', 'logo', 'logoDark'])
    assert.equal(info[field], './assets/specrune.svg')
  assert.equal(info.brandColor, '#242943')
  assert.deepEqual(
    readFileSync(join(dir, 'assets/specrune.svg')),
    readFileSync(new URL('../icon.svg', import.meta.url)),
  )
  assert.equal(existsSync(join(dir, 'assets/moon-phase.svg')), false)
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
  checkMarketplace(source)
  assert.deepEqual(JSON.parse(readFileSync(original.path)), hooks)
  assert.deepEqual(readdirSync(join(source, 'plugins/specrune')).sort(), [
    '.codex-plugin',
    'assets',
    'hooks',
  ])
  checkIcon(join(source, 'plugins/specrune'))
  checkIcon(cache)
  const text = readFileSync(config, 'utf8')
  assert.doesNotMatch(text, /trusted_hash/)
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
  assert.equal(plugin().pluginVersion, '0.14.0')
  plugin().install()
  assert.equal(plugin().pluginVersion, '0.15.0')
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

const goalScript = 'skills/specrune-goal/scripts/specrune-goal'
const goalVersion = '0.14.0-goal.1'
// Include invalid UTF-8 and exceed the text file size limit. Neither the
// fake nor the real Codex CLI should ever execute this test payload.
const binary = Buffer.alloc(256 * 1024, 0xfe)
function goalFixture({ dir, hooks }, version = goalVersion) {
  const bundleDir = join(dir, 'exports', version)
  const icon = './assets/specrune.svg'
  write(
    join(bundleDir, '.codex-plugin/plugin.json'),
    JSON.stringify({
      name: 'specrune',
      version,
      description: 'SpecRune',
      skills: './skills/',
      interface: {
        displayName: 'SpecRune',
        shortDescription: 'SpecRune Goal',
        category: 'Productivity',
        developerName: 'SpecRune',
        composerIcon: icon,
        composerIconDark: icon,
        logo: icon,
        logoDark: icon,
        brandColor: '#242943',
      },
    }),
  )
  write(join(bundleDir, icon), readFileSync(new URL('../icon.svg', import.meta.url)))
  write(
    join(bundleDir, 'skills/specrune-goal/SKILL.md'),
    '---\nname: specrune-goal\ndescription: Test goal\n---\nTest.',
  )
  write(
    join(bundleDir, 'skills/specrune-goal/agents/openai.yaml'),
    'interface:\n  display_name: "Goal"\n',
  )
  write(join(bundleDir, goalScript), binary)
  const events = structuredClone(hooks)
  events.hooks.PreToolUse = [
    {
      matcher: 'Bash',
      hooks: [{ type: 'command', command: '"${PLUGIN_ROOT}/' + goalScript + '" hook', timeout: 5 }],
    },
  ]
  write(join(bundleDir, 'hooks/hooks.json'), JSON.stringify(events))
  return { bundleDir, version }
}

// Model the earlier app's managed market. Three-hook installs had no icon
// while the first Goal build used the unmodified upstream manifest and SVG.
function previousMarket({ root, source, cache, config }, goal, samePayload = false) {
  const ownerPath = join(source, '.specrune.json')
  const owner = JSON.parse(readFileSync(ownerPath))
  const marketFile = '.agents/plugins/marketplace.json'
  const market = JSON.parse(readFileSync(join(source, marketFile)))
  market.name = 'workflow-lite-local'
  if (!samePayload) market.interface.displayName = 'Workflow Lite'
  const legacy = JSON.stringify(market, null, 2) + '\n'
  write(join(source, marketFile), legacy)
  owner.hashes[marketFile] = createHash('sha256').update(legacy).digest('hex')
  if (!samePayload) {
    const previous = goal
      ? {
          '.codex-plugin/plugin.json': readFileSync(
            join(goal.bundleDir, '.codex-plugin/plugin.json'),
            'utf8',
          )
            .replaceAll('assets/specrune.svg', 'assets/moon-phase.svg')
            .replace('#242943', '#202C40'),
          'assets/moon-phase.svg': '<svg xmlns="http://www.w3.org/2000/svg"/>',
        }
      : {
          '.codex-plugin/plugin.json': JSON.stringify({
            name: 'specrune',
            version: owner.version,
            description: 'SpecRune 会话上下文与工作流 Hooks',
          }),
        }
    delete owner.hashes['plugins/specrune/assets/specrune.svg']
    for (const dir of [join(source, 'plugins/specrune'), join(dirname(cache), owner.version)]) {
      rmSync(join(dir, 'assets'), { recursive: true })
      for (const [name, data] of Object.entries(previous)) {
        write(join(dir, name), data)
        owner.hashes['plugins/specrune/' + name] = createHash('sha256').update(data).digest('hex')
      }
    }
  }
  owner.id = 'specrune@workflow-lite-local'
  write(join(source, '.workflow-lite.json'), JSON.stringify(owner))
  rmSync(ownerPath)
  const oldSource = join(root, 'workflow-lite-marketplace')
  const oldCache = join(root, 'plugins/cache/workflow-lite-local/specrune')
  renameSync(source, oldSource)
  mkdirSync(dirname(oldCache), { recursive: true })
  renameSync(dirname(cache), oldCache)
  write(
    config,
    readFileSync(config, 'utf8')
      .replace('marketplaces.specrune]', 'marketplaces.workflow-lite-local]')
      .replace('specrune-desktop-marketplace', 'workflow-lite-marketplace')
      .replace('specrune@specrune', owner.id),
  )
  return { oldSource, oldCache }
}

function migrate(ctx, codex) {
  const { get, config, source, cache, script } = ctx
  if (!codex) write(script, shim)
  const plugin = () => get(codex ? { codex } : {})
  write(config, userConfig)
  plugin().install()
  const { oldSource, oldCache } = previousMarket(ctx)
  const hooks = readFileSync(join(oldCache, plugin().pluginVersion, 'hooks/hooks.json'))
  assert.equal(plugin().installed, true)
  assert.equal(plugin().incomplete, true)
  plugin().install()
  assert.equal(plugin().incomplete, false)
  assert.equal(plugin().installed, true)
  assert.equal(existsSync(oldSource), false)
  assert.equal(existsSync(oldCache), false)
  assert.deepEqual(readFileSync(join(cache, 'hooks/hooks.json')), hooks)
  checkMarketplace(source)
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
    write(config, userConfig)
    get().install()
    const { oldSource, oldCache } = previousMarket(ctx)
    const before = readFileSync(config, 'utf8')
    const version = get().pluginVersion
    write(join(root, 'fail-add'), '')
    assert.throws(() => get().install(), /操作失败/)
    assert.equal(existsSync(source), false)
    assert.equal(existsSync(cache), false)
    assert.equal(readFileSync(config, 'utf8'), before)
    assert.equal(get().installed, true)
    assert.equal(get().incomplete, true)
    for (const path of [join(oldSource, 'plugins/specrune'), join(oldCache, version)])
      assert.deepEqual(JSON.parse(readFileSync(join(path, 'hooks/hooks.json'))), ctx.hooks)
  }))

function goalLifecycle(ctx, codex) {
  const { get, config, script, source, cache } = ctx
  if (!codex) write(script, shim)
  write(config, userConfig)
  const options = codex ? { codex } : {}
  get(options).install()
  const { oldSource, oldCache } = previousMarket(ctx)
  const goal = goalFixture(ctx)
  const plugin = () => get({ ...options, ...goal })
  assert.equal(plugin().incomplete, true)
  plugin().install()
  assert.equal(plugin().incomplete, false)
  assert.equal(existsSync(cache), false)
  assert.equal(existsSync(oldSource), false)
  assert.equal(existsSync(oldCache), false)
  assert.doesNotMatch(readFileSync(config, 'utf8'), /workflow-lite-local/)
  checkMarketplace(source)
  const saved = join(source, 'plugins/specrune')
  const cached = join(dirname(cache), goal.version)
  for (const dir of [saved, cached]) {
    checkIcon(dir)
    const manifest = JSON.parse(readFileSync(join(dir, '.codex-plugin/plugin.json')))
    assert.equal(manifest.skills, './skills/')
    assert.equal(manifest.interface.shortDescription, 'SpecRune Goal')
    for (const path of [
      'hooks/hooks.json',
      'skills/specrune-goal/SKILL.md',
      'skills/specrune-goal/agents/openai.yaml',
      goalScript,
    ])
      assert.deepEqual(readFileSync(join(dir, path)), readFileSync(join(goal.bundleDir, path)))
    if (process.platform !== 'win32') {
      chmodSync(join(dir, goalScript), 0o600)
      assert.equal(plugin().incomplete, true)
      plugin().install()
      assert.ok(statSync(join(dir, goalScript)).mode & 0o100)
      assert.equal(plugin().incomplete, false)
    }
  }
  const missing = join(cached, 'assets/specrune.svg')
  rmSync(missing)
  assert.equal(plugin().incomplete, true)
  assert.equal(plugin().update, false)
  plugin().install()
  assert.equal(plugin().incomplete, false)
  for (const dir of [saved, cached]) {
    const path = join(dir, goalScript)
    write(path, Buffer.alloc(binary.length, 0xff))
    assert.throws(() => plugin().uninstall(), /已修改/)
    write(path, binary)
  }
  plugin().uninstall()
  assert.equal(existsSync(cached), false)
  assert.equal(existsSync(source), false)
  assert.equal(readFileSync(config, 'utf8').trim(), userConfig.trim())
}

test(
  'three-hook market upgrades to a complete Goal plugin, verifies bytes and repairs permissions',
  { timeout: 30_000 },
  () => fixture((ctx) => goalLifecycle(ctx)),
)

test('an existing Goal plugin with the old moon icon upgrades in place at the same version', () =>
  fixture((ctx) => {
    const { get, script, source, cache } = ctx
    write(script, shim)
    const goal = goalFixture(ctx)
    get(goal).install()
    previousMarket(ctx, goal)
    assert.equal(get(goal).incomplete, true)
    assert.equal(get(goal).update, true)
    assert.equal(get(goal).goal, true)
    get(goal).install()
    assert.equal(get(goal).incomplete, false)
    checkMarketplace(source)
    checkIcon(join(source, 'plugins/specrune'))
    checkIcon(join(dirname(cache), goal.version))
  }))

test(
  'real Codex CLI migrates only the ID on an up-to-date Goal install without granting trust',
  { skip: !real || process.platform === 'win32', timeout: 30_000 },
  () =>
    fixture((ctx) => {
      const { get, config, source, cache } = ctx
      const goal = { ...goalFixture(ctx), codex: real }
      get(goal).install()
      const { oldSource, oldCache } = previousMarket(ctx, goal, true)
      const oldTrust =
        '[hooks.state."specrune@workflow-lite-local:hooks/hooks.json:session_start:0:0"]\ntrusted_hash = "unchanged"\n'
      write(config, readFileSync(config, 'utf8') + oldTrust)
      const old = get(goal)
      assert.equal(old.update, true)
      assert.equal(old.goal, true)
      assert.equal(old.pluginVersion, goal.version)
      old.install()
      const after = readFileSync(config, 'utf8')
      assert.ok(after.includes(oldTrust))
      assert.doesNotMatch(after, /hooks\.state\."specrune@specrune:/)
      assert.doesNotMatch(after, /marketplaces\.workflow-lite-local/)
      assert.ok(after.includes(pluginHeader + '\nenabled = true'))
      assert.equal(existsSync(oldSource), false)
      assert.equal(existsSync(oldCache), false)
      const fresh = get(goal)
      assert.equal(fresh.goal, true)
      assert.equal(fresh.incomplete, false)
      checkMarketplace(source)
      for (const dir of [join(source, 'plugins/specrune'), join(dirname(cache), goal.version)]) {
        for (const path of readdirSync(goal.bundleDir, { recursive: true })) {
          const file = join(goal.bundleDir, path)
          if (statSync(file).isFile())
            assert.deepEqual(readFileSync(join(dir, path)), readFileSync(file))
        }
      }
      fresh.install()
      assert.equal(readFileSync(config, 'utf8'), after)
    }),
)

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
    get().install()
    previousMarket(ctx)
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
    const { get, script, config } = ctx
    write(script, shim)
    get().install()
    const { oldSource, oldCache } = previousMarket(ctx)
    const before = readFileSync(config)
    rmSync(oldSource, { recursive: true })
    assert.throws(() => get(), /未受管理/)
    assert.deepEqual(readFileSync(config), before)
    assert.ok(existsSync(oldCache))
  }))

test('migration restores an old Goal install on failure and leaves old trust inactive', () =>
  fixture((ctx) => {
    const { get, script, root, config, source, cache } = ctx
    write(script, shim)
    const goal = goalFixture(ctx)
    get(goal).install()
    const { oldSource, oldCache } = previousMarket(ctx, goal)
    const oldTrust = trust.replace('specrune@specrune', 'specrune@workflow-lite-local')
    const original = readFileSync(config, 'utf8') + oldTrust
    write(config, original)
    const before = get(goal)
    assert.equal(before.installed, true)
    assert.equal(before.update, true)
    const failed = join(root, 'fail-add')
    write(failed, '')
    assert.throws(() => before.install(), /操作失败/)
    assert.equal(readFileSync(config, 'utf8'), original)
    assert.equal(existsSync(source), false)
    assert.equal(existsSync(dirname(cache)), false)
    assert.deepEqual(readFileSync(join(oldCache, goal.version, goalScript)), binary)
    assert.deepEqual(readFileSync(join(oldSource, 'plugins/specrune', goalScript)), binary)
    assert.equal(get(goal).goal, true)
    rmSync(failed)
    write(join(root, 'keep-disabled'), '')
    before.install()
    const after = readFileSync(config, 'utf8')
    assert.ok(after.includes(oldTrust))
    assert.ok(!after.includes(trust))
    assert.ok(after.includes('[plugins."specrune@workflow-lite-local"]\nenabled = false'))
    assert.equal(existsSync(oldSource), false)
    assert.equal(existsSync(oldCache), false)
    assert.equal(get(goal).goal, true)
    assert.equal(get(goal).incomplete, false)
    before.install()
    assert.equal(readFileSync(config, 'utf8'), after)
  }))

test('an old installation can be removed, but conflicts cannot be adopted', () =>
  fixture((ctx) => {
    const { get, script, config, source } = ctx
    write(script, shim)
    get().install()
    const active = readFileSync(config, 'utf8')
    const { oldSource, oldCache } = previousMarket(ctx)
    const preview = get()
    const saved = readFileSync(config, 'utf8')
    for (const entry of [active, '[plugins."specrune@specrune-local"]\nenabled = true\n']) {
      write(config, saved + entry)
      for (const change of [get, preview.install, preview.uninstall])
        assert.throws(() => change(), /其他来源|两个 SpecRune/)
      assert.equal(readFileSync(config, 'utf8'), saved + entry)
      assert.equal(existsSync(source), false)
    }
    write(config, saved)
    const file = join(oldSource, 'plugins/specrune/hooks/hooks.json')
    const data = readFileSync(file)
    write(file, 'user changes')
    assert.throws(() => preview.install(), /文件已修改/)
    assert.equal(readFileSync(file, 'utf8'), 'user changes')
    write(file, data)
    preview.uninstall()
    assert.equal(existsSync(oldSource), false)
    assert.equal(existsSync(oldCache), false)
    assert.equal(get().installed, false)
  }))

test('invalid, incomplete and unrelated bundle files are refused before writing', () =>
  fixture((ctx) => {
    const goal = goalFixture(ctx)
    const { get, root } = ctx
    const manifestPath = join(goal.bundleDir, '.codex-plugin/plugin.json')
    const manifest = readFileSync(manifestPath)
    write(manifestPath, JSON.stringify({ ...JSON.parse(manifest), mcpServers: './other.json' }))
    assert.throws(() => get(goal), /插件清单/)
    write(manifestPath, manifest)
    if (process.platform !== 'win32') {
      chmodSync(join(goal.bundleDir, goalScript), 0o600)
      assert.throws(() => get(goal), /不可执行/)
      chmodSync(join(goal.bundleDir, goalScript), 0o755)
    }
    const path = join(goal.bundleDir, 'hooks/hooks.json')
    const original = JSON.parse(readFileSync(path))
    original.hooks.PreToolUse[0].hooks[0].command = 'unexpected'
    write(path, JSON.stringify(original))
    assert.throws(() => get(goal), /四条 Hook/)
    write(join(goal.bundleDir, 'skills/another/SKILL.md'), 'unexpected')
    assert.throws(() => get(goal), /其他内容/)
    rmSync(join(goal.bundleDir, 'skills/another'), { recursive: true })
    rmSync(join(goal.bundleDir, goalScript))
    assert.throws(() => get(goal), /不完整/)
    assert.equal(existsSync(root), false)
  }))

test(
  'failed Goal upgrade restores the old binary and original execution mode',
  { timeout: 30_000 },
  () =>
    fixture((ctx) => {
      const { get, script, root, cache } = ctx
      write(script, shim)
      const before = goalFixture(ctx)
      const next = goalFixture(ctx, '0.14.0-goal.2')
      write(join(next.bundleDir, goalScript), Buffer.alloc(binary.length, 0xff))
      get(before).install()
      const path = join(dirname(cache), before.version, goalScript)
      if (process.platform !== 'win32') chmodSync(path, 0o750)
      const mode = statSync(path).mode
      write(join(root, 'fail-add'), '')
      assert.throws(() => get(next).install(), /操作失败/)
      assert.deepEqual(readFileSync(path), binary)
      assert.equal(statSync(path).mode, mode)
      assert.equal(get(before).incomplete, false)
    }),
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

test(
  'real Codex CLI upgrades the isolated market to a Goal plugin',
  { skip: !real || process.platform === 'win32', timeout: 30_000 },
  () => fixture((ctx) => goalLifecycle(ctx, real)),
)
