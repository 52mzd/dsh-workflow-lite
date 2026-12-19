// Private JSONL transport for SpecRune's unmodified Cordis panel. No listening
// socket. Each request has its own registry and filesystem view, including the
// asynchronous callbacks that keep an upgrade running after the first reply.
import { AsyncLocalStorage } from 'node:async_hooks'
import * as fs from 'node:fs'
import { registerHooks } from 'node:module'
import { basename, dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'
import { activeRepoFile, uiStateFile } from './vendor/state-dir.mjs'
import { findWorktree, stopChildren, subprocess } from './subprocess.mjs'

const requests = new AsyncLocalStorage()
const vendor = new URL('./vendor/panel/lib/index.js', import.meta.url)
const metadata = ['package.json', '.cli-version-stamp'].map((name) =>
  fileURLToPath(new URL('../../' + name, vendor)),
)
const upgrades = new Map()
const badPath = '目录未授权，请通过系统选择器选择项目文件夹'
const current = () => requests.getStore()
const requireValue = (ok, message = badPath) => {
  if (!ok) throw Error(message)
}
const inside = (root, target) => {
  const rel = relative(root, target)
  return !isAbsolute(rel) && rel !== '..' && !rel.startsWith('..' + sep)
}
function clean(raw) {
  requireValue(
    typeof raw === 'string' &&
      raw &&
      !/[\x00-\x1f\x7f]/.test(raw) &&
      !raw.split(/[\\/]/).includes('..'),
  )
  return raw
}
// Resolve an existing prefix even for a new project/worktree. A dangling
// symlink is not an absent directory and must never be followed for writes.
function canonical(path) {
  requireValue(isAbsolute(clean(path)))
  let base = resolve(path)
  while (!fs.lstatSync(base, { throwIfNoEntry: false })) {
    requireValue(dirname(base) !== base)
    base = dirname(base)
  }
  return resolve(fs.realpathSync.native(base), relative(base, resolve(path)))
}
function existing(value) {
  try {
    const dir = canonical(value)
    return fs.statSync(dir).isDirectory() ? dir : null
  } catch {
    return null
  }
}

class Scope {
  trees = new Set()
  add = new Set()
  remove = new Set()
  constructor({ roots, active, grants = [] }, route) {
    requireValue(Array.isArray(roots) && Array.isArray(grants))
    this.route = route
    this.roots = [...new Set(roots.map(existing).filter(Boolean))]
    this.grants =
      route.startsWith('/specrune/project/') || route === '/specrune/host'
        ? grants.map(existing).filter(Boolean)
        : []
    const selected = existing(active)
    this.active = this.roots.includes(selected) ? selected : ''
  }
  allowed(path) {
    return [...this.roots, ...this.grants, ...this.trees].some((root) => inside(root, path))
  }
  check(path) {
    const real = canonical(path)
    requireValue(this.allowed(real))
    return real
  }
  discover(text) {
    for (const record of text.split(/\r?\n\r?\n/)) {
      const raw = record.match(/^worktree ([^\r\n]+)/)?.[1]
      if (!raw || /^bare$/m.test(record)) continue
      const dir = existing(raw)
      if (dir && !relative(dir, resolve(raw)) && fs.existsSync(join(dir, '.git')))
        this.trees.add(dir)
    }
  }
  async directory(value) {
    const path = existing(value)
    requireValue(path)
    requireValue(this.allowed(path) || (await findWorktree(this, path)))
    return path
  }
}

// Node 22.15+ resolve hook: only the vendored handler imports these named
// exports in place of node:fs. No process-wide fs monkey patches.
function guarded(file, write = false) {
  if (!write && metadata.includes(file)) return file
  const ui = uiStateFile()
  if ([ui, ui + '.tmp', dirname(ui)].includes(file)) {
    const path = canonical(file)
    requireValue(inside(canonical(process.env.DSH_HOME), path))
    return path
  }
  return current().check(file)
}
export function readFileSync(file, ...args) {
  if (file === activeRepoFile()) return current().active
  if (file === join(process.cwd(), '.specrune', '.version')) {
    const active = current().active
    if (!active) return ''
    file = join(active, '.specrune', '.version')
  }
  const path = guarded(file)
  const stat = fs.statSync(path)
  requireValue(stat.isFile() && stat.size <= 16 * 1024 * 1024, '面板仅读取不超过 16 MiB 的普通文件')
  return fs.readFileSync(path, ...args)
}
export function existsSync(file) {
  try {
    return fs.existsSync(guarded(file))
  } catch {
    return false
  }
}
export const readdirSync = (file, ...args) => fs.readdirSync(guarded(file), ...args)
export const statSync = (file, ...args) => fs.statSync(guarded(file), ...args)
export const mkdirSync = (file, ...args) => fs.mkdirSync(guarded(file, true), ...args)
export const writeFileSync = (file, ...args) => fs.writeFileSync(guarded(file, true), ...args)
export const appendFileSync = (file, ...args) => fs.appendFileSync(guarded(file, true), ...args)
export const renameSync = (a, b) => fs.renameSync(guarded(a, true), guarded(b, true))

const registry = {
  list() {
    return (current()?.roots || []).map((path) => ({ id: path, path, title: basename(path) }))
  },
  async resolveByPath(path) {
    return registry.list().find((w) => w.path === path)
  },
  async create(path) {
    current().add.add(current().check(path))
  },
  async delete(path) {
    current().remove.add(current().check(path))
  },
}
async function load() {
  const hook = registerHooks({
    resolve(specifier, context, next) {
      if (context.parentURL === vendor.href && specifier === 'node:fs')
        return { url: import.meta.url, shortCircuit: true }
      return next(specifier, context)
    },
  })
  let panel
  try {
    panel = await import(vendor.href)
  } finally {
    hook.deregister()
  }
  let handler
  const services = {
    workspaceRegistry: registry,
    subprocess: subprocess(current),
    webServer: {
      register(route) {
        handler = route.handler
      },
    },
    effect: (setup) => setup(),
  }
  panel.apply({
    inject(_names, setup) {
      return setup(services)
    },
  })
  requireValue(handler, '面板未注册路由')
  return handler
}

function safeRemote(value, scope) {
  const raw = clean(value)
  if (isAbsolute(raw)) {
    scope.localRemote = true
    return scope.check(raw)
  }
  const scp = /^git@[\w.-]+:[\w./-]+$/.test(raw)
  if (!scp) {
    const url = new URL(raw)
    requireValue(
      ['https:', 'ssh:'].includes(url.protocol) &&
        url.hostname &&
        !url.password &&
        !url.search &&
        !url.hash &&
        (!url.username || url.protocol === 'ssh:') &&
        !/\s/.test(raw),
      '请使用 HTTPS 或 SSH 仓库地址',
    )
  }
  return raw
}

async function validate(scope, url) {
  const q = url.searchParams
  const route = scope.route
  for (const [key, value] of q) {
    requireValue(q.getAll(key).length === 1, '参数不能重复')
    if (!value) continue
    if (['repo', 'dir', 'parent'].includes(key)) {
      // The Rust writer lock and the route must always identify the same root.
      requireValue(
        ['repo', 'dir', 'parent'].filter((k) => q.has(k)).length === 1,
        '只允许指定一个工作区',
      )
      const dir = await scope.directory(value.trim())
      q.set(key, dir)
      // Also bound the inputs passed to the CLI, which owns its own filesystem calls.
      for (const sub of [
        '.specrune',
        '.specrune/.runtime',
        '.specrune/tasks',
        '.specrune/config.yaml',
        '.git',
      ]) {
        scope.check(join(dir, sub))
      }
      if (route === '/specrune/project/import') scope.check(join(dir, '.trellis'))
      if (
        ['/specrune/project/init', '/specrune/project/import', '/specrune/project/update'].includes(
          route,
        )
      )
        for (const sub of [
          '.gitignore',
          '.gitattributes',
          '.specrune/.version',
          '.specrune/.developer',
          '.specrune/workflow.md',
          '.specrune/spec',
          '.specrune/sessions',
          '.specrune/.state',
        ])
          scope.check(join(dir, sub))
      if (route === '/specrune/host')
        for (const sub of ['.codex', '.agents', '.opencode', '.claude', '.pi'])
          scope.check(join(dir, sub))
    }
    if (['developer', 'branch', 'base', 'ref', 'name'].includes(key)) {
      const atom = clean(value.trim())
      requireValue(
        !atom.startsWith('-') &&
          !['.', '..', '__proto__', 'prototype', 'constructor'].includes(atom),
        '无效的参数',
      )
      if (['developer', 'name'].includes(key))
        requireValue(!/[\\/:]/.test(atom), '名称不能包含路径')
      if (['branch', 'base'].includes(key))
        requireValue(!/[\s\\~^:?*\[]|\.\.|@\{/.test(atom), '无效的分支名称')
      if (key === 'ref')
        requireValue(/^(?:archive\/\d{4}-\d{2}\/)?[\w.-]+$/.test(value), '无效的任务标识')
    }
    if (key === 'url' || key === 'origin') q.set(key, safeRemote(value, scope))
    if (key === 'key')
      requireValue(!['__proto__', 'prototype', 'constructor'].includes(value), '无效的状态键')
  }
  const repo = q.get('repo')
  const target = q.get('path')
  if (route === '/specrune/task' && repo && q.get('ref'))
    scope.check(join(repo, '.specrune/tasks', q.get('ref'), 'task.json'))
  if (route === '/specrune/open') {
    requireValue(repo)
    const path = await scope.directory(target)
    requireValue(!basename(path).toLowerCase().endsWith('.app'), '只能打开普通文件夹')
    q.set('path', path)
    if (!inside(repo, path) && scope.trees.has(path)) q.set('repo', path)
  } else if (target) {
    clean(target)
    if (route === '/specrune/spec') {
      requireValue(repo && !isAbsolute(target))
      const abs = scope.check(resolve(repo, target))
      requireValue(inside(join(repo, '.specrune/spec'), abs), '只允许阅读项目规范')
    } else if (route === '/specrune/worktrees') {
      q.set('path', scope.check(target))
    } else q.set('path', await scope.directory(target))
  }
  if (route === '/specrune/project/create' && q.get('name') && q.get('parent')) {
    const path = scope.check(join(q.get('parent'), q.get('name').trim()))
    requireValue(!fs.existsSync(path), '项目目录已存在，请改用登记已有项目')
  }
  if (route === '/specrune/project/update-status') {
    const root = upgrades.get(q.get('runId'))
    if (root) requireValue(scope.roots.includes(root))
    requireValue(/^\d+$/.test(q.get('offset') || '0'), '无效日志位置')
  }
  if (route === '/specrune/host') {
    requireValue(
      ['pi', 'opencode', 'claude', 'codex'].includes(q.get('host')) &&
        ['install', 'uninstall'].includes(q.get('verb')),
      '未知宿主或操作',
    )
    for (const key of ['dry', 'force', 'pscope'])
      if (q.has(key)) requireValue(['0', '1'].includes(q.get(key)), '无效的宿主操作')
  }
}
async function dispatch(handler, message) {
  const { id, method, path } = message
  requireValue(
    Number.isSafeInteger(id) &&
      ['GET', 'POST'].includes(method) &&
      typeof path === 'string' &&
      /^\/specrune\/[a-z-]+(?:\/[a-z-]+)?(?:\?[^#]*)?$/.test(path),
    '无效的面板请求',
  )
  const url = new URL(path, 'http://localhost')
  const scope = new Scope(message, url.pathname)
  return requests.run(scope, async () => {
    await validate(scope, url)
    let result
    const response = {
      writeHead() {},
      end(body) {
        result = JSON.parse(body)
      },
    }
    await handler({ url: url.pathname + url.search, method }, response)
    requireValue(result, '面板没有返回结果')
    if (
      result.ok &&
      ['/specrune/project/create', '/specrune/project/clone'].includes(scope.route)
    ) {
      const dir = scope.check(result.dir)
      requireValue(dirname(dir) === url.searchParams.get('parent'))
      scope.add.add(dir)
    }
    if (result.runId && scope.route === '/specrune/project/update') {
      upgrades.set(result.runId, url.searchParams.get('repo'))
      if (upgrades.size > 20) upgrades.delete(upgrades.keys().next().value)
    }
    if (scope.route === '/specrune/project/update-status' && !result.error) {
      // The panel cursor is a byte offset. The upstream string slice would
      // otherwise skip Chinese text in the middle of a running update.
      const run = url.searchParams.get('runId')
      const root = upgrades.get(run)
      if (root) {
        const log = readFileSync(join(root, '.specrune', '.runtime', 'update-' + run + '.log'))
        result.text = log.subarray(Number(url.searchParams.get('offset') || 0)).toString('utf8')
        result.offset = log.length
      }
    }
    return {
      id,
      result,
      ...(scope.add.size && { add: [...scope.add] }),
      ...(scope.remove.size && { remove: [...scope.remove] }),
    }
  })
}

async function main() {
  const handler = await load()
  const lines = createInterface({ input: process.stdin, crlfDelay: Infinity })
  const send = (value) => process.stdout.write(JSON.stringify(value) + '\n')
  lines.on('line', async (line) => {
    let request
    try {
      request = JSON.parse(line)
      send(await dispatch(handler, request))
    } catch (error) {
      send({ id: request?.id ?? null, result: { error: error.message || '面板请求失败' } })
    }
  })
  process.once('SIGTERM', () => {
    stopChildren()
    lines.close()
    process.stdin.destroy()
  })
}
main().catch(() => {
  process.exitCode = 1
})
