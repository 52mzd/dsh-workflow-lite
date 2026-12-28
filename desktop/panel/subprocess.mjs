// The panel expects Cordis' in-memory collector. Preserve its UTF-16 offsets,
// including while a long update is still running. Never inherit the RPC pipes.
import { spawn } from 'node:child_process'
import {
  accessSync,
  constants,
  copyFileSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { basename, delimiter, dirname, isAbsolute, join } from 'node:path'
import { StringDecoder } from 'node:string_decoder'
import { tmpdir } from 'node:os'
import { fileURLToPath } from 'node:url'
import { stripVTControlCharacters } from 'node:util'

const windows = process.platform === 'win32'
const pathDirs = (process.env.PATH || '')
  .split(delimiter)
  .filter((path) => isAbsolute(path) && basename(path) !== '.bin')
if (!pathDirs.includes(dirname(process.execPath))) pathDirs.push(dirname(process.execPath))
const cli = process.env.SPECRUNE_BIN_APP
const programs = new Map()
const active = new Set()
const directInstaller = Symbol('verified desktop installer')
const projectCodex = new URL('./vendor/codex/', import.meta.url)

function codexPackage() {
  const path = new URL('package.json', projectCodex)
  const { version } = JSON.parse(readFileSync(path, 'utf8'))
  return 'specrune-codex@' + version
}

// Project Codex keeps its desktop-specific Goal adapter. Global installs
// combine the official adapter with the app's native plugin exporter.
function installerPackage(scope, host, dir) {
  return !scope.kit || (host === 'codex' && dir)
    ? codexPackage()
    : 'specrune-' + host + '@' + installerTools(scope.kit, host).version
}

function installerTools(kit, host) {
  return host === 'codex' && kit.published ? kit.published : kit
}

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
  /^specrune-(pi|opencode|codex)@\d+\.\d+\.\d+(?:-[a-zA-Z0-9.-]+)?(?:\+[a-zA-Z0-9.-]+)?$/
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
    // Reuse the upstream global package pins for the additional project checks.
    const host = installer.exec(pkg)[1]
    if (scope.hostStatus && kind === 'global' && host !== 'codex')
      scope.hostStatus.packages.set(host, pkg)
    if ((scope.kit || dir || host === 'codex') && (scope.hostStatus || scope.hostAction))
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
  if ((file === cli || file === scope.kit?.cli) && typeof file === 'string' && isAbsolute(file)) {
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
  } else if (file === directInstaller || key === 'npx' || key === 'npx.cmd') {
    const plan = checkInstaller(args, scope)
    const host = installer.exec(args[1])[1]
    const project = args[4] === 'project'
    if (file === directInstaller) {
      if (!plan || plan.pkg !== installerPackage(scope, host, project))
        throw Error('安装器与已校验的版本不匹配')
      if (scope.kit) {
        plan.cli = installerTools(scope.kit, host).cli
        if (host !== 'codex') {
          plan.published = scope.kit.published
          plan.previousReceipt = scope.kit.previousReceipt
          env.SPECRUNE_AUTO_UPDATE = '0'
        }
        plan.root =
          host === 'codex' && project ? fileURLToPath(projectCodex) : scope.kit.packages[host]
        if (!plan.root || !isAbsolute(plan.root)) throw Error('缺少已校验的宿主安装器')
      }
    } else if (scope.kit || host === 'codex') throw Error('禁止从 npx 启动此安装器')
    // An installer is never resolved from the selected project's .npmrc,
    // package.json or node_modules/.bin, even for status or dry-run.
    cwd = mkdtempSync(join(tmpdir(), 'workflow-panel-installer-'))
    clean = () => rmSync(cwd, { recursive: true, force: true })
    try {
      if (plan) {
        if (!plan.cli || !isAbsolute(plan.cli)) throw Error('找不到 SpecRune CLI')
        const entry = new URL('installer.mjs', import.meta.url)
        if (host === 'codex') {
          if (process.env.CODEX_HOME) env.CODEX_HOME = process.env.CODEX_HOME
          if (scope.kit && scope.codex) env.PATH = scope.codexPath ?? ''
          plan.codex = scope.codex ?? codexExecutable()
        }
        writeFileSync(join(cwd, 'request.json'), JSON.stringify(plan), { mode: 0o600 })
        if (file === directInstaller)
          return { program: process.execPath, params: [fileURLToPath(entry)], env, cwd, clean }
        // npx resolves the same pinned package as the upstream panel. Only
        // constant command words and the validated package go through npm's
        // shell. Paths, including the chosen project, stay in this private dir.
        copyFileSync(entry, join(cwd, 'installer.mjs'))
        args.splice(0, args.length, '--yes', '--package=' + plan.pkg, '--', 'node', 'installer.mjs')
      }
      writeFileSync(join(cwd, 'package.json'), '{"private":true}')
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

// Diagnostics can come from a child process and may contain registry
// credentials. Keep explicit file plans (needed for confirmation) separate.
function hostOutput(message) {
  const text = stripVTControlCharacters(String(message ?? '')).replace(
    /[\0-\x08\x0b-\x1f\x7f-\x9f\u202a-\u202e\u2066-\u2069]/g,
    ' ',
  )
  // Other adapters and the Skills CLI can embed JSON exceptions in warning
  // text. A quoted fragment may span lines and start in the middle of a key.
  if (
    /\bunexpected token\b|\b(?:unexpected end of|not valid|in) JSON\b|\bJSON\.parse\b|不是合法 JSON|JSON 解析失败/i.test(
      text,
    )
  ) {
    const file = [
      'hooks.json',
      '.install.json',
      'settings.json',
      'opencode.json',
      'specrune-install.json',
    ].find((name) => text.includes(name))
    return '无法解析' + (file ? ' ' + file : '安装器数据') + '，请检查 JSON 格式后重试。'
  }
  return text
    .replace(/(?:https?|git\+https?|ssh):\/\/[^\s"<>]+/gi, '[地址]')
    .replace(/\b(?:bearer|basic)\s+\S+/gi, '[凭据]')
    .replace(
      /(?:token|password|passwd|secret|api[_-]?key|authorization|cookie|_auth|credential)[\w.-]{0,64}["']?\s*[:=][^\n]*/gi,
      '[凭据]',
    )
    .replace(
      /--(?:token|password|passwd|secret|api[_-]?key|_auth|credential)\s+(?:"(?:\\.|[^"\\\n])*"?|'(?:\\.|[^'\\\n])*'?|\\.|[^\s"'\\])+/gi,
      '[凭据]',
    )
    .replace(/\b(?:sk-|gh[pousr]_|github_pat_|npm_)[a-zA-Z0-9_-]{12,}/g, '[凭据]')
}

export function hostDiagnostic(message) {
  return hostOutput(message)
    .replace(
      /(^|[\s"'(（:：=])(?:[A-Za-z]:[\\/]|\\\\|~[\\/]|\/(?!hooks(?=\s|$|[，。])))[^\r\n"'）)，。]*/gm,
      '$1[本地路径]',
    )
    .trim()
    .slice(0, 1600)
}

export function isHostVersion(version) {
  if (typeof version !== 'string' || version.length > 80) return false
  const match = version.match(
    /^(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*)){2}(?:-([a-z\d-]+(?:\.[a-z\d-]+)*))?(?:\+[a-z\d-]+(?:\.[a-z\d-]+)*)?$/i,
  )
  return !!match && !match[1]?.split('.').some((id) => /^0\d+$/.test(id))
}

export function hostGoalStatus(goal) {
  if (!goal || typeof goal !== 'object') return
  return {
    supported: goal.supported === true,
    installed: goal.installed === true,
    hook: goal.hook === true,
    ...([null, 'go', 'python'].includes(goal.runtime) && { runtime: goal.runtime }),
    ...(goal.error && {
      error: (typeof goal.error === 'string' && hostDiagnostic(goal.error)) || 'Goal 检查失败。',
    }),
  }
}

async function runPanelCommand(scope, argv, cwd, limit = 60000) {
  const child = launch(scope, {
    argv,
    cwd,
    stdio: { stdout: { maxBytes: 1024 * 1024 }, stderr: { maxBytes: 16384 } },
  })
  let timedOut = false
  const timeout = setTimeout(() => {
    timedOut = true
    child.terminate()
  }, limit)
  try {
    const { exitCode } = await child.done
    if (timedOut)
      return {
        exitCode: -1,
        out: '',
        err: '命令超时（' + limit / 1000 + ' 秒），已停止。请重新检测后重试。',
      }
    return {
      exitCode,
      out: child.collected.stdout.readFrom(0).text,
      err: child.collected.stderr.readFrom(0).text.trim(),
    }
  } finally {
    clearTimeout(timeout)
  }
}

function incompleteHost(host, dir, status) {
  if (status.incomplete) return true
  if (!status.installed) return false
  // Shared Hook files aren't part of the adapter's file hash list.
  if (host === 'codex' && dir && status.hooks?.hook === false) return true
  return (
    Array.isArray(status.files) &&
    status.files.some((file) => file.state === 'missing' || file.state === 'modified')
  )
}

// A host directory can contain only user files or retained Skills. Let each
// adapter read its own state before offering install or uninstall again.
async function inspectHost(scope, host, pkg, dir = '') {
  const row = { host, dir, scope: dir ? 'project' : 'global', manageable: true }
  if (pkg && (host === 'codex' || scope.kit)) row.localVersion = pkg.split('@')[1]
  if (scope.kit && host !== 'codex') {
    row.onlineVersion = scope.kit.published?.version ?? scope.kit.version
    row.receiptKit = !!scope.kit.published
  }
  try {
    if (!pkg) throw Error('无法确定宿主安装器版本，请检查 SpecRune CLI 和 npx')
    const program = host === 'codex' || scope.kit ? directInstaller : locate('npx')
    const args = [program, '--yes', pkg, 'status', '--scope', row.scope]
    if (dir) args.push('--dir', dir)
    args.push('--json')
    const { exitCode, out, err } = await runPanelCommand(
      scope,
      args,
      dir || process.cwd(),
      scope.kit || host === 'codex' ? 6000 : 60000,
    )
    if (exitCode !== 0) throw Error(err || '无法检查宿主，退出码 ' + exitCode)
    let status
    try {
      status = JSON.parse(out)
    } catch {
      throw Error('宿主状态返回格式错误，请重新检测。')
    }
    if (typeof status?.installed !== 'boolean' || status.scope !== row.scope)
      throw Error('无法确认宿主状态')
    return {
      ...row,
      installed: status.installed,
      ...(row.receiptKit !== undefined && {
        receiptInstalled: row.receiptKit && status.receiptInstalled === true,
      }),
      ...(row.receiptKit &&
        typeof status.previousReceiptInstalled === 'boolean' && {
          previousReceiptInstalled: status.previousReceiptInstalled,
        }),
      ...(status.installed &&
        isHostVersion(status.version) && { installedVersion: status.version }),
      ...(host === 'codex' &&
        !dir &&
        isHostVersion(status.pluginVersion) && { pluginVersion: status.pluginVersion }),
      ...(host === 'codex' && { goal: hostGoalStatus(status.goal) }),
      ...(incompleteHost(host, dir, status) && { incomplete: true }),
      ...(host === 'codex' &&
        !dir &&
        ['legacy', 'ready', 'repair', 'update', 'missing'].includes(status.hookPlugin) && {
          hookPlugin: status.hookPlugin,
        }),
    }
  } catch (error) {
    return { ...row, installed: false, error: hostDiagnostic(error.message) || '无法检查宿主' }
  }
}

export function inspectAdditionalHosts(scope) {
  const { dir, packages, codex, project, selected } = scope.hostStatus
  const checks = project
    ? [...packages].map(([host, pkg]) => inspectHost(scope, host, pkg, dir))
    : []
  if (scope.kit) for (const [host, pkg] of packages) checks.push(inspectHost(scope, host, pkg))
  if (dir && (!selected || selected === 'codex'))
    checks.push(inspectHost(scope, 'codex', codexPackage(), dir))
  if (codex) checks.push(inspectHost(scope, 'codex', installerPackage(scope, 'codex')))
  return Promise.all(checks)
}

// Neither the webview nor the installed CLI selects the Codex package.
export async function runHost(scope) {
  const { host, dir, verb, dry, force } = scope.hostAction
  const pkg = installerPackage(scope, host, dir)
  const args = [directInstaller, '--yes', pkg, verb, '--scope', dir ? 'project' : 'global']
  if (dir) args.push('--dir', dir)
  if (force) args.push('--force')
  if (dry) args.push('--dry-run')
  const { exitCode, out, err } = await runPanelCommand(scope, args, dir || process.cwd()).catch(
    (error) => ({ exitCode: -1, out: '', err: error.message }),
  )
  // The stock npx hint would direct the user to the project-only CLI.
  const report = {
    ok: exitCode === 0,
    out:
      dry && exitCode === 0
        ? hostOutput(
            scope.kit && host !== 'codex' ? out.replaceAll(scope.kit.cli, '应用内置 CLI') : out,
          )
        : hostDiagnostic(out),
    err: hostDiagnostic(err.replace(/^安装器经 npx 取用.*$/gm, '')),
  }
  return {
    host,
    exitCode,
    ...report,
    steps: [{ step: scope.installerCommand || pkg, ...report }],
    ...(dry ? { dry } : { status: await inspectHost(scope, host, pkg, dir || '') }),
  }
}

// Standalone skill installation never needs an adapter package, a project
// directory, force, or access to the CLI's migration/removal commands.
export async function installGlobalSkills(scope, host, dry) {
  const program = scope.kit?.cli ?? cli
  if (!program || !isAbsolute(program)) throw Error('找不到 SpecRune CLI')
  const args = ['skills', 'install', '--adapter', host, '--scope', 'global', '--json']
  if (dry) args.push('--dry-run')
  const { exitCode, out, err } = await runPanelCommand(scope, [program, ...args], process.cwd())
  if (exitCode !== 0)
    return { ok: false, exitCode, err: hostDiagnostic(err || out) || '全局 Skills 安装失败' }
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
    out: hostOutput(
      [
        result.sharedRoot,
        ...extraRoots.map((extra) => extra.root),
        `新增 ${result.created.length} · 更新 ${result.updated.length} · 跳过 ${result.skipped.length} · 保留 ${result.kept.length}`,
        ...result.created,
        ...result.updated,
        ...result.warnings,
      ].join('\n'),
    ),
    err: hostDiagnostic(err),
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
