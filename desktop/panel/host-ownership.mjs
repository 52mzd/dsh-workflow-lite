import { lstatSync } from 'node:fs'
import { basename, isAbsolute, join, relative, sep } from 'node:path'
import { isDeepStrictEqual } from 'node:util'

// A registered relative path must still point inside this host. In particular,
// a parent directory replaced with a link can redirect the core's unlink.
function regularFile(root, path) {
  let dir = root
  for (const part of relative(root, path).split(sep)) {
    const stat = lstatSync(dir, { throwIfNoEntry: false })
    if (!stat) return false
    if (!stat.isDirectory()) throw Error('宿主路径已重定向或类型不符，请核对安装目录。')
    dir = join(dir, part)
  }
  const stat = lstatSync(path, { throwIfNoEntry: false })
  if (stat && !stat.isFile()) throw Error(`请核对宿主文件 ${basename(path)} 的类型。`)
  return !!stat
}

// Before plugin manifests, project init recorded hashes relative to the
// workspace. Only v2 is an ownership baseline (see installer-core).
function legacyHashes(targets, core) {
  if (!targets.projectRoot) return new Map()
  const path = join(targets.projectRoot, '.specrune', '.template-hashes.json')
  try {
    if (!regularFile(targets.projectRoot, path)) return new Map()
    const doc = JSON.parse(core.readIfExists(path))
    if (
      doc.__version === 2 &&
      doc.hashes &&
      typeof doc.hashes === 'object' &&
      !Array.isArray(doc.hashes)
    )
      return new Map(
        Object.entries(doc.hashes).map(([key, hash]) => [key.replaceAll('\\', '/'), hash]),
      )
  } catch {
    // Invalid JSON is not evidence. Avoid quoting it in the diagnostic.
  }
  return new Map()
}

// The local.16 and local.18 installers ship identical host templates except
// for this private skill. Re-render the global entry with the original CLI
// path, without importing an old adapter or executing the recorded binary.
const goalSkill = 'skills/specrune-goal/SKILL.md'
const local16GoalHash = {
  pi: 'dd49e93a88b8b87c34ea052e81be28dc53cc089099930c42bff6ec35a177e72a',
  opencode: 'bf6692ea86907ebb70ca2c5d7668c46a6a7470119001afc839c53f1430778c4e',
}

function previousReceipt(adapter, state, request) {
  return (
    request.published &&
    adapter.version === '0.18.1-local.18' &&
    state?.version === '0.18.1-local.16' &&
    request.previousReceipt?.version === state.version
  )
}

// The core accepts byte-identical files even without a manifest, both for
// adoption and for removal. Require independent evidence before either path.
function checkFiles(targets, state, { adapter, plugin, core }, verb, request) {
  if (!state && verb === 'status') return
  const manifest = basename(targets.statePath)
  const invalid = () => Error(`宿主安装清单无效，请核对 ${manifest} 后重新检测。`)
  const client = adapter.name === 'pi' || adapter.name === 'opencode'
  const published = client && request.published && state?.version === request.published.version
  const previous = client && previousReceipt(adapter, state, request)
  const expectedCLI = published
    ? request.published.cli
    : previous
      ? request.previousReceipt.cli
      : request.cli
  if (
    client &&
    state &&
    ((!published && !previous && state.version !== adapter.version) ||
      state.cli !== 'global' ||
      typeof expectedCLI !== 'string' ||
      !isAbsolute(expectedCLI) ||
      state.cliPath !== expectedCLI)
  )
    throw Error('已安装的版本或 CLI 来自其他来源，请先核对原安装，不能覆盖或降级。')
  const files = client ? adapter.templateFiles(expectedCLI, { targets }) : adapter.templateFiles('')
  const templates = new Set(files.map((file) => file.rel))
  const expected = new Map()
  if (client) {
    for (const { rel, content } of files) {
      // The published Pi installer adds specrune- to prompt names at
      // install time. Both releases register the same paths except Goal.
      if (published && rel === goalSkill) continue
      expected.set(
        rel,
        previous && rel === goalSkill ? local16GoalHash[adapter.name] : core.contentHash(content),
      )
    }
  }
  const registered = new Map()
  if (state) {
    if (
      state.protocol !== adapter.protocol ||
      !state.files.length ||
      (state.host && state.host !== adapter.name)
    )
      throw invalid()
    for (const file of state.files) {
      if (
        !file ||
        typeof file.path !== 'string' ||
        registered.has(file.path) ||
        (client
          ? !expected.has(file.path) || (!published && file.sha256 !== expected.get(file.path))
          : !templates.has(file.path) && file.path !== plugin.bundledRel?.()) ||
        typeof file.sha256 !== 'string' ||
        !/^[a-f0-9]{64}$/.test(file.sha256)
      )
        throw invalid()
      registered.set(file.path, file.sha256)
    }
  }
  const legacy = state ? null : legacyHashes(targets, core)
  for (const rel of new Set([...templates, ...registered.keys()])) {
    const path = core.resolveWithin(targets.root, rel)
    if (!regularFile(targets.root, path) || verb === 'status') continue
    // Normal uninstall keeps edits to registered files. Explicit force
    // applies only to those registered paths.
    if (registered.has(rel) && (verb === 'uninstall' || !templates.has(rel))) continue
    const hash =
      registered.get(rel) ??
      (targets.projectRoot && legacy?.get(relative(targets.projectRoot, path).split(sep).join('/')))
    if (hash && hash === core.contentHash(core.readIfExists(path))) continue
    throw Error(
      `同名文件已修改或未登记（${rel}），请核对 ${manifest}，备份并移开冲突文件后重新预览。`,
    )
  }
  // Status from the core only lists paths that still have a manifest row.
  return [...(client ? expected.keys() : templates)].every((rel) => registered.has(rel))
}

