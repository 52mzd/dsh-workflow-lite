// The local marketplace is ours. Codex owns plugin registration, its cache and
// hook trust. Never enable trust, edit the TOML or hand-install into the cache.
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  chmodSync,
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
import { isDeepStrictEqual } from 'node:util'
import { isHostVersion } from './subprocess.mjs'

const targetMarket = marketplace('specrune', 'specrune-desktop-marketplace', '.specrune.json')
const legacy = marketplace(
  'workflow-lite-local',
  'workflow-lite-marketplace',
  '.workflow-lite.json',
)
const marketplaceFile = '.agents/plugins/marketplace.json'
const pluginDir = 'plugins/specrune/'
const manifestFile = '.codex-plugin/plugin.json'
const hooksFile = 'hooks/hooks.json'
const appIcon = 'assets/specrune.svg'
const oldIcon = 'assets/moon-phase.svg'
const skill = 'skills/specrune-goal'
const executable = skill + '/scripts/specrune-goal'
const goalFiles = [
  manifestFile,
  hooksFile,
  appIcon,
  skill + '/SKILL.md',
  skill + '/agents/openai.yaml',
  executable,
]
const supportedFiles = [...goalFiles, oldIcon]
const iconSource = new URL('./vendor/codex/' + appIcon, import.meta.url)
const ownedFiles = [marketplaceFile, ...supportedFiles.map((name) => pluginDir + name)]
const ownerLayouts = [
  [manifestFile, hooksFile],
  [manifestFile, hooksFile, appIcon],
  goalFiles.map((name) => (name === appIcon ? oldIcon : name)),
  goalFiles,
].map((files) => [marketplaceFile, ...files.map((name) => pluginDir + name)])
const json = (value) => ({ data: Buffer.from(JSON.stringify(value, null, 2) + '\n'), mode: 0o600 })
const hash = (value) => createHash('sha256').update(value).digest('hex')
const localPath = (path) => typeof path === 'string' && isAbsolute(path) && !/^[/\\]{2}/.test(path)

// SyntaxError can quote the input, including private configuration.
function parsePluginJson(data, source) {
  try {
    return JSON.parse(data)
  } catch {
    throw Error(source + ' 不是有效的 JSON，请核对后重试。')
  }
}

// A supported installation can lose files or executable bits. Its ownership
// record must still describe one complete release, with no unrecognized data.
function validOwner(owner, id) {
  if (owner?.id !== id || !isHostVersion(owner.version) || Object.keys(owner).length !== 3)
    return false
  const { hashes } = owner
  if (!hashes || typeof hashes !== 'object' || Array.isArray(hashes)) return false
  const count = Object.keys(hashes).length
  return ownerLayouts.some(
    (files) =>
      files.length === count &&
      files.every(
        (name) => typeof hashes[name] === 'string' && /^[a-f0-9]{64}$/.test(hashes[name]),
      ),
  )
}

function pluginInterface(shortDescription) {
  const icon = './' + appIcon
  return {
    displayName: 'SpecRune',
    shortDescription,
    category: 'Productivity',
    developerName: 'SpecRune',
    composerIcon: icon,
    composerIconDark: icon,
    logo: icon,
    logoDark: icon,
    brandColor: '#242943',
  }
}

