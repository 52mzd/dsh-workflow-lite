// Codex user-level adapter. The native plugin owns hook registration,
// while the pinned SpecRune installer owns its agents and skill policy.
import { lstatSync, mkdirSync, mkdtempSync, readFileSync, unlinkSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, isAbsolute, join, relative, resolve } from 'node:path'
import { isDeepStrictEqual } from 'node:util'
import { codexPlugin } from './codex-plugin.mjs'
import { exportBundle } from './vendor/codex/src/bundle.mjs'
import { scrubHooks as scrubLegacyHooks } from './vendor/codex/src/install.mjs'

const supportsGoal =
  ['darwin', 'linux'].includes(process.platform) && ['arm64', 'x64'].includes(process.arch)

// The Codex package redirects --scope global to a project. Keep its templates,
// hook definitions, file hashes and installer core, but supply a user-level target.
// Validate the entire write set before the core reconciles even the first file.
function codexPath(path, directory = false) {
  const entry = lstatSync(path, { throwIfNoEntry: false })
  if (!entry) return false
  if (entry.isSymbolicLink() || !(directory ? entry.isDirectory() : entry.isFile()))
    throw Error(`Codex 路径是符号链接或类型不符，请先检查 ${path}`)
  return true
}

// The pinned Goal adapter turns some parser exceptions into warnings or a
// nested status error. Reject malformed input before it can quote any of it.
function checkProjectJson(path, label, allowEmpty = false) {
  if (!codexPath(path)) return
  const text = readFileSync(path, 'utf8')
  if (allowEmpty && !text.trim()) return
  try {
    JSON.parse(text)
  } catch {
    throw Error('请检查项目 ' + label + ' 的 JSON 格式，修复后重新检测。')
  }
}

function projectAdapter(adapter, installing) {
  return {
    ...adapter,
    // Installation already checked CODEX_HOME, which the stock check ignores.
    ...(installing && { detectOtherScope: undefined }),
    resolveTargets(opts, ctx) {
      const targets = adapter.resolveTargets(opts, ctx)
      const { root } = targets
      if (codexPath(root, true)) {
        checkProjectJson(join(root, 'hooks.json'), 'Codex hooks.json', true)
        const skills = join(root, 'skills')
        const goal = join(skills, 'specrune-goal')
        if (codexPath(skills, true) && codexPath(goal, true))
          checkProjectJson(join(goal, '.install.json'), 'Goal 安装记录 .install.json')
      }
      return targets
    },
    templateFiles(binary, ctx) {
      try {
        return adapter.templateFiles(binary, ctx)
      } catch (error) {
        // The adapter checks the active Goal records before modifying agents.
        if (error instanceof SyntaxError)
          throw Error('无法读取 Goal 运行记录，请检查 codex-goal 目录中的 JSON 文件后重试。')
        throw error
      }
    },
  }
}

// The upstream scrubber recognizes an executable even when a user has
// changed its event, matcher or timeout. Validate each candidate in its own
// group so neighboring user commands can still be preserved by the scrubber.
function checkLegacyHooks(plugin, raw, root, owned, template, command, path) {
  for (const [event, groups] of Object.entries(JSON.parse(raw).hooks)) {
    if (!Array.isArray(groups)) continue
    for (const group of groups) {
      if (!Array.isArray(group?.hooks)) continue
      for (const hook of group.hooks) {
        if (!plugin.isOurHookCommand(hook?.command, root, owned)) continue
        const candidate = { ...group, hooks: [{ ...hook, command }] }
        if (!isDeepStrictEqual(template.hooks[event]?.[0], candidate))
          throw Error(
            `发现自定义 SpecRune Hook（${event}），请先核对匹配条件和命令参数。文件 ${path}`,
          )
      }
    }
  }
}

