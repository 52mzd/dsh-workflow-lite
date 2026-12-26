// The local marketplace is ours. Codex owns plugin registration, its cache and
// hook trust. Never enable trust, edit the TOML or hand-install into the cache.
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  renameSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { dirname, isAbsolute, join, resolve, toNamespacedPath } from 'node:path'

const currentMarket = {
  market: 'specrune',
  directory: 'specrune-desktop-marketplace',
  ownerFile: '.specrune.json',
}
const legacyMarket = {
  market: 'workflow-lite-local',
  directory: 'workflow-lite-marketplace',
  ownerFile: '.workflow-lite.json',
}
const marketplaceFile = '.agents/plugins/marketplace.json'
const pluginDir = 'plugins/specrune/'
const manifestFile = '.codex-plugin/plugin.json'
const hooksFile = 'hooks/hooks.json'
const validVersion = /^\d+\.\d+\.\d+(?:-[a-zA-Z0-9.-]+)?(?:\+[a-zA-Z0-9.-]+)?$/
const json = (value) => JSON.stringify(value, null, 2) + '\n'
const hash = (value) => createHash('sha256').update(value).digest('hex')
const localPath = (path) => typeof path === 'string' && isAbsolute(path) && !/^[/\\]{2}/.test(path)

function bundle(version, hooks, cli, market, id, ownerFile) {
  const events = hooks?.hooks ?? {}
  if (!validVersion.test(version) || !localPath(cli) || Object.keys(events).length !== 3)
    throw Error('Codex 插件模板或版本无效')
  for (const event of ['SessionStart', 'UserPromptSubmit', 'SubagentStart']) {
    const groups = events[event]
    const commands = groups?.[0]?.hooks
    if (
      !Array.isArray(groups) ||
      groups.length !== 1 ||
      !Array.isArray(commands) ||
      commands.length !== 1 ||
      commands[0]?.type !== 'command' ||
      commands[0].command !== JSON.stringify(resolve(cli)) + ' codex-hook'
    )
      throw Error('无法确认 SpecRune 插件的三条 Hook 命令')
  }
  const files = {
    [marketplaceFile]: json({
      name: market,
      interface: { displayName: 'SpecRune' },
      plugins: [
        {
          name: 'specrune',
          source: { source: 'local', path: './plugins/specrune' },
          policy: { installation: 'AVAILABLE', authentication: 'ON_USE' },
          category: 'Productivity',
        },
      ],
    }),
    [pluginDir + manifestFile]: json({
      name: 'specrune',
      version,
      description: 'SpecRune 会话上下文与工作流 Hooks',
      interface: { displayName: 'SpecRune' },
    }),
    [pluginDir + hooksFile]: json(hooks),
  }
  files[ownerFile] = json({
    id,
    version,
    hashes: Object.fromEntries(Object.entries(files).map(([name, data]) => [name, hash(data)])),
  })
  return files
}

function check(path, directory) {
  const stat = lstatSync(path, { throwIfNoEntry: false })
  if (
    stat &&
    (stat.isSymbolicLink() || !(directory ? stat.isDirectory() : stat.isFile() && stat.nlink === 1))
  )
    throw Error('Codex 插件路径不安全，请核对 ' + path)
  return stat
}

// A repair can supply missing files, but an add/remove must never discard an
// edited file or an unrelated plugin placed in this private marketplace.
function readTree(dir, allowed, prefix = '', files = {}) {
  if (!check(dir, true)) return files
  for (const entry of readdirSync(dir)) {
    const name = prefix + entry
    const path = join(dir, entry)
    if (allowed.includes(name)) {
      if (check(path, false).size > 128 * 1024) throw Error('插件文件过大，请核对 ' + path)
      files[name] = readFileSync(path, 'utf8')
    } else if (allowed.some((file) => file.startsWith(name + '/'))) {
      readTree(path, allowed, name + '/', files)
    } else throw Error('插件目录含其他内容，请先核对 ' + path)
  }
  return files
}

function writeTree(dir, files) {
  for (const [name, data] of Object.entries(files)) {
    const path = join(dir, name)
    mkdirSync(dirname(path), { recursive: true, mode: 0o700 })
    writeFileSync(path, data, { flag: 'wx', mode: 0o600 })
  }
}