// Only accept the fixed export of specrune-codex. In particular, a directory
// supplied to the exporter cannot introduce other plugin entry points.
function goalBundle(dir, version, hooks, cli) {
  if (!localPath(dir)) throw Error('Codex 插件包目录无效')
  const files = readTree(dir, goalFiles)
  if (!goalFiles.every((name) => files[name]?.data.length) || !runnable(files[executable]))
    throw Error('Codex 本地插件包不完整或 Goal 程序不可执行')

  const manifest = JSON.parse(files[manifestFile].data)
  const description = manifest?.description
  const shortDescription = manifest?.interface?.shortDescription
  if (
    typeof description !== 'string' ||
    typeof shortDescription !== 'string' ||
    !isDeepStrictEqual(manifest, {
      name: 'specrune',
      version,
      description,
      skills: './skills/',
      interface: pluginInterface(shortDescription),
    })
  )
    throw Error('Codex 本地插件清单与预期不符')

  // exportBundle quotes shell metacharacters in a CLI path as well as spaces.
  const expected = structuredClone(hooks)
  const quoted = '"' + cli.replace(/["$\\\x60]/g, '\\$&') + '"'
  for (const [group] of Object.values(expected.hooks))
    group.hooks[0].command = quoted + ' codex-hook'
  expected.hooks.PreToolUse = [
    {
      matcher: 'Bash',
      hooks: [{ type: 'command', command: '"${PLUGIN_ROOT}/' + executable + '" hook', timeout: 5 }],
    },
  ]
  if (!isDeepStrictEqual(JSON.parse(files[hooksFile].data), expected))
    throw Error('无法确认 Codex 本地插件的四条 Hook 命令')
  if (!files[appIcon].data.equals(readFileSync(iconSource)))
    throw Error('Codex 插件图标与内置版本不符')
  return files
}

function bundle(version, hooks, cli, bundleDir) {
  const { market, id, ownerFile } = targetMarket
  const events = hooks?.hooks ?? {}
  if (!isHostVersion(version) || !localPath(cli) || Object.keys(events).length !== 3)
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
  const description = 'SpecRune 会话上下文与工作流 Hooks'
  const payload =
    bundleDir !== undefined
      ? goalBundle(bundleDir, version, hooks, cli)
      : {
          [manifestFile]: json({
            name: 'specrune',
            version,
            description,
            interface: pluginInterface(description),
          }),
          [hooksFile]: json(hooks),
          [appIcon]: { data: readFileSync(iconSource), mode: 0o600 },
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
  }
  for (const [name, file] of Object.entries(payload))
    files[pluginDir + name] = { data: file.data, mode: name === executable ? 0o755 : 0o600 }
  files[ownerFile] = json({
    id,
    version,
    hashes: Object.fromEntries(Object.entries(files).map(([name, { data }]) => [name, hash(data)])),
  })
  return { files, payload }
}

function runnable(file) {
  return file && (process.platform === 'win32' || (file.mode & 0o100) !== 0)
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
      const stat = check(path, false)
      const binary = name === executable || name.endsWith('/' + executable)
      if (stat.size > (binary ? 16 * 1024 * 1024 : 128 * 1024))
        throw Error('插件文件过大，请核对 ' + path)
      files[name] = { data: readFileSync(path), mode: stat.mode & 0o777 }
    } else if (allowed.some((file) => file.startsWith(name + '/'))) {
      readTree(path, allowed, name + '/', files)
    } else throw Error('插件目录含其他内容，请先核对 ' + path)
  }
  return files
}

function writeTree(dir, files) {
  for (const [name, { data, mode }] of Object.entries(files)) {
    const path = join(dir, name)
    mkdirSync(dirname(path), { recursive: true, mode: 0o700 })
    writeFileSync(path, data, { flag: 'wx', mode })
    // Preserve the original cache permissions even under the host's 0077 umask.
    if (process.platform !== 'win32') chmodSync(path, mode)
  }
}