export function inspectCodexHome({ adapter, core, plugin }, { cli, codex }, verb) {
  if (
    [
      adapter.mergeOwnedConfig,
      adapter.scrubOwnedConfig,
      adapter.stateFields,
      plugin.defaultHooks,
      plugin.scrubHooks,
      plugin.hookCommandForBinary,
      plugin.hooksHaveOurHook,
      plugin.isOurHookCommand,
    ].some((fn) => typeof fn !== 'function')
  )
    throw Error('当前 Codex 安装器不支持全局宿主管理，请核对 SpecRune 版本')
  const home = process.env.CODEX_HOME || join(homedir(), '.codex')
  const root = resolve(home)
  if (!isAbsolute(home) || dirname(root) === root) throw Error('CODEX_HOME 必须是有效的绝对目录')
  const statePath = join(root, 'specrune-install.json')
  const hooksPath = join(root, 'hooks.json')
  codexPath(root, true)
  codexPath(join(root, 'agents'), true)
  codexPath(hooksPath)
  codexPath(statePath)

  const templates = adapter.templateFiles()
  const agents = new Set(templates.map((file) => file.rel))
  if (!agents.size || [...agents].some((rel) => !/^agents\/specrune-[a-z0-9-]+\.toml$/.test(rel)))
    throw Error('无法确认 Codex 子代理模板，请核对 SpecRune 版本')
  const { state, error } = core.loadState(statePath)
  if (
    error ||
    (state &&
      (state.host !== 'codex' ||
        state.protocol !== adapter.protocol ||
        state.files.some((f) => !agents.has(f?.path) || !/^[a-f0-9]{64}$/.test(f.sha256))))
  )
    throw Error(`无法确认 Codex 全局安装清单，请先检查 ${statePath}`)

  const raw = core.readIfExists(hooksPath)
  const owned = [cli, state?.cliPath].filter(Boolean)
  // Use the pinned desktop scrubber for legacy hooks. The 0.18.0 installer
  // also deletes user events whose arrays were empty before migration.
  const scrub = raw?.trim() ? scrubLegacyHooks(raw, root, owned) : null
  if (scrub?.error) throw Error(`无法核对 Codex Hooks，请检查 ${hooksPath} 的格式`)
  const hooked = Boolean(raw && plugin.hooksHaveOurHook(raw, root, owned))
  if (!state && hooked) throw Error(`已有手动安装的 SpecRune Hooks，请先检查 ${hooksPath}`)
  const command = plugin.hookCommandForBinary(cli)
  const hooks = JSON.parse(plugin.defaultHooks(command))
  if (hooked && verb !== 'status')
    checkLegacyHooks(plugin, raw, root, owned, hooks, command, hooksPath)
  // Export into the private, short-lived request directory. This also allows
  // status and preview to compare the exact bytes without touching CODEX_HOME.
  const bundleDir = supportsGoal ? join(process.cwd(), 'plugin') : undefined
  if (bundleDir) exportBundle(bundleDir, cli)
  // The native Goal payload has its own release cycle. Its manifest must
  // match the exporter, even when the host adapter has a newer version.
  const version = supportsGoal
    ? JSON.parse(readFileSync(new URL('./vendor/codex/package.json', import.meta.url), 'utf8'))
        .version
    : adapter.version
  const native = codexPlugin({ root, cli, version, hooks, codex, bundleDir })
  const hookPlugin = hooked
    ? 'legacy'
    : native.update
      ? 'update'
      : native.incomplete
        ? 'repair'
        : native.installed
          ? 'ready'
          : 'missing'
  const hashes = new Map(state?.files.map((file) => [file.path, file.sha256]))
  for (const rel of agents) {
    const path = join(root, rel)
    const legacy = join(root, rel.replace('specrune-', 'specrune_'))
    if (verb === 'install' && codexPath(legacy))
      throw Error(`发现同名旧版 Codex 子代理，请先检查 ${legacy}`)
    // A normal uninstall intentionally leaves edited agents behind. They
    // block a new install but must not count as an installed host.
    if (!codexPath(path) || verb !== 'install') continue
    if (!hashes.has(rel)) throw Error(`已有未受管理的同名 Codex 子代理，请先检查 ${path}`)
    if (core.contentHash(readFileSync(path, 'utf8')) !== hashes.get(rel))
      throw Error(`Codex 子代理已修改，请先备份并核对 ${path}`)
  }
  return {
    targets: { root, statePath, scope: 'global' },
    templates,
    state,
    hooked,
    hooksPath,
    raw,
    scrub,
    native,
    hookPlugin,
    migrationOnly:
      hooked &&
      state?.version === adapter.version &&
      state.cliPath === cli &&
      state.skills?.scope === 'global' &&
      templates.every(({ rel }) => codexPath(join(root, rel))),
  }
}