// Read only the registrations Codex writes. Check the namespace before the
// key so an unrelated table such as [mcp_servers.specrune.env] stays valid.
const enabledLine = /^(\s*enabled\s*=\s*)(true|false)(\s*(?:#.*)?)$/
function registrations(text, market, id) {
  const markets = new Map()
  const plugins = new Map()
  const invalid = () => {
    throw Error('无法核对 Codex 配置，请检查 SpecRune 的插件和市场登记')
  }
  let body = null
  let section = ''
  for (const raw of text.split('\n')) {
    const line = raw.trim()
    if (!line || line.startsWith('#')) continue
    // Decode escapes only to detect a conflict, never to establish ownership.
    const candidate = line.replace(/\\(?:x|u00|U000000)([\da-fA-F]{2})/g, (_, hex) =>
      String.fromCharCode(Number.parseInt(hex, 16)),
    )
    if (line.startsWith('[')) {
      body = null
      const parent = candidate.match(/^\[\s*["']?(marketplaces|plugins)["']?\s*\]/)
      section = parent?.[1] ?? ''
      const entry = candidate.match(
        /^\[+\s*["']?(marketplaces|plugins)["']?\s*\.\s*["']?([^"'\s.\]]+)/,
      )
      if (!entry) continue
      const plugin = entry[1] === 'plugins'
      if (plugin ? !entry[2].startsWith('specrune@') : entry[2] !== market) continue
      // Nested, duplicate, escaped and non-standard tables cannot be safely removed.
      const header = plugin
        ? line.match(/^\[\s*plugins\s*\.\s*(["'])(specrune@[^"']+)\1\s*\]\s*(?:#.*)?$/)
        : line.match(/^\[\s*marketplaces\s*\.\s*(["']?)([\w-]+)\1\s*\]\s*(?:#.*)?$/)
      const tables = plugin ? plugins : markets
      if (!header || header[2] !== entry[2] || tables.has(header[2])) invalid()
      body = []
      tables.set(header[2], body)
    } else {
      // Reject dotted keys and inline replacements, including within a parent table.
      const namespace = candidate.match(/^["']?(marketplaces|plugins)["']?\s*[.=]/)?.[1] ?? section
      if (namespace === 'plugins' && candidate.includes('specrune@')) invalid()
      if (
        namespace === 'marketplaces' &&
        /(?:^|[\s.{"',])(?:specrune|workflow-lite-local)["']?\s*[.=]/.test(candidate)
      )
        invalid()
      if (body) body.push(line)
    }
  }

  let enabled = null
  for (const [key, lines] of plugins) {
    const flag = lines.length === 1 && lines[0].match(enabledLine)
    if (!flag) invalid()
    const active = flag[2] === 'true'
    if (key === id) enabled = active
    if (active && key !== 'specrune@specrune' && key !== 'specrune@workflow-lite-local')
      throw Error('已启用其他来源的 SpecRune 插件，请先核对 Codex 配置')
  }
  return { listed: markets.get(market) ?? null, enabled }
}

// Codex canonicalizes local sources (notably /var -> /private/var on macOS).
function sourcePath(root, directory) {
  return join(realpathSync.native(root), directory)
}

// Windows Codex can write a namespaced path in TOML and a DOS path in JSON.
function sameSource(value, path) {
  return [path, toNamespacedPath(path)].some(
    (expected) => value === JSON.stringify(expected) || value === "'" + expected + "'",
  )
}

function localMarket(listed, root, directory) {
  const path = sourcePath(root, directory)
  return (
    listed.length === 2 &&
    listed.some((line) => /^source_type\s*=\s*(?:"local"|'local')\s*(?:#.*)?$/.test(line)) &&
    listed.some((line) => {
      const match = line.trim().match(/^source\s*=\s*(.+)$/)
      return match && sameSource(match[1], path)
    })
  )
}

// Only ignore the exact registrations emitted by Codex. An extra key, comment
// or nested table (even in our own section) must survive a failed command.
function outsideRegistrations(text, path, market, id) {
  const lines = text.replaceAll('\r\n', '\n').split('\n')
  const rest = []
  for (let i = 0; i < lines.length; i++) {
    if (
      lines[i] === `[marketplaces.${market}]` &&
      lines[i + 1] === 'source_type = "local"' &&
      lines[i + 2]?.startsWith('source = ') &&
      sameSource(lines[i + 2].slice(9), path)
    )
      i += 2
    else if (lines[i] === `[plugins."${id}"]` && /^enabled = (true|false)$/.test(lines[i + 1])) i++
    else {
      rest.push(lines[i])
      continue
    }
    // Codex inserts an empty line before a new table and terminates the file.
    if (rest.at(-1) === '') rest.pop()
  }
  return rest.join('\n').replace(/\n+$/, '')
}

function cliCommand(codex, root, ...args) {
  const argv = ['plugin', ...args, '--json']
  if (process.platform === 'win32' && /\.cmd$/i.test(codex)) {
    const script = join(dirname(codex), 'node_modules', '@openai', 'codex', 'bin', 'codex.js')
    if (!check(script, false)) throw Error('未找到 Codex CLI 的 npm 入口')
    argv.unshift(script)
    codex = process.execPath
  }
  const result = spawnSync(codex, argv, {
    cwd: root,
    env: { ...process.env, CODEX_HOME: root },
    windowsHide: true,
    timeout: 12_000,
    encoding: 'utf8',
    maxBuffer: 512 * 1024,
  })
  if (result.error || result.status !== 0)
    throw Error(
      'Codex 插件操作失败：' +
        (result.error?.message || result.stderr.trim().slice(0, 400) || args[0]),
    )
  return JSON.parse(result.stdout)
}

function registration({ root, cli, version, hooks, codex }, { market, directory, ownerFile }) {
  const id = 'specrune@' + market
  const source = join(root, directory)
  const cache = join(root, 'plugins', 'cache', market, 'specrune')
  const config = join(root, 'config.toml')
  const expected = bundle(version, hooks, cli, market, id, ownerFile)

  function validOwner(owner) {
    if (owner?.id !== id || !validVersion.test(owner.version) || !owner.hashes) return false
    const files = Object.keys(expected).filter((name) => name !== ownerFile)
    return (
      Object.keys(owner.hashes).length === files.length &&
      files.every((name) => /^[0-9a-f]{64}$/.test(owner.hashes[name]))
    )
  }

  function checkPaths() {
    for (const dir of [
      root,
      join(root, 'plugins'),
      join(root, 'plugins', 'cache'),
      dirname(cache),
      cache,
    ])
      check(dir, true)
  }

  function inspect() {
    checkPaths()
    const configStat = check(config, false)
    const text = configStat ? readFileSync(config, 'utf8') : ''
    const { listed, enabled } = registrations(text, market, id)
    if (listed !== null && !localMarket(listed, root, directory))
      throw Error('Codex 已配置其他同名插件市场，请核对 ' + config)
    const files = readTree(source, Object.keys(expected))
    const owner = files[ownerFile] && JSON.parse(files[ownerFile])
    const needsOwner = check(source, true) || (market === legacyMarket.market && listed !== null)
    if (files[ownerFile] !== undefined ? !validOwner(owner) : needsOwner)
      throw Error('已有未受管理的 SpecRune 插件目录，请先核对 ' + source)
    for (const [name, data] of Object.entries(files)) {
      if (name !== ownerFile && owner.hashes?.[name] !== hash(data))
        throw Error('插件文件已修改，请先核对 ' + join(source, name))
    }
    const old = owner?.version ?? version
    const cached = readTree(cache, [old + '/' + manifestFile, old + '/' + hooksFile])
    for (const [name, data] of Object.entries(cached)) {
      const rel = pluginDir + name.slice(old.length + 1)
      if (hash(data) !== (owner ? owner.hashes?.[rel] : hash(expected[rel])))
        throw Error('Codex 插件缓存已修改，请先核对 ' + join(cache, name))
    }
    // Codex can leave a disabled entry and its hook preferences after removal.
    if (!owner && listed === null && (enabled || Object.keys(cached).length))
      throw Error('已存在其他来源的 Codex 插件，请核对 ' + id)
    const installed = !!owner || listed !== null
    const ready =
      !!(owner && listed && enabled) &&
      Object.keys(expected).every((name) => files[name] === expected[name]) &&
      Object.keys(cached).length === 2
    return {
      installed,
      incomplete: installed && !ready,
      listed: listed !== null,
      cached,
      text,
      configStat,
    }
  }

  function apply(install, before, replacement) {
    if (before.installed === install && (!install || !before.incomplete)) return
    if (!localPath(codex)) throw Error('未找到支持原生插件的 Codex CLI')
    mkdirSync(root, { recursive: true, mode: 0o700 })
    const stage = mkdtempSync(join(root, '.specrune-install-'))
    const previous = join(stage, 'previous')
    const command = (...args) => cliCommand(codex, root, ...args)
    let changed = false
    let cleaned = false
    try {
      if (install) {
        const next = join(stage, 'next')
        writeTree(next, expected)
        if (check(source, true)) renameSync(source, previous)
        renameSync(next, source)
        changed = true
        const result = command('marketplace', 'add', source)
        if (
          result.marketplaceName !== market ||
          resolve(result.installedRoot) !== sourcePath(root, directory)
        )
          throw Error('Codex 市场安装目录不匹配')
        const added = command('add', id)
        const after = inspect()
        if (
          added.pluginId !== id ||
          added.version !== version ||
          !after.installed ||
          after.incomplete
        )
          throw Error('Codex 未启用完整的 SpecRune 插件')
      } else {
        changed = true
        if (command('remove', id).pluginId !== id) throw Error('Codex 插件未移除')
        if (before.listed && command('marketplace', 'remove', market).marketplaceName !== market)
          throw Error('Codex 插件市场未移除')
        if (check(source, true)) renameSync(source, previous)
        if (inspect().installed) throw Error('Codex 插件仍已登记')
        // Keep the old files and registration snapshot until the replacement
        // passes its own checks. A failed add unwinds both transactions.
        if (replacement) replacement()
      }
      cleaned = true
    } catch (error) {
      try {
        if (changed && install) renameSync(source, join(stage, 'failed'))
        if (check(previous, true)) renameSync(previous, source)
        if (changed) restore(before, stage)
        cleaned = true
      } catch (rollback) {
        throw Error(`Codex 插件回退失败，请检查 ${stage} 和安装备份：${rollback.message}`, {
          cause: error,
        })
      }
      throw error
    } finally {
      // Do not discard the original directory if its rollback failed.
      if (cleaned) rmSync(stage, { recursive: true, force: true })
    }
  }

  function restore(before, stage) {
    checkPaths()
    restoreCache(before, stage)
    const saved = join(stage, 'config.toml')
    if (before.configStat)
      writeFileSync(saved, before.text, { mode: before.configStat.mode & 0o777 })
    const path = sourcePath(root, directory)
    const previous = outsideRegistrations(before.text, path, market, id)
    const current = check(config, false)
    const text = current ? readFileSync(config, 'utf8') : ''
    if (!!current === !!before.configStat && text === before.text) return
    if (outsideRegistrations(text, path, market, id) !== previous)
      throw Error('Codex 配置同时被修改，已保留现场，请核对 ' + config)
    if (before.configStat) renameSync(saved, config)
    else rmSync(config, { force: true })
  }

  function restoreCache(before, stage) {
    // A failed update may have already removed the last working cache.
    // Validate its exact shape again before restoring the previous bytes.
    const allowed = [
      ...Object.keys(before.cached),
      version + '/' + manifestFile,
      version + '/' + hooksFile,
    ]
    const after = readTree(cache, allowed)
    if (json(after) === json(before.cached)) return
    for (const [name, data] of Object.entries(after)) {
      const ours = pluginDir + name.slice(version.length + 1)
      if (
        data !== before.cached[name] &&
        !(name.startsWith(version + '/') && data === expected[ours])
      )
        throw Error('Codex 插件缓存同时被修改，请核对 ' + join(cache, name))
    }
    if (check(cache, true)) renameSync(cache, join(stage, 'failed-cache'))
    writeTree(cache, before.cached)
  }

  return { inspect, apply, path: join(source, pluginDir, hooksFile) }
}

export function codexPlugin(options) {
  const { root } = options
  if (!localPath(root) || dirname(root) === root || root !== resolve(root))
    throw Error('CODEX_HOME 必须是本机用户目录')
  const current = registration(options, currentMarket)
  const legacy = registration(options, legacyMarket)

  // Recheck both names at execution time, including after a dry run. Never
  // register a second set of hooks alongside an independent CLI installation.
  function state() {
    const active = current.inspect()
    const old = legacy.inspect()
    if (old.installed && active.installed)
      throw Error('同时存在新旧 SpecRune 市场，请先核对 Codex 配置')
    return old.installed ? { selected: legacy, info: old } : { selected: current, info: active }
  }

  function change(install) {
    const { selected, info } = state()
    if (!install || selected === current) return selected.apply(install, info)
    legacy.apply(false, info, () => {
      const next = state()
      if (next.info.installed) throw Error('Codex 配置同时被修改，请核对 SpecRune 插件')
      current.apply(true, next.info)
    })
  }

  const { selected, info } = state()
  return {
    installed: info.installed,
    incomplete: selected === legacy || info.incomplete,
    path: current.path,
    install: () => change(true),
    uninstall: () => change(false),
  }
}
