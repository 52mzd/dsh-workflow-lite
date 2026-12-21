// The panel expects Cordis' in-memory collector. Preserve its UTF-16 offsets,
// including while a long update is still running. Never inherit the RPC pipes.
import { spawn } from 'node:child_process'
import {
  accessSync,
  constants,
  copyFileSync,
  mkdtempSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { basename, delimiter, dirname, isAbsolute, join } from 'node:path'
import { StringDecoder } from 'node:string_decoder'
import { tmpdir } from 'node:os'

const windows = process.platform === 'win32'
const pathDirs = (process.env.PATH || '')
  .split(delimiter)
  .filter((path) => isAbsolute(path) && basename(path) !== '.bin')
if (!pathDirs.includes(dirname(process.execPath))) pathDirs.push(dirname(process.execPath))
const cli = process.env.SPECRUNE_BIN_APP
const programs = new Map()
const active = new Set()

function executable(file) {
  try {
    accessSync(file, constants.X_OK)
    return statSync(file).isFile()
  } catch {
    return false
  }
}

// Resolve the host before npx prepends its temporary package binaries.
// Desktop launches on macOS can have only the system PATH.
function codexExecutable() {
  const dirs = [...pathDirs]
  if (process.platform === 'darwin')
    dirs.push(
      '/Applications/Codex.app/Contents/Resources',
      '/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS',
    )
  const names = windows ? ['codex.exe', 'codex.cmd'] : ['codex']
  return dirs.flatMap((dir) => names.map((name) => join(dir, name))).find(executable)
}

function locate(key) {
  const choices = {
    git: windows ? 'git.exe' : 'git',
    open: process.platform === 'linux' ? 'xdg-open' : 'open',
    explorer: 'explorer.exe',
    npx: windows ? 'npx.cmd' : 'npx',
    'npx.cmd': 'npx.cmd',
  }
  if (!Object.hasOwn(choices, key)) throw Error('不支持的面板工具')
  const dirs = key === 'explorer' ? [process.env.SystemRoot].filter(Boolean) : pathDirs
  const file = dirs.map((dir) => join(dir, choices[key])).find(executable)
  if (!file) throw Error('找不到 ' + choices[key])
  programs.set(file, key)
  return file
}

// On Windows do not pass arbitrary path arguments through cmd.exe. Resolve
// npm's standard launcher layout directly and run its JS with this Node.
function nativeCommand(file, args) {
  if (!windows || !/\.(cmd|bat)$/i.test(file)) return [file, args]
  const entry = file === cli ? 'specrune/bin/specrune.js' : 'npm/bin/npx-cli.js'
  const js = [dirname(file), dirname(process.execPath)]
    .map((dir) => join(dir, 'node_modules', entry))
    .find(executable)
  if (!js) throw Error('未找到 npm 启动器，请在设置中选择原生可执行文件')
  return [process.execPath, [js, ...args]]
}

function collect(stream, options) {
  const decoder = new StringDecoder('utf8')
  const max = options?.maxBytes || 0
  let text = '',
    used = 0,
    lossy = false
  stream.on('data', (chunk) => {
    const bytes = chunk.subarray(0, Math.max(0, max - used))
    used += bytes.length
    text += decoder.write(bytes)
    lossy ||= chunk.length > bytes.length
  })
  stream.on('end', () => {
    text += decoder.end()
  })
  return {
    readFrom(offset) {
      return { text: text.slice(offset), nextOffset: text.length, lossy }
    },
  }
}

const installer =
  /^specrune-(pi|opencode|claude|codex)@\d+\.\d+\.\d+(?:-[a-zA-Z0-9.-]+)?(?:\+[a-zA-Z0-9.-]+)?$/
function checkInstaller(args, scope) {
  const [yes, pkg, verb, flag, kind, ...rest] = args
  if (
    yes !== '--yes' ||
    !installer.test(pkg) ||
    !['status', 'install', 'uninstall'].includes(verb) ||
    flag !== '--scope' ||
    !['project', 'global'].includes(kind) ||
    !['/specrune/hosts', '/specrune/host'].includes(scope.route)
  )
    throw Error('无效的宿主安装命令')
  let dir
  if (kind === 'project') {
    if (rest.shift() !== '--dir') throw Error('项目级命令缺少目录')
    dir = scope.check(rest.shift())
    if (pkg.startsWith('specrune-codex@')) scope.checkCodexProject(dir)
  }
  if (
    verb === 'status'
      ? rest.join(' ') !== '--json'
      : scope.route !== '/specrune/host' || rest.some((a) => !['--dry-run', '--force'].includes(a))
  )
    throw Error('无效的宿主操作')
  if (verb === 'status') {
    // The upstream list checks Codex in the project and all other hosts
    // globally. Reuse its exact package pins for the additional local checks.
    const host = installer.exec(pkg)[1]
    if (scope.hostStatus && kind === 'global' && host !== 'codex')
      scope.hostStatus.packages.set(host, pkg)
    if ((dir || host === 'codex') && (scope.hostStatus || scope.hostAction))
      return { pkg, args: args.slice(2), cli }
    return
  }
  // The upstream panel omits force during preview. Keep the selected options
  // on this request, and never turn a dry run into a write (or vice versa).
  const action = scope.hostAction
  if (verb !== action?.verb || action.dry !== rest.includes('--dry-run'))
    throw Error('安装器操作与预览请求不一致')
  if (action.force !== rest.includes('--force')) {
    if (!action.dry || !action.force) throw Error('强制选项与宿主请求不一致')
    args.splice(args.indexOf('--dry-run'), 0, '--force')
  }
  if (installer.exec(pkg)[1] !== action.host || dir !== (action.dir ?? undefined))
    throw Error('安装器目标与宿主请求不一致')
  scope.installerCommand = [pkg, ...args.slice(2), 'Skills=' + action.skills].join(' ')
  return { pkg, args: args.slice(2), skills: action.skills, cli }
}

function environment() {
  const env = { PATH: pathDirs.join(delimiter), NO_COLOR: '1', GIT_TERMINAL_PROMPT: '0' }
  for (const name of [
    'HOME',
    'USER',
    'USERPROFILE',
    'HOMEDRIVE',
    'HOMEPATH',
    'SystemRoot',
    'WINDIR',
    'LOCALAPPDATA',
    'APPDATA',
    'PATHEXT',
    'COMSPEC',
    'LANG',
    'LC_ALL',
    'TMPDIR',
    'TEMP',
    'TMP',
    'SSH_AUTH_SOCK',
    'XDG_CONFIG_HOME',
    'XDG_RUNTIME_DIR',
    'DISPLAY',
    'WAYLAND_DISPLAY',
    'DBUS_SESSION_BUS_ADDRESS',
  ]) {
    if (process.env[name]) env[name] = process.env[name]
  }
  return env
}

function prepare(scope, { argv, cwd }) {
  const [file, ...args] = argv
  const env = environment()
  if (!scope) throw Error('跳过后台预热')
  if (cwd !== process.cwd()) scope.check(cwd)
  const key = programs.get(file)
  let clean
  if (file === cli && isAbsolute(file)) {
    if (!['version', 'task', 'init', 'import', 'update', 'skills'].includes(args[0]))
      throw Error('不支持的 CLI 命令')
    if (args[0] === 'import') scope.check(args[1])
    // Do not let a child folder resolve to its parent's separate project.
    if (args[0] === 'task' || args[0] === 'update') args.push('--repo', '.')
  } else if (key === 'git') {
    if (
      ![
        'clone',
        'init',
        'remote',
        'commit',
        'worktree',
        'rev-parse',
        'rev-list',
        'for-each-ref',
        'status',
        'log',
        'merge',
        'checkout',
        'branch',
      ].includes(args[0])
    )
      throw Error('不支持的 Git 命令')
    if (args[0] === 'worktree' && ['add', 'remove'].includes(args[1])) {
      scope.check(args[2] === '-b' ? args[4] : args[2])
    }
    env.GIT_ALLOW_PROTOCOL = scope.localRemote ? 'https:ssh:file' : 'https:ssh'
    env.GIT_CEILING_DIRECTORIES = dirname(cwd)
    env.GIT_CONFIG_COUNT = '2'
    env.GIT_CONFIG_KEY_0 = 'core.hooksPath'
    env.GIT_CONFIG_VALUE_0 = windows ? 'NUL' : '/dev/null'
    env.GIT_CONFIG_KEY_1 = 'core.fsmonitor'
    env.GIT_CONFIG_VALUE_1 = 'false'
  } else if (key === 'npx' || key === 'npx.cmd') {
    const plan = checkInstaller(args, scope)
    // An installer is never resolved from the selected project's .npmrc,
    // package.json or node_modules/.bin, even for status or dry-run.
    cwd = mkdtempSync(join(tmpdir(), 'workflow-panel-npx-'))
    clean = () => rmSync(cwd, { recursive: true, force: true })
    try {
      writeFileSync(join(cwd, 'package.json'), '{"private":true}')
      if (plan) {
        if (!cli || !isAbsolute(cli)) throw Error('找不到 SpecRune CLI')
        if (plan.pkg.startsWith('specrune-codex@') && process.env.CODEX_HOME)
          env.CODEX_HOME = process.env.CODEX_HOME
        // npx resolves the same pinned package as the upstream panel. Only
        // constant command words and the validated package go through npm's
        // shell. Paths, including the chosen project, stay in this private dir.
        for (const file of ['installer.mjs', 'codex-host.mjs', 'codex-plugin.mjs'])
          copyFileSync(new URL(file, import.meta.url), join(cwd, file))
        if (plan.pkg.startsWith('specrune-codex@')) plan.codex = codexExecutable()
        writeFileSync(join(cwd, 'request.json'), JSON.stringify(plan), { mode: 0o600 })
        args.splice(0, args.length, '--yes', '--package=' + plan.pkg, '--', 'node', 'installer.mjs')
      }
    } catch (error) {
      clean()
      throw error
    }
    Object.assign(env, {
      npm_config_userconfig: join(cwd, '.npmrc'),
      npm_config_ignore_scripts: 'true',
      npm_config_registry: 'https://registry.npmjs.org/',
      npm_config_audit: 'false',
      npm_config_fund: 'false',
    })
  } else if (key === 'open' || key === 'explorer') {
    if (
      scope.route !== '/specrune/open' ||
      args.length !== 1 ||
      !statSync(scope.check(args[0])).isDirectory()
    )
      throw Error('只可打开项目文件夹')
    if (process.platform === 'darwin') args.unshift('-a', 'Finder')
  } else throw Error('找不到 SpecRune，请先设置 CLI 路径')
  try {
    const [program, params] = nativeCommand(file, args)
    return { program, params, env, cwd, clean, key }
  } catch (e) {
    clean?.()
    throw e
  }
}

function launch(scope, options) {
  const { program, params, env, cwd, clean, key } = prepare(scope, options)
  let child
  try {
    child = spawn(program, params, {
      cwd,
      env,
      stdio: 'pipe',
      shell: false,
      windowsHide: true,
      detached: !windows,
    })
  } catch (e) {
    clean?.()
    throw e
  }
  const { stdout, stderr, stdin } = options.stdio
  const collected = { stdout: collect(child.stdout, stdout), stderr: collect(child.stderr, stderr) }
  child.stdin.on('error', () => {})
  child.stdin.end(stdin?.data)
  let alarm
  const signal = (sig) => {
    if (!child.pid || (windows && (child.exitCode !== null || child.signalCode !== null))) return
    try {
      if (windows) child.kill(sig)
      else process.kill(-child.pid, sig)
    } catch {}
  }
  const terminate = () => {
    signal('SIGTERM')
    alarm = setTimeout(() => {
      signal('SIGKILL')
      child.stdout.destroy()
      child.stderr.destroy()
    }, options.graceMs ?? 1000)
    alarm.unref()
  }
  active.add(terminate)
  const done = new Promise((ok, fail) => {
    let error
    child.once('error', (e) => {
      error = e
    })
    child.once('close', (exitCode) => {
      clearTimeout(alarm)
      active.delete(terminate)
      try {
        clean?.()
        if (error) throw error
        const [, cmd, action] = options.argv
        if (exitCode === 0 && key === 'git' && cmd === 'worktree' && action === 'list') {
          scope.discover(collected.stdout.readFrom(0).text)
        }
        ok({ exitCode: exitCode ?? -1 })
      } catch (e) {
        fail(e)
      }
    })
  })
  return { collected, done, terminate, waitForExit: () => done }
}

export function subprocess(current) {
  return {
    resolveExecutable: async (key) => locate(key),
    spawn: (options) => launch(current(), options),
  }
}

async function runPanelCommand(scope, argv, cwd) {
  const child = launch(scope, {
    argv,
    cwd,
    stdio: { stdout: { maxBytes: 1024 * 1024 }, stderr: { maxBytes: 16384 } },
  })
  const timeout = setTimeout(child.terminate, 60000)
  try {
    const { exitCode } = await child.done
    return {
      exitCode,
      out: child.collected.stdout.readFrom(0).text,
      err: child.collected.stderr.readFrom(0).text.trim(),
    }
  } finally {
    clearTimeout(timeout)
  }
}

// A host directory can contain only user files or retained Skills. Let each
// adapter read its own state before offering install or uninstall again.
async function inspectHost(scope, host, pkg, dir = '') {
  const row = { host, dir, scope: dir ? 'project' : 'global', manageable: true }
  try {
    if (!pkg) throw Error('无法确定宿主安装器版本，请检查 SpecRune CLI 和 npx')
    const args = [locate('npx'), '--yes', pkg, 'status', '--scope', row.scope]
    if (dir) args.push('--dir', dir)
    args.push('--json')
    const { exitCode, out, err } = await runPanelCommand(scope, args, dir || process.cwd())
    if (exitCode !== 0) throw Error(err || '无法检查宿主')
    const status = JSON.parse(out)
    if (typeof status?.installed !== 'boolean' || status.scope !== row.scope)
      throw Error('无法确认宿主状态')
    return {
      ...row,
      installed: status.installed,
      ...(status.incomplete && { incomplete: true }),
      ...(host === 'codex' &&
        !dir &&
        ['legacy', 'ready', 'repair', 'missing'].includes(status.hookPlugin) && {
          hookPlugin: status.hookPlugin,
        }),
    }
  } catch (error) {
    return { ...row, installed: false, error: error.message }
  }
}

export function inspectAdditionalHosts(scope) {
  const { dir, packages, codex } = scope.hostStatus
  const checks = dir ? [...packages].map(([host, pkg]) => inspectHost(scope, host, pkg, dir)) : []
  if (codex) {
    // The upstream panel already pinned the same release for every host.
    const version = packages.values().next().value?.split('@')[1]
    checks.push(inspectHost(scope, 'codex', version && 'specrune-codex@' + version))
  }
  return Promise.all(checks)
}

// Upstream only dispatches Codex to a project. Resolve the local CLI's
// release exactly as pinInstaller does, without accepting package names,
// versions or destination paths from the WebView.
async function codexPackage(scope) {
  if (!cli || !isAbsolute(cli)) throw Error('找不到 SpecRune CLI')
  const { exitCode, out } = await runPanelCommand(scope, [cli, 'version'], process.cwd())
  const version = out.match(/\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?/)?.[0]
  if (exitCode !== 0 || !version) throw Error('无法确定 SpecRune CLI 版本')
  return 'specrune-codex@' + version.replace(/-\d+-g[0-9a-f]{4,}(?:\+[0-9A-Za-z.-]+)?$/i, '')
}

export async function runGlobalCodex(scope) {
  const { host, verb, dry, force } = scope.hostAction
  const pkg = await codexPackage(scope)
  const args = [locate('npx'), '--yes', pkg, verb, '--scope', 'global']
  if (force) args.push('--force')
  if (dry) args.push('--dry-run')
  const { exitCode, out, err } = await runPanelCommand(scope, args, process.cwd())
  // The stock npx hint would direct the user to the project-only CLI.
  const report = {
    ok: exitCode === 0,
    out: out.slice(-4000),
    err: err
      .replace(/^安装器经 npx 取用.*$/gm, '')
      .trim()
      .slice(-2000),
  }
  return {
    host,
    exitCode,
    ...report,
    steps: [{ step: scope.installerCommand, ...report }],
    ...(dry ? { dry } : { status: await inspectHost(scope, host, pkg) }),
  }
}

// Standalone skill installation never needs an adapter package, a project
// directory, force, or access to the CLI's migration/removal commands.
export async function installGlobalSkills(scope, host, dry) {
  if (!cli || !isAbsolute(cli)) throw Error('找不到 SpecRune CLI')
  const args = ['skills', 'install', '--adapter', host, '--scope', 'global', '--json']
  if (dry) args.push('--dry-run')
  const { exitCode, out, err } = await runPanelCommand(scope, [cli, ...args], process.cwd())
  if (exitCode !== 0) return { ok: false, err: err || out || '全局 Skills 安装失败' }
  let result
  try {
    result = JSON.parse(out)
  } catch {
    throw Error('无法读取 CLI 的 Skills 安装结果')
  }
  const { extraRoots = [] } = result ?? {}
  if (
    result?.scope !== 'global' ||
    result.adapter !== host ||
    typeof result.sharedRoot !== 'string' ||
    !isAbsolute(result.sharedRoot) ||
    !Array.isArray(extraRoots) ||
    extraRoots.some((extra) => typeof extra?.root !== 'string' || !isAbsolute(extra.root))
  )
    throw Error('CLI 返回的 Skills 目标与选择不符')
  if (
    ['created', 'updated', 'skipped', 'kept', 'warnings'].some((key) => !Array.isArray(result[key]))
  )
    throw Error('CLI 返回的 Skills 安装清单不完整，请核对 SpecRune 版本')
  return {
    ok: true,
    out: [
      result.sharedRoot,
      ...extraRoots.map((extra) => extra.root),
      `新增 ${result.created.length} · 更新 ${result.updated.length} · 跳过 ${result.skipped.length} · 保留 ${result.kept.length}`,
      ...result.created,
      ...result.updated,
      ...result.warnings,
    ].join('\n'),
    err,
  }
}

// External worktree paths are trusted only after Git reports them for a
// project in this request. Never accept a path merely because the UI sent it.
export async function findWorktree(scope, target) {
  const git = locate('git')
  for (const cwd of scope.roots) {
    const handle = launch(scope, {
      argv: [git, 'worktree', 'list', '--porcelain'],
      cwd,
      stdio: { stdout: { maxBytes: 1024 * 1024 } },
    })
    const timeout = setTimeout(handle.terminate, 5000)
    try {
      await handle.done
    } finally {
      clearTimeout(timeout)
    }
    if (scope.trees.has(target)) return true
  }
  return false
}
export function stopChildren() {
  for (const terminate of active) terminate()
}