// The upstream installer owns the global agents, skill policy and manifest.
// Redirect only its mixed-configuration stage: no second hooks.json writer.
export function codexAdapter(loaded, request, home) {
  const { adapter } = loaded
  const [verb, , scope] = request.args
  if (scope === 'project') {
    if (home?.state || home?.native.installed)
      throw Error('Codex 已全局安装，请先卸载全局宿主，避免重复加载 Hooks 和子代理')
    return projectAdapter(adapter, verb === 'install')
  }
  if (!home) return adapter
  const { targets, templates, state, hooked, hooksPath, native, hookPlugin } = home
  if (scope !== 'global' || (verb === 'uninstall' && !state))
    throw Error('找不到可管理的 Codex 全局安装')
  // This is a disposable installer process. Keep private hook files private
  // across the core's atomic replacement, including existing 0600 files.
  if (process.platform !== 'win32') process.umask(0o077)
  return {
    ...adapter,
    allowDir: false,
    mergeOwnedConfig: () => ({ label: 'hooks', action: 'unchanged', path: native.path }),
    scrubOwnedConfig: () => ({
      label: 'hooks',
      action: hooked ? 'updated' : 'absent',
      path: hooksPath,
    }),
    actualScope: undefined,
    detectOtherScope: undefined,
    // The project plan would incorrectly list a loose ~/.codex/skills copy.
    installPlanLines: undefined,
    resolveTargets: () => targets,
    templateFiles: () => templates,
    loadState: () => ({ state, error: null }),
    stateFields: (result, ctx) => ({ ...adapter.stateFields(result, ctx), host: 'codex' }),
    statusPayload(_targets, _state, _ctx, payload) {
      return {
        ...payload,
        // A partial install still owns its manifest. Leave uninstall enabled
        // even if the user has removed every hook and agent manually.
        installed: Boolean(state),
        hookPlugin,
        ...(native.pluginVersion && { pluginVersion: native.pluginVersion }),
        goal: { supported: supportsGoal, installed: native.goal, hook: native.goal },
        incomplete: Boolean(
          state &&
          (!['ready', 'update'].includes(hookPlugin) ||
            templates.some(
              ({ rel }) =>
                !payload.files.some((file) => file.path === rel && file.state !== 'missing'),
            )),
        ),
        hooks: { path: native.path, hook: native.installed },
      }
    },
    // The project adapter removes its entire legacy specrune/ directory.
    // Nothing in the user's equivalent directory belongs to this installer.
    uninstallExtra: undefined,
    installSummary: undefined,
    installDoneHint: undefined,
    uninstallSummary({ opts, removed, kept, scrub }) {
      const lines = [
        `${opts.dryRun ? '[dry-run] ' : ''}卸载 Codex 全局宿主，保留原有 Skills`,
        ...removed.map((rel) => `删除 ${join(targets.root, rel)}`),
        ...kept.map((rel) => `保留 ${join(targets.root, rel)}`),
      ]
      if (scrub.action === 'updated' || scrub.action === 'removed')
        lines.push(`移除 SpecRune Hooks ${hooksPath}`)
      lines.push(`删除 ${targets.statePath}`)
      return lines.join('\n') + '\n'
    },
  }
}

