// WL_REAL_SPECRUNE=1 node --test panel/skills.integration.mjs
// Uses the installed CLI (or WF_SPECRUNE) and downloads its pinned host installers.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { delimiter, isAbsolute, join, resolve } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const skip = process.env.WL_REAL_SPECRUNE !== '1'
const entry = fileURLToPath(new URL('./host.mjs', import.meta.url))

function snapshot(path) {
  if (!existsSync(path)) return null
  if (!statSync(path).isDirectory()) return readFileSync(path)
  return Object.fromEntries(readdirSync(path).map((name) => [name, snapshot(join(path, name))]))
}

function panel(t, customHome = false) {
  const tmp = realpathSync(mkdtempSync(join(tmpdir(), 'panel-skills-')))
  t.after(() => rmSync(tmp, { recursive: true, force: true }))
  const home = join(tmp, 'home')
  const cwd = join(tmp, 'state')
  const dir = join(tmp, '临时 project')
  const codex = customHome ? join(tmp, '自定义 Codex & user') : join(home, '.codex')
  for (const path of [home, cwd, dir]) mkdirSync(path)
  const cli = process.env.WF_SPECRUNE
    ? resolve(process.env.WF_SPECRUNE)
    : process.env.PATH.split(delimiter)
        .filter(isAbsolute)
        .flatMap((path) =>
          ['specrune', 'specrune.exe', 'specrune.cmd'].map((name) => join(path, name)),
        )
        .find(existsSync)
  assert.ok(cli, 'Set WF_SPECRUNE to the installed SpecRune CLI')
  // The panel filters npm_config_* before launching npx. Its default cache
  // lives under this private HOME (LOCALAPPDATA on Windows).
  const env = {
    PATH: process.env.PATH,
    HOME: home,
    USERPROFILE: home,
    LOCALAPPDATA: home,
    APPDATA: home,
    TMPDIR: tmp,
    TEMP: tmp,
    TMP: tmp,
    DSH_HOME: cwd,
    SPECRUNE_BIN_APP: cli,
    ...(customHome && { CODEX_HOME: codex }),
  }
  for (const key of ['SystemRoot', 'COMSPEC', 'PATHEXT', 'WINDIR'])
    if (process.env[key]) env[key] = process.env[key]
  function request(method, route, query, expectError = false) {
    const path = '/specrune/' + route + '?' + new URLSearchParams(query)
    const roots = query.dir || (route === 'host' && query.host === 'codex') ? [dir] : []
    const input = JSON.stringify({ id: 1, method, path, roots, active: query.dir }) + '\n'
    const { result } = JSON.parse(execFileSync(process.execPath, [entry], { cwd, env, input }))
    if (expectError) return result.error
    assert.ok(!result.error, path + ' ' + result.error)
    return result
  }
  function post(route, query, expected = true) {
    const result = request('POST', route, query)
    assert.equal(result.ok, expected, route + ' ' + JSON.stringify(result))
    return result
  }
  const projectHosts = () => request('GET', 'hosts', { dir, pscope: 1, codex: 1 }).hosts
  const skills = () => [
    snapshot(join(home, '.agents')),
    snapshot(join(home, '.claude/skills')),
    snapshot(join(dir, '.agents')),
    snapshot(join(dir, '.claude/skills')),
    snapshot(join(dir, '.specrune/.state/skills.json')),
  ]
  const files = () => [
    ...skills(),
    snapshot(join(home, '.codex')),
    customHome && snapshot(codex),
    snapshot(join(dir, '.codex')),
    snapshot(join(dir, '.specrune/.state/plugins')),
  ]
  function apply(route, query) {
    const before = files()
    post(route, { ...query, dry: 1 })
    assert.deepEqual(files(), before, 'preview changed the host or skills')
    post(route, query)
    if (customHome || route !== 'host' || query.host !== 'codex' || query.dir)
      assert.equal(existsSync(join(home, '.codex')), false)
  }
  const conflict = (query) => request('POST', 'host', query, true)
  return { home, dir, codex, post, apply, skills, projectHosts, conflict }
}

