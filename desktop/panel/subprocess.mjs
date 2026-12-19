// The panel expects Cordis' in-memory collector. Preserve its UTF-16 offsets,
// including while a long update is still running. Never inherit the RPC pipes.
import { spawn } from 'node:child_process'
import { accessSync, constants, mkdtempSync, rmSync, statSync, writeFileSync } from 'node:fs'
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
  if (kind === 'project') {
    if (rest.shift() !== '--dir') throw Error('项目级命令缺少目录')
    scope.check(rest.shift())
  }
  if (
    verb === 'status'
      ? rest.join(' ') !== '--json'
      : scope.route !== '/specrune/host' || rest.some((a) => !['--dry-run', '--force'].includes(a))
  )
    throw Error('无效的宿主操作')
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
    checkInstaller(args, scope)
    // An installer is never resolved from the selected project's .npmrc,
    // package.json or node_modules/.bin, even for status or dry-run.
    cwd = mkdtempSync(join(tmpdir(), 'workflow-panel-npx-'))
    clean = () => rmSync(cwd, { recursive: true, force: true })
    writeFileSync(join(cwd, 'package.json'), '{"private":true}')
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