// Keep the original when a user edits a file while Codex is registering the
// plugin. A whole-directory restore could undo other settings or agents.
function restoreOwnedFiles(core, root, changes, error) {
  const failed = []
  let backup
  for (const [path, { original, written }] of changes) {
    try {
      codexPath(root, true)
      codexPath(dirname(path), true)
      codexPath(path)
      const current = core.readIfExists(path)
      if (current === original) continue
      if (current === written) {
        if (original === null) unlinkSync(path)
        else core.atomicWriteFile(path, original)
        continue
      }
    } catch {
      // Save a recovery copy below if the original path cannot be restored.
    }
    failed.push(path)
    if (original === null) continue
    try {
      codexPath(root, true)
      backup ??= mkdtempSync(join(root, '.workflow-lite-recovery-'))
      const dest = join(backup, relative(root, path))
      mkdirSync(dirname(dest), { recursive: true, mode: 0o700 })
      core.atomicWriteFile(dest, original)
    } catch {
      failed.push('无法写入备份 ' + path)
    }
  }
  if (failed.length) {
    const note = backup ? '。原始文件备份 ' + backup : ''
    throw Error(error.message + '。未能安全回退，请核对 ' + failed.join('、') + note, {
      cause: error,
    })
  }
}

// Snapshot only adapter-owned targets. The native plugin transaction handles
// its marketplace, cache and config. Never restore a whole user directory.
export async function codexChange(loaded, home, request, execute) {
  const { core } = loaded
  const { targets, templates, hooksPath, raw, scrub, hooked, native, migrationOnly } = home
  const removing = request.args[0] === 'uninstall'
  const dry = request.args.includes('--dry-run')
  const verb = removing ? '卸载' : hooked ? '迁移到' : '安装或更新'
  if ((!removing || native.installed) && !request.codex)
    throw Error('找不到支持插件的 Codex CLI，请安装或更新 Codex。')
  if (!removing && /\b(?:codex-hook|specrune-goal)\b/.test(scrub?.content ?? ''))
    throw Error('存在无法确认来源的 SpecRune Hook，请先检查 ' + hooksPath)
  const plan = [`${verb} Codex 原生插件 SpecRune`, native.path]
  if (hooked) plan.push('移除全局旧版 SpecRune Hooks · ' + hooksPath)
  if (!removing) {
    if (supportsGoal) plan.push('包含 specrune-goal 技能和 Bash 的 PreToolUse Hook。')
    plan.push(
      `首次安装或迁移后，请在 Codex /hooks 中审阅并信任${supportsGoal ? '四' : '三'}个插件 Hooks，再新开会话。`,
    )
  }
  const onlyHooks = !removing && migrationOnly
  if (onlyHooks) plan.push('保留当前全局 Skills、三个子代理和安装清单。')
  if (dry) {
    console.log('[dry-run] ' + plan.join('\n'))
    return onlyHooks ? 0 : execute()
  }
  const snapshot = new Map()
  if (!onlyHooks)
    for (const path of [targets.statePath, ...templates.map(({ rel }) => join(targets.root, rel))])
      snapshot.set(path, { original: core.readIfExists(path) })
  try {
    if (!onlyHooks) {
      let code
      try {
        code = await execute()
      } finally {
        // Freeze the adapter's output before invoking the independent CLI.
        for (const [path, record] of snapshot) {
          codexPath(dirname(path), true)
          codexPath(path)
          record.written = core.readIfExists(path)
        }
      }
      if (code !== 0) throw Error('宿主安装步骤失败，未切换插件。')
    }
    if (core.readIfExists(hooksPath) !== raw) throw Error('配置已变化，请重新检查 Codex Hooks。')
    if (hooked) {
      snapshot.set(hooksPath, { original: raw, written: scrub.fullyEmpty ? null : scrub.content })
      if (scrub.fullyEmpty) unlinkSync(hooksPath)
      else core.atomicWriteFile(hooksPath, scrub.content)
    }
    if (removing) native.uninstall()
    else native.install()
  } catch (error) {
    restoreOwnedFiles(core, targets.root, snapshot, error)
    throw error
  }
  console.log(plan.join('\n'))
  return 0
}