function checkSkills(root, scope, installed = true, adapter = 'codex') {
  const path = join(root, '.agents/skills')
  const manifest =
    scope === 'global'
      ? join(path, '.specrune-managed.json')
      : join(root, '.specrune/.state/skills.json')
  assert.equal(existsSync(path), installed, path)
  assert.equal(existsSync(manifest), installed, manifest)
  if (!installed) return
  const names = readdirSync(path).filter((name) => name.startsWith('specrune-'))
  if (adapter === 'codex') assert.equal(names.length, 11)
  assert.ok(names.includes('specrune-before-dev'))
  for (const name of names) assert.ok(statSync(join(path, name, 'SKILL.md')).size > 0)
  assert.deepEqual(JSON.parse(readFileSync(manifest)).adapters, [adapter])
}

test(
  'standalone global Codex skills preserve a user skill without an open project',
  { skip },
  (t) => {
    const { home, apply } = panel(t)
    const custom = join(home, '.agents/skills/specrune-before-dev')
    mkdirSync(custom, { recursive: true })
    writeFileSync(join(custom, 'SKILL.md'), 'mine')
    apply('skills', { host: 'codex', scope: 'global', verb: 'install' })
    checkSkills(home, 'global')
    assert.equal(readFileSync(join(custom, 'SKILL.md'), 'utf8'), 'mine')
  },
)

const pluginHooks = (codex) =>
  join(codex, 'specrune-desktop-marketplace/plugins/specrune/hooks/hooks.json')