// Hook and settings files are shared with the user. Check them before the core edits
// individual files and keep parse errors (which can quote secrets) private.
function readSettings(root, file, ctx, jsonc = false) {
  try {
    if (!regularFile(root, file)) return { doc: {} }
    const raw = ctx.readIfExists(file)
    // OpenCode permits comments and trailing commas. Preserve quoted URLs.
    const text = jsonc
      ? raw
          .replace(/"(?:\\.|[^"\\])*"|\/\/[^\n]*|\/\*[\s\S]*?\*\//g, (s) =>
            s.startsWith('"') ? s : ' ',
          )
          .replace(/"(?:\\.|[^"\\])*"|,(?=\s*[}\]])/g, (s) => (s === ',' ? '' : s))
      : raw
    const doc = text?.trim() ? JSON.parse(text) : {}
    if (!doc || typeof doc !== 'object' || Array.isArray(doc)) throw Error()
    return { raw, doc }
  } catch {
    throw Error('无法安全读取宿主 ' + basename(file) + '，请检查文件类型、权限和 JSON 格式。')
  }
}

// Native package registrations and managed files are independent entry
// points. Never follow URLs or read arbitrary directories named by settings.
function checkPackageSources(list, file) {
  if (list == null) return
  if (!Array.isArray(list)) throw Error('请核对 ' + file + ' 中的插件列表。')
  for (const entry of list) {
    const source = Array.isArray(entry) ? entry[0] : (entry?.source ?? entry)
    if (
      typeof source === 'string' &&
      /(?:^|[/\\:])specrune(?:-pi|-opencode)?(?:$|[@#./\\])/i.test(source)
    )
      throw Error(file + ' 已配置其他来源的 SpecRune 插件，请先核对原安装，避免重复加载。')
  }
}

function registeredCommand(state, plugin) {
  if (state?.cli === 'path' && !state.cliPath) return plugin.HOOK_COMMAND
  // The project adapter also records a PATH fallback as global + an empty path.
  if (state?.cli === 'global' && state.cliPath === '') return plugin.HOOK_COMMAND
  if (
    ['global', 'bundled'].includes(state?.cli) &&
    typeof state.cliPath === 'string' &&
    isAbsolute(state.cliPath)
  )
    return plugin.hookCommandForBinary(state.cliPath)
  return null
}

// Match single entries, allowing unrelated neighbors in the same group. The
// adapter would otherwise adopt or delete *any* matching command, regardless
// of its event, matcher, timeout or other options.
function checkHooks(doc, state, plugin) {
  const file = plugin.HOOKS_REL
  const command = registeredCommand(state, plugin)
  const { hooks } = JSON.parse(plugin.defaultHooks(command ?? plugin.HOOK_COMMAND))
  const remaining = new Map(
    Object.entries(hooks).map(([event, groups]) => [event, new Set(groups)]),
  )
  const token = /(?:^|\s)["']?codex-hook(?=["'\s;&|]|$)/
  if (doc.hooks != null && (typeof doc.hooks !== 'object' || Array.isArray(doc.hooks)))
    throw Error('请检查 ' + file + ' 的 Hook 配置格式。')
  for (const [event, groups] of Object.entries(doc.hooks ?? {})) {
    // Codex scrubs matching commands even in events it never creates. Goal's
    // separate PreToolUse handler stays under its own manifest and checks.
    const expected = remaining.get(event)
    if (!Array.isArray(groups)) {
      if (expected) throw Error('请检查 ' + file + ' 的 Hook 事件格式。')
      continue
    }
    for (const group of groups) {
      if (!Array.isArray(group?.hooks)) continue
      for (const entry of group.hooks) {
        if (typeof entry?.command !== 'string' || !token.test(entry.command)) continue
        const candidate = { ...group, hooks: [entry] }
        const match = expected && [...expected].find((item) => isDeepStrictEqual(item, candidate))
        if (!command || !match)
          throw Error(
            file + ' 中有未登记、重复或自定义的 SpecRune Hook，请先核对命令、事件和匹配条件。',
          )
        expected.delete(match)
      }
    }
  }
  return [...remaining.values()].every((groups) => !groups.size)
}

export function guardHostOwnership(adapter, kit, verb, request) {
  const { plugin, core } = kit
  const codex = adapter.name === 'codex'
  const config = plugin.HOOKS_REL ?? plugin.SETTINGS_REL
  const settings = (targets) => join(targets.root, config)
  let targets
  let completeHook
  let completeFiles
  return {
    ...adapter,
    // Only a registered legacy CLI can reach the core as a binary. Its hash
    // covers raw bytes, including invalid UTF-8 and CRLF.
    isBinaryRel: (rel) => rel === plugin.bundledRel?.(),
    resolveTargets(opts, ctx) {
      targets = adapter.resolveTargets(opts, ctx)
      return targets
    },
    loadState(path) {
      regularFile(targets.projectRoot ?? targets.root, path)
      const loaded = adapter.loadState(path)
      completeFiles = checkFiles(targets, loaded.state, kit, verb, request)
      if (config) {
        const { doc } = readSettings(targets.root, settings(targets), core)
        if (codex) completeHook = checkHooks(doc, loaded.state, plugin)
        else if (verb === 'install' || !loaded.state) {
          checkPackageSources(doc.packages, config)
          if (Array.isArray(doc.extensions))
            checkPackageSources(
              doc.extensions.filter((entry) => entry !== plugin.EXTENSION_MOUNT),
              config,
            )
        }
      } else if (adapter.name === 'opencode' && (verb === 'install' || !loaded.state)) {
        for (const root of [targets.root, targets.projectRoot].filter(Boolean)) {
          for (const file of ['opencode.json', 'opencode.jsonc']) {
            const { doc } = readSettings(root, join(root, file), core, true)
            checkPackageSources(doc.plugin, file)
          }
        }
      }
      return loaded
    },
    statusPayload(targets, state, ctx, payload) {
      const result = adapter.statusPayload?.(targets, state, ctx, payload) ?? payload
      // A valid manifest remains removable even if every file went missing.
      result.installed = Boolean(state)
      if (state && !completeFiles) result.incomplete = true
      if (request.published) {
        const intact = completeFiles && result.files.every((file) => file.state === 'ok')
        result.receiptInstalled = state?.version === adapter.version && intact
        if (previousReceipt(adapter, state, request)) result.previousReceiptInstalled = intact
      }
      if (codex) result.hooks.hook = completeHook
      return result
    },
    ...(codex && {
      mergeOwnedConfig(targets, templates, opts, ctx) {
        const { doc } = readSettings(targets.root, settings(targets), ctx)
        checkHooks(doc, ctx.state, plugin)
        return adapter.mergeOwnedConfig(targets, templates, opts, ctx)
      },
    }),
    ...(config && {
      scrubOwnedConfig(targets, state, opts, ctx) {
        const path = settings(targets)
        const { raw, doc } = readSettings(targets.root, path, ctx)
        if (codex) {
          checkHooks(doc, state, plugin)
          return adapter.scrubOwnedConfig(targets, state, opts, ctx)
        }
        if (!state) return { label: 'settings', path, action: 'unchanged' }
        // Pi templates in prompts/ never establish ownership of the shared mount.
        if (!Array.isArray(doc.prompts) || !doc.prompts.length)
          return adapter.scrubOwnedConfig(targets, state, opts, ctx)
        const result = plugin.scrubSettings(raw, { removePrompts: false })
        if (result.error) throw Error('无法安全清理宿主 settings.json，请核对配置。')
        const next = JSON.parse(result.content)
        const changed = !isDeepStrictEqual(doc, next)
        if (changed && !opts.dryRun) ctx.atomicWriteFile(path, JSON.stringify(next, null, 2) + '\n')
        return { label: 'settings', path, action: changed ? 'updated' : 'unchanged' }
      },
    }),
  }
}