function marketplace(market, directory, ownerFile) {
  const id = 'specrune@' + market
  return {
    market,
    id,
    directory,
    ownerFile,
    header: new RegExp(String.raw`^\[\s*plugins\s*\.\s*(?:"${id}"|'${id}')\s*\]\s*(?:#.*)?$`),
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

// Codex reports a DOS path in --json but writes its extended spelling to
// config.toml on Windows. Match only those spellings of our own directory.
// Never strip arbitrary prefixes from a configured marketplace.
function isSourceValue(value, path) {
  return [path, toNamespacedPath(path)].some(
    (expected) => value === JSON.stringify(expected) || value === `'${expected}'`,
  )
}

function localMarket(listed, path) {
  return (
    listed.length === 2 &&
    listed.some((line) => /^source_type\s*=\s*(?:"local"|'local')\s*(?:#.*)?$/.test(line)) &&
    listed.some((line) => {
      const match = line.match(/^source\s*=\s*(.+)$/)
      return match && isSourceValue(match[1], path)
    })
  )
}

// Only ignore the exact registrations emitted by Codex. An extra key, comment
// or nested table (even in our own section) must survive a failed command.
function outsideRegistrations(text, path, { market, id, header }) {
  const lines = text.replaceAll('\r\n', '\n').split('\n')
  const rest = []
  for (let i = 0; i < lines.length; i++) {
    if (
      lines[i] === `[marketplaces.${market}]` &&
      lines[i + 1] === 'source_type = "local"' &&
      lines[i + 2]?.startsWith('source = ') &&
      isSourceValue(lines[i + 2].slice('source = '.length), path)
    )
      i += 2
    else if (lines[i] === `[plugins."${id}"]` && /^enabled = (true|false)$/.test(lines[i + 1])) i++
    else if (header.test(lines[i].trim())) {
      // For a pre-existing commented entry, Codex can trim whitespace before
      // the dot and flip just the boolean. Compare every comment and setting.
      rest.push(lines[i].replace(/^(\s*\[\s*plugins)\s+\./, '$1.'))
      while (/^\s*(?:#.*)?$/.test(lines[i + 1])) rest.push(lines[++i])
      if (enabledLine.test(lines[i + 1])) rest.push(lines[++i].replace(enabledLine, '$1false$3'))
      continue
    } else {
      rest.push(lines[i])
      continue
    }
    // Codex inserts an empty line before a new table and terminates the file.
    if (rest.at(-1) === '') rest.pop()
  }
  return rest.join('\n').replace(/\n+$/, '')
}

const windowsPath = /^[a-z]:[\\/][^"<>:|?*\x00-\x1f]*$/i

function cliCommand(codex, root, { market, id }, ...args) {
  const argv = ['plugin', ...args, '--json']
  const env = { ...process.env, CODEX_HOME: root }
  if (process.platform === 'win32' && /\.(cmd|bat)$/i.test(codex)) {
    // Match runner.ClientCommand. Expand each quoted path once, keeping
    // user paths out of the command line even for npm's %* forwarding.
    const system = process.env.SystemRoot
    if (!windowsPath.test(system) || !windowsPath.test(codex))
      throw Error('请检查 Windows 客户端的启动路径')
    env.NoDefaultCurrentDirectoryInExePath = '1'
    env.WORKFLOW_LITE_CLIENT = '"' + codex + '"'
    if (args[0] === 'marketplace' && args[1] === 'add' && args.length === 3) {
      if (!windowsPath.test(args[2])) throw Error('Codex 插件市场路径无效')
      env.WORKFLOW_LITE_MARKET = '"' + args[2] + '"'
      argv[3] = '%WORKFLOW_LITE_MARKET%'
    } else if (args.some((arg) => !['marketplace', 'add', 'remove', market, id].includes(arg)))
      throw Error('Codex 插件操作参数无效')
    argv.unshift('/d', '/v:off', '/c', '%WORKFLOW_LITE_CLIENT%')
    codex = join(system, 'System32', 'cmd.exe')
  }
  const result = spawnSync(codex, argv, {
    cwd: root,
    env,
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
  return parsePluginJson(result.stdout, 'Codex CLI 的插件操作结果')
}

function managedPlugin({ root, codex, version }, record, { files: expected, payload }) {
  const { market, id, ownerFile, directory } = record
  const source = join(root, directory)
  // Codex canonicalizes local sources (notably /var -> /private/var on macOS).
  const sourcePath = () => join(realpathSync.native(root), directory)
  const cache = join(root, 'plugins', 'cache', market, 'specrune')
  const config = join(root, 'config.toml')
  const expectedOwner = JSON.parse(expected[targetMarket.ownerFile].data)

  function checkCachePath() {
    for (const dir of [root, join(root, 'plugins'), join(root, 'plugins', 'cache'), dirname(cache)])
      check(dir, true)
    return !!check(cache, true)
  }

  function inspect() {
    const hasCache = checkCachePath()
    const configStat = check(config, false)
    const text = configStat ? readFileSync(config, 'utf8') : ''
    const { listed, enabled } = registrations(text, market, id)
    if (listed !== null && !localMarket(listed, sourcePath()))
      throw Error('Codex 已配置其他同名插件市场，请核对 ' + config)
    // An earlier three-hook installation can be upgraded in place. Only
    // files whose hashes are accounted for in that installation may move.
    const files = readTree(source, [ownerFile, ...ownedFiles])
    const owner =
      files[ownerFile] && parsePluginJson(files[ownerFile].data, 'Codex 插件清单 ' + ownerFile)
    const needsOwner = check(source, true) || (record === legacy && listed !== null)
    if (files[ownerFile] ? !validOwner(owner, id) : needsOwner)
      throw Error('已有未受管理的 SpecRune 插件目录，请先核对 ' + source)
    for (const [name, { data }] of Object.entries(files)) {
      if (name !== ownerFile && owner.hashes?.[name] !== hash(data))
        throw Error('插件文件已修改，请先核对 ' + join(source, name))
    }
    const old = owner?.version ?? version
    const cached = readTree(
      cache,
      supportedFiles.map((name) => old + '/' + name),
    )
    for (const [name, { data }] of Object.entries(cached)) {
      const rel = pluginDir + name.slice(old.length + 1)
      if (hash(data) !== (owner ?? expectedOwner).hashes?.[rel])
        throw Error('Codex 插件缓存已修改，请先核对 ' + join(cache, name))
    }
    // Codex can leave just enabled=false after removing a plugin. Only an
    // isolated flag is inert. A managed disabled plugin still needs repair.
    const installed = !!owner || listed !== null
    if (!installed && (enabled || hasCache))
      throw Error('已存在其他来源的 Codex 插件，请核对 ' + id)
    // A complete older release (including the original icon) can be updated.
    // Reserve "repair" for a broken registration, missing files or lost modes.
    const present = (name) => files[pluginDir + name] && cached[old + '/' + name]
    const hasGoal = !!owner?.hashes?.[pluginDir + executable]
    const complete = !!(
      owner &&
      listed &&
      enabled &&
      files[marketplaceFile] &&
      present(manifestFile) &&
      present(hooksFile) &&
      Object.keys(owner.hashes).every(
        (path) =>
          path === marketplaceFile ||
          (path.startsWith(pluginDir) && present(path.slice(pluginDir.length))),
      ) &&
      (!hasGoal ||
        (runnable(files[pluginDir + executable]) && runnable(cached[old + '/' + executable])))
    )
    const ready = complete && isDeepStrictEqual(owner, expectedOwner)
    return {
      installed,
      pluginVersion: owner?.version,
      incomplete: installed && !ready,
      update: complete && !ready,
      goal: complete && hasGoal,
      listed: listed !== null,
      hasCache,
      cached,
      text,
      configStat,
    }
  }

  function apply(install, before, replace) {
    if (before.installed === install && (!install || !before.incomplete)) return
    if (!localPath(codex)) throw Error('未找到支持原生插件的 Codex CLI')
    mkdirSync(root, { recursive: true, mode: 0o700 })
    const stage = mkdtempSync(join(root, '.specrune-install-'))
    const previous = join(stage, 'previous')
    const command = (...args) => cliCommand(codex, root, record, ...args)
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
        if (result.marketplaceName !== market || resolve(result.installedRoot) !== sourcePath())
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
        // Keep the old bytes and config recoverable until the new registration
        // succeeds. A failed replacement rolls back both transactions in order.
        replace?.()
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
    restoreCache(before, stage)
    const saved = join(stage, 'config.toml')
    if (before.configStat)
      writeFileSync(saved, before.text, { mode: before.configStat.mode & 0o777 })
    const path = sourcePath()
    const previous = outsideRegistrations(before.text, path, record)
    const current = check(config, false)
    const text = current ? readFileSync(config, 'utf8') : ''
    if (!!current === !!before.configStat && text === before.text) return
    if (outsideRegistrations(text, path, record) !== previous)
      throw Error('Codex 配置同时被修改，已保留现场，请核对 ' + config)
    if (before.configStat) renameSync(saved, config)
    else rmSync(config, { force: true })
  }

  function restoreCache(before, stage) {
    // A failed update may have already removed the last working cache.
    // Validate its exact shape again before restoring the previous bytes.
    const hasCache = checkCachePath()
    const allowed = [
      ...Object.keys(before.cached),
      ...Object.keys(payload).map((name) => version + '/' + name),
    ]
    const after = readTree(cache, allowed)
    if (hasCache === before.hasCache && isDeepStrictEqual(after, before.cached)) return
    for (const [name, file] of Object.entries(after)) {
      const ours = name.slice(version.length + 1)
      if (
        !isDeepStrictEqual(file, before.cached[name]) &&
        !(name.startsWith(version + '/') && payload[ours]?.data.equals(file.data))
      )
        throw Error('Codex 插件缓存同时被修改，请核对 ' + join(cache, name))
    }
    if (check(cache, true)) renameSync(cache, join(stage, 'failed-cache'))
    if (before.hasCache) mkdirSync(cache, { recursive: true, mode: 0o700 })
    writeTree(cache, before.cached)
  }

  return { inspect, apply, path: join(source, pluginDir, hooksFile) }
}

export function codexPlugin(options) {
  const { root, cli, version, hooks, bundleDir } = options
  if (!localPath(root) || dirname(root) === root || root !== resolve(root))
    throw Error('CODEX_HOME 必须是本机用户目录')
  const pack = bundle(version, hooks, cli, bundleDir)
  const target = managedPlugin(options, targetMarket, pack)
  const old = managedPlugin(options, legacy, pack)

  function inspect() {
    const active = target.inspect()
    const previous = old.inspect()
    if (active.installed && previous.installed)
      throw Error('已同时安装两个 SpecRune 插件市场，请先核对 Codex 配置')
    return previous.installed ? { state: previous, plugin: old } : { state: active, plugin: target }
  }

  function change(install) {
    const { state, plugin } = inspect()
    if (!install || plugin === target) return plugin.apply(install, state)
    old.apply(false, state, () => {
      const next = target.inspect()
      if (next.installed) throw Error('Codex 配置同时被修改，请核对 SpecRune 插件')
      target.apply(true, next)
    })
  }

  const { installed, pluginVersion, incomplete, update, goal } = inspect().state
  return {
    installed,
    pluginVersion,
    incomplete,
    update,
    goal,
    path: target.path,
    install: () => change(true),
    uninstall: () => change(false),
  }
}