for (const custom of [false, true]) {
  test(
    `global Codex host installs global Skills with ${custom ? 'custom' : 'default'} CODEX_HOME`,
    { skip },
    (t) => {
      const { home, dir, codex, apply, skills, post } = panel(t, custom)
      const agents = join(codex, 'agents')
      const hooks = join(codex, 'hooks.json')
      const state = join(codex, 'specrune-install.json')
      const mine = { hooks: [{ type: 'command', command: 'echo mine' }] }
      const original = { description: 'my hooks', hooks: { SessionStart: [mine] } }
      mkdirSync(agents, { recursive: true })
      writeFileSync(hooks, JSON.stringify(original))
      writeFileSync(join(codex, 'config.toml'), '# keep')
      writeFileSync(join(agents, 'mine.toml'), 'mine')
      const install = { host: 'codex', verb: 'install', skills: 'global' }
      const preview = post('host', { ...install, dry: 1 })
      assert.match(preview.out, /Codex 原生插件 SpecRune$/m)
      assert.doesNotMatch(preview.out, /workflow-lite-local/)
      assert.match(preview.out, /hooks\.json/)
      assert.match(preview.out, /Codex \/hooks/)
      assert.ok(!preview.err.includes('npx specrune-codex'))
      apply('host', install)
      assert.equal(JSON.parse(readFileSync(state)).host, 'codex')
      const events = JSON.parse(readFileSync(pluginHooks(codex))).hooks
      assert.deepEqual(JSON.parse(readFileSync(hooks)), original)
      assert.equal(Object.keys(events).length, 3)
      for (const key of ['SessionStart', 'UserPromptSubmit', 'SubagentStart']) {
        const commands = events[key].flatMap((group) => group.hooks)
        assert.equal(commands.filter((entry) => entry.command.endsWith(' codex-hook')).length, 1)
      }
      assert.equal(readdirSync(agents).length, 4)
      assert.deepEqual(snapshot(dir), {})
      assert.equal(existsSync(join(home, '.specrune')), false)
      checkSkills(home, 'global')
      // A stale or repeated project action cannot install duplicate hooks.
      post('project/init', { dir, developer: 'tester' })
      const blocked = post('host', { ...install, dir, pscope: 1, dry: 1 }, false)
      assert.match(blocked.err, /全局/)
      assert.equal(existsSync(join(dir, '.codex')), false)
      const before = skills()
      writeFileSync(join(agents, 'specrune-check.toml'), 'edited')
      apply('host', { host: 'codex', verb: 'uninstall', skills: 'none' })
      assert.deepEqual(snapshot(agents), {
        'mine.toml': Buffer.from('mine'),
        'specrune-check.toml': Buffer.from('edited'),
      })
      assert.match(readFileSync(join(codex, 'config.toml'), 'utf8'), /# keep/)
      assert.deepEqual(JSON.parse(readFileSync(hooks)), original)
      assert.deepEqual(skills(), before)
      assert.equal(existsSync(state), false)
    },
  )
}

test('Codex project hooks must be retired before global plugin installation', { skip }, (t) => {
  const { dir, codex, post, projectHosts, skills, conflict } = panel(t)
  post('project/init', { dir, developer: 'tester' })
  const install = { host: 'codex', verb: 'install', skills: 'global' }
  const local = { ...install, dir, pscope: 1 }
  post('host', local)
  const before = skills()
  const agents = snapshot(join(dir, '.codex/agents'))
  const old = JSON.parse(readFileSync(join(dir, '.codex/hooks.json'))).hooks
  for (const query of [{ ...install, dry: 1 }, install]) {
    assert.match(conflict(query), /重复注入/)
    assert.equal(existsSync(codex), false)
  }
  post('host', { ...local, verb: 'uninstall', skills: 'none' })
  assert.equal(existsSync(join(dir, '.codex/hooks.json')), false)
  assert.equal(existsSync(join(dir, '.specrune/.state/plugins/codex.json')), false)
  const result = post('host', install)
  assert.equal(result.status.hookPlugin, 'ready')
  assert.deepEqual(snapshot(join(codex, 'agents')), agents)
  assert.deepEqual(JSON.parse(readFileSync(pluginHooks(codex))).hooks, old)
  assert.equal(existsSync(join(codex, 'hooks.json')), false)
  const hosts = projectHosts().filter((h) => h.host === 'codex')
  assert.deepEqual(
    hosts.map((h) => [h.scope, h.installed, h.error]),
    [
      ['project', false, undefined],
      ['global', true, undefined],
    ],
  )
  assert.deepEqual(skills(), before)
})

test(
  'legacy migration keeps unrelated hooks and leaves agents and Skills intact',
  { skip },
  (t) => {
    const { codex, post, skills, projectHosts } = panel(t)
    const install = { host: 'codex', verb: 'install', skills: 'global' }
    post('host', install)
    const state = join(codex, 'specrune-install.json')
    const original = readFileSync(state)
    const agents = join(codex, 'agents')
    const existing = snapshot(agents)
    const { hooks } = JSON.parse(readFileSync(pluginHooks(codex)))
    post('host', { host: 'codex', verb: 'uninstall', skills: 'none' })
    mkdirSync(agents, { recursive: true })
    for (const [name, data] of Object.entries(existing)) writeFileSync(join(agents, name), data)
    writeFileSync(state, original)
    const file = join(codex, 'hooks.json')
    const mine = { type: 'command', command: 'echo keep' }
    hooks.SessionStart[0].hooks.push(mine)
    writeFileSync(file, JSON.stringify({ description: 'mine', hooks }))
    const before = skills()
    assert.equal(
      projectHosts().find((h) => h.host === 'codex' && h.scope === 'global').hookPlugin,
      'legacy',
    )
    const legacy = readFileSync(file)
    // Hooks that share the executable can have intentionally different
    // triggers. Do not broaden their scope by replacing them with defaults.
    for (const mutate of [
      (events) => {
        events.SubagentStart[0].matcher = '^specrune_check$'
      },
      (events) => {
        events.SessionStart[0].hooks[0].timeout = 77
      },
      (events) => {
        events.Stop = events.SessionStart
      },
    ]) {
      const modified = JSON.parse(legacy)
      mutate(modified.hooks)
      writeFileSync(file, JSON.stringify(modified))
      const saved = snapshot(codex)
      for (const change of [
        { ...install, dry: 1 },
        install,
        { host: 'codex', verb: 'uninstall', skills: 'none' },
      ]) {
        assert.match(post('host', change, false).err, /自定义/)
        assert.deepEqual(snapshot(codex), saved)
      }
    }
    writeFileSync(file, legacy)
    assert.match(post('host', { ...install, dry: 1 }).out, /迁移到/)
    assert.deepEqual(readFileSync(file), legacy)
    assert.equal(existsSync(pluginHooks(codex)), false)
    assert.equal(post('host', install).status.hookPlugin, 'ready')
    assert.deepEqual(JSON.parse(readFileSync(file)), {
      description: 'mine',
      hooks: { SessionStart: [{ ...hooks.SessionStart[0], hooks: [mine] }] },
    })
    assert.deepEqual(snapshot(agents), existing)
    assert.deepEqual(readFileSync(state), original)
    assert.deepEqual(skills(), before)
  },
)

test('even a manifest-only global Codex installation can be cleaned up', { skip }, (t) => {
  const { codex, post, projectHosts } = panel(t)
  const result = post('host', { host: 'codex', verb: 'install', skills: 'global' })
  assert.equal(result.status.installed, true)
  assert.ok(!result.status.incomplete)
  const path = pluginHooks(codex)
  rmSync(path)
  const expectPartial = () => {
    const row = projectHosts().find((r) => r.host === 'codex' && r.scope === 'global')
    assert.equal(row.installed, true)
    assert.equal(row.incomplete, true)
  }
  expectPartial()
  rmSync(join(codex, 'agents'), { recursive: true })
  expectPartial()
  const removal = post('host', { host: 'codex', verb: 'uninstall', skills: 'none' })
  assert.equal(removal.status.installed, false)
  assert.equal(existsSync(join(codex, 'specrune-install.json')), false)
})

test('global Codex rejects conflicts before writing any files', { skip }, (t) => {
  const { codex, dir, post } = panel(t)
  const install = { host: 'codex', verb: 'install', skills: 'global' }
  const agents = join(codex, 'agents')
  mkdirSync(agents, { recursive: true })
  const conflict = join(agents, 'specrune-check.toml')
  writeFileSync(conflict, 'mine')
  const before = snapshot(codex)
  for (const query of [{ ...install, dry: 1 }, install]) {
    const result = post('host', query, false)
    assert.match(result.err, /specrune-check.toml/)
    assert.deepEqual(snapshot(codex), before)
  }
  rmSync(agents, { recursive: true })
  symlinkSync(dir, agents, 'junction')
  post('host', install, false)
  assert.deepEqual(snapshot(dir), {})
  assert.deepEqual(readdirSync(codex), ['agents'])
})

test('Codex can recover global skills without rewriting the host', { skip }, (t) => {
  const { home, dir, post, apply } = panel(t)
  post('project/init', { dir, developer: 'tester' })
  const request = { dir, host: 'codex', pscope: 1, verb: 'install', skills: 'global' }
  post('host', { ...request, dry: 1 })
  const blocker = join(home, '.agents')
  writeFileSync(blocker, 'mine')
  const result = post('host', request, false)
  assert.equal(result.status.installed, true)
  assert.match(result.err, /specrune skills install --adapter codex --scope global/)
  assert.doesNotMatch(result.err, /npx specrune-codex/)
  assert.match(result.err, /宿主已安装.*「全局」.*「更新 Skills」/)
  assert.equal(readFileSync(blocker, 'utf8'), 'mine')
  const host = snapshot(join(dir, '.codex'))
  rmSync(blocker)
  apply('skills', { host: 'codex', scope: 'global', verb: 'install' })
  assert.deepEqual(snapshot(join(dir, '.codex')), host)
  checkSkills(home, 'global')
  checkSkills(dir, 'project', false)
})

test(
  'Claude Code installs shared Skills and preserves pre-existing project Skills across reinstallation',
  { skip },
  (t) => {
    const { home, dir, post, projectHosts, skills } = panel(t)
    post('project/init', { dir, developer: 'tester' })
    const host = { dir, host: 'claude', pscope: 1 }
    const installed = () => {
      const rows = projectHosts()
      const row = rows.find((r) => r.host === 'claude' && r.dir === dir && r.scope === 'project')
      assert.ok(row && !row.error, JSON.stringify(rows))
      return row.installed
    }
    const extra = join(dir, '.claude/skills')
    mkdirSync(join(extra, 'custom'), { recursive: true })
    writeFileSync(join(extra, 'custom/SKILL.md'), 'mine')
    const retained = snapshot(extra)
    post('host', { ...host, verb: 'install', skills: 'global' })
    assert.equal(installed(), true)
    checkSkills(home, 'global', true, 'claude')
    checkSkills(dir, 'project', false)
    assert.ok(snapshot(join(home, '.claude/skills')))
    assert.deepEqual(snapshot(extra), retained)
    const before = skills()
    post('host', { ...host, verb: 'uninstall', skills: 'none' })
    assert.deepEqual(snapshot(extra), retained)
    assert.equal(installed(), false)
    post('host', { ...host, verb: 'install', skills: 'global' })
    assert.equal(installed(), true)
    assert.deepEqual(skills(), before)
    assert.deepEqual(snapshot(extra), retained)
  },
)

for (const legacy of [true, false]) {
  test(
    `Codex project install from ${legacy ? 'legacy' : 'studio'} client always shares Skills`,
    { skip },
    (t) => {
      const { home, dir, post, apply, skills } = panel(t)
      post('project/init', { dir, developer: 'tester' })
      const host = { dir, host: 'codex', ...(!legacy && { pscope: 1 }) }
      apply('host', { ...host, verb: 'install', ...(!legacy && { skills: 'global' }) })
      checkSkills(home, 'global')
      checkSkills(dir, 'project', false)
      const manifest = JSON.parse(readFileSync(join(dir, '.specrune/.state/plugins/codex.json')))
      assert.equal(manifest.skills.scope, 'global')
      const agents = join(dir, '.codex/agents')
      const hooks = join(dir, '.codex/hooks.json')
      assert.deepEqual(readdirSync(agents).sort(), [
        'specrune-check.toml',
        'specrune-implement.toml',
        'specrune-research.toml',
      ])
      const events = JSON.parse(readFileSync(hooks)).hooks
      assert.deepEqual(Object.keys(events).sort(), [
        'SessionStart',
        'SubagentStart',
        'UserPromptSubmit',
      ])
      for (const groups of Object.values(events)) {
        const entries = groups.flatMap((group) => group.hooks)
        assert.equal(entries.length, 1)
        assert.match(entries[0].command, / codex-hook$/)
      }
      writeFileSync(join(agents, 'mine.toml'), 'mine')
      writeFileSync(join(agents, 'specrune-check.toml'), 'edited')
      const before = skills()
      apply('host', { ...host, verb: 'uninstall', ...(!legacy && { skills: 'none' }), force: 1 })
      assert.deepEqual(skills(), before)
      assert.deepEqual(snapshot(agents), { 'mine.toml': Buffer.from('mine') })
      assert.equal(existsSync(hooks), false)
      assert.equal(existsSync(join(dir, '.specrune/.state/plugins/codex.json')), false)
    },
  )
}

for (const host of ['pi', 'opencode', 'claude']) {
  test(`${host} shares Skills for both host scopes and keeps them on removal`, { skip }, (t) => {
    const { home, dir, post, skills } = panel(t)
    post('project/init', { dir, developer: 'tester' })
    for (const scope of [{ dir, pscope: 1 }, {}]) {
      const before = skills()
      const install = { host, ...scope, verb: 'install', skills: 'global' }
      post('host', { ...install, dry: 1 })
      assert.deepEqual(skills(), before)
      const result = post('host', install)
      assert.equal(result.status.installed, true)
      checkSkills(home, 'global', true, host)
      checkSkills(dir, 'project', false)
      assert.equal(existsSync(join(dir, '.claude/skills')), false)
      const installed = skills()
      post('host', { host, ...scope, verb: 'uninstall', skills: 'none' })
      assert.deepEqual(skills(), installed)
    }
  })
}
